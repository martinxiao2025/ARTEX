# egress-guard

面向 ARTEX 容器的、由 DNS 驱动的出口允许列表。它阻止数据外传到任意主机（例如恶意 PoC 把密钥
发给攻击者），同时不破坏资产发现：范围内域名的任何子域名一经解析即自动放行。

需主动开启，且仅限 Linux。它是一个独立的 compose 文件，需要 `NET_ADMIN`；它会修改宿主机
防火墙，所以启用前先读完本文。

## 工作原理
1. ARTEX 使用 `172.31.250.1`（本服务的 dnsmasq）作为 DNS。发往其他任何 DNS 服务器的查询
   （dnsx、bbot、`dig @8.8.8.8`）都被重定向到这里。
2. 后缀命中 `lists/base-domains.txt` 或 `lists/scope-domains.txt` 的域名，其解析出的 IP 会加入
   `artex_allow` ipset（最后一次查询 6 小时后过期）。
3. 在 `DOCKER-USER` 链里，来自 ARTEX 网络的新出站连接只有在目的地位于 `artex_allow` 或
   `lists/scope-cidrs.txt` 之内时才放行。其余的都会被记录（内核日志里的 `ARTEX-EGRESS-*`），
   并在 `enforce` 模式下被拒绝。

## 模式（`.env` 里的 `EGRESS_MODE`）
| 模式 | 效果 |
|---|---|
| `enforce`（**存在范围清单时为默认**） | 允许列表主动阻断 `scope-domains.txt` / `scope-cidrs.txt` / `base-domains.txt` 之外的出站流量 |
| `monitor`（仅在范围清单为空时作为回退） | **只观察**——记录一条醒目的警告，不阻断任何流量 |
| `off` | 不加防火墙规则；只做 DNS 重定向（记录一条醒目的警告） |

**只要 `lists/scope-domains.txt` 或 `lists/scope-cidrs.txt` 里至少有一条记录，
`EGRESS_MODE=enforce` 就是默认值。** 范围清单填好之后，让 `EGRESS_MODE` 保持未设置（或显式
设置 `EGRESS_MODE=enforce`）；只在校准期间临时设置 `EGRESS_MODE=monitor`。在 `enforce`
下，搭建过程是 **fail-closed** 的：先装上一条一概拒绝的规则，再构建允许列表，所以一旦搭建
失败，ARTEX 容器就失去出站连通性（DNS 除外），直到守卫干净地重启。

## 操作
- 新项目：编辑 `lists/scope-domains.txt` 与 `lists/scope-cidrs.txt`（或用脚本生成，
  见"从 ARTEX 导出范围清单"），然后
  `docker compose -f docker-compose.yml -f docker-compose.egress.yml restart egress-guard`。
- 校准：`sudo egress-guard/report.sh`（或传入 `"48 hours ago"`）。列出允许列表之外被标记的
  连接与已解析的域名。
- 打开阻断：在 `.env` 里设置 `EGRESS_MODE=enforce`，再把服务拉起来。
- 停止服务会移除规则。如果 dnsmasq 自己挂了，规则会留下（fail-closed）。

## 从 ARTEX 导出范围清单
`export-scope.sh` 从 ARTEX 数据库写出 `lists/scope-domains.txt` 与 `lists/scope-cidrs.txt`，
不用手工维护，所以 overlay 不会偏离操作者批准的范围：

```bash
egress-guard/export-scope.sh            # every task that is not finished
egress-guard/export-scope.sh --tasks 12,15
docker compose -f docker-compose.yml -f docker-compose.egress.yml restart egress-guard
```

- **与沙箱出口代理同源。** 导出时运行的是每任务 `artex-egress-proxy` 策略所依据的那套推导
  （见 `docs/sandbox/SANDBOX.md`）：操作者批准的任务范围（`approved_by_operator = true`）、批准时
  冻结的公司授权，以及已启用的操作者任务允许规则。智能体添加的、自动添加的和扩展出来的行
  只用于覆盖，绝不导出。
- **所有任务共用一份允许列表。** overlay 过滤的是整个 ARTEX 网络，所以清单是所有导出任务的
  并集；它没法像每任务代理那样区分任务。`base-domains.txt` 不会被改动。
- **失败即关闭。** 只有整个导出成功（读数据库、每条记录都解析、输出完整）才替换清单；
  失败或格式错误的导出不会改动任何一个文件。随后每个文件逐个用改名的方式替换。没有任何
  记录的导出会被拒绝，除非给出 `--allow-empty`：在 `EGRESS_MODE` 未设置时，空的范围清单会让
  守卫回退到 `monitor`。清单由脚本生成时，请显式设置 `EGRESS_MODE=enforce`。
- **不是实时的。** 守卫在启动时读取清单。批准或撤销范围之后、任务开始或结束时，重新运行
  导出并重启守卫；重启也会清掉为已撤销域名放行的 IP。
- **仅限 IPv4。** IPv6 范围记录会被报告并跳过（见"已知缺口"）。一个域名允许它解析到的
  任何地址，包括代理会拒绝的私有地址。
- 脚本运行 `docker compose exec -T artex /app/artex -export-egress-guard-scope`。
  在 `--` 之后传入另一条命令，可以使用不同的 compose 调用方式，或容器之外的可执行文件
  （需设置 `ARTEX_PG_DSN`）。该命令以服务端的方式打开数据库，会应用 schema 与迁移，
  所以那个可执行文件必须与运行中的服务端版本相同。

## 已知缺口
- **IPv6 不被过滤。** 允许列表只有 IPv4（ipset 的 `hash:ip`/`hash:net`）。
  请让 ARTEX 网络保持纯 IPv4（不要给它设置 `enable_ipv6`）——这样容器没有 IPv6 地址，
  这个缺口就是潜在的而不是现实的。如果确实启用了 IPv6，请设置 `ARTEX_SUBNET6`，
  让 `enforce` 为它安装一条 `ip6tables` 拒绝规则；IPv6 未被过滤时守卫会记录一条警告。
- **发往宿主机/网关的流量绕过过滤器。** 容器→网关的流量走宿主机的 `INPUT`
  链，而不是 `DOCKER-USER`（`FORWARD`），所以绑定在网关 IP 上的代理是可达的。
  不要在网关上运行正向代理，或者设置 `EGRESS_FILTER_GATEWAY=1`，让 `enforce` 加一条
  `INPUT` 规则，丢弃从子网到网关的除 DNS 以外的一切（默认关闭——它会修改宿主机的
  `INPUT` 链）。
- 通过被允许的目的地外传（GitHub gist、OAST 服务器、攻击者控制的范围内主机）。
- 藏在 DNS 查询里的数据（慢；在 `logs/dnsmasq.log` 里可见）。
- CDN 共享 IP：放行一个域名，就放行了同一 IP 上其他站点的 IP。
