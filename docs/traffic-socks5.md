# 选择加入 SOCKS5 入站代理和原始 TCP 记录 (P4.1a)

ARTEX 在 `traffic/` 中提供了一个选择加入 **RFC 1928 SOCKS5 `CONNECT`** 入站侦听器，该侦听器记录与 HTTP 流量分开的原始 TCP 连接。

## 选择加入配置（默认关闭）

|环境变量 |默认 |行为 |
|---|---|---|
| `ARTEX_SOCKS5_ENABLED` |取消设置（关闭）|设置为 `1` / `true` / `on` / `yes` 以在 `127.0.0.1:1080`（环回）上启动 SOCKS5 侦听器。即使设置了 `ARTEX_SOCKS5_ADDR`，显式 `0` / `false` / `off` / `no` 也会强制关闭它。 |
| `ARTEX_SOCKS5_ADDR` | `127.0.0.1:1080` |显式 TCP 绑定地址；设置非空值也会启用侦听器，除非 `ARTEX_SOCKS5_ENABLED` 明确为 false。 |

- **标记关闭**：没有启动 SOCKS5 侦听器，并且 HTTP MITM 记录代理是字节相同的。
- **需要流量记录器**：服务器仅在启用流量记录器时启动 SOCKS5 侦听器（在 `server/manager.go` 中的流量代理块内）。如果禁用流量捕获，设置 `ARTEX_SOCKS5_ENABLED` / `ARTEX_SOCKS5_ADDR` 不会打开侦听器。
- **代理不变**：工作人员和工具保持 `HTTP_PROXY`、`HTTPS_PROXY` 和 `ALL_PROXY` 指向现有的 HTTP 代理； ARTEX 不会静默地将代理切换到 SOCKS5。
- **仅限环回客户端**：RFC 1929 username/password (`0x02`) 不验证凭据（用户名仅带有节奏标记 `artex-pace`），因此它的提供方式与 no-auth (`0x00`) 相同：仅向环回客户端提供。无论它提供哪种方法，从任何其他地址连接的客户端都会被 `0xFF`（*没有可接受的方法*）拒绝，因此将 `ARTEX_SOCKS5_ADDR` 绑定到非环回地址不会公开开放代理；它只是不接受远程客户端。目标门和出口调控器仍然适用于每个接受的连接。

## 协议范围 (P4.1a)

- **命令**：默认为 `CONNECT` (`0x01`)。 `BIND` (`0x02`) 和未知命令返回 RFC 1928 回复 `0x07` (*不支持命令*)。 `UDP ASSOCIATE` (`0x03`) 也会返回 `0x07`，除非设置了 `ARTEX_SOCKS5_UDP_ENABLED=1`（请参阅 [docs/traffic-socks5-udp.md](traffic-socks5-udp.md)）。
- **寻址**：IPv4 (`0x01`)、域名 (`0x03`) 和 IPv6 (`0x04`)。未知地址类型返回 `0x08`（*不支持地址类型*）。
- **身份验证**：
  - 环回对等点 (`net.IP.IsLoopback()`) 可以通过**无身份验证** (`0x00`) 进行连接。仅提供 `0x00` 的非环回对等点将被 `0x05 0xFF` 拒绝。
  - **Username/Password**（`0x02`、RFC 1929）无需凭据即可接受，因此客户端可以通过用户名中的速度标记（`artex-pace`、`egress.PaceUser`）。
- **中继**：全双工、半关闭感知（每个方向上 `CloseWrite` 位于 EOF 上）。

## 拨号前的策略执行

在打开任何出站 TCP 套接字之前，侦听器会调用 HTTP 路径使用的相同控件：

1. **出口调控器 (`egress.Do(egress.Current(), ...)`)**：强制执行主动噪声配置文件（`off` 是零延迟直通）。如果等待 slot/token 的时间超过 `PaceTimeout`，则在使用 SOCKS5 回复 `0x02` 进行拨号之前会拒绝连接（*规则集不允许连接*）。
2. **目标门（`intercept.Interceptor.DialSOCKS5` / `intercept.PinnedDialer`）**：强制执行全局资产块规则（在新的 DNS 解析之前和之后）和任何启用的 `intercept.TargetScope` pins/exemptions，仅拨打经过验证的地址。被阻止的目标在拨号前返回`0x02`； DNS 查找失败返回 `0x04`（*主机无法访问*）。

## 原始 TCP 存储 (SQLite)

每个完成的中继连接都会将一行写入 SQLite 流量索引中的 `raw_tcp_streams` 表（`traffic/traffic.go`、`indexSchema` — 无 PostgreSQL 迁移）：

- 列：`id` (`tcp-<ms>-<seq>`)、`protocol` (`'tcp'`)、`host`、`port`、`started_at`、`ended_at`、`duration_ms`、`c2s_bytes`、`s2c_bytes`、`truncated`、`c2s_preview`、 `c2s_blob`、`s2c_preview`、`s2c_blob`。
- **没有 HTTP 交换行**：原始 TCP 流永远不会插入到 `exchanges` 中。
- **预览和斑点溢出**：
  - 高达 `PreviewBytes`（默认 `8 KiB`）的定向有效负载在 `c2s_preview` / `s2c_preview` 中保持内联。
  - `PreviewBytes` 之上的有效负载保持前导 `PreviewBytes` 内联，并将捕获的字节（最多 `MaxBytesPerDir`）原子地（临时文件 + 重命名）溢出到 `_blobs/sha256/` 中，并在流的 `tcp-*` ID 下的 `blob_refs` 中注册引用。
  - 超过 `MaxBytesPerDir` 设置 `truncated = 1`，同时继续计算准确的总转发 `c2s_bytes` / `s2c_bytes`。

## 操作范围

|参数|默认 |
|---|---|
| `MaxConcurrent` | `64` 活动流（过多连接接收 `0x01`）|
| `MaxBytesPerDir` | `4 MiB` 按方向捕获 |
| `PreviewBytes` | `8 KiB` 每个方向内联预览 |
| `IdleTimeout` | `2m` 单向 read/write 截止日期 |
| `HandshakeTimeout` | `10s` 用于问候语、身份验证和 `CONNECT` 请求 |
| `DialTimeout` | `30s` 出站 TCP 连接超时 |
| `PaceTimeout` | `30s` 出口调控器等待绑定 |

关闭 `Traffic` 会停止接受新的 SOCKS5 连接，关闭活动套接字，并等待所有处理程序 goroutine 退出，然后再关闭 SQLite。
