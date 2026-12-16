# 出口警卫

DNS 驱动的 ARTEX 容器的出口允许列表。它阻止数据离开
到任意主机（例如，恶意 PoC 将密钥发送给攻击者），而无需
破坏资产发现：允许范围内域的任何子域
解决的那一刻自动。

选择加入且仅限 Linux。它是一个单独的撰写文件，需要`NET_ADMIN`；它
编辑主机防火墙，因此在启用它之前请阅读此内容。

## 它是如何运作的
1. ARTEX 使用 `172.31.250.1`（此服务的 dnsmasq）作为其 DNS。 DNS 查询
   任何其他服务器（dnsx、bbot、`dig @8.8.8.8`）都会重定向到此处。
2. 与 `lists/base-domains.txt` 或 `lists/scope-domains.txt` 中的后缀匹配的名称
   将其解析的 IP 添加到 `artex_allow` ipset（它们在 6 小时后过期）
   最后一个查询）。
3. 在 `DOCKER-USER` 链中，来自 ARTEX 网络的新出站连接是
   仅当目标位于 `artex_allow` 或 `lists/scope-cidrs.txt` 中时才允许。
   其他所有内容都会被记录（内核日志中的 `ARTEX-EGRESS-*`），并且在
   `enforce`，被拒绝。

## 模式（`.env` 中的 `EGRESS_MODE`）
|模式|效果|
|---|---|
| `enforce`（**当范围列表存在时默认**）|允许列表主动阻止 `scope-domains.txt` / `scope-cidrs.txt` / `base-domains.txt` 之外的出站流量 |
| `monitor`（仅当范围列表为空时才回退）| **仅观察** — 记录响亮的警告并且不阻止任何内容 |
| `off` |没有防火墙规则； DNS 仅重定向（记录大声警告）|

**只要 `lists/scope-domains.txt` 或
`lists/scope-cidrs.txt` 至少有一个条目，默认即为 `EGRESS_MODE=enforce`。** 保留 `EGRESS_MODE` 未设置（或
填充范围列表后，显式设置 `EGRESS_MODE=enforce` ；仅有的
校准时临时设置`EGRESS_MODE=monitor`。在 `enforce` 中，
设置是**失败关闭**：在允许列表之前安装一揽子拒绝
构建，因此如果安装失败，ARTEX 容器将失去出站连接（除了
DNS) 直到守卫完全重新启动。

## 手术
- 新订婚：编辑 `lists/scope-domains.txt` 和 `lists/scope-cidrs.txt` （或
  生成它们，请参阅“从 ARTEX 派生范围列表”），然后
  `docker compose -f docker-compose.yml -f docker-compose.egress.yml restart egress-guard`.
- 校准：`sudo egress-guard/report.sh`（或通过 `"48 hours ago"`）。已标记的列表
  允许列表之外的连接和解析名称。
- 打开阻止：在 `.env` 中设置 `EGRESS_MODE=enforce` 并再次启动服务。
- 停止服务会删除规则。如果 dnsmasq 自行消亡，规则仍然存在
  （失败关闭）。

## 从 ARTEX 派生范围列表
`export-scope.sh` 写入 `lists/scope-domains.txt` 和 `lists/scope-cidrs.txt`
ARTEX 数据库而不是手动，因此覆盖层不会偏离范围
运营商批准：

```bash
egress-guard/export-scope.sh            # every task that is not finished
egress-guard/export-scope.sh --tasks 12,15
docker compose -f docker-compose.yml -f docker-compose.egress.yml restart egress-guard
```

- **与沙箱出口代理相同的来源。** 导出运行派生
  每个任务 `artex-egress-proxy` 策略的构建依据（参见 `docs/SANDBOX.md`）：
  操作员批准的任务范围（`approved_by_operator = true`），公司授予
  批准时冻结，并启用操作员任务允许规则。代理添加，
  自动添加和扩展的行仅用于覆盖范围，并且永远不会导出。
- **所有任务都有一个白名单。** 覆盖层会过滤整个 ARTEX 网络，因此
  列表是导出任务的并集；它无法区分任务
  就像每个任务代理所做的那样。 `base-domains.txt` 没有被触及。
- **失败关闭。** 仅当整个导出成功时才会替换列表
  （数据库读取，解析每个条目，输出完成）；导出失败或
  格式错误不会更改任何文件。然后将每个文件替换为重命名，一个
  在另一个之后。没有入境的出口将被拒绝，除非
  给出 `--allow-empty`：在 `EGRESS_MODE` 未设置的情况下，空范围列表使
  守卫退回到`monitor`。当以下情况时显式设置 `EGRESS_MODE=enforce`
  生成列表。
- **不是实时的。** 警卫在启动时读取列表。重新运行导出并
  在批准或撤销范围后以及任务开始或
  完成；重新启动还会刷新已撤销域允许的 IP。
- **仅限 IPv4。** 报告并跳过 IPv6 范围条目（请参阅已知差距）。一个
  域允许解析任何内容，包括私有地址
  代理人会拒绝。
- 该脚本运行 `docker compose exec -T artex /app/artex -export-egress-guard-scope`。
  在 `--` 之后传递另一个命令以进行不同的 compose 调用或
  容器外部的二进制文件（设置了 `ARTEX_PG_DSN`）。该命令打开
  数据库的方式与服务器一样，应用架构和迁移，所以
  该二进制文件必须与正在运行的服务器版本相同。

## 已知的差距
- **IPv6 不会被过滤。** 允许列表仅限 IPv4 (ipset `hash:ip`/`hash:net`)。
  保持 ARTEX 网络仅 IPv4（不要在其上设置 `enable_ipv6`）——然后
  容器没有 IPv6 地址，并且间隙是潜在的。如果您启用 IPv6，请设置
  `ARTEX_SUBNET6` 因此 `enforce` 为其安装 `ip6tables` 拒绝；守卫日志
  当 IPv6 未过滤时发出警告。
- **流向 host/gateway 的流量绕过过滤器。** 容器→网关流量
  通过主机 `INPUT` 链，而不是 `DOCKER-USER` (`FORWARD`)，因此代理
  绑定的网关IP可达。不要在网关上运行转发代理，
  或设置 `EGRESS_FILTER_GATEWAY=1` 让 `enforce` 添加删除的 `INPUT` 规则
  从子网到网关的所有内容，除了 DNS（默认情况下关闭 - 它编辑
  主机 `INPUT` 链）。
- 通过允许的目的地（GitHub 要点、OAST 服务器、
  攻击者控制范围内的主机）。
- DNS 查询中隐藏的数据（缓慢；在 `logs/dnsmasq.log` 中可见）。
- CDN-共享 IP：允许一个名称允许同一 IP 上的其他站点使用该 IP。
