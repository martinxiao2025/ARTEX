# 可选的 SOCKS5 入站代理与原始 TCP 录制（P4.1a）

ARTEX 在 `internal/traffic/` 中提供一个可选的 **RFC 1928 SOCKS5 `CONNECT`** 入站监听器，
它与 HTTP 流量分开录制原始 TCP 连接。

## 开启配置（默认关闭）

| 环境变量 | 默认值 | 行为 |
|---|---|---|
| `ARTEX_SOCKS5_ENABLED` | 未设置（关闭） | 设为 `1` / `true` / `on` / `yes` 可在 `127.0.0.1:1080`（回环）启动 SOCKS5 监听器。显式设为 `0` / `false` / `off` / `no` 会强制关闭，即使设置了 `ARTEX_SOCKS5_ADDR`。 |
| `ARTEX_SOCKS5_ADDR` | `127.0.0.1:1080` | 显式的 TCP 绑定地址；设置非空值也会启用监听器，除非 `ARTEX_SOCKS5_ENABLED` 被显式设为 false。 |

- **开关关闭**：不启动 SOCKS5 监听器，HTTP MITM 录制代理的行为逐字节不变。
- **依赖流量录制器**：只有启用流量录制器时服务端才会启动 SOCKS5 监听器（位于 `internal/interfaces/httpapi/manager.go` 的流量代理块内）。若流量捕获已禁用，设置 `ARTEX_SOCKS5_ENABLED` / `ARTEX_SOCKS5_ADDR` 不会打开监听器。
- **智能体不受影响**：worker 与工具仍让 `HTTP_PROXY`、`HTTPS_PROXY`、`ALL_PROXY` 指向现有 HTTP 代理；ARTEX 不会悄悄把智能体切到 SOCKS5。
- **仅限回环客户端**：RFC 1929 用户名/密码（`0x02`）不校验凭据（用户名只携带节奏标记 `artex-pace`），因此它与无鉴权（`0x00`）按同样条件提供：仅对回环客户端。来自其他任何地址的客户端，无论提供哪种方法，都会以 `0xFF`（*无可接受的方法*）拒绝，因此把 `ARTEX_SOCKS5_ADDR` 绑到非回环地址不会暴露开放代理；它只是不接受任何远程客户端。目标闸门与出口调节器仍对每个被接受的连接生效。

## 协议范围（P4.1a）

- **命令**：默认支持 `CONNECT`（`0x01`）。`BIND`（`0x02`）与未知命令返回 RFC 1928 回复 `0x07`（*不支持该命令*）。除非设置 `ARTEX_SOCKS5_UDP_ENABLED=1`，`UDP ASSOCIATE`（`0x03`）同样返回 `0x07`（见 [docs/traffic-socks5-udp.md](traffic-socks5-udp.md)）。
- **地址类型**：IPv4（`0x01`）、域名（`0x03`）、IPv6（`0x04`）。未知地址类型返回 `0x08`（*不支持该地址类型*）。
- **鉴权**：
  - 回环对端（`net.IP.IsLoopback()`）可以用**无鉴权**（`0x00`）连接。仅提供 `0x00` 的非回环对端会以 `0x05 0xFF` 拒绝。
  - **用户名/密码**（`0x02`，RFC 1929）在不要求凭据的情况下接受，以便客户端在用户名中传入节奏标记（`artex-pace`，`egress.PaceUser`）。
- **中继**：全双工，支持半关闭（每个方向 EOF 时 `CloseWrite`）。

## 拨号前的策略执行

在打开任何出站 TCP 套接字之前，监听器会调用与 HTTP 路径相同的控制：

1. **出口调节器（`egress.Do(egress.Current(), ...)`）**：执行当前噪声档位（`off` 为零延迟直通）。若等待槽位/令牌超过 `PaceTimeout`，会在拨号前以 SOCKS5 回复 `0x02`（*规则不允许该连接*）拒绝。
2. **目标闸门（`intercept.Interceptor.DialSOCKS5` / `intercept.PinnedDialer`）**：执行全局资产阻断规则（在新的 DNS 解析前后各一次）以及任何已启用的 `intercept.TargetScope` 固定/豁免，只连接到已验证的地址。被阻断的目标在拨号前返回 `0x02`；DNS 查询失败返回 `0x04`（*主机不可达*）。

## 原始 TCP 存储（SQLite）

每一条完成的中继连接都会向 SQLite 流量索引（`internal/traffic/traffic.go`，`indexSchema`——不涉及 PostgreSQL 迁移）
的 `raw_tcp_streams` 表写入一行：

- 列：`id`（`tcp-<ms>-<seq>`）、`protocol`（`'tcp'`）、`host`、`port`、`started_at`、`ended_at`、`duration_ms`、`c2s_bytes`、`s2c_bytes`、`truncated`、`c2s_preview`、`c2s_blob`、`s2c_preview`、`s2c_blob`。
- **不写 HTTP 交换行**：原始 TCP 流绝不插入 `exchanges`。
- **预览与外溢**：
  - 每个方向不超过 `PreviewBytes`（默认 `8 KiB`）的载荷内联保存在 `c2s_preview` / `s2c_preview`。
  - 超过 `PreviewBytes` 的载荷保留开头 `PreviewBytes` 内联，并把捕获的字节（最多 `MaxBytesPerDir`）以原子方式（临时文件 + 重命名）外溢到 `_blobs/sha256/`，其引用以该流的 `tcp-*` ID 登记在 `blob_refs` 中。
  - 超过 `MaxBytesPerDir` 时置 `truncated = 1`，同时继续精确统计中继的 `c2s_bytes` / `s2c_bytes` 总量。

## 运行边界

| 参数 | 默认值 |
|---|---|
| `MaxConcurrent` | `64` 条活跃流（超出的连接收到 `0x01`） |
| `MaxBytesPerDir` | 每个方向捕获 `4 MiB` |
| `PreviewBytes` | 每个方向内联预览 `8 KiB` |
| `IdleTimeout` | 每个方向读写截止时间 `2m` |
| `HandshakeTimeout` | 问候、鉴权与 `CONNECT` 请求共 `10s` |
| `DialTimeout` | 出站 TCP 连接超时 `30s` |
| `PaceTimeout` | 出口调节器等待上限 `30s` |

关闭 `Traffic` 会停止接受新的 SOCKS5 连接、关闭活跃套接字，并等待所有处理 goroutine 退出后再关闭 SQLite。