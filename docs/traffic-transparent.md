# 选择加入 Linux 透明 TCP 入站和原始 TCP 记录 (P4.1b)

ARTEX 在 `traffic/` 中提供了一个可选的**仅限 Linux 的 IPv4 透明 TCP 入站侦听器**，它接受由 `iptables` 或 `nftables` `REDIRECT` 规则重定向的连接，通过 `getsockopt(SOL_IP, SO_ORIGINAL_DST)` 恢复每个套接字的原始 IPv4 目标，在拨号之前强制执行现有的目标门和出口调控器，并在 SQLite `raw_tcp_streams` 中记录连接。

## 选择加入配置（默认关闭）

|环境变量 |默认 |行为 |
|---|---|---|
| `ARTEX_TRANSPARENT_TCP_ENABLED` |取消设置（关闭）|设置为 `1` / `true` / `on` / `yes` 以在 `127.0.0.1:1081`（IPv4 环回）上启动透明 TCP 侦听器。即使设置了 `ARTEX_TRANSPARENT_TCP_ADDR`，显式 `0` / `false` / `off` / `no` 也会强制关闭它。 |
| `ARTEX_TRANSPARENT_TCP_ADDR` | `127.0.0.1:1081` |显式 IPv4 TCP 绑定地址；设置非空值也会启用侦听器，除非 `ARTEX_TRANSPARENT_TCP_ENABLED` 明确为 false。仅当从其他接口 (`PREROUTING`) 重定向流量时才使用 `0.0.0.0:1081`，并使用主机防火墙保护端口。 |

- **标记关闭**：不启动透明 TCP 侦听器，不触及防火墙规则，并且 HTTP MITM 代理不变。
- **需要流量记录器**：服务器仅在启用流量记录器时启动透明 TCP 侦听器（在 `server/manager.go` 中的流量代理块内）。如果禁用流量捕获，设置这些环境变量不会打开侦听器。
- **仅限 Linux**：在非 Linux 操作系统（`windows`、`darwin`）上，关闭该标志是无操作；显式启用它会记录 `ErrTransparentTCPNotLinux` 并禁用侦听器。
- **仅限 IPv4（不包括 IPv6）**：P4.1b 仅针对 IPv4 TCP 套接字恢复 `SO_ORIGINAL_DST`（`SOL_IP`、`AF_INET`）。 IPv6 (`IP6T_SO_ORIGINAL_DST`) **不包括**； IPv6 绑定地址和 IPv6 套接字被拒绝。
- **ARTEX 从未触及防火墙**：ARTEX 从未安装、修改或删除 `iptables`/`nftables` 规则。 **仅**操作员在安装和清理主机重定向规则时才需要 root 或 `CAP_NET_ADMIN` — 切勿运行 ARTEX 本身。

## 防火墙规则和清理（运营商管理）

选择** `iptables` **或** `nftables`。始终从本地 `OUTPUT` 重定向规则中排除运行 ARTEX 的 UID（例如：`artex`），以便 ARTEX 自己的出站拨号不会循环回透明侦听器。

### 选项 1：`iptables`（IPv4 本地 `OUTPUT` REDIRECT）

安装到专用链中，以便清理是原子的：

```bash
# Requires root or CAP_NET_ADMIN
sudo iptables -t nat -N ARTEX_TRANSPARENT
# Never redirect ARTEX's own outbound dials or loopback traffic
sudo iptables -t nat -A ARTEX_TRANSPARENT -m owner --uid-owner artex -j RETURN
sudo iptables -t nat -A ARTEX_TRANSPARENT -d 127.0.0.0/8 -j RETURN
# Example: redirect outbound TCP to lab target 198.51.100.0/24 into ARTEX on 127.0.0.1:1081
sudo iptables -t nat -A ARTEX_TRANSPARENT -p tcp -d 198.51.100.0/24 -j REDIRECT --to-ports 1081
sudo iptables -t nat -A OUTPUT -p tcp -j ARTEX_TRANSPARENT
```

清理（精确去除）：

```bash
sudo iptables -t nat -D OUTPUT -p tcp -j ARTEX_TRANSPARENT
sudo iptables -t nat -F ARTEX_TRANSPARENT
sudo iptables -t nat -X ARTEX_TRANSPARENT
```

*（对于到达另一个接口（例如容器或路由虚拟机）的流量，绑定 `ARTEX_TRANSPARENT_TCP_ADDR=0.0.0.0:1081`，将 `ARTEX_TRANSPARENT` 连接到 `PREROUTING` 而不是 `OUTPUT`，并将直接非重定向数据包丢弃到主机防火墙的端口 1081。）*

### 选项 2：`nftables`（IPv4 本地 `OUTPUT` REDIRECT）

安装到专用表中，因此清理只需一个命令：

```bash
# Requires root or CAP_NET_ADMIN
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

清理（精确去除）：

```bash
sudo nft delete table ip artex_transparent
```

## 策略执行、环路防护和存储（与 P4.1a 共享）

对于每个接受的 TCP 连接：

1. **原始目标恢复**：读取`HandshakeTimeout`（默认`10s`）下的`getsockopt(SOL_IP, SO_ORIGINAL_DST)`，解析`struct sockaddr_in`（拒绝短缓冲区，非`AF_INET`系列，包括IPv6，端口`0`和`0.0.0.0`），并拒绝**自重定向**（直接非重定向连接，其中`SO_ORIGINAL_DST`等于侦听器自己的连接address/port) 拨号前。
2. **出口调控器 (`egress.Do(egress.Current(), ...)`)**：在拨号前强制执行活动噪声配置文件（`PaceTimeout`，默认 `30s`）。
3. **目标门 (`intercept.Interceptor.DialSOCKS5` / `intercept.PinnedDialer`)**：在打开任何出站套接字之前强制执行全局资产块规则和任何已启用的 `intercept.TargetScope` pins/exemptions。由于透明侦听器只知道恢复的目标 IP（从不知道 DNS 主机名），因此基于主机名的阻止或允许规则无法匹配 — 应用的是 IP 和 CIDR 规则。拒绝的连接将立即关闭，无需拨号，也无需写入存储行。
4. **继电器和边界**：重用 P4.1a 全双工半近距离感知继电器 (`CloseWrite`) 和默认值（`MaxConcurrent=64`、`MaxBytesPerDir=4 MiB`、`PreviewBytes=8 KiB`、`IdleTimeout=2m`、`HandshakeTimeout=10s`、`DialTimeout=30s`、`PaceTimeout=30s`）。
5. **SQLite 存储**：在 `raw_tcp_streams` 中每个已完成的连接记录一行（`protocol='tcp'`、原子临时+重命名 `_blobs/sha256/` 溢出 + `blob_refs`），**零 HTTP `exchanges` 行**并且**无 PostgreSQL 迁移**。

关闭 `Traffic` 会停止接受新的透明连接，关闭活动套接字，并等待所有处理程序 goroutine 退出，然后再关闭 SQLite。
