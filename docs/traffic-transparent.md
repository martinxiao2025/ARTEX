# 可选的 Linux 透明 TCP 入站与原始 TCP 录制（P4.1b）

ARTEX 在 `internal/traffic/` 中提供一个可选的、**仅限 Linux 的 IPv4 透明 TCP 入站监听器**：
它接受由 `iptables` 或 `nftables` 的 `REDIRECT` 规则重定向来的连接，通过
`getsockopt(SOL_IP, SO_ORIGINAL_DST)` 恢复每个套接字的原始 IPv4 目的地，在拨号前执行现有的目标闸门
与出口调节器，并把该连接记录到 SQLite 的 `raw_tcp_streams`。

## 开启配置（默认关闭）

| 环境变量 | 默认值 | 行为 |
|---|---|---|
| `ARTEX_TRANSPARENT_TCP_ENABLED` | 未设置（关闭） | 设为 `1` / `true` / `on` / `yes` 可在 `127.0.0.1:1081`（IPv4 回环）启动透明 TCP 监听器。显式设为 `0` / `false` / `off` / `no` 会强制关闭，即使设置了 `ARTEX_TRANSPARENT_TCP_ADDR`。 |
| `ARTEX_TRANSPARENT_TCP_ADDR` | `127.0.0.1:1081` | 显式的 IPv4 TCP 绑定地址；设置非空值也会启用监听器，除非 `ARTEX_TRANSPARENT_TCP_ENABLED` 被显式设为 false。只有在重定向来自其他接口的流量（`PREROUTING`）时才使用 `0.0.0.0:1081`，并用主机防火墙保护该端口。 |

- **开关关闭**：不启动透明 TCP 监听器，不触碰任何防火墙规则，HTTP MITM 代理行为不变。
- **依赖流量录制器**：只有启用流量录制器时服务端才会启动透明 TCP 监听器（位于 `internal/interfaces/httpapi/manager.go` 的流量代理块内）。若流量捕获已禁用，设置这些环境变量不会打开监听器。
- **仅限 Linux**：在非 Linux 操作系统（`windows`、`darwin`）上，关闭该开关是无操作；显式启用会记录 `ErrTransparentTCPNotLinux` 并保持监听器禁用。
- **仅限 IPv4（不覆盖 IPv6）**：P4.1b 只为 IPv4 TCP 套接字恢复 `SO_ORIGINAL_DST`（`SOL_IP`、`AF_INET`）。IPv6（`IP6T_SO_ORIGINAL_DST`）**不在覆盖范围**；IPv6 绑定地址与 IPv6 套接字都会被拒绝。
- **ARTEX 绝不触碰防火墙**：ARTEX 从不安装、修改或删除 `iptables`/`nftables` 规则。安装与清理主机重定向规则时**只有**操作者需要 root 或 `CAP_NET_ADMIN`——运行 ARTEX 本身从不需要。

## 防火墙规则与清理（由操作者管理）

请在 `iptables` **或** `nftables` 中**二选一**。务必把运行 ARTEX 的 UID（示例：`artex`）排除在本地
`OUTPUT` 重定向规则之外，以免 ARTEX 自己的出站拨号回路进入透明监听器。

### 方案一：`iptables`（IPv4 本地 `OUTPUT` REDIRECT）

装入专用链，以便原子清理：

```bash
# 需要 root 或 CAP_NET_ADMIN
sudo iptables -t nat -N ARTEX_TRANSPARENT
# 绝不重定向 ARTEX 自己的出站拨号或回环流量
sudo iptables -t nat -A ARTEX_TRANSPARENT -m owner --uid-owner artex -j RETURN
sudo iptables -t nat -A ARTEX_TRANSPARENT -d 127.0.0.0/8 -j RETURN
# 示例：把发往实验目标 198.51.100.0/24 的出站 TCP 重定向到 127.0.0.1:1081 上的 ARTEX
sudo iptables -t nat -A ARTEX_TRANSPARENT -p tcp -d 198.51.100.0/24 -j REDIRECT --to-ports 1081
sudo iptables -t nat -A OUTPUT -p tcp -j ARTEX_TRANSPARENT
```

清理（精确删除）：

```bash
sudo iptables -t nat -D OUTPUT -p tcp -j ARTEX_TRANSPARENT
sudo iptables -t nat -F ARTEX_TRANSPARENT
sudo iptables -t nat -X ARTEX_TRANSPARENT
```

*（对于从其他接口到达的流量——例如容器或被路由的虚拟机——请绑定
`ARTEX_TRANSPARENT_TCP_ADDR=0.0.0.0:1081`，把 `ARTEX_TRANSPARENT` 挂到 `PREROUTING` 而不是 `OUTPUT`，
并在主机防火墙上丢弃直连到 1081 端口的非重定向报文。）*

### 方案二：`nftables`（IPv4 本地 `OUTPUT` REDIRECT）

装入专用 table，这样清理只需一条命令：

```bash
# 需要 root 或 CAP_NET_ADMIN
sudo nft -f - <<'NFT'
table ip artex_transparent {
  chain output {
    type nat hook output priority -100; policy accept;
    meta skuid "artex" return
    ip daddr 127.0.0.0/8 return
    ip daddr 198.51.100.0/24 tcp redirect to :1081
  }
}
NFT
```

清理（精确删除）：

```bash
sudo nft delete table ip artex_transparent
```

## 策略执行、回路防护与存储（与 P4.1a 共用）

对每一个被接受的 TCP 连接：

1. **恢复原始目的地**：在 `HandshakeTimeout`（默认 `10s`）内读取 `getsockopt(SOL_IP, SO_ORIGINAL_DST)`，解析 `struct sockaddr_in`（拒绝过短的缓冲区、非 `AF_INET` 家族（含 IPv6）、端口 `0` 和 `0.0.0.0`），并在拨号前拒绝**自我重定向**（`SO_ORIGINAL_DST` 等于监听器自身地址/端口的、非重定向的直连）。
2. **出口调节器（`egress.Do(egress.Current(), ...)`）**：拨号前执行当前噪声档位（`PaceTimeout`，默认 `30s`）。
3. **目标闸门（`intercept.Interceptor.DialSOCKS5` / `intercept.PinnedDialer`）**：在打开任何出站套接字之前执行全局资产阻断规则以及任何已启用的 `intercept.TargetScope` 固定/豁免。由于透明监听器只知道恢复出的目的地 IP（永远没有 DNS 主机名），基于主机名的阻断或允许规则无法匹配——生效的是 IP 与 CIDR 规则。被拒绝的连接立即关闭，不拨号，也不写入存储行。
4. **中继与边界**：复用 P4.1a 的全双工、支持半关闭的中继（`CloseWrite`）与默认值（`MaxConcurrent=64`、`MaxBytesPerDir=4 MiB`、`PreviewBytes=8 KiB`、`IdleTimeout=2m`、`HandshakeTimeout=10s`、`DialTimeout=30s`、`PaceTimeout=30s`）。
5. **SQLite 存储**：每条完成的连接在 `raw_tcp_streams` 中记录一行（`protocol='tcp'`，原子 temp+rename 的 `_blobs/sha256/` 外溢 + `blob_refs`），**零条 HTTP `exchanges` 行**，**不涉及 PostgreSQL 迁移**。

关闭 `Traffic` 会停止接受新的透明连接、关闭活跃套接字，并等待所有处理 goroutine 退出后再关闭 SQLite。