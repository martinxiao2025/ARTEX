# ARTEX 沙箱 MVP (`docker-compose.sandbox.yml`)

沙箱覆盖层将特权**面板**（`artex`，持有
PostgreSQL 凭证、`jwt.key`、`secret.key`、`config.json` 和 LLM 密钥）
来自一次性每个任务 **worker** 容器 (`artex-worker:local`)。

有关工作文件系统策略及其范围，请参阅 [Landlock 指南](LANDLOCK.md)。

## 组件

1. **`artex`（面板）**：API、UI、仅 DB 工具（`report_finding`、`insert_assets`、
   `record_fact`）。从不挂载 `/var/run/docker.sock` 且从不执行代理
   `ARTEX_SANDBOX=required`（默认）时本地命令。
2. **`artex-runner`（内部 `runner-net` 上的 `:8789`）**： **唯一** 服务
   安装发动机插座。主机端来自`ARTEX_DOCKER_SOCK`（默认
   `/var/run/docker.sock`，为无根 Podman 自动设置），并且始终为
   安装在运行器内部的 `/var/run/docker.sock` 处，以便该路径是唯一的
   运行器曾经拨打电话。需要 `Authorization: Bearer $ARTEX_RUNNER_TOKEN`
   在每个端点上，包括 `GET /v1/health`。创建并跟踪一名工作者 +
   Docker 标签 (`artex.task=<id>`) 每个任务一个出口代理。
3. **`artex-worker-<id>` (`artex-worker:local`)**：作为 `10001:10001` 运行，
   `--read-only`, `--cap-drop ALL`, `--security-opt no-new-privileges:true`,
   默认情况下 `--pids-limit 512`、`--memory 2g`（[可配置](#工作者内存限制)）、`--cpus 2`、`/tmp` 上的有界 `tmpfs` 和
   `/home/exec`，**仅**与 `/app/data/tasks/<id>:/workspace:rw` 安装（加上
   可选的运算符允许只读严格绑定在 `/mnt/extra/<subpath>` 下，
   `/workspace` 之外的只读 rootfs 上的 root 拥有的前缀，当
   `ARTEX_WORKER_EXTRA_BINDS` 和 `ARTEX_WORKER_EXTRA_BIND_ROOTS` 已配置），并且
   **仅**附加到每个任务 `internal: true` 网络 `artex-task-<id>`。
   任务桥需要 Docker Engine 28 或更高版本。运行器请求被隔离
   IPv4 和 IPv6 网关模式并抑制桥接 IPv4 地址。一个守护进程
   拒绝或缺少隔离的遗留任务桥会停止设置。之前
   升级，停止现有任务并分离其容器，然后删除
   旧的每个任务桥梁，以便运行器可以重新创建它们。工作空间是分开的
   来自这些网络。 [Docker Engine 28 发行说明](https://docs.docker.com/engine/release-notes/28/)
4. **`artex-egress-<id>` (`artex-egress-proxy:local`)**：附加到
   `artex-task-<id>` 和 `egress-net`。强制执行任务的域后缀和 CIDR
   允许列表（默认拒绝、阻止 RFC1918、环回、链接本地、元数据
   端点 `169.254.169.254`、`fd00:ec2::254`、`168.63.129.16`、`100.100.100.200`、
   和 HTTP/HTTPS CONNECT 上的 non-public/special-use 全局单播 `2000::/3` 外部的 IPv6，除非在 `ARTEX_SCOPE_CIDRS` 中明确指定）
   (`:3128`) 和 SOCKS5 (`:1080`) 与 DNS 固定（无重新绑定窗口）。
   没有范围打开环回，未指定的地址，链接本地
   (`169.254.0.0/16`, `fe80::/10`), `168.63.129.16`, `100.100.100.200`,
   `fd00:ec2::254`、`fd20:ce::254`、`egress-net` 的子网（每个任务的
   代理在上面）、`capture-net`（面板在上面）和任务
   网络，每个桥接网络的网关
   （Docker 主机的地址），或被拒绝的 IPv4 的 NAT64 形式
   范围：运行程序在创建代理并传递时读取网络
   列表为 `ARTEX_NEVER_CIDRS`。主机的其他地址（LAN，公共）
   当范围覆盖它们时保持可达性。
   管理覆盖范围 `100.64.0.0/10` 和 `fd7a:115c:a1e0::/48`
   （包括 mapped/NAT64/6to4 形式）无论范围如何也被拒绝，
   包括使用 `EgressPolicy` 的面板工具。 LLM/notification 端点
   异常不会打开任务出口。升级时，替换并验证现有的
   恢复任务之前的任务代理；仅重新启动运行器是不够的。
   请参阅[管理网络目标](../SECURITY.md#管理网络目的地)。
   `ARTEX_TASK_DNS` 可以固定代理的解析器；工作者永远无法解决
   名称。 `deny_rules` 列表（`exact_domain`、`domain_suffix`、`fuzzy_domain`、
   `exact_ip`、`cidr`) 在白名单**之前**应用并解析
   地址，因此即使主机在范围内，规则也会拒绝。 Exec 和 stdio
   MCP 请求都将列表携带给运行器，运行器将其交给代理；
   面板加载已启用的全局资产块和任务级 `action=block`
   将规则纳入每个沙箱运行；规则格式错误或规则读取失败
   关闭。仅 URL 和模糊 IP 规则仍由目标门强制执行
   因为它们没有安全的原始套接字等效项。每个连接记录一行 JSON 到
   `/app/data/egress-audit/<id>/egress.jsonl` 和标准输出。

## 使用沙箱运行

运行器、工作器和代理是 `docker-compose.yml` 的一部分，
`docker-compose.ghcr.yml`。 `install.sh` 和 `update.sh` 生成
`ARTEX_RUNNER_TOKEN` 并构建三个图像：

```bash
./install.sh   # first install
./update.sh    # existing checkout
```

手动，从源结帐。通过粘贴内容将 `ARTEX_RUNNER_TOKEN` 放入 `.env` 一次
`openssl rand -hex 32` 打印：Compose 未运行在 `.env` 中找到的命令，并且面板
并且运行器拒绝以包含 `$(` 或 `${` 的令牌开始。然后构建并启动：

```bash
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
```

从发布的图片来看：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

`docker-compose.sandbox.yml` 保留为兼容性覆盖；它不再是
需要。

## 重大更改：默认为 `ARTEX_SANDBOX=required`

从此版本开始，`ARTEX_SANDBOX` 默认为 **`required`**。如果
`artex-runner`不可用，ARTEX拒绝启动新任务并暂停
运行任务而不是回到面板上的本地执行。

在开发中明确选择退出（降级模式 - 记录了一家著名的初创公司
警告横幅并在每个任务事件日志中记录 `sandbox=off`）：

```bash
ARTEX_SANDBOX=off
```

### 所需模式下的工具可用性

任务命令使用工作程序映像中安装的工具。存货工作者
包括 Bash、curl、DNS 实用程序、Git、jq、Nmap 和 Python。面板和
工作人员在 [面板 Dockerfile](../Dockerfile) 中有单独的包列表，并且
[worker Dockerfile](../Dockerfile.worker)。任务出口策略还
适用于工作程序内部启动的任何运行时依赖项下载。

### Android模拟器（可选KVM）

该worker没有`/dev/kvm`，因此它内部的Android模拟器在TCG（软件）中运行：它可以工作，但速度很慢。使用 `ARTEX_WORKER_KVM=on`，运行程序将 `/dev/kvm` 传递到工作程序中，并将 `ARTEX_WORKER_KVM_GID` 添加为补充组（设备在主机上为 `root:kvm 0660`，工作程序以 uid 10001 运行）。主机必须暴露设备，工作程序镜像必须携带模拟器。默认关闭：`/dev/kvm` 允许代理创建虚拟机，从而扩大沙箱。

### Android ADB 端点（工作线程和 REA MCP）

任务仅通过运行程序配置的 ADB 到达外部 Android 设备
服务器端点； Worker没有直达路由，也没有主机子网进入
`task_scope`。设置两个运行变量：

- `ARTEX_ADB_ENDPOINTS`：精确的 `ip:port` 条目（可选 `tcp:` 前缀）
  ADB **服务器** 端点，例如 `172.22.0.1:5037`。运行器给出
  每个任务出口代理这些条目的精确 SOCKS5-only 津贴（从不）
  a CIDR，从不 HTTP/HTTPS）并将第一个传递给工作人员和 REA
  MCP 容器为 `ARTEX_ADB_ENDPOINT`。
- `ARTEX_ADB_SERIAL`：暴露给任务的一个设备序列（`adb devices`
  格式，例如 `emulator-5554`)。它是 ADB 路径所必需的，并且是
  由出口代理的 ADB 协议过滤器和任务代理强制执行；不
  该 ADB 服务器上的其他设备序列可见或可访问。

当面板进程同时具有`ARTEX_ADB_ENDPOINTS`和`ARTEX_ADB_SERIAL`时
（撰写文件同时传递到面板和运行器），设备所需的覆盖范围
单元计入覆盖模式完成而不是被跳过
仅静态。保持这些变量在面板、运行器和任务中保持一致
环境。这是配置检查，而不是实时可达性探测：如果
配置的设备无法访问，请关闭记录的设备单元
结果或让运营商放弃它们。

Worker 和 REA MCP 映像安装固定平台工具 `adb` shim
（`/usr/local/bin/adb`、Linux/amd64）和 `artex-adb-broker`。第一次使用时
shim 在工作环回上启动代理；真正的 adb 客户端与之对话
`ADB_SERVER_SOCKET=tcp:127.0.0.1:5037`。代理通过隧道传输每个连接
通过任务 SOCKS5 代理到确切的端点，固定串行，拒绝
服务器范围的命令（`host:kill`，另一个设备传输，`host:forward`），
拒绝 `reboot` 和 `tcpip`，并将 `adb forward tcp:<port> ...` 实现为
任务容器内的环回侦听器。因此弗里达到达了设备
通过 `adb forward` （或 REA 远程设备工具），无需暴露第二个
主机端口。出口代理独立解析ADB控制流
允许的端点，因此打开自己的 SOCKS5 连接的工作进程仍然
无法终止服务器、寻址其他设备或发送不安全的服务。的
现有的精确 IP 限额、块规则优先级和 `allow_adb`/`deny_adb`
审计决定不变。

工作线程 PATH 上的 `nmap` 是通过任务代理进行的 TCP 连接扫描
（[cmd/artex-nmap](../cmd/artex-nmap)，安装为 `/usr/local/bin/nmap`）。的
Worker没有默认路由，并且stock nmap忽略`ALL_PROXY`，所以
`/usr/bin/nmap` 会将已批准目标的每个端口报告为 `filtered
(network unreachable)`。 shim 通过任务代理为每个任务创建一个 SOCKS5 CONNECT
目标和端口，因此代理的范围、从不列出和审核日志决定每个
连接。仅当代理建立连接时，端口才是 `open`。每个
其他端口是 `inconclusive`，因为代理拒绝超出范围或
列入拒绝名单的地址、关闭的端口、过滤的端口和无法访问的主机
一样；没有可用代理的扫描会这样说并退出 1. 它需要 `-sT -Pn -n
-6 -p -oN -oX --open --reason -v -d -T --max-rate --max-retries
--unprivileged` 和单个 IP 地址或主机名目标，拒绝原始 SYN，
UDP、ICMP 和其他原始数据包模式，并且每个连接数限制为 1024 个
运行，16 个在飞行中（1 个在 `-T0` 到 `-T2`），每个连接 10 秒，5
每次运行分钟数。版本检测（`-sV`）、默认脚本（`-sC`）等
脚本选项 (`--script`) 不受支持，并被拒绝列表
支持的选项；操作系统检测 (`-O`) 和 `-A` 作为原始数据包被拒绝
模式。工作者中股票 `/usr/bin/nmap` 的结果，`filtered` 或
`net-unreach`，是不确定的，不是端口关闭的证据或
过滤。如果没有 `-p` 它会扫描
nmap 服务文件的 1000 个最常用端口。代理解析主机
name 目标，因此此类扫描的 `-oX` 输出没有地址，并且
`ingest_scan_output` 跳过它：扫描地址以获取结果。

在必需模式下，发现重新测试会获得自己的工作人员、出口代理和
工作空间位于 `tasks/retest-<conversation-id>`。 Bash 和受限文件工具
共享该工作空间。第一个重新测试回合继承源任务的当前任务
操作员批准的出口范围通过与正常任务相同的范围构建器。
寻找证据、重新测试笔记和对话批准引脚不予授予
出口。没有源任务或批准范围的发现可以运行本地命令
在工作人员中，但默认情况下其网络访问仍然被拒绝。对话的
目标批准门仍然适用。
源任务的 Git 代码源也属于这份继承来的出口范围；复测开始时，它们的检出会被复制到复测的
workspace（`sources/<name>`），因此修复是在任务当前持有的代码中得到验证的
（[code-sources.md](code-sources.md)）。

当重新测试完成、失败或失败时，工作人员、代理和网络将被删除
取消;工作区文件和对话记录将被保留。一个新的
重新测试使用新的工作区。对已完成的复试进行后续讨论
普通的独立聊天不会获得沙箱执行上下文，因此它们不是
提供 Bash、WebFetch 或自定义命令、脚本和 HTTP 工具（请参阅 #805）。
口译前检查笔录 **无法确认**：目标被拒绝，
缺少工作程序依赖性或不可用的运行程序仍然会阻止验证。

## 启动权限迁移

启用根服务器和执行程序权限删除后，第一次启动
递归修复现有的 task/session 工作区权限。成功
目录迁移记录在 `<data>/.exec-permissions-v1` 中（root 拥有的，
0700，外部任务档案）。稍后开始检查task/session/run目录
元数据，而无需打开未更改的迁移工作区的内容。

缺少记录，更改了执行程序 UID/GID，替换了目录，更改了根目录
权限或直接 additions/removals 触发该迁移的另一次迁移
目录。存档恢复始终修复提取的树。记录是
仅在成功迁移稳定目录快照后发布；一个
重试步行过程中中断的传球或 additions/removals。更换
迁移期间的目录启动失败，而不是验证不同的树。
如果没有缓存（包括存档恢复），并发写入不会增加
新的故障情况；普通的I/O和硬链接错误仍然无法修复。

这是**首次启动迁移**，而不是定期权限修复。不像
以前的版本，重新启动不会修复新创建的文件或目录
在已经迁移的根下面：嵌套的 0600/0700 条目保持这种状态，并且可能
执行者无法访问。外部恢复或手动更改**内部**后
现有工作区，在 ARTEX 停止时删除 `<data>/.exec-permissions-v1`
强制在下次启动时进行完全修复。保留文件权限
复制数据。其他用户可写的数据目录无法安全地保存这些
记录，因此它保留了完整的启动过程。

隔离自检、密钥保护和递归修复的symlink/hard-link
检查保持启用状态。流量 blob 权限扫描未更改。启动
日志报告 reused/migrated 目录计数和经过的权限设置时间。

## 安全强化说明

### 执行错误后的工作人员清理

命令超时、取消或执行流中断会删除工作线程
运行命令的容器。当 Docker 无法运行时，运行程序也会将其删除
确认 exec 已完成。这终止了分离的孩子和**所有
该任务中的其他并发命令和后台服务**。下一个执行者
重新创造工作者；任务的 `/workspace` 目录仍然存在。成功
命令让其工作人员保持运行，并可能使有意的后台服务保持运行。

清理使用捕获的容器 ID，因此延迟完成无法删除
替代工作者或其他任务的工作者。删除失败会返回错误并
跟踪工作人员以进行重试。删除任务会先删除其工作人员
代理和网络，包括当工作线程中没有应用程序进程时。

使用 `go test -race ./sandbox` 运行单元和模拟引擎测试。上一个
专用 Docker 主机，内置沙箱镜像，启用分离子进程
清理测试：

```bash
ARTEX_SANDBOX_DOCKER_TEST=1 go test ./sandbox -run TestDockerTimeoutRemovesDetachedChild -v
```

- **防篡改出口审核日志**：`artex-egress-<id>` 将 JSONL 连接日志写入仅代理绑定安装（`/app/data/egress-audit/<id>/egress.jsonl`，安装在代理内的 `/audit:rw` 处）和标准输出。 Worker容器仅挂载`/app/data/tasks/<id>:/workspace:rw`，无法读取、截断或伪造出口审核日志。
- **工作文件系统策略（Linux Landlock）**。在 [#1394](https://github.com/BaaRai/ARTEX/pull/1394) 版本中，[工作策略](LANDLOCK.md#强制执行什么) 可以限制命令及其后代的文件系统访问。挂载选项和文件权限可以进一步限制访问。让敏感数据远离工作人员安装。 [运行器健康状况](LANDLOCK.md#运行器健康) 无法确认单个工作人员的隔离情况。请参阅 [策略模式](LANDLOCK.md#模式) 了解强制执行不可用时的行为。
- **内核支持的终止开关（无代理可写状态）**：`artex-worker-<id>` 将 `/usr/local/bin/artex-exec-wrap --init` 作为 PID 1 运行（收获所有孤儿）。在 `POST /v1/tasks/{id}/kill` 上，`artex-runner` 将 `/usr/local/bin/artex-exec-wrap --kill-uid 10001` 作为 uid `10001`（保留 `--cap-drop ALL`）直接扫描 `/proc`（击败 `setsid`、`nohup`、嵌套双分叉守护进程、`trap '' TERM` 和 `/tmp` 篡改），验证零非 PID-1 uid-10001 进程仍保留，如果任何检查失败，则回退到强制删除工作容器。
- **浏览器和`WebFetch`遏制**：在`ARTEX_SANDBOX=required`模式下，面板上会跳过本地stdio MCP服务器（包括默认的私有浏览器MCP）； `WebFetch` 在每个 URL、重定向跃点和固定拨号上强制执行任务的 `sandbox.EgressPolicy`（禁用直接重试）；仅当启用 `target_gate` 或配置显式出口代理时，才会附加选择加入面板托管的共享浏览器 MCP，每个浏览器导航 URL 都针对任务的 `sandbox.EgressPolicy` 进行门控（执行遏制 + 范围门控面板 fetch/browser；完整的子资源浏览器网络隔离需要在 `EGRESS_MODE=enforce` 中的 `egress-guard` 后面运行共享浏览器）。

- **流量捕获和面板工具**：打开流量捕获后，`WebFetch` 和带有 `use_recording_proxy` 的 http 工具将通过记录代理（默认为 `traffic.ProxyAddr()`、`127.0.0.1:8788`）。沙箱拨号程序将 `host:port` 打开为代理跃点，由面板在启动时注册 (`agent.SetSandboxRecordingProxy`)，并且仅针对其代理的呼叫；在请求代理之前，目标 URL 和每个重定向跃点都会根据任务的 `sandbox.EgressPolicy` 进行检查，就像在任何代理后面一样。记录代理没有目标检查，并且会再次解析名称，因此拨号器还将其打开的每个连接固定到代理 (`traffic.PinUpstream`)：代理将该客户端连接的每个上游连接发送到面板的环回部分，其中相同的策略（任务在每个连接上的当前策略）解析、检查和拨号目标。它批准的地址以记录代理离开面板的方式打开：设置时通过全局出口代理，否则直接打开。重新绑定到环回的名称或 URL 检查和拨号之间的元数据地址将被拒绝。如果没有注册的 PIN 码，就没有跳跃。环回不会添加到任务范围中，任何其他环回地址、端口或代理仍会作为目标进行检查。

- **无范围漂移 (`approved_by_operator`)**：仅运营商批准的 `task_scope` 行（`approved_by_operator = true`，通过运营商 API/UI 或 `TaskCreateOptions.CompanyIDs` 专门设置）和运营商 `task_intercept_rules` 向 Bash、`WebFetch` 和共享浏览器授予沙箱出口。代理添加 (`add_task_scope`)、自动添加 (`insert_assets`) 和扩展行仅覆盖 (`approved_by_operator = false`)。没有批准范围的任务默认拒绝所有出口。

- **代码源的主机只是一项出口授权，别无其他**：任务所审计的每个 Git 仓库的主机
  （`task_code_sources.host`）都会加入任务的出口策略，域名按域名条目、地址按单地址 CIDR 添加，
  平台自己的拉取经任务的出口代理到达它。该主机从不作为范围行，也从不进入资产图，因此不是目标；
  与任何授权一样，此后 worker 的每条命令都能访问它。部署密钥不在 worker 可及的范围内：
  它只交给那一条拉取命令，经其标准输入传入。见 [code-sources.md](code-sources.md)。

### 工作者内存限制

每个 Docker 工作线程默认为 **2048 MiB (2 GiB)**。启动时，`artex-runner`
将 `ARTEX_WORKER_MEMORY_MIB` 读取为从 **512 到 32768** 的整数。一个空的
值保持默认值。无效值会记录警告并回退到 2048 MiB。

当 Docker 创建工作线程时，该限制适用。现有容器保留
他们以前的限制，即使在运行器重新启动后也是如此。一名替代工作者
同一任务使用当前设置。

Kubernetes 使用 `ARTEX_KUBE_WORKER_MEMORY_LIMIT`（默认 `2Gi`）。码头工作者
出口代理保持其 256 MiB 限制，并且 [MCP 容器](MCP-CONTAINERS.md)
使用他们自己的配置文件中的 `memory_mib` 值。

### 工作命令的流量捕获

打开流量捕获并在运行器上设置 `ARTEX_CAPTURE_UPSTREAM`（撰写文件将其设置为
`artex:8788` 并将面板连接到内部 `capture-net`、`ARTEX_CAPTURE_NET`)、HTTP(S)
沙箱工作人员命令的流量会落在流量存储中，就像本地 Bash 命令的操作一样：

1. 工作者的 `HTTP_PROXY` / `HTTPS_PROXY` 保留为 `artex-egress-<id>:3128`。出口代理检查
   每个 plain-HTTP 请求和每个 `CONNECT` 都针对任务策略（范围，从不列出），其中
   与没有捕获时相同的拒绝和相同的审核条目（`http`、`https-connect`）。
2. 允许的请求将传递给位于 `ARTEX_CAPTURE_UPSTREAM` 的记录代理，其中包含
   `Proxy-Authorization` 标记 `artex-capture:<direct port>:<capture token>[:<task id>]`（任务 ID 属性记录的交换；它不是经过身份验证的秘密的一部分）；录音代理
   记录它（并在噪声配置文件下调整它的速度，就像它调整本地 Bash 的速度一样）。令牌是一个秘密
   录制代理在启动时进行；面板将其与每个执行请求和运行程序一起发送
   仅将其提供给任务的出口代理。记录代理打开标记链
   该令牌在客户端连接发送到代理本身的第一个请求时，并保留该令牌
   连接的路由：没有令牌的标记会被 `407` 拒绝，而一个在
   拦截的隧道或稍后的请求将被忽略。
3. 录音代理没有目的地检查，因此对于标记的连接，它永远不会拨打目标：
   该客户端连接的每个上游连接（`CONNECT` 目标、普通 HTTP 请求、
   被拦截的隧道中命名另一个主机（WebSocket）的请求会返回到同一主机
   出口代理在 `:3129` 上的直接路径，位于标记连接的对等地址。直接的
   腿是没有链的相同策略：它检查、固定和拨打目标并记录
   `capture-http` / `capture-https-connect` 条目（包括拒绝）。

因此，与目标的每个连接仍然由任务的出口代理根据其策略打开；
重定向是一个新的代理请求并再次检查，并且在两条腿之间重新绑定的名称
被直接腿拒绝。如果无法到达记录代理，则允许的请求将失败并显示
`502` 而不是不加记录地发送。

该面板不在 `egress-net` 上：每个任务的代理都在那里，任何容器都有一个操作员
附加，并且记录代理 (`:8788`) 和面板 (`:8787`) 可以从所有
他们。任务的代理仅在链接时加入 `capture-net`，并且 `capture-net` 的子网
位于每个代理的 never-list 上，因此没有范围允许工作人员通过其代理访问面板。一个
保留较旧的撰写文件的部署仍会将面板附加到 `egress-net`：采用新的
升级时的文件。

运行者将记录 CA（仅证书；否则请求被拒绝）写入
`<audit root>/_capture-ca/<id>/ca.pem` 并将该目录以只读方式安装在 `/etc/artex-capture`
在工作者身上；当捕获在每个命令上时获取 `SSL_CERT_FILE`、`CURL_CA_BUNDLE`，
`REQUESTS_CA_BUNDLE`、`GIT_SSL_CAINFO` 和 `NODE_EXTRA_CA_CERTS` 指向它，代替
面板自己的 CA 路径。打开或关闭捕获会重新创建任务的出口代理（而不是工作线程），
新的捕获令牌（面板重新启动）也是如此：直到任务的下一个命令重新创建它，
仍然持有旧令牌的链式代理被记录代理拒绝（`407`，`502`
工作者）。
关闭捕获或 `ARTEX_CAPTURE_UPSTREAM` 为空时，代理会像以前一样直接拨打目标。

限制：SOCKS5（`ALL_PROXY`，`nmap` 包装器）未记录，因此连接扫描仍会报告
仅当出口代理建立连接时端口才打开；绕过 `HTTP(S)_PROXY` 的命令，
或使用直接腿本身，被强制执行但不记录。链式流量不使用
全局出口代理（出口代理拨打目标，就像在沙箱模式下一样）。交流
像其他捕获一样由主机存储。这是 Docker 后端； Kubernetes 后端
忽略捕获状态。

### 运算符作用域编写器和存档恢复语义

|写入路径|设置 `approved_by_operator` |笔记|
|---|---|---|
| `POST /api/tasks` (`TaskCreateOptions.CompanyIDs`, 运算符 API) | `true` |操作员在任务创建时选择的公司 |
| `POST /api/tasks/{id}/scope` (`AddOperatorScope`) | `true` |运算符API/UI；提升现有的未经批准的覆盖行（如果存在）|
| `POST /api/tasks/{id}/retarget` (`db.RetargetTask`) | `true` |操作员重新定位到新配置的目标主机 |
| `add_task_scope` (`AddAgentScope`) | `false` |仅代理覆盖（即使通过了 `source="manual"`）|
| `insert_assets` (`AddAutoScope`) | `false` |仅自动发现的覆盖范围 |
| `spawn_task` (`CompanyScopeByAgent: true`) | `false`; `true` 仅适用于其整个库存已获得操作员批准的公司 **且** 调用任务本身已获得操作员批准 |长期同意仅通过调用者的信任边界（#841）继承；没有任务调用者的生成（聊天会话，直接 API）保持仅覆盖等待操作员确认（#830）|
|存档恢复 (`restoreTaskScopes`) |保留（`false` 如果不​​存在） | 0023后档案保留`approved_by_operator`；旧版 0023 之前的存档默认为 `false`（失败关闭 — 操作员必须在授予沙箱出口之前重新批准范围行）|

### 目标门批准与工作人员出口（MVP 行为）

在`ARTEX_SANDBOX=required`模式下，**目标门批准仅清除工具调用批准门；工作人员出口（以及沙箱 `WebFetch` 和共享浏览器导航）仍然需要操作员批准的任务范围条目 (`POST /api/tasks/{id}/scope`) 或任务允许规则。**

这种行为是显式地表现出来的，而不是默默地失败：
- 当 `ARTEX_SANDBOX=required` 时，通过 `POST /api/intercept/pending/{id}/decide` 或 `POST /api/intercept/pending/batch-decide` 批准挂起的目标门请求会在 JSON 响应中包括 `sandbox_egress_note`。
- 来自每个任务代理 (`HTTP 403`)、`WebFetch` 和共享浏览器的每个沙箱出口拒绝都逐字说明目标门批准仅清除工具门并指示操作员批准任务范围中的目标。
- Turbo 模式下的任务不会改变这一切：Turbo 会自动接受目标门请求，这会像单击一样清除工具调用门，并且工作线程出口仍然需要操作员批准的任务范围条目或任务允许规则。

### 读取强制出口视图

`GET /api/tasks/{id}/egress`（操作员身份验证）返回每个任务代理的启动内容以及最近决定的内容，因此操作员可以告诉被阻止的主机与未批准任何内容的主机：沙箱模式、交给 `artex-egress-<id>` 的白名单（`domains` 和 `cidrs`，完全按照代理派生它们的方式派生 — 操作员批准的任务范围、冻结的公司授权和操作员任务允许规则）、任务允许规则的计数它还授予出口，`/app/data/egress-audit/<id>/egress.jsonl`是否存在（`audit_written`，带有`audit_size`和`audit_mtime`），以及其中的最新决策行（`entries`：任务，时间，主机，端口，解析地址，协议，决策，字节），当旧行被切断时使用`entries_truncated`。降级读取停留在 `200`：尚不存在的审核文件返回没有条目的 `audit_written=false`，不可用的 PostgreSQL 范围读取返回非空 `scope_error`，而不是使请求失败。任务概览选项卡将其呈现在其 `Task egress` 卡中。

### 升级说明（迁移`0023`）

- 迁移 `0023_task_scope_operator_approval.sql` 添加 `task_scope.approved_by_operator BOOLEAN NOT NULL DEFAULT FALSE` 并回填所有现有 `source = 'manual'` 行的 `approved_by_operator = TRUE`，因此升级后的操作员范围任务会立即保留沙箱出口。
- Goal-derived/agent 范围（`source = 'agent'`，通过 `add_task_scope` 创建）和自动发现范围（`source = 'auto'`，通过 `insert_assets` 创建）保留 `approved_by_operator = FALSE`（仅覆盖），并且如果这些主机需要沙箱出口，**必须通过任务范围 UI (`POST /api/tasks/{id}/scope`) 重新批准一次。
