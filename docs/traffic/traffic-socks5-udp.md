# 可选的 SOCKS5 UDP ASSOCIATE 与原始 UDP 录制（P4.1c）

ARTEX 为可选的 SOCKS5 入站监听器扩展了 **RFC 1928 `UDP ASSOCIATE`（`0x03`）**，**优先支持 IPv4**，
逐数据报执行目的地策略，并把转发的数据报与 HTTP 流量分开录制到 SQLite 中。透明 UDP
（`IP_RECVORIGDSTADDR`）不在本文范围内，另行规划（C2）。

## 开启配置（默认关闭）

| 环境变量 | 默认值 | 行为 |
|---|---|---|
| `ARTEX_SOCKS5_UDP_ENABLED` | 未设置（关闭） | 设为 `1` / `true` / `on` / `yes` 可在 SOCKS5 监听器上启用 RFC 1928 `UDP ASSOCIATE`（同时会在 `ARTEX_SOCKS5_ADDR` 或 `127.0.0.1:1080` 启动 SOCKS5 监听器，除非 `ARTEX_SOCKS5_ENABLED` 被显式设为 `0`/`false`/`off`/`no`）。 |
| `ARTEX_SOCKS5_ENABLED` | 未设置（关闭） | 显式设为 `0` / `false` / `off` / `no` 会禁用整个 SOCKS5 监听器（TCP 与 UDP），即使设置了 `ARTEX_SOCKS5_UDP_ENABLED`。 |
| `ARTEX_SOCKS5_ADDR` | `127.0.0.1:1080` | SOCKS5 TCP 控制监听器的绑定地址；每个关联的 IPv4 UDP 中继套接字绑定在同一个本地 IPv4 接口的临时端口（`:0`）上。 |

- **开关关闭即无监听**：
  - 所有 SOCKS5 开关未设置/关闭时，不启动 SOCKS5 监听器，也不打开 UDP 中继套接字。
  - SOCKS5 TCP 已启用而 `ARTEX_SOCKS5_UDP_ENABLED` 关闭时，`UDP ASSOCIATE`（`0x03`）会以 RFC 1928 回复 `0x07`（*不支持该命令*）拒绝，且不打开 UDP 套接字。
- **依赖流量录制器**：与 P4.1a、P4.1b 一样，只有启用流量录制器时服务端才会启动 SOCKS5 监听器（位于 `internal/interfaces/httpapi/manager.go` 的流量代理块内）。
- **仅限回环客户端**：如 [docs/traffic-socks5.md](traffic-socks5.md) 所述，请求 `UDP ASSOCIATE` 的控制连接只接受回环客户端，无论其提供哪种鉴权方式。

## 协议范围与生命周期

- **优先 IPv4**：
  - `UDP ASSOCIATE` 接受 IPv4（`0x01`）与域名（`0x03`）请求（包括 RFC 1928 §4 的 `0.0.0.0:0`）。IPv6（`0x04`）的 `UDP ASSOCIATE` 请求返回 `0x08`（*不支持该地址类型*）；IPv6 UDP 数据报目的地会被丢弃。
  - 每个客户端 UDP 数据报头（`RSV=0x0000`、`FRAG=0x00`、`ATYP=0x01` IPv4 或 `ATYP=0x03` 解析为 IPv4 的域名）单独解析。
- **不做分片重组**：
  - 按 RFC 1928 §7，`FRAG != 0` 的数据报直接丢弃，不做重组。
  - 每个转发的 `FRAG == 0` 数据报（以及每个上游回复数据报）在到达时即被记录，不做跨数据报重组。
- **客户端源地址固定**：
  - 临时中继端口上收到的客户端 UDP 数据报，只接受来自预期的 IPv4 客户端地址（`UDP ASSOCIATE` 中给定的 `DST.ADDR`/`DST.PORT`，或 TCP 控制连接对端 IP 在首个有效数据报时固定）。
  - 上游回复数据报只接受来自该关联此前转发过允许数据报的目的地（`ip:port`）。
- **与 TCP 控制连接绑定**：
  - 关闭 SOCKS5 TCP 控制连接会立即关闭两个 UDP 套接字并终止关联。
  - 超过 `UDPIdleTimeout`、`UDPMaxDatagrams` 或 `UDPMaxBytes`，或调用 `Traffic.Close()`，也会干净地关闭关联及其 TCP 控制连接。

## 逐数据报目的地的策略执行

在把**每一个**客户端到服务端的 UDP 数据报转发到 `(host, port)` 之前：

1. **目标闸门（`intercept.Interceptor.ResolveUDP4` / `intercept.PinnedUDP4Resolver`）**：执行全局资产阻断规则（域名、IP 与 CIDR，在新的 IPv4 DNS 解析前后各一次）以及任何已启用的 `intercept.TargetScope` 固定/豁免，返回已验证的 IPv4 `*net.UDPAddr`。
2. **出口调节器（`egress.Do(egress.Current(), ...)`）**：发送前执行当前噪声档位（`PaceTimeout`，默认 `30s`）。
3. **fail-closed 丢弃（绝不静默直通）**：目的地被目标闸门拒绝、DNS/IPv4 解析失败或被出口调节器拒绝的数据报会被**丢弃**，既不向上游发送字节，也不记录为已转发数据报。同一关联上后续被允许的数据报正常运行。

## 原始 UDP 存储（SQLite）

每个转发的数据报都会向 SQLite 流量索引（`internal/traffic/traffic.go`，`indexSchema`——不涉及 PostgreSQL 迁移）
的 `raw_udp_datagrams` 表写入一行：

- 列：`id`（`udp-<ms>-<seq>`）、`association_id`（`udpa-<ms>-<seq>`）、`protocol`（`'udp'`）、`host`、`port`、`direction`（`'c2s'` | `'s2c'`）、`ts`（Unix 毫秒）、`size`、`preview`、`blob`。
- **不写 HTTP 交换行**：原始 UDP 数据报绝不插入 `exchanges`。
- **预览与原子外溢**：
  - 不超过 `UDPPreviewBytes`（默认 `8 KiB`）的载荷内联保存在 `preview`。
  - 超过 `UDPPreviewBytes` 的载荷保留开头 `UDPPreviewBytes` 内联，并把完整数据报载荷以原子方式（临时文件 + 重命名）外溢到 `_blobs/sha256/`，其引用以该数据报的 `udp-*` ID 登记在 `blob_refs` 中。

## 运行边界

| 参数 | 默认值 |
|---|---|
| `MaxConcurrent` | 活跃 TCP 流与 UDP 关联合计 `64` |
| `UDPMaxDatagrams` | 每个关联转发的数据报数（`c2s` + `s2c`）`1000` |
| `UDPMaxBytes` | 每个关联转发的载荷字节（`c2s` + `s2c`）`4 MiB` |
| `UDPPreviewBytes` | 外溢前每个数据报的内联预览 `8 KiB` |
| `UDPIdleTimeout` | 每个关联的空闲超时 `2m` |
| `HandshakeTimeout` | 问候、鉴权与 `UDP ASSOCIATE` 请求共 `10s` |
| `DialTimeout` | 每个数据报的目标闸门 / DNS 查询上限 `30s` |
| `PaceTimeout` | 每个数据报的出口调节器等待上限 `30s` |