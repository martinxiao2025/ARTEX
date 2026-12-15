# ARTEX 沙箱

沙箱部署把特权的 **面板**（`artex`，持有 PostgreSQL 凭据、`jwt.key`、`secret.key`、`config.json` 与 LLM 密钥）
与可按任务丢弃的 **worker** 容器（`artex-worker:local`）分开。

> 代码注释里的 `CONTRACT.md §N` 指什么：那是约定这套沙箱接口的原始契约文档，不在本仓库中，
> 本文件是它的现行描述。各节的内容可以从引用处确定：§1 范围与出口策略（`internal/runtime/sandbox/policy.go`），
> §2 runner 服务（`Dockerfile`），§3 runner HTTP API 与请求校验（`internal/runtime/sandbox/runner.go`、`internal/runtime/sandbox/validate.go`），
> §4 worker 镜像（`Dockerfile`、`internal/runtime/sandbox/docker.go`），§5 出口代理与审计日志（`internal/runtime/sandbox/policy.go`），
> §6 面板侧的后端选择（`internal/interfaces/httpapi/sandbox.go`、`internal/agent/sandbox.go`）。

## 组件

1. **`artex`（面板）**：API、界面、仅数据库工具（`report_finding`、`insert_assets`、`record_fact`）。
   它绝不挂载 `/var/run/docker.sock`，且当 `ARTEX_SANDBOX=required`（默认）时绝不在本地执行智能体命令。
2. **`artex-runner`（内部 `runner-net` 上的 `:8789`）**：**唯一**挂载引擎 socket 的服务。宿主侧路径来自 `ARTEX_DOCKER_SOCK`
   （默认 `/var/run/docker.sock`，rootless Podman 时自动设置），并且始终挂载在 runner 内的 `/var/run/docker.sock`，
   因此该路径是 runner 唯一会拨号的路径。所有端点（包括 `GET /v1/health`）都需要 `Authorization: Bearer $ARTEX_RUNNER_TOKEN`。
   按 Docker 标签（`artex.task=<id>`）为每个任务创建并跟踪一个 worker + 一个出网代理。
3. **`artex-worker-<id>`（`artex-worker:local`）**：以 `10001:10001` 运行、`--read-only`、`--cap-drop ALL`、
   `--security-opt no-new-privileges:true`、`--pids-limit 512`、`--memory 2g`、`--cpus 2`，`/tmp` 与 `/home/exec` 上有界 `tmpfs`，
   **仅**挂载 `/app/data/tasks/<id>:/workspace:rw`（配置了 `ARTEX_WORKER_EXTRA_BINDS` 与 `ARTEX_WORKER_EXTRA_BIND_ROOTS` 时，
   另可挂载运维允许列表内的只读绑定，严格位于 `/mnt/extra/<subpath>` 之下，该前缀在只读 rootfs 上由 root 拥有、在 `/workspace` 之外），
   且**仅**接入按任务的 `internal: true` 网络 `artex-task-<id>`。
4. **`artex-egress-<id>`（`artex-egress-proxy:local`）**：接入 `artex-task-<id>` 与 `egress-net`。在 HTTP/HTTPS CONNECT（`:3128`）
   与 SOCKS5（`:1080`）上执行任务的域名后缀与 CIDR 允许列表（默认拒绝，阻断 RFC1918、回环、link-local、
   元数据端点 `169.254.169.254`、`fd00:ec2::254`、`168.63.129.16`、`100.100.100.200`，以及全局单播 `2000::/3` 之外的非公开/特殊用途 IPv6，
   除非显式位于 `ARTEX_SCOPE_CIDRS` 中），并做 DNS 固定（无重绑定窗口）。
   任何范围都不会打开回环、未指定地址、link-local（`169.254.0.0/16`、`fe80::/10`）、`168.63.129.16`、`100.100.100.200`、
   `fd00:ec2::254`、`fd20:ce::254`、`egress-net`（每个任务的代理都在其上）、`capture-net`（面板在其上）与任务网络的子网、
   每个桥接网络的网关（那是 Docker 宿主机的地址），以及被拒绝 IPv4 范围的 NAT64 形式：
   runner 在创建代理时读取这些网络，并作为 `ARTEX_NEVER_CIDRS` 传入。当范围覆盖宿主机的其他地址（LAN、公网）时，它们仍然可达。
   管理 overlay 范围 `100.64.0.0/10` 与 `fd7a:115c:a1e0::/48`（包括映射/NAT64/6to4 形式）也无论范围如何都被拒绝，
   包括使用 `EgressPolicy` 的面板工具。LLM/通知端点例外不会打开任务出网。升级时，请在恢复任务之前替换并验证既有任务代理；
   仅重启 runner 不够。参见[管理网络目的地](../../SECURITY.md#management-network-destinations)。
   `ARTEX_TASK_DNS` 可以固定代理的解析器；worker 从不解析名字。`deny_rules` 列表（`exact_domain`、`domain_suffix`、`fuzzy_domain`、
   `exact_ip`、`cidr`）在允许列表**之前**应用，并作用于解析后的地址，因此即使主机在范围内，规则也会拒绝。
   Exec 与 stdio MCP 请求都会把该列表带给 runner，由其交给代理；面板把启用的全局资产阻断与任务级 `action=block` 规则
   加载到每次沙箱运行中；格式错误的规则或读取规则失败会 fail closed。仅 URL 与模糊 IP 规则仍由目标闸门执行，
   因为它们没有安全的原始 socket 等价物。每个连接向 `/app/data/egress-audit/<id>/egress.jsonl` 与 stdout 记录一行 JSON。

## 使用沙箱运行

runner、worker 与代理是 `docker-compose.yml` 与 `docker-compose.ghcr.yml` 的一部分。`install.sh` 与 `update.sh`
会生成 `ARTEX_RUNNER_TOKEN` 并构建三个镜像：

```bash
./install.sh   # 首次安装
./update.sh    # 已有检出
```

从源码检出手动运行（先把 `ARTEX_RUNNER_TOKEN` 放进 `.env`）：

```bash
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
```

使用已发布镜像：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

## 破坏性变更：默认 `ARTEX_SANDBOX=required`

从本版本开始，`ARTEX_SANDBOX` 默认为 **`required`**。若 `artex-runner` 不可用，ARTEX 会拒绝启动新任务并暂停运行中的任务，
而不是回退到面板上的本地执行。

要在开发中显式退出（降级模式——记录醒目的启动警告横幅，并在每个任务事件日志中记录 `sandbox=off`）：

```bash
ARTEX_SANDBOX=off
```

### required 模式下的工具可用性

任务命令使用 worker 镜像中安装的工具。标准 worker 包含 Bash、curl、DNS 工具、Git、jq、Nmap 与 Python。
面板与 worker 在主 [Dockerfile](../../Dockerfile) 中各有独立的 stage（runtime 与 worker target），包列表写在其 apt 安装指令里。
任务出网策略同样适用于在 worker 内发起的任何运行时依赖下载。

### Android 模拟器（可选 KVM）

worker 没有 `/dev/kvm`，因此其中的 Android 模拟器以 TCG（软件）方式运行：可用，但很慢。设置 `ARTEX_WORKER_KVM=on` 后，
runner 会把 `/dev/kvm` 传入 worker，并把 `ARTEX_WORKER_KVM_GID` 添加为补充组（宿主机上该设备为 `root:kvm 0660`，
worker 以 uid 10001 运行）。宿主机必须暴露该设备，worker 镜像必须自带模拟器。默认关闭：`/dev/kvm` 允许智能体创建虚拟机，
会扩大沙箱范围。

worker PATH 上的 `nmap` 是通过任务代理执行的 TCP connect 扫描
（[cmd/artex-nmap](../../cmd/artex-nmap)，安装为 `/usr/local/bin/nmap`）。worker 没有默认路由，且原版 nmap 忽略 `ALL_PROXY`，
因此 `/usr/bin/nmap` 对已批准目标的每个端口都报告 `filtered (net-unreach)`。该 shim 对每个目标与端口通过任务代理建立一次
SOCKS5 CONNECT，因此代理的范围、never 列表与审计日志决定每个连接。只有当代理建立了连接时，端口才是 `open`。
其他每个端口都是 `inconclusive`，因为代理对超出范围或列入拒绝列表的地址、关闭端口、被过滤端口与不可达主机的拒绝方式相同；
没有可用代理的扫描会明确说明并以 1 退出。它接受 `-sT -Pn -n -6 -p -oN -oX --open --reason -v -d -T --max-rate --max-retries
--unprivileged` 与单个 IP 地址或主机名目标，拒绝原始 SYN、UDP、ICMP 及其他原始数据包模式，并限制每次运行 1024 个连接、
16 个在途（`-T0` 至 `-T2` 时为 1）、每连接 10 秒、每次运行 5 分钟。版本探测（`-sV`）、默认脚本（`-sC`）
与其他脚本选项（`--script`）不受支持，会连同受支持选项列表一起被拒绝；OS 探测（`-O`）与 `-A` 因属原始数据包模式被拒绝。
worker 中原版 `/usr/bin/nmap` 的 `filtered` 或 `net-unreach` 结果是不确定的，不能作为端口关闭或被过滤的证据。
不带 `-p` 时，它扫描 nmap 服务文件中最常见的 1000 个端口。代理会解析主机名目标，因此这类扫描的 `-oX` 输出没有地址，
`ingest_scan_output` 会跳过它：请扫描地址以摄取结果。

在 required 模式下，发现复测会获得自己的 worker、出网代理与位于 `tasks/retest-<conversation-id>` 的工作区。
Bash 与受限文件工具共享该工作区。首个复测回合通过与普通任务相同的范围构建器继承源任务当前由运维批准出的网范围。
发现证据、复测备注与会话审批固定项不授予出网。没有源任务或已批准范围的发现可以在 worker 中运行本地命令，
但其网络访问默认仍被拒绝。会话的目标审批闸门仍然生效。

复测完成、失败或被取消时，worker、代理与网络会被移除；工作区文件与会话记录被保留。新的复测使用新工作区。
已完成复测的后续讨论与普通独立对话不会获得沙箱执行上下文，因此不会提供 Bash、WebFetch 或自定义命令、脚本与 HTTP 工具（见 #805）。
在解读 **Cannot confirm** 之前请检查会话记录：目标被拒绝、worker 依赖缺失或 runner 不可用仍会阻止校验。

## 启动时的权限迁移

在 root 服务端并启用执行器权限降级的情况下，首次启动会递归修复既有任务/会话工作区的权限。成功迁移的目录会记录在
`<data>/.exec-permissions-v1`（root 拥有、0700，位于任务归档之外）。后续启动会检查任务/会话/运行目录元数据，
而不会打开未变更、已迁移工作区的内容。

记录缺失、执行器 UID/GID 改变、目录被替换、root 权限改变或直接的增删都会触发该目录再次迁移。归档恢复总是修复解压出的树。
记录只在稳定目录快照成功迁移之后发布；遍历过程中断或发生增删会重试。迁移期间替换目录会使启动失败，而不是为另一棵树出具认证。
没有缓存时（包括归档恢复），并发写入不会新增失败条件；普通 I/O 与硬链接错误仍会使修复失败。

这是**首次启动迁移**，不是周期性权限修复。与之前的版本不同，重启不会修复已在迁移过的根目录之下新建的文件或目录：
嵌套的 0600/0700 条目保持原样，可能对执行器不可访问。在外部恢复或对既有工作区**内部**做手工修改之后，
请在 ARTEX 停止时删除 `<data>/.exec-permissions-v1`，以强制下次启动做完整修复。复制数据时请保留文件权限。
可被其他用户写入的数据目录无法安全存放这些记录，因此它会保留完整的启动遍历。

隔离自检、密钥保护与递归修复的符号链接/硬链接检查保持启用。流量 blob 权限扫描不变。启动日志报告复用/迁移的目录数量
以及权限设置耗时。

## 安全加固说明

### 执行错误后的 worker 清理

命令超时、取消或执行流中断会移除运行该命令的 worker 容器。当 Docker 无法确认 exec 已结束时，runner 也会移除它。
这会终止分离的子进程以及**该任务中所有其他并发命令与后台服务**。下一次 exec 会重建 worker；任务的 `/workspace` 目录仍然保留。
成功的命令保留其 worker，可能留下有意运行的后台服务。

清理使用被捕获的容器 ID，因此延迟的完成不会移除替换后的 worker 或其他任务的 worker。移除失败会返回错误，并保留该 worker 以便重试。
删除任务会先移除其 worker，再移除代理与网络，包括 worker 中没有应用进程残留的情况。

请用 `go test -race ./internal/runtime/sandbox` 运行单元测试与模拟 Engine 测试。在构建了沙箱镜像的专用 Docker 宿主机上，
用以下命令启用分离子进程清理测试：

```bash
ARTEX_SANDBOX_DOCKER_TEST=1 go test ./internal/runtime/sandbox -run TestDockerTimeoutRemovesDetachedChild -v
```

- **防篡改的出网审计日志**：`artex-egress-<id>` 把 JSONL 连接日志写入仅代理可访问的绑定挂载（`/app/data/egress-audit/<id>/egress.jsonl`，
   在代理内挂载为 `/audit:rw`）与 stdout。worker 容器只挂载 `/app/data/tasks/<id>:/workspace:rw`，无法读取、截断或伪造出网审计日志。
- **内核支撑的断路开关（无智能体可写状态）**：`artex-worker-<id>` 以 PID 1 运行 `/usr/local/bin/artex-exec-wrap --init`（回收所有孤儿子进程）。
  收到 `POST /v1/tasks/{id}/kill` 时，`artex-runner` 以 uid `10001` 执行 `/usr/local/bin/artex-exec-wrap --kill-uid 10001`
  （保持 `--cap-drop ALL`），直接扫描 `/proc`（挫败 `setsid`、`nohup`、嵌套双重 fork 的守护进程、`trap '' TERM` 与 `/tmp` 篡改），
  验证 uid 10001 除 PID 1 外已无残留进程，并在任一检查失败时回退为强制移除 worker 容器。
- **浏览器与 `WebFetch` 限制**：在 `ARTEX_SANDBOX=required` 模式下，本地 stdio MCP 服务器（包括默认的私有浏览器 MCP）在面板上被跳过；
  `WebFetch` 对每个 URL、重定向跳与固定拨号执行任务的 `sandbox.EgressPolicy`（并禁用直接重试）；可选的、托管在面板上的共享浏览器 MCP
  只在启用 `target_gate` 或配置了显式出网代理时才会被接入，且每个浏览器导航 URL 都要按任务的 `sandbox.EgressPolicy` 接受闸门检查
  （执行受限 + 受范围约束的面板抓取/浏览器；完整的浏览器子资源网络隔离需要在 `EGRESS_MODE=enforce` 下把共享浏览器放在 `egress-guard` 之后运行）。

- **流量捕获与面板工具**：开启流量捕获时，`WebFetch` 与带 `use_recording_proxy` 的 http 工具会经过录制代理
  （`traffic.ProxyAddr()`，默认 `127.0.0.1:8788`）。沙箱拨号器把该 `host:port` 当作代理跳精确打开，由面板在启动时注册
  （`agent.SetSandboxRecordingProxy`），且只对使用该代理的调用这样做；目标 URL 与每个重定向跳都会在向代理请求之前
  按任务的 `sandbox.EgressPolicy` 检查，如同在任何代理之后。录制代理没有目的地检查，会再次解析名字，
  因此拨号器还会把它打开的每个到代理的连接固定到上游（`traffic.PinUpstream`）：代理把该客户端连接的每个上游连接
  送到面板的一个回环腿，在那里由同一策略（每次连接时使用任务的当前策略）解析、检查并拨号目标。
  它批准的地址按录制代理离开面板的方式打开：配置了全局出网代理时经该代理，否则直接打开。
  在 URL 检查与拨号之间重绑定到回环或元数据地址的名字会在那里被拒绝。没有已注册的固定项就没有跳。
  回环不会被加入任务范围，其他任何回环地址、端口或代理仍作为目标接受检查。

- **无范围漂移（`approved_by_operator`）**：只有运维批准的 `task_scope` 行（`approved_by_operator = true`，仅通过运维 API/界面
  或 `TaskCreateOptions.CompanyIDs` 设置）与运维 `task_intercept_rules` 才会为 Bash、`WebFetch` 与共享浏览器授予沙箱出网。
  智能体添加的（`add_task_scope`）、自动添加的（`insert_assets`）与扩展出来的行仅作为覆盖（`approved_by_operator = false`）。
  没有已批准范围的任务默认拒绝所有出网。

<a id="traffic-capture-of-worker-commands"></a>

### 对 worker 命令的流量捕获

开启流量捕获且在 runner 上设置 `ARTEX_CAPTURE_UPSTREAM`（compose 文件把它设为 `artex:8788`，并把面板接入内部
`capture-net`，即 `ARTEX_CAPTURE_NET`）时，沙箱 worker 命令的 HTTP(S) 流量会像本地 Bash 命令一样进入流量存储：

1. worker 的 `HTTP_PROXY` / `HTTPS_PROXY` 仍是 `artex-egress-<id>:3128`。出网代理按任务策略（范围、never 列表）
   检查每个明文 HTTP 请求与每个 `CONNECT`，拒绝方式与审计条目（`http`、`https-connect`）与未开启捕获时相同。
2. 被允许的请求带着 `Proxy-Authorization` 标记 `artex-capture:<direct port>:<capture token>[:<task id>]`
   （task id 用于归属被录制的交换；它不是认证密钥的一部分）交给位于 `ARTEX_CAPTURE_UPSTREAM` 的录制代理；
   录制代理记录它（并按噪声画像控制节奏，如同对本地 Bash 的处理）。该 token 是录制代理在启动时生成的密钥；
   面板在每次 exec 请求中发送它，runner 只把它交给该任务的出网代理。录制代理会为带该 token 的标记打开链路——
   条件是在客户端连接向代理本身发送的第一个请求上——并在该连接上保持这条路由：没有 token 的标记以 `407` 拒绝，
   位于被拦截隧道内或在后续请求上的标记会被忽略。
3. 录制代理没有目的地检查，因此对被标记的连接它绝不直接拨号目标：该客户端连接的每个上游连接
   （`CONNECT` 目标、明文 HTTP 请求、被拦截隧道中指定另一主机的请求、WebSocket）都会回到同一出网代理 `:3129` 上的直接腿，
   使用被标记连接的对端地址。直接腿是同一策略但无链路：它检查、固定并拨号目标，并记录 `capture-http` / `capture-https-connect` 条目（含拒绝）。

因此，每个到目标的连接仍由任务出网代理按其策略打开；重定向是新的代理请求并会被再次检查，
在两条腿之间重绑定的名字会被直接腿拒绝。若无法到达录制代理，被允许的请求以 `502` 失败，而不是未被录制地发出。

面板不在 `egress-net` 上：每个任务的代理都在那里，运维接入的任何容器也在那里，录制代理（`:8788`）与面板（`:8787`）
会从它们全部可达。任务的代理只在被链接时加入 `capture-net`，且 `capture-net` 的子网在每个代理的 never 列表上，
因此任何范围都不能让 worker 通过其代理到达面板。仍使用旧 compose 文件的部署会把面板接入 `egress-net`：升级时请换用新文件。

runner 把录制 CA（仅证书；否则请求被拒绝）写到 `<audit root>/_capture-ca/<id>/ca.pem`，并把该目录以只读方式挂载到 worker 的
`/etc/artex-capture`；捕获开启期间，每条命令都会设置 `SSL_CERT_FILE`、`CURL_CA_BUNDLE`、`REQUESTS_CA_BUNDLE`、
`GIT_SSL_CAINFO` 与 `NODE_EXTRA_CA_CERTS` 指向它，替代面板自己的 CA 路径。开启或关闭捕获会重建任务的出网代理（不是 worker），
新的捕获 token（面板重启）也会如此：在任务下一条命令重建之前，仍持有旧 token 的被链接代理会被录制代理拒绝
（`407`，对 worker 表现为 `502`）。捕获关闭或 `ARTEX_CAPTURE_UPSTREAM` 为空时，代理像以前一样直接拨号目标。

限制：SOCKS5（`ALL_PROXY`、`nmap` 包装器）不被录制，因此 connect 扫描仍只在出网代理建立了连接时报告端口开放；
绕过 `HTTP(S)_PROXY` 或自行使用直接腿的命令会被执行但不被录制。被链接的流量不使用全局出网代理
（出网代理拨号目标，如它在沙箱模式下一贯所做）。交换像其他捕获一样按主机存储。这是 Docker 后端；
Kubernetes 后端忽略捕获状态。

### 运维范围写入方与归档恢复语义

| 写入路径 | 是否设置 `approved_by_operator` | 备注 |
|---|---|---|
| `POST /api/tasks`（`TaskCreateOptions.CompanyIDs`，运维 API） | `true` | 创建任务时由运维选择公司 |
| `POST /api/tasks/{id}/scope`（`AddOperatorScope`） | `true` | 运维 API/界面；若存在既有未批准覆盖行则提升它 |
| `POST /api/tasks/{id}/retarget`（`db.RetargetTask`） | `true` | 运维重定向到新配置的目标主机 |
| `add_task_scope`（`AddAgentScope`） | `false` | 智能体仅覆盖（即使传了 `source="manual"`） |
| `insert_assets`（`AddAutoScope`） | `false` | 自动发现，仅覆盖 |
| `spawn_task`（`CompanyScopeByAgent: true`） | `false`；仅当运维批准了某公司的完整清单**且**调用任务本身已获运维批准时才为 `true` | 常设同意只通过调用方的信任边界继承（#841）；没有任务调用方的 spawn（chat 会话、直接 API）保持仅覆盖，等待运维确认（#830） |
| 归档恢复（`restoreTaskScopes`） | 保留（缺失时为 `false`） | 0023 之后的归档保留 `approved_by_operator`；0023 之前的旧归档默认为 `false`（fail-closed——运维必须重新批准范围行后才会授予沙箱出网） |

### 目标闸门批准与 worker 出网（MVP 行为）

在 `ARTEX_SANDBOX=required` 模式下，**目标闸门批准只解除工具调用审批闸门；worker 出网（以及沙箱 `WebFetch` 与共享浏览器导航）
仍需要运维批准的任务范围条目（`POST /api/tasks/{id}/scope`）或任务允许规则。**

该行为是显式呈现的，而不是静默失败：

- 当 `ARTEX_SANDBOX=required` 时，通过 `POST /api/intercept/pending/{id}/decide` 或 `POST /api/intercept/pending/batch-decide`
  批准待处理的目标闸门请求，会在 JSON 响应中包含 `sandbox_egress_note`。
- 来自按任务代理（`HTTP 403`）、`WebFetch` 与共享浏览器的每一次沙箱出网拒绝都会原样说明：目标闸门批准只解除工具闸门，
  并引导运维在 Task Scope 中批准该目标。
- Turbo 模式的任务不会改变这一点：Turbo 自动接受目标闸门请求，就像点击一样解除工具调用闸门，
  而 worker 出网仍需要运维批准的任务范围条目或任务允许规则。

### 解读已执行的出网视图

`GET /api/tasks/{id}/egress`（运维认证）返回按任务代理启动时所用的配置及其最近的决策，使运维能区分被阻断的主机与
没有任何批准的主机：沙箱模式、交给 `artex-egress-<id>` 的允许列表（`domains` 与 `cidrs`，派生方式与代理完全一致——
运维批准的任务范围、冻结的公司授权与运维任务允许规则）、同时也授予出网的任务允许规则数量、
`/app/data/egress-audit/<id>/egress.jsonl` 是否存在（`audit_written`，附 `audit_size` 与 `audit_mtime`），
以及其中最近的决策行（`entries`：任务、时间、主机、端口、解析地址、协议、决策、字节），较旧行被裁掉时给出 `entries_truncated`。
降级读取仍返回 `200`：尚不存在的审计文件返回 `audit_written=false` 且无条目，PostgreSQL 范围读取不可用时返回非空的
`scope_error` 而不是让请求失败。任务概览标签页在其 `Task egress` 卡片中渲染这些内容。

### 升级说明（迁移 `0023`）

- 迁移 `0023_task_scope_operator_approval.sql` 增加 `task_scope.approved_by_operator BOOLEAN NOT NULL DEFAULT FALSE`，
  并为所有既有 `source = 'manual'` 行回填 `approved_by_operator = TRUE`，使升级后的运维范围任务立即保留沙箱出网。
- 目标派生/智能体范围（`source = 'agent'`，经 `add_task_scope` 创建）与自动发现范围（`source = 'auto'`，经 `insert_assets` 创建）
  保持 `approved_by_operator = FALSE`（仅覆盖）；若这些主机需要沙箱出网，**必须通过 Task Scope 界面（`POST /api/tasks/{id}/scope`）
  重新批准一次**。