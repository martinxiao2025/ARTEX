# 工作文件系统策略（Landlock）

> Docker 和 Kubernetes 强制执行需要 [#1394](https://github.com/BaaRai/ARTEX/pull/1394)。
> 任务请求、审批记录和管理 API 还需要
> [#1506](https://github.com/BaaRai/ARTEX/pull/1506).
> [健康报告](#运行器健康)区分配置模式、主机
> 能力和基本政策。

克隆的存储库、SDK 或安装脚本可以运行代理从未编写的代码。
当 Landlock 处于活动状态时，内核会限制以下文件系统的操作
工作命令及其后代，即使在父命令退出后也是如此。的
[mode](#模式) 确定如果无法应用策略会发生什么情况。

> 外部输入可能会影响计算，但不得隐式增益
> 权威。

## 该功能是如何构建的

工作者融入和健康报告共有三个先决条件。

1. [#1393](https://github.com/BaaRai/ARTEX/pull/1393) 定义策略模型
   (`Policy`、`Access`、`Rule`) 和工作人员白名单 (`WorkerPolicy`)。
   测试表记录每个路径的预期权限。
2. [#1395](https://github.com/BaaRai/ARTEX/pull/1395) 涵盖内核强制执行
   （`Restrict`、`ABI`）、ABI 特定权限和内核回归测试。
3. [#1396](https://github.com/BaaRai/ARTEX/pull/1396) 对工作包装器进行分组
   (`artex-exec-wrap`) 及其通知、测试和图像打包。

在 #1396 之后，这些更改可以按任意顺序进行。

- [#1394](https://github.com/BaaRai/ARTEX/pull/1394) 涵盖运行器配置，
  Docker 和 Kubernetes、诊断、Helm 和 Compose。
- [#1398](https://github.com/BaaRai/ARTEX/pull/1398) 添加了本指南和报告
  配置的模式、运行器 ABI 和 [运行器健康状况](#运行器健康) 中的基本权限。

[#1506](https://github.com/BaaRai/ARTEX/pull/1506) 中的面板集成
取决于 #1394。它添加了任务审批记录、迁移和 API。

## 强制执行什么

该表描述了 `landlock.WorkerPolicy()` 授予的权限
执行成功。后代继承这些限制。文件权限
和安装选项可以进一步限制访问。

Landlock 将规则应用于 [文件层次结构](https://docs.kernel.org/userspace-api/landlock.html#bind-mounts-and-overlayfs)。
它不会检查运行器是否注册了坐骑。绑定安装可以
在允许的层次结构下公开数据。保留面板数据、凭据和
其他任务的工作空间脱离了工作人员的坐骑。

|路径 |阅读 |写 |执行 |
|---|---|---|---|
| `/workspace`, `/home/exec` |是的 |是的 |是的 |
| `/tmp` |是的 |是的 |否（Docker 工作线程也将其挂载为 noexec；Kubernetes `emptyDir` 则不会，因此该策略使其无法执行）|
| `/usr`、`/bin`、`/sbin`、`/lib`、`/lib32`、`/lib64`、`/libx32`、`/opt` |是的 |没有|是的 |
| `/mnt/extra`（仅限运算符额外绑定）|是的 |没有|是的 |
| `/app/skills`（图像的捆绑技能）|是的 |没有|是的 |
| `/etc`、`/proc`、`/sys`、`/dev`、`/run`、`/var` |是的 |没有|没有|
| `/usr/local/lib/artex-pycache` |是的 |是（pycache tmpfs 子树）|继承自 `/usr`，所以实际上是的：Docker 挂载子树 `noexec`，而 Kubernetes `emptyDir` 则不会 |
| `/dev/null`、`/dev/zero`、`/dev/full`、`/dev/random`、`/dev/urandom`、`/dev/tty`、`/dev/ptmx`、`/dev/pts`、`/dev/kvm` |是的 |是的 | — |

在标准工作线程布局中，策略不授予对 `/data`、`/root` 的访问权限
或 `/app` 在 `/app/skills` 之外的部分。 `/dev` 上的读取授权也
覆盖 `/dev/shm`。只有列出的设备路径才能接收写访问权限。

权利沿着等级制度累积。 Python 缓存继承执行访问权限
来自 `/usr` 以及其显式读写权限。码头工作者的
`noexec` 挂载选项仍然适用于缓存子树。只读额外内容
Bind 还保留其执行策略授予，具体取决于安装和
文件权限。

此策略在代码中固定，不能通过命令、其 argv 或
exec `Env`: `ARTEX_*` 名称被 exec 请求验证器拒绝，并且
策略模式是运行者拥有的命令行标志，而不是命令的变量
可以设置。

## 失败并重试

核心思想是**失败并重试**。当内核拒绝访问时，调用者
可以纠正合法错误，例如选择可写目录，以及
在同一策略内重试。重复被拒绝的操作给出
呼叫者没有新的权利。更广泛的拨款需要单独的批准决定。
[任务审批流程](#任务请求和批准) 需要#1506。

未来的网络政策可以使用相同的原则来降低风险
可疑的出站连接。此更改既不添加网络控制
也不自动重试。

**运行器诊断（需要 #1394）。** 失败命令列表的提示
通用工作目录
并省略了一些授权。参见[权限表](#强制执行什么)
只读额外绑定、捆绑技能和继承权利。

仅凭权限错误无法确定 Landlock 导致了失败。
当包装器报告策略已被执行时，运行器会忽略提示
不可用。

一次拒绝看起来不像是权限错误。在 ABI 1 上（Linux 5.13 到 5.18）
内核没有 `REFER` 权限，因此在两个文件之间移动或硬链接文件**
目录** 即使在内部也失败并显示 `EXDEV`（“无效的跨设备链接”）
`/workspace`。运行程序为该情况添加了第二个提示，将 ABI 1 命名为
一种可能的解释（真正的跨文件系统重命名也会以同样的方式失败），
下面的支持表建议使用 ABI 2+ 用于暂存文件的工作流程
一个目录并将其重命名为另一个目录。重命名一个目录内的工作
每个ABI。

该提示保留退出代码并且不请求批准。

## 支持边界

Landlock 是 Linux 内核的一项功能。包装器需要 ABI 1 或更高版本。

|内核|内陆锁 ABI |这里用什么 |
|---|---|---|
| < 5.13 |无 |无策略：命令不受限制地运行，并且包装器在 stderr 上如此说明。 `ARTEX_LANDLOCK=required` 关闭失败（退出 126）|
| 5.13 – 5.18 | 1 | read/write/execute 家庭 |
| 5.19 – 6.1 | 2 | ABI 1 + `REFER`（重命名并跨目录链接）|
| 6.2 – 6.6 | 3 | ABI 2 + `TRUNCATE`（请参阅下面的截断限制）|
| 6.7 – 6.9 | 4 | ABI 3 + TCP connect/bind 规则（未处理：出口代理拥有网络，因此套接字不受容器限制）|
| 6.10 – 6.11 | 5 | ABI 4 + 设备 ioctl 规则（未处理：ioctls 保持不受限制）|
| 6.12 及更高版本 | 6+ |后来的 ABI 添加范围、UDP 和 capability/namespace 规则；这个包不处理其中任何一个，因此这些操作不受限制 |

**截断需要 ABI 3 或更高版本 (Linux 6.2+)。** 即使在 `required` 中
模式下，ABI 1 和 2 可以强制执行其他支持的限制，而无需
`LANDLOCK_ACCESS_FS_TRUNCATE`。在这些内核上，进程仍可能被截断
如果普通文件系统权限允许，则为文件。对每个工作者使用 ABI 3+
需要这种保护。

发行版默认值，假设发行版内核有
`CONFIG_SECURITY_LANDLOCK=y` 和 LSM 列表包括 `landlock`：

|环境 |内核|状态 |
|---|---|---|
| Ubuntu 22.04 LTS | 5.15 |支持 (ABI 1) |
| Ubuntu 24.04 LTS | 6.8 |支持 (ABI 4) |
| Debian 12 | 6.1 |支持 (ABI 2) |
| RHEL 9 / 洛奇 9 | 5.14 |版本足够新；构建可能仍会省略 `CONFIG_SECURITY_LANDLOCK`，因此请检查 `GET /v1/health` | 中的 `landlock_abi` |
| Docker 桌面 (macOS/Windows) | LinuxKit 虚拟机 |检查`landlock_abi`；决定的是虚拟机内核，而不是主机
| WSL2 |微软内核|检查`landlock_abi`；最近的内核支持它|
| gVisor (`runsc`) |虚拟化| gVisor 的 Landlock 支持取决于其版本（当前版本中部分为 ABI 1）：`enforce` 应用运行时接受的任何内容，并不受限制地运行命令，如果拒绝，则会发出警告，`required` 无法关闭。 `off` 是不需要警告的节点上的显式选择 |
|无根 Podman / Docker |主机内核|与主机内核相同 |
| Kubernetes 与 `ARTEX_KUBE_RUNTIME_CLASS=gvisor` |虚拟化|与gVisor相同；决定的是工作单元，而不是运行器。

## 运行器健康

`GET /v1/health` 报告运行程序 ABI，即使后端没有报告
报告配置的模式。如果后端不可用，默认409
响应省略了路径列表，以减少旧面板上的错误。使用
`GET /v1/health?details=1` 也将列表包含在 409 上。

|领域 |意义|
|---|---|
| `landlock_abi` | ABI 对运行程序进程可见。零意味着探测器在那里没有发现可用的 ABI。 |
| `landlock_mode` |配置模式。空字符串表示后端未报告。 |
| `landlock_paths` |编译到运行程序中的基本策略，包括显式权利和继承权利。它不包括每个任务的批准。即使在 `off` 模式下也会成功返回。 |

正的 ABI 并不能确认工作人员应用了该策略。库伯内特斯
pod 可能运行在不同的节点上或不同的运行时下。零 ABI 上
同样，这位运行器也没有对远程工作人员给出任何结论。如果
**worker** 无法应用该策略，`required` 拒绝该命令，同时
`enforce` 发出警告并继续。仅靠健康并不能确定这两种结果。

## 模式

**Docker 和 Kubernetes 激活需要 #1394。** 在此之前，运行状况
报告可以显示运行程序 ABI 和空模式的基本路径。设置
该变量本身并不能限制任一后端。

`artex-runner` 上的 `ARTEX_LANDLOCK`（由撰写文件从 `.env` 转发，
以及 Helm 图表中的 `sandbox.landlock` 值）选择三种模式之一：

|模式|在可以强制执行的内核或运行时上 |在一个不能|
|---|---|---|
| `enforce`（默认）|限制|无限制地运行命令，并在每次执行时在 stderr 上打印一条警告行；任务继续进行|
| `required` |限制|拒绝运行命令，退出126，有原因和出路|
| `off` |无拘无束|无拘无束，无预警|

在受支持的内核上，显式授予必须解析为现有目录。
如果组件
丢失、是符号链接或者是常规文件。可选的基本图像路径
仍然可以缺席。额外的拨款只能添加读或写访问权限。
`off` 忽略它们。 `required` 模式接受 ABI 1 和 2，因此它确实
不保证[截断控制](#支持边界)。

默认值故意为 `enforce`，而不是 `required`：比 Linux 更旧的主机
5.13，没有 `CONFIG_SECURITY_LANDLOCK` 构建的内核，或运行时，例如
gVisor 不得将每个代理命令变成失败命令。退化是
永不沉默——包装印刷

```
artex-exec-wrap: WARNING: landlock policy not applied (landlock: not supported by this kernel (need Linux 5.13+ with CONFIG_SECURITY_LANDLOCK)); the command runs without filesystem confinement. Set ARTEX_LANDLOCK=required to fail closed instead.
```

在每次执行时，运行程序都会记录配置的模式以及它的**自己的** ABI
主机在启动时报告。请参阅 [运行器健康状况](#运行器健康) 了解限制
该主机探针的。对于 Kubernetes，`required` 拒绝
像任何其他失败的命令一样报告（退出 126 加上包装器的消息），
不是运行器停电。宁愿停止任务也不愿运行的操作员
无侧限集 `required`；代价是这样的工作者无法执行每条命令
退出 126，直到节点固定或模式改变。

在任何模式下都不会发生任何其他变化：容器的 uid、只读 rootfs、
`cap-drop ALL`、无新权限、网络范围、超时终止和终止开关保持不变
地方。

MCP 容器不属于此策略的一部分。它们是管理员提供的
具有自己的安装座的图像，并且它们从构建的 argv 开始
for（包装器在没有策略标志的情况下运行），因此之前构建的 MCP 映像
此版本无需重建即可继续工作。


## 额外路径、批准和审核

任务批准和审核记录需要 [#1506](https://github.com/BaaRai/ARTEX/pull/1506)。

允许名单固定在图像中；一项任务可能需要另外一个目录（a
数据集挂载、工具的缓存）。额外补助需要明确批准
决定。有效的请求首先由平台的 LLM 后备审核
法官： `allow` 判决会自动记录拨款，而其他判决则自动记录拨款
结果（`ask`、`deny`、禁用或无法使用的法官、失败或无效
回复）将请求记录为等待操作员处理。受保护的根和
在任何审查之前，格式错误的论点都会被拒绝。

工作人员使用相同的描述符进行目录检查和规则。
基本映像规则仍然可以使用系统符号链接，例如 `/bin`。

**清单。** `landlock.WorkerPolicy().Manifest()` 列出了带有
它自己的规则授予的权利 (`explicit`) 以及一旦
其祖先的规则在 (`effective`) 中联合。两者的区别在哪里
锁累积：`/usr/local/lib/artex-pycache` 授予读+写，但它是
有效地读取+写入+执行，因为上面的 `/usr` 授予执行权限。
该清单描述了保单权利。挂载选项和文件权限
可以进一步限制访问。

### 任务请求和批准

下面的 `task_path_scope` 表和 API 路由附带 #1506。
健康报告本身无法存储或批准请求。

**询问。** `path_access` 工具让模型将目录声明为脚本
需要（`path`、`access=read|write`、`reason`）。其描述指出
工作人员在 Landlock 下运行并列出已经允许的内容，因此模型会这样做
不问它拥有什么。结果是以下之一：

- `in_scope` — 有效权限已涵盖该请求；没有记录。
- `approved` — 请求已批准并记录 (`decided_by = 'model'`
  对于自动 LLM 审核，当操作员解决时 `'human'`
  同时）；该授权适用于后续命令。
- `approval_pending` — 请求存储在 `task_path_scope` 中
  `approved_by_operator = false` 和 `decided_by = ''`（评论没有
  允许、被禁用或不可用、已达到授予限制或
  相同的待处理行已存在）；这不是赠款，模型不得
  轮询或重试被拒绝的命令。每行仅运行一次自动审核
  时间，并且对待处理行的重复请求不会再次调用法官。
- `denied` — 路径是受保护的根（`/app`、`/data`、`/keys`、`/root`、
  `/proc`、`/sys`、`/dev`)；该请求不会被记录。一个畸形的论证，
  重复字段或非规范字段名称（例如 `Path`）返回
  `PATH_INVALID_INPUT` 并且不被记录。

**管理记录。** 收集路线为`/api/tasks/{id}/path-scope`
对于 GET 和 POST。 DELETE 需要记录 ID
`/api/tasks/{id}/path-scope/{row}`.
GET 将每个请求和决策列为 JSON； POST 记录批准的拨款
对于操作员来说。没有专门的路径批准页面。
只有批准的行才能到达运行器：`approved_by_operator = true`（由
操作员 `decided_by = 'human'`) 或 `decided_by = 'model'` (经批准
自动审核）。面板在每个命令之前读取它们，
因此批准或删除适用于下一次执行。运行器验证
每次授予再次 (`landlock.ValidateGrantPath`)，将其转发为
`--allow-read=`/`--allow-write=`，包装器将其与
`WorkerPolicyWith`，并且授权是每次执行：没有它的下一个命令是
再次否认。一项任务最多可批准 16 项拨款
(`sandbox.MaxPathGrants`);自动审查拒绝第 17 项资助
有原因的挂起行，并且运算符 POST 被拒绝并具有相同的限制
直到另一项拨款被删除。

**审核。** [运行状况报告](#运行器健康) 描述了基本策略。
`GET /api/tasks/{id}/path-scope` 列出每个路径和访问类型一行。
`decided_by` 在待处理时为空，`model` 用于自动批准，
`human` 为操作员。
请求注释、操作员决定注释（`reason`）、自动
审查的决定原因（`decision_reason`）及其审核
（`decision_audit`：操作、消息、配置文件 ID、配置摘要、模型输入和
摘要、封闭式判断答案、后备标志）单独保存。的
如果操作员稍后解决，则保留待处理请求的 `decision_audit`
它。这不是事件历史。待处理的请求不会授予任何权利。两者都没有
视图确定特定工作人员成功应用了策略。

**配置。** `ARTEX_LANDLOCK` 选择 [模式](#模式)。批准
范围仅限于某项任务。自动路径审查重用了LLM后备判断
配置（`GET /api/intercept/judge`、`PUT /api/intercept/judge`）：
在封闭模式下运行的启用法官会询问其固定问题，并且每个
失败、超时或无效回复为`ask`； `model_fallback` 结果永远不会
即使配置了自由形式的失败操作，也会自动批准。只有有效的
`allow` 没有后备的判决授予路径；其他一切都在等待
操作员。法官收到的规范化参数是
持久化（`path`，`access`，修剪后的`reason`），并且自动批准是
仅当判断配置修订相同时才解决（包括已解决的
模型配置文件的模型、端点和凭据）仍然启用且未更改
结算交易内；法官被禁用或改变，或个人资料
在同一 ID 下更改，而呼叫正在进行时将允许变为
等待操作员的请求。

## 升级中

这些推出步骤适用于包含 #1394 的 Docker 和 Kubernetes 版本。

**面板升级为 [#1506](https://github.com/BaaRai/ARTEX/pull/1506)。**
[备份数据库和关键目录](OPS.md#3-备份和恢复)
升级之前。面板在启动时应用迁移 0039–0041。
没有这些迁移的面板将拒绝启动升级版
数据库。仅 #1394 中的运行程序更改不需要数据库迁移。

该策略存在于 `artex-worker` 中附带的 `artex-exec-wrap` 二进制文件中，
模式由`artex-runner`读取。模式的改变取代了受影响的
任务的工作人员在两个后端执行下一个命令：每个工作人员记录
它是使用（Docker 标签、Kubernetes 注释）创建的模式，以及
runner 替换了在不同模式下创建的worker，因为它的背景
进程和交互式 tmux 会话是在旧策略下启动的。
`/workspace` 是体积并且仍然存在。

1. 将 `artex-worker`、`artex-runner` 和 `artex-egress-proxy` 一起更新为
   在 [SANDBOX.md](SANDBOX.md) 中描述。对于带有 #1506 的版本，请更新
   同一卷展栏中的面板 (`artex`)。
   对于 GHCR 安装，合并版本的 `docker-compose.ghcr.yml`
   到本地副本中，以便运行程序从 `.env` 接收 `ARTEX_LANDLOCK`。
   单独拉取新图像会保留旧的 Compose 设置。
   在 Kubernetes 上，以相同的方式升级 Helm 版本
   步骤：图表的准入策略允许worker的`artex.landlock`
   注释，并且针对前一个图表的新运行程序将有其工作人员
   Pod 被 API 服务器拒绝。
2. 现有的工作人员将在其任务的下一个命令时自动替换：
   在记录该模式之前（或由其他模式）创建的工作人员不是
   可重复使用，并且 `/workspace` 在更换后仍然存在。任务的交互性
   会话以老工作者结束，这就是要点：他们是在
   旧政策。仅当操作员需要时才需要手动清理容器
   立即停止正在运行的后台工作。
3. 检查运行程序的启动日志以了解其模式和主机 ABI。发布与
   #1398 还在 `GET /v1/health` 中报告 `landlock_abi` 和 `landlock_mode`。
   为主机选择 `enforce`（默认）、`required` 或 `off`。

MCP 图像不需要重建：它们的命令保留它们构建的 argv
对于，没有策略标志。

**#1506 之后的面板回滚。** 要返回到这些迁移之前的面板，
在启动之前将升级前转储恢复到空数据库中。
备份后所做的更改将不会出现在恢复的数据库中。

**运行器回滚。** 在此功能之前的运行器既不写入也不更新
工作模式标记（Docker 标签 `artex.landlock`、Kubernetes 注释
`artex.landlock`)，并且它启动没有策略标志的命令，因此工作线程
让它们不受限制地运行。如果回滚 `artex-runner` 并稍后再次升级，则会出现
旧运行器继续运行的标记工作者仍然显示其原始模式：替换
该任务的工作人员在依赖其持有的更严格的会话策略之前。
旧的运行器从头开始创建的工作者没有任何标记并被替换
自动。相反的顺序也是无害的：由此构建的工作者图像
发布但由较老的运行者启动不会收到任何标志并保留预策略
直到运行程序升级为止的行为（*旧的工作程序映像*反而拒绝
带有退出 2 的标志，这就是为什么这些工作人员在第一次使用时被替换）。

## 测试

在 **Linux** 上运行内核检查。 Go 排除了对其他系统的仅限 Linux 的测试
平台，甚至使用 `ARTEX_LANDLOCK_TEST=1`。政策测试需要
可执行临时目录。包装测试还需要一个可写的，
可执行 `/tmp` 和可写 `/dev/shm` 和 `/var/tmp`。

```bash
go test ./landlock ./cmd/artex-exec-wrap ./sandbox
ARTEX_LANDLOCK_TEST=1 go test -count=1 -v ./landlock ./cmd/artex-exec-wrap
```

第二次运行处理不可用的 Landlock 支持和缺少包装器
固定装置作为故障。检查各个测试的详细结果。

下面的 Docker 检查需要 [#1394](https://github.com/BaaRai/ARTEX/pull/1394)。
如果没有它，测试过滤器将无法匹配任何测试。使用带有 Docker CLI 的 Linux Docker 主机和
`artex-worker:local` 和 `artex-egress-proxy:local` 图像来自此结账。
运行这两个测试并确认每个报告 `PASS`。首先检查工作者
政策。当 Landlock 为时，第二个检查 `enforce`、`required` 和 `off`
如果 Docker CLI 丢失，则不可用并跳过。

```bash
ARTEX_SANDBOX_DOCKER_TEST=1 go test -count=1 -v ./sandbox -run '^(TestDockerSandboxLandlockPolicy|TestDockerLandlockModesOnUnsupportedKernel)$'
```

`sandbox/docker_e2e_test.go` 遏制测试还涵盖 Python 字节码
写入和导入（pycache 前缀），策略必须保持可写。
策略单元测试直接检查 `/mnt/extra` 和读取授权
`/etc` 覆盖捕获 CA 目录。 Docker 捕获测试检查
单独安装只读 CA。遏制测试两者都没有进行。

## 未涵盖

- **网络。** 每个任务的出口代理和任务范围拥有它；内陆的
  未使用 TCP 规则 (ABI 4)，因此命令仍然可以打开
  代理允许。
- **设备 ioctl** (ABI 5) 不受限制； `/dev/kvm` 只交给
  当操作员启用 `ARTEX_WORKER_KVM` 时的工作人员。
- **策略内任意代码执行。**命令仍然可以运行
  `/workspace` 中的任何内容，写入此处并消耗任务范围的出口
  批准。这是隐含权威的边界，而不是安全证明。
- **匿名可执行文件。** Landlock 在它可以看到的 inode 上调解 `EXECUTE`，因此
  使用 `memfd_create` 创建并以 `fexecve` 启动的二进制文件不会被拒绝
  通过执行规则。它什么也没买：新程序仍然继承了
  域，并且无法到达策略之外的任何路径。
- **`ARTEX_SANDBOX=off`。** 在降级模式下，命令在面板上运行，并且
  不存在工作者政策。
- **有状态的 MCP 容器。** 它们是具有自己的独立容器
  挂载，在没有策略标志的情况下启动，并且不在此策略范围内。
- **内核级完整性。** 内锁保护文件系统访问。确实如此
  不虚拟化内核，也不能替代容器，
  seccomp 或出口代理。
