# 选择加入 SOCKS5 UDP ASSOCIATE 和原始 UDP 录制 (P4.1c)

ARTEX 使用 **RFC 1928 `UDP ASSOCIATE` (`0x03`)**、**IPv4 优先** 扩展了选择加入的 SOCKS5 入站侦听器，强制执行每个数据报目标策略并与 SQLite 中的 HTTP 流量分开记录转发的数据报。透明 UDP (`IP_RECVORIGDSTADDR`) 超出了此处的范围，需要单独规划 (C2)。

## 选择加入配置（默认关闭）

|环境变量 |默认 |行为 |
|---|---|---|
| `ARTEX_SOCKS5_UDP_ENABLED` |取消设置（关闭）|设置为 `1` / `true` / `on` / `yes` 以在 SOCKS5 侦听器上启用 RFC 1928 `UDP ASSOCIATE`（在 `ARTEX_SOCKS5_ADDR` 或 `127.0.0.1:1080` 上启动 SOCKS5 侦听器，除非 `ARTEX_SOCKS5_ENABLED` 显式为 `0`/`false`/`off`/`no`）。 |
| `ARTEX_SOCKS5_ENABLED` |取消设置（关闭）|即使设置了 `ARTEX_SOCKS5_UDP_ENABLED`，显式 `0` / `false` / `off` / `no` 也会禁用整个 SOCKS5 侦听器（TCP 和 UDP）。 |
| `ARTEX_SOCKS5_ADDR` | `127.0.0.1:1080` | SOCKS5 TCP 控制监听器的绑定地址；每个关联 IPv4 UDP 中继套接字绑定在临时端口 (`:0`) 上的同一本地 IPv4 接口上。 |

- **关闭标志意味着没有听众**：
  - 对于所有 SOCKS5 标志 unset/off，不会启动 SOCKS5 侦听器和 UDP 中继套接字。
  - 启用 SOCKS5 TCP 并关闭 `ARTEX_SOCKS5_UDP_ENABLED` 时，`UDP ASSOCIATE` (`0x03`) 会被拒绝，并收到 RFC 1928 回复 `0x07`（*不支持命令*），并且不会打开任何 UDP 套接字。
- **需要流量记录器**：与 P4.1a 和 P4.1b 一样，服务器仅在启用流量记录器时启动 SOCKS5 侦听器（在 `server/manager.go` 中的流量代理块内）。
- **仅限环回客户端**：如 [docs/traffic-socks5.md](traffic-socks5.md) 中所述，仅环回客户端接受请求 `UDP ASSOCIATE` 的控制连接，无论它提供哪种身份验证方法。

## 协议范围和生命周期

- **首先是 IPv4**：
  - `UDP ASSOCIATE` 接受 IPv4 (`0x01`) 和域 (`0x03`) 请求（包括根据 RFC 1928 §4 的 `0.0.0.0:0`）。 IPv6 (`0x04`) `UDP ASSOCIATE` 请求返回 `0x08`（*不支持地址类型*）； IPv6 UDP 数据报目标被丢弃。
  - 每个客户端 UDP 数据报头（`RSV=0x0000`、`FRAG=0x00`、`ATYP=0x01` IPv4 或解析为 IPv4 的 `ATYP=0x03` 域）都会单独解析。
- **无碎片重组**：
  - 根据 RFC 1928 §7，带有 `FRAG != 0` 的数据报将被丢弃而无需重新组装。
  - 每个转发的 `FRAG == 0` 数据报（以及每个上游回复数据报）在到达时都会被记录，而无需进行交叉数据报重组。
- **客户端源固定**：
  - 临时中继端口上传入的客户端 UDP 数据报仅接受来自预期 IPv4 客户端地址（`UDP ASSOCIATE` 中给出的 `DST.ADDR`/`DST.PORT`，或固定在第一个有效数据报上的 TCP 控制连接的对等 IP）。
  - 仅接受来自关联先前将允许的数据报转发到的目的地 (`ip:port`) 的上游回复数据报。
- **绑定到 TCP 控制连接**：
  - 关闭 SOCKS5 TCP 控制连接会立即关闭两个 UDP 套接字并终止关联。
  - 超过 `UDPIdleTimeout`、`UDPMaxDatagrams` 或 `UDPMaxBytes`，或调用 `Traffic.Close()`，也会彻底关闭关联及其 TCP 控制连接。

## 每个数据报目的地的策略执行

在将 **每个** 客户端到服务器 UDP 数据报转发到 `(host, port)` 之前：

1. **目标门 (`intercept.Interceptor.ResolveUDP4` / `intercept.PinnedUDP4Resolver`)**：强制执行全局资产块规则（域、IP 和 CIDR，在新的 IPv4 DNS 解析之前和之后）和任何启用的 `intercept.TargetScope` pins/exemptions，返回经过验证的 IPv4 `*net.UDPAddr`。
2. **出口调节器 (`egress.Do(egress.Current(), ...)`)**：在发送之前强制执行活动噪声配置文件（`PaceTimeout`，默认 `30s`）。
3. **失败关闭丢弃（无静默直通）**：任何其目的地被目标门拒绝、DNS/IPv4 解析失败或被出口调控器拒绝的数据报都会被 **丢弃**，而不向上游发送字节，也不记录转发的数据报。同一关联上的后续允许数据报将正常继续。

## 原始 UDP 存储 (SQLite)

每个转发的数据报都会向 SQLite 流量索引中的 `raw_udp_datagrams` 表写入一行（`traffic/traffic.go`、`indexSchema` — 无 PostgreSQL 迁移）：

- 列：`id` (`udp-<ms>-<seq>`)、`association_id` (`udpa-<ms>-<seq>`)、`protocol` (`'udp'`)、`host`、`port`、`direction` (`'c2s'` | `'s2c'`)、`ts` (unix 毫秒)、 `size`、`preview`、`blob`。
- **没有 HTTP 交换行**：原始 UDP 数据报永远不会插入到 `exchanges` 中。
- **预览和原子斑点溢出**：
  - 高达 `UDPPreviewBytes`（默认 `8 KiB`）的有效负载在 `preview` 中保持内联。
  - `UDPPreviewBytes` 之上的有效负载保持前导 `UDPPreviewBytes` 内联，并将完整数据报有效负载自动溢出（临时文件 + 重命名）到 `_blobs/sha256/` 中，并在数据报的 `udp-*` ID 下的 `blob_refs` 中注册引用。

## 操作范围

|参数|默认 |
|---|---|
| `MaxConcurrent` | `64` 活动 TCP 流 + UDP 关联组合 |
| `UDPMaxDatagrams` |每个关联的 `1000` 转发数据报 (`c2s` + `s2c`) |
| `UDPMaxBytes` |每个关联的 `4 MiB` 转发的有效负载字节 (`c2s` + `s2c`) |
| `UDPPreviewBytes` | `8 KiB` 在 blob 溢出之前对每个数据报进行内联预览 |
| `UDPIdleTimeout` | `2m` 每个关联的不活动超时 |
| `HandshakeTimeout` | `10s` 用于问候语、身份验证和 `UDP ASSOCIATE` 请求 |
| `DialTimeout` | `30s` 每个数据报目标门/ DNS 查找绑定 |
| `PaceTimeout` | `30s` 每个数据报出口调控器等待界限 |
