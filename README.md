<div align="center">

<img src="web/public/logo.svg" width="84" alt="ARTEX logo" />

# ARTEX

**自主渗透测试保留其收据。**


自托管多代理攻击安全。规划者探索，工作者们运行真实的工具，
每个发现都与证明它的资产和 HTTP 流量有关。

[![释放](https://badgen.net/github/release/BaaRai/ARTEX?label=release&color=6b34db)](https://github.com/BaaRai/ARTEX/releases)
[![许可证](https://img.shields.io/github/license/BaaRai/ARTEX?color=6b34db)](LICENSE)
[![X](web/public/x-badge.svg)](https://x.com/racem_m3lm)
[![CI](https://github.com/BaaRai/ARTEX/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/BaaRai/ARTEX/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/BaaRai/ARTEX?color=6b34db)](go.mod)
[![不和谐](https://img.shields.io/badge/Discord-join%20the%20server-5865F2?logo=discord&logoColor=white)](https://discord.gg/VKyvMTcgXh)

[快速入门](#快速启动) · [安装指南](INSTALL.md) · [屏幕截图](#截图) · [工作原理](#它是如何运作的) · [安装](#安装) · [配置](#配置) · [安全](SECURITY.md)

[![在 Discord 上加入我们](https://img.shields.io/badge/JOIN%20US%20ON-DISCORD-5865F2?style=for-the-badge&logo=discord&logoColor=white)](https://discord.gg/VKyvMTcgXh) [![在 X 上关注我](web/public/x-badge-big.svg)](https://x.com/racem_m3lm)

</div>

---

ARTEX 是一个自托管、LLM 驱动的渗透测试平台。它不是一个聊天包装器
扫描仪：计划者将目标分解为意图，工作人员使用真实的工具执行它们，然后
结果被写回**两个链接图**：一个表示您对目标的了解，另一个表示您对目标的了解
了解测试的进展情况。每个发现都可以携带捕获的请求和响应
证明其合理性，每项自主行动都会经过范围规则、审批门禁和预算。

- **它探索，但它不聊天。** 目标分解、意图调度、工作者执行和
  回写形成一个闭环，不断前进，直到目标得到证明。
- **两张图，一个审计跟踪。**共享资产图说明*存在什么*；每个任务
  探索图说明*尝试了什么、产生了什么以及为什么*。锚将两者联系起来。
- **有证据的调查结果。** 记录 MITM 代理和浏览器扩展捕获真实流量；
  调查结果、证据引用和重新测试均与确切的 request/response. 相关
- **带刹车的自主性。** 人机交互批准、argv 前缀规则、scope/deny 门、
  令牌和转弯预算、目标噪声调节器以及工具输出的即时注入框架。
- **自托管且与模型无关。** 嵌入 Next.js UI 的 One Go 二进制文件、PostgreSQL、
  您自己的 Anthropic/OpenAI-compatible 端点，或本地 Ollama。

---

> **第一次安装ARTEX？** [INSTALL.md](INSTALL.md)有三个命令的Docker
> 安装，使用安装令牌首次登录，并修复了最常见的安装错误。

## 快速启动

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
cp .env.example .env            # set POSTGRES_PASSWORD, ARTEX_RUNNER_TOKEN (and optionally an LLM key)
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d            # starts PostgreSQL, the panel and the runner
```

`artex-worker` 和 `artex-egress-proxy` 映像是仅构建服务：运行程序
从 Docker 套接字按任务实例化它们，以及一个普通的 `docker compose up -d --build`
不构建它们，因此全新安装的第一个任务将失败
`No such image: artex-egress-proxy:local` (#900).

打开 **http://localhost:8787**. 第一次访问时 `/setup` 要求一次性设置令牌
启动时打印：

```bash
docker compose logs artex | grep "Setup token"
```

> **在适用于 Windows 或 macOS 的 Docker Desktop 上**，添加桌面覆盖，以便保持代理隔离：
> 运行上面的两个构建命令，然后开始
> `docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d`。没有它
> `artex` 隔离自检上的容器崩溃循环。参见
> [Windows 和 macOS 上的 Docker 桌面](#windows-和-macos-上的-docker-桌面)。

> 多架构发布镜像（`linux/amd64`、`linux/arm64`）发布到 GitHub Container
> 注册表位于 `ghcr.io/baarai/artex`； `0.7.1` 并随后匿名拉取。用于拉动
> 预构建的映像和所有其他安装路径（脚本、二进制文件、源代码、发布档案），
> 参见[安装](#安装)。

---

## 多供应商员工

在 **系统 → LLM** 中，配置您要使用的配置文件。在**系统→设置**中，
在启动任务之前将并发工作线程数设置为至少 **2**（该计数
适用于随后启动的任务）。在**系统→代理→工作人员**中，保留
模型设置为跟随任务；固定 Worker 模型优先于轮换模型。

创建任务时，选择**LLM配置链**中的两个配置文件，排列它们
命令，并启用 **启用多 LLM 工作轮换**。对于现有任务，打开
其 LLM 配置控件，更改开关或配置文件顺序，然后保存。

轮换分配连续的工作人员意图 A、B、A、B，无论是否完成
命令。单独的意图可以在不同的提供者上同时运行；每个意图
保留其选择的提供者，除非发生故障转移。计划员和其他不受约束的角色
继续使用任务的当前配置文件。关闭轮换可恢复有序
任务级故障转移。跳过排除的提供者，因此将意图固定到
耗尽的配置文件回退到任务的当前配置文件而不是重试；
轮换会持续循环整个列表，并且不会围绕失效的提供者进行重新平衡。
保存链条会重置其故障状态。更改不会中断飞行中的情况
来电。服务器重新启动并保存链后，旋转光标再次开始
不重置它；配置文件顺序和切换保持不变。

任务创建和 `PUT /api/tasks/{id}/llm` API 接受 `llm_rotate: true`
有序的 `llm_profile_ids`。在更新时省略 `llm_rotate` 会保留其值。

## 截图

|任务 |调查结果|
| :---: | :---: |
| ![任务](screenshots/tasks.png) | ![调查结果](screenshots/findings.png) |

|任务执行：会话和工具调用 |探索图|
| :---: | :---: |
| ![执行](screenshots/sessions.png) | ![探索图](screenshots/graph.png) |

|资产覆盖率图|交通记录 |
| :---: | :---: |
| ![资产覆盖图](screenshots/assets_test.png) | ![交通](screenshots/traffic.png) |

|人机交互聊天 |拦截批准|
| :---: | :---: |
| ![聊天](screenshots/chat.png) | ![拦截](screenshots/intercept.png) |

<details>
<summary>更多屏幕截图（资产、代理、LLM、日志）</summary>

|资产|代理管理|
| :---: | :---: |
| ![资产](screenshots/assets.png) | ![代理](screenshots/agents.png) |

| LLM 配置 |后端日志 |
| :---: | :---: |
| ![LLM](screenshots/llm.png) | ![日志](screenshots/logs.png) |

</details>

---

## 它是如何运作的

### 双图架构：探索图+资产图

ARTEX 将*目标是什么*与*测试进展如何*分成两个独立的
由锚点链接的图：

- **资产图（跨任务共享）。**`root_domain / subdomain / ip /的事实来源之一
  服务/应用程序/端点`，由公司拥有。父子关系和去重密钥
  由程序计算；代理仅提交原始观察结果。
- **探索图（每个任务）。**任务的推理和进度：`目标/意图/事实/
  寻找/hint` nodes connected by `spawns/衍生自/产生/证明`边缘到谱系中
  链。
- **锚点将它们联系起来。** `exploration_anchors(node_id, asset_id)` 将意图、事实和发现联系起来
  具体资产：方向触及哪些资产，以及测试给定资产的意图。
  这也为**资产测试覆盖率**和覆盖率图提供支持。

```mermaid
flowchart LR
  subgraph EG["Exploration graph (per-task · advance chain)"]
    direction TB
    G["goal"]
    I1["intent A"]
    F1["fact"]
    I2["intent B"]
    FD["finding (vulnerability)"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["Asset graph (globally shared · source of truth)"]
    direction TB
    RD["root_domain"]
    SD["subdomain"]
    SV["service"]
    EP["endpoint"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor .-> SD
  F1 -. anchor .-> SV
  I2 -. anchor .-> EP
  FD -. anchor .-> EP
```

**规划器**读取探索图，判断目标，并仅在存在时调度意图
是一个未覆盖的方向；一个 **worker** 声明一个意图，执行它，写入 assets/facts/findings
返回两个图表，然后停止。

### 引擎循环

引擎是事件驱动的：任何图形变化都会唤醒规划者，工作人员声明并执行意图，
write-back 触发下一轮，直到 `prove_goal` 关闭任务。

```mermaid
sequenceDiagram
  autonumber
  participant EV as graph-change debounce
  participant P as planner
  participant FR as frontier intent queue
  participant W as worker
  participant PX as recording proxy
  participant DB as dual graphs + activity

  EV-->>P: wake up
  P->>DB: read situation (graph_overview prefetch + coverage/scope)
  P->>FR: dispatch 0..N intents (with asset_ids)
  Note over P,FR: most wake-ups dispatch 0 (no new direction means done)
  W->>FR: claimNext claims one intent
  W->>DB: fetch the raw assets of the intent's asset_ids
  W->>PX: real tool execution (Kali / Bash / HTTP)
  PX-->>W: response (fully traced + CA verified)
  W->>DB: write back fact / asset / finding + per-step activity
  DB-->>EV: graph change
  EV-->>P: wake again (closed loop)
```

### 持久的攻击链，共享的工作内存

真正的攻击链是多步骤且有序的（找到注入→获取凭证→移动
横向）。规划器在唤醒过程中保留一个**待办事项列表**：它记录了
链一次，然后仅当事实满足其先决条件时才分派下一步。

Workers还可以**搜索彼此的执行痕迹**（`search_all_worker_traces`，
`list_worker_traces`、`get_worker_trace`)。从未成为正式事实的观察结果（错误
消息、响应片段、隐藏参数）仍然可以被下一个工作人员重用，而每个工作人员
工作者仍然局限于其声称的意图。

---

## 特点

### 证据，而不是聊天记录

- **使用生成的 CA 记录 MITM 代理** (`:8788`)：跟踪每个 Bash/HTTP 工具调用，并且
  request/response 证据可以与调查结果绑定。在沙箱模式下，worker 的代理 HTTP(S)
  流量也会被记录：任务的出口代理根据任务范围检查每个请求，然后
  将其交给录制代理（[docs/SANDBOX.md](docs/SANDBOX.md#工作命令的流量捕获)）。
- **浏览器扩展** (`extension/`) 用于经过身份验证的目标：登录一次（验证码、电子邮件 OTP、
  包括 2FA），捕获会话，并且 requests/responses 落在同一流量存储中。

  <details>
  <summary>使用流量捕获扩展</summary>

  - 从`extension/`加载解压的扩展（Chrome/Edge：开发者模式→加载解压的）；
  - 在弹出窗口中，设置您的 ARTEX URL 和令牌，然后按您所在选项卡上的 **开始捕获**
    浏览；
  - 正常使用本网站；文本 requests/responses 批处理为 `POST /api/traffic/ingest`
    （已验证）。二进制正文（图像、字体）被跳过，正文被截断为 256 KiB，
    批次上限为 50 件；
  - 完成后按 **停止**。一切都保留在您当地的流量存储中。

  </details>
- **选择加入实时查看和接管的共享浏览器**（功能 → 浏览器）：默认禁用
  （每个代理运行都会启动自己的私有无头浏览器）。使用 `-shared-browser` 或
  `ARTEX_SHARED_BROWSER=true` 实时查看浏览器并干预验证码、email/SMS 代码、2FA、
  或登录。无反机器人隐身标志（`AutomationControlled` 或 `HeadlessChrome` 用户代理重写）
  应用：当出现人工验证挑战时，代理工具将被拒绝，代理将移交
  通过 `ask_operator` 关闭；按**接管**，在视图中完成它，然后**交回**，以便代理
  继续在同一选项卡中（空闲操作员锁或 `ask_operator` 保留在
  `-shared-browser-lock-timeout` / `ARTEX_SHARED_BROWSER_LOCK_TIMEOUT`，默认 `15m`）。配置文件是
  每个任务或聊天会话在 `<data>/browser-profiles/<scope>` 下隔离，CDP 则在以下位置隔离
  `--remote-debugging-pipe` (Unix) 在每次运行令牌验证的服务器代理后面，因此代理 `Bash`
  无法直接驱动 Chromium，流量捕获仅信任 ARTEX 的记录 CA SPKI 引脚
  而不是禁用证书验证。残余风险：因为 Playwright MCP 在相同的环境下运行
  执行者 UID 作为代理 `Bash`，Playwright MCP 的 `--cdp-endpoint` argv 中的每次运行令牌是可读的
  在运行处于活动状态时由 Same-UID 代理进程执行；运行时令牌立即被撤销
  结束，Chromium 在 Unix 上没有绑定 TCP 端口，并且服务器 CDP 代理强制执行操作员保持和
  每个 HTTP 请求和 WebSocket 消息上的活动租约，因此无法绕过操作员接管。
  已知限制：在 Linux 上，共享浏览器（例如 Playwright MCP 和 `playwright-cli`）运行
  铬与 `--no-sandbox`。该映像没有 setuid 沙箱助手（setuid 位被剥离并且
  面板以 `no-new-privileges` 运行），并且 Docker 的默认 seccomp 配置文件为执行器提供了 no
  用户命名空间。因此，渲染器漏洞仅由容器和执行器包含
  uid，可以读取每个任务的记录和工作区：仅打开您准备打开的页面
  暴露这一点，并通过 Chromium 安全版本保持图像最新。
- **已验证的结果**：结果带有 POE 级别、验证状态和注释；一个发现是
  `verified` 仅当绑定的 proof/response 和逐字证据引用支持它时。 Gzip/deflate
  正文在引用检查之前解码。结果表支持批量状态更新，并且
  报告和导出会在其状态旁边显示每个发现的证据强度。
- **流量重放**：打开捕获的交换并重放记录的请求（方法，URL，
  来自流量详细信息的标头和存储的正文；重播保持禁用状态，而只有正文
  预览已加载。
- **漏洞重新测试循环**：专用的 `retester` 代理使用可选的修复重新运行发现结果
  version/conditions，记录`Still reproducible / Fixed / Cannot confirm`，并且可以移动
  自动查找到`Fixed`。原始证据和报告均被保留。
- **报告和导出**：调查结果、证据和任务档案，并保留流量快照
  静态时加密。

### 控制不减速

- **拦截门**：每个工具调用都需要人工批准，规则由 `string` 制定，
  `regex` 或 **argv 前缀**。 argv 规则是一个包含 1 到 8 个标记的 JSON 数组（仅限 Bash，对于
  例如 `["git","push"]`);它只匹配一个简单的命令，其解析的前缀等于
  图案完全一样。管道、列表、重定向、前缀分配、子 shell、后台作业、
  包装程序和 command/parameter 替换不匹配；标志被忽略
  构造（`["git","push"]` 覆盖 `git push --force`，但 `git -C /repo push` 匹配
  什么也没有）。每个批准记录决定者：`human`、`rule`、`model`、`system` 或 `turbo`。
- **范围和目标门**：范围行定义覆盖范围分母；以外的资产
  未探讨声明的范围。目标门（对于具有链接公司的任务，默认情况下处于打开状态）
  或资产规则，否则关闭；在创建时或从任务概述中设置）可以拒绝声明
  未获批准的目标。它管理工具调用声明的目标，而不是沙箱
  工作人员的套接字，由沙箱出口列表决定。每次翻转都会记录在任务的
  操作员的活动历史记录、客户地址以及之前和新的设置。
- **Turbo 模式**：每个任务的开关，默认情况下关闭，在创建时或从任务概述中设置。
  当它打开时，该任务的批准请求（目标批准和拦截批准）
  系统会自动接受，无需等待操作员。每个人都经过决定
  操作员的点击会被 `decided_by: turbo` 记录；目标批准固定
  任务的地址，就像单击一样，并且不会创建任何规则和豁免。涡轮增压不是
  目标门开关：门保持打开状态，阻止或拒绝规则拒绝的目标或呼叫保持不变
  被拒绝，沙箱出口、平台豁免和所有其他网络控制均保持不变。
  有两种请求仍然等待操作员：命令的批准、拒绝规则
  匹配或可能匹配（ask 代表拒绝规则，或高于它），并且内置
  持久性变更的批准（自定义工具、MCP 服务器、技能）。
  关闭 Turbo 会停止进一步的自动决策；记录的内容及其引脚保留
  直至撤销。每次切换都会像门翻转一样记录在任务的活动历史记录中。
- **预算**：`ARTEX_TASK_BUDGET_TOKENS` / `ARTEX_TASK_BUDGET_TURNS` 限制整个任务（计划者和
  工作者）； `ARTEX_INTENT_BUDGET_TOKENS` / `ARTEX_INTENT_BUDGET_TURNS` 上限为一名工作人员运行。附近的
  限制任务进入强制结束；当剩余预算无法启动时，worker 不会启动
  盖住它。仅当剩余预算覆盖规划者时才开始正常的规划者回合
  估计和下一个工作者；经过任务预算加上储备，最终的目标判断是
  跳过，因此超出预算的任务不能花费更多。已在 `llm_usage` 中花费的费用已恢复
  重新启动后。已经在里面的任务
  总结储备只剩下该储备，因此恢复的运行会结束而不是开始
  另一个工作者。每个工作者的成本估算再次从默认值开始（50,000 个代币和
  10 圈），直到工作者完成此过程。
- **噪声调节器**：`ARTEX_NOISE_PROFILE=quiet|balanced|aggressive` 调整请求 ARTEX 发送至
  目标（每个主机速率、突发、飞行限制、抖动、429/503 上的退避、短 GET 缓存）。
  通过配置文件集，代理还会收到已安装扫描仪的低速和慢速标志。
- **不受信任的输出边界（默认情况下处于打开状态）**：工具结果在随机数标记之间构建
  标记，以便模型将它们视为数据，而不是指令。禁用与
  `ARTEX_UNTRUSTED_BOUNDARY=0`.

### 资产和覆盖范围

- **覆盖分类账和强制覆盖图**：范围内的资产在测试时突出显示
  或未经测试，每个节点都有链接的意图、事实和发现。
- **公司范围资产图**：跨任务共享，由程序去重，包含
  域 → 子域 → 服务 → 端点层级。
- **ScopeSentry 同步**：从
  [ScopeSentry](https://github.com/Autumn-27/ScopeSentry) 实例按项目或任务，合并为
  公司范围纳入资产图，供代理商探索。

  <details>
  <summary>从 ScopeSentry 同步</summary>

  - 在**资产同步**页面，输入ScopeSentry地址和API密钥；
  - 按**项目**或**任务**选择目标和资产类型（域/子域/IP/
    端口/站点/端点...);
  - 导入：行按公司资产范围合并并成为资产图的一部分。

  </details>
- **任务类别、模板、关系和档案**可重复参与。

### 代码源

- **任务要审计的 Git 仓库与上传的压缩包**：在任务上声明一个仓库（SSH 配合托管的部署密钥，或 HTTP(S)），或者上传一个压缩包。平台在第一轮 agent 之前把它取到任务沙箱里，固定到某个提交，并把每次拉取记录为一个版本。修复之后，重新拉取或上传修复后的代码，即可针对新版本复测发现项，变更的文件会进入复测的上下文。私钥密封保存，只经一条命令的标准输入进入沙箱；每个 Git 服务器的 SSH 主机密钥在首次使用时记录并固定。

  <details>
  <summary>使用代码源</summary>

  - 在 **管理 → Git SSH 密钥** 下添加部署密钥对的私钥，并把公钥以只读权限安装到 Git 服务器。
  - 在*新建任务*的**代码源（可选）**下填写仓库 URL、分支或标签和部署密钥；或者上传 `.zip`、`.tar`、`.tar.gz` 或 `.tgz` 压缩包。
  - 在任务的**代码源**标签页里重新拉取、上传修复后的压缩包，并查看每个版本及其变更的文件。复测对话框可以选择先重新拉取任务代码。
  - 需要 `ARTEX_SANDBOX=required` 以及当前版本的 worker 和 runner 镜像。详情、限制与 API 见 [docs/code-sources.md](docs/code-sources.md)。

  </details>

### 平台

- **具有故障转移功能的 LLM 配置文件**：Anthropic、OpenAI、OpenAI 兼容继电器和无钥匙 Ollama；
  每个任务有多个配置文件，并具有自动故障转移功能。
- **令牌记账**：每个任务和每个会话的使用情况、缓存 reads/writes 和 LLM 记录视图
  每次通话。
- **MCP 服务器、技能、内存和工作空间**：使用远程工具扩展代理并可重复使用
  prompt/playbook 材料。
- **可选的 Ghidra 静态分析**：自托管 sidecar 为代理提供 `ghidra_*` 工具
  反编译函数、提取字符串并对本机二进制文件中的攻击面进行排名；看到
  [`docs/ghidra.md`](docs/ghidra.md).
- **网络搜索**：代理的搜索工具使用 Brave、Tavily 或选择加入的 Keenable 后端，
  在**系统→设置**中配置，密钥静态加密；搜索也可以出口
  通过它自己的代理。
- **单个二进制**：Next.js UI 嵌入了 `go:embed`； PostgreSQL 是唯一的外部
  依赖性。

---

## 安装

> 需要**PostgreSQL**；探索需要 **LLM** （`ANTHROPIC_API_KEY` 或
> `OPENAI_API_KEY`，也可在 UI 中配置）。

### 选项一：一键安装脚本（推荐）

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
./install.sh
```

该脚本检测或安装 Docker，然后提供 **① all-Docker** （写入 `.env`，构建
面板、运行器和沙箱图像，启动堆栈）或**②本地构建并运行**（生成
`config.json`，构建嵌入式二进制文件，启动它）。

打开 **http://localhost:8787**; `/setup` 要求提供启动时打印的一次性设置令牌
(`docker compose logs artex | grep "Setup token"`).

默认情况下，UI 侦听 `127.0.0.1`。要从另一台计算机（或从 Windows 访问）
ARTEX 在 WSL 内部运行），在 `.env` 中设置 `ARTEX_BIND_ADDR=0.0.0.0` （设置令牌仍然保护
首次运行声明），或者保持环回并使用反向代理或 SSH 隧道。

### 选项 2：Docker（编写签出版本或预构建的 GHCR 映像）

使用 Docker Compose 从结帐构建：

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
cp .env.example .env            # set POSTGRES_PASSWORD, optionally ANTHROPIC_API_KEY
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
# → http://localhost:8787
```

两个构建命令都是必需的： `artex-worker` 和 `artex-egress-proxy` 仅用于构建
运行程序为每个任务实例化服务，普通的 `docker compose up -d --build` 会跳过它们
（第一个任务失败并显示 `No such image: artex-egress-proxy:local`、#900）。

签出构建需要 Docker **buildx** 插件 (BuildKit)。 Docker 桌面和
get.docker.com 包含它；发行版软件包和 Homebrew 的 docker CLI (Colima) 可能不会。如果
`docker buildx version` 失败，安装 `docker-buildx-plugin` 或 `docker-buildx`，或者在 macOS 上
`brew install docker-buildx`。如果没有它，构建将在第一阶段停止
`failed to parse platform`.

发布工作流程将多架构镜像（`linux/amd64`、`linux/arm64`）发布到 GitHub
每个 `v*` 标签上的容器注册表，包含标签 `:latest`、`:v<version>` 和 `:<version>`。
`0.7.1` 已发布，下面的 `docker pull` 无需 GHCR 凭据即可运行；释放
工作流程会验证每个已发布的图像是否以匿名方式提取，否则作业将失败。

独立容器需要可从容器访问的现有 PostgreSQL 数据库。
设置下面的 `ARTEX_PG_*` 变量。该示例使用 Docker Desktop 的
`host.docker.internal` 到达主机上的 PostgreSQL。在本机 Linux Docker 引擎上，添加
对于主机数据库，`--add-host=host.docker.internal:host-gateway` 到 `docker run`，或使用
数据库服务器的可访问主机名。

```bash
docker pull ghcr.io/baarai/artex:latest

mkdir -p data keys
docker run -d --name artex \
  --security-opt no-new-privileges:true \
  -p 127.0.0.1:8787:8787 \
  -p 127.0.0.1:8788:8788 \
  -e ARTEX_PG_HOST=host.docker.internal \
  -e ARTEX_PG_PORT=5432 \
  -e ARTEX_PG_USER=artex \
  -e ARTEX_PG_PASSWORD='yourpass' \
  -e ARTEX_PG_DBNAME=artex \
  -e ARTEX_PG_SSLMODE=disable \
  -e ARTEX_JWT_KEY_DIR=/app/keys \
  -v "$PWD/data:/app/data" \
  -v "$PWD/keys:/app/keys" \
  ghcr.io/baarai/artex:latest
# → http://localhost:8787  (docker logs artex | grep "Setup token")
```

在 `docker-compose.yml` 和 `docker-compose.ghcr.yml` 中，`POSTGRES_PASSWORD` 被传递给 ARTEX 作为
它自己的变量。服务器将其百分比编码为连接 URL，因此密码可能包含
`/`、`?`、`%`、`@`、`:` 或空格。在 `.env` 中，引用包含 `#` 的值，并将 `$$` 写入
文字 `$`。 `ARTEX_PG_*` 变量采用原始密码；在 shell 中引用它。

该映像包括扫描仪工具链（`nmap`、`nuclei`、`httpx`、`katana`、`ffuf`、`dalfox`、
`sqlmap`、`ripgrep`、`curl`、`npm`、…)、烘焙核模板
(`$NUCLEI_TEMPLATES_DIR=/opt/nuclei-templates`)，捆绑的 ffuf 单词列表
(`$WORDLISTS_DIR=/opt/wordlists`: `common.txt`, `api.txt`, `subdomains.txt`,
`params.txt` — 参见 `wordlists/README.md`；更大的上游集通过
`wordlists/fetch-seclists.sh`) 和内置 `/app/skills`。下面的 GHCR Compose 文件
持续存在 `./keys` 和 `./data`；它不会挂载主机 `skills/` 目录，因此图像的
使用内置技能。

#### 从预构建的镜像中构建堆栈

`docker-compose.ghcr.yml` 从发布的映像运行相同的 ARTEX + PostgreSQL 堆栈，没有
结账构建。它会固定 `0.7.1`，除非 `ARTEX_IMAGE_TAG` 覆盖它。下载文件并
`.env.example` 一次：

```bash
curl -fsSLO https://raw.githubusercontent.com/BaaRai/ARTEX/main/docker-compose.ghcr.yml
curl -fsSLO https://raw.githubusercontent.com/BaaRai/ARTEX/main/.env.example
cp .env.example .env            # set POSTGRES_PASSWORD, ARTEX_RUNNER_TOKEN (openssl rand -hex 32)
docker compose -f docker-compose.ghcr.yml --profile build-only pull
# --profile build-only also pulls artex-worker and artex-egress-proxy. The runner
# starts them per task; without them the stack looks healthy but the first task fails.
docker compose -f docker-compose.ghcr.yml up -d
# → http://localhost:8787  (docker compose -f docker-compose.ghcr.yml logs artex | grep "Setup token")
```

无需 git checkout 即可更新堆栈：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
# --profile build-only also updates artex-worker and artex-egress-proxy, which the
# runner starts per task; a plain pull leaves the old sandbox images in place.
docker compose -f docker-compose.ghcr.yml up -d
```

`ARTEX_IMAGE_TAG`默认为`docker-compose.ghcr.yml`中的`0.7.1`；将其设置为较新的标签（例如
例如 `ARTEX_IMAGE_TAG=v0.7.2`) 来显式固定，或 `latest` 来浮动。使用
自定义技能，将其复制到主机目录中并将 `- ./skills:/app/skills` 添加到 `artex`
卷，它会覆盖内置的 `/app/skills`。

#### Windows 和 macOS 上的 Docker 桌面

Docker Desktop 在 Linux VM 内运行容器并为项目的 `./data`、`./keys` 和
作为绑定安装，服务器无法锁定 `./skills` 将主机目录放入容器中。的
代理隔离自检（失败关闭权限下降）然后拒绝启动，因此 `artex`
`self-test failed ... Bash can create files in /app/data` 启动时容器崩溃循环。在
启动服务器以 root 身份运行，并且 `chown`/`chmod`s 这些路径，因此 uid-10001 代理执行程序
不能写信给他们；在 Docker Desktop 上，它不能： Windows/WSL 强制绑定挂载世界可写
(`0777`) 并忽略 `chown`/`chmod`，而 macOS 将其用作报告的 `fakeowner` 文件系统
`root:root 0755` 在容器内但不强制执行，因此 uid 10001 仍然可以创建文件。
（这也是为什么 `chmod -R go-w` 解决方法对 WSL 有帮助，但在 Mac 上不起作用。）

将 `docker-compose.desktop.yml` 放在基础文件上以交换这三个主机绑定挂载
Docker 管理的命名卷，位于虚拟机自己的文件系统内，服务器的文件系统位于其中
权限强化生效，因此隔离保持**启用**（无 `-dev-insecure-no-isolation`）。
覆盖文件还把面板的 `data` 卷交给了 runner：任务的 workspace 是面板的
`/app/data/tasks/<id>`，runner 把它以 `/workspace` 绑定进任务的 worker，因此两者必须是同一个
目录（上传的代码源压缩包和复测用的检出副本都经由它传递）。runner 会被告知该卷在虚拟机内的位置
（`<docker root>/volumes/<project>_data/_data`）；如果 daemon 的数据根目录不是 `/var/lib/docker`，
把 `ARTEX_DOCKER_ROOT` 设为它：

如果您要迁移 Postgres 数据库已保存的**现有绑定安装部署**
加密的秘密，在第一个 `up`** 之前为命名的 `keys` 和 `data` 卷播种（或设置
`ARTEX_SECRET_KEY`)，否则 ARTEX 将拒绝针对具有密封秘密的数据库启动，并且
一个空的 `keys` 卷：

```bash
docker compose -f docker-compose.yml -f docker-compose.desktop.yml create artex
docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./keys/. artex:/app/keys
docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./data/. artex:/app/data
```

然后启动堆栈：

```bash
# From this checkout — the build-only sandbox images need an explicit build (#900):
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
# or, from the prebuilt image (use -f docker-compose.ghcr.yml in the migration commands above too):
docker compose -f docker-compose.ghcr.yml -f docker-compose.desktop.yml up -d
```

为以后的每个 `docker compose` 命令保留相同的 `-f` 对（`logs`、`up -d artex`、`down`、
`cp`): `-f docker-compose.yml -f docker-compose.desktop.yml` 用于本地构建，或者
`-f docker-compose.ghcr.yml -f docker-compose.desktop.yml` 运行预构建的 GHCR 映像时。的
命名卷在重建过程中仍然存在，但 `data` 和 `keys` 不再可直接在
项目路径 - 检查或备份它们
`docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp artex:/app/data ./data`（和
对于 `/app/keys` 也是如此，用 `-f docker-compose.ghcr.yml` 代替 GHCR）。 `/app/skills` 是种子
来自第一次创建体积时图像的烘焙技巧；通过本地结账，您可以
刷新它
`docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./skills/. artex:/app/skills`,
而仅安装 GHCR 而无需签出则可以停止堆栈 (`down`) 并删除
`skills` 卷，以便下次启动从新映像重新播种内置技能，或绑定挂载主机
自定义技能目录。 **Linux 文件系统上的本机 Linux 安装不需要此覆盖**
— 主机绑定挂载强制执行 POSIX 所有权和模式，因此默认 `docker-compose.yml`
已通过自检并将 `./data`、`./keys` 和 `./skills` 保留在主机上。 （注：码头工作者
WSL2 内部的引擎以及 `/mnt/c` 下的存储库会遇到与以下相同的 `0777` 绑定安装限制
Docker Desktop — 使用此覆盖或将存储库移动到 WSL2 的本机 Linux ext4 上
文件系统。）

对于远程 MCP，您可以在系统设置中选择 `http`（可流式 HTTP）或 `sse`（旧版 SSE）。
传统 SSE 服务器通常使用 `GET /sse` 建立事件流并通过以下方式接收 JSON-RPC
`/message?sessionId=...`;将 URL 配置为 `/sse` 并发送 `Authorization: Bearer <token>`。

### 可选：Ghidra 静态二进制分析

可选的 sidecar 在内置 `ghidra_*` 工具后面添加了 Ghidra 的 `analyzeHeadless`
`ghidra`技能：从运行目录上传二进制文件，轮询分析，然后反编译函数，
列出字符串并对攻击面进行排名。二进制文件会被分析，但不会被执行。

```bash
docker compose -f docker-compose.yml -f docker-compose.ghidra.yml up -d
```

选择加入覆盖在隔离的上启动摘要固定的 `ghidra-headless-rest` 图像
`internal: true` 组成网络（无主机端口、无出站出口、`read_only`、`cap_drop: ALL`、
`no-new-privileges`, `pids_limit`/`mem_limit`/`cpus`) 并将 `artex` 附加到 `default` 和
`ghidra-internal` (`ARTEX_GHIDRA_URL=http://ghidra:9090`)。如果没有覆盖层，则不会发生任何变化
工具报告该服务未配置。请参阅 [`docs/ghidra.md`](docs/ghidra.md) 了解
信任边界、工具列表、资源使用和故障排除。

### 选项 3：预构建的二进制文件（发布）

从 [Releases](https://github.com/BaaRai/ARTEX/releases) 下载适合您平台的 zip。它
包含 `artex`、`start.sh`（Windows 上为 `start.bat`）、`skills/` 和 `config.example.json`：

```bash
cp config.example.json config.json   # fill in the database connection
./start.sh                           # → http://localhost:8787
```

以 `start.sh` / `start.bat` 开头，而不是 `./artex`：它是重新启动进程的守护程序脚本
退避之后。将其保留在后台：`nohup ./start.sh >artex.log 2>&1 &`。

#### 验证发布

每个版本都附加了 `SHA256SUMS` 和 CycloneDX SBOM、`artex-<tag>.cdx.json`（Go 模块中的
linux/amd64 二进制文件，前端 `package-lock.json`、`go.mod`/`go.sum`)，位于 zip 旁边。拉链
还带有 GitHub 构建来源证明。添加此功能之前发布的版本有
两者都不。

```bash
sha256sum -c SHA256SUMS                           # add --ignore-missing if you downloaded only some zips
gh attestation verify <zip> --repo BaaRai/ARTEX   # built by this repository's release workflow
```

### 选项 4：从源代码构建单个二进制文件

需要 Node.js >= 20.9 （推荐 Node 22 LTS；前端使用 Next.js 16）和 Go。 `./build.sh` 预先检查节点版本。

```bash
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
./start.sh
```

只有 `-tags embedui` 将前端嵌入到二进制文件中。

### 选项5：跨平台发布档案

`build.sh` 构建并嵌入前端、剥离调试信息并为 Linux 编写 zip
默认情况下 amd64/arm64、macOS amd64/arm64 和 Windows amd64：

```bash
./build.sh --release
# output: dist/artex-<version>-*.zip

ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
./build.sh --target linux/amd64 --upx
```

默认情况下禁用 UPX：自解压二进制文件可能与某些内核不兼容，
虚拟化环境或安全策略。确认目标后才传递`--upx`
运行时支持它。

---

## 配置

**数据库**（`config.json`、`ARTEX_PG_DSN` 或 `ARTEX_PG_*` 环境变量 — 请参阅 [外部 PostgreSQL](#外部-postgresql)）：

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "yourpass",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

**LLM**：`export ANTHROPIC_API_KEY=sk-...`（或`OPENAI_API_KEY`），或在UI中配置它
“LLM 配置”页面，还可以添加本地 Ollama 服务器作为无密钥提供程序（格式
“Ollama”，默认基数 URL `http://127.0.0.1:11434/v1`)。可选：
`ARTEX_LLM_PROVIDER` (`anthropic | openai | openai-responses | ollama | bedrock-gateway`), `ARTEX_LLM_MODEL`,
`ARTEX_LLM_BASE_URL`，`ARTEX_LLM_PROXY`。型号列表和连接测试仅到达公共地址；要测试本地服务器，请将其精确的 `host:port` 添加到 `ARTEX_LLM_PRIVATE_ENDPOINTS`（以逗号分隔，例如 `host.docker.internal:11434`）。在自托管模型上，请参阅 [docs/local-models.md](docs/local-models.md) 了解决定任务是否可以通过证明完成的四个设置。

**Base URL 问题**：对于 Anthropic 格式，输入主机**不带** `/v1`（例如
`https://api.anthropic.com`); ARTEX 附加 `/v1/messages`。 OpenAI 格式提供商附加
`/chat/completions`（或 `/responses` 表示 `openai-responses`），因此它们的基数 **确实** 以 `/v1` 结尾
（例如 `https://api.openai.com/v1`）。

**响应额外参数**：对于 **OpenAI（响应 API）** 配置文件，输入 JSON
**额外参数 (JSON)** 中的对象，以向每个请求添加顶级字段。 ARTEX 拒绝
它已控制的字段，包括 `store` 和 `prompt_cache_key`。例如，一个
已批准[黎明蓝](https://developers.openai.com/api/docs/guides/daybreak)项目
使用`gpt-5.6-sol`可以输入`{"access_programs":{"cyber":"daybreak_blue"}}`。
从链接指南中选择型号和访问程序值； UI 不会推断出
程序来自型号名称。使用配置文件之前测试连接。

**OpenAI 兼容网关**：任何提供 OpenAI 风格服务的提供商
`/v1/chat/completions` 端点通过 **OpenAI** 格式工作 - 无专用格式
需要。创建格式为 **OpenAI** 的配置文件，将 **Base URL** 设置为网关的 `/v1`
root，粘贴密钥，然后单击 *Model* 旁边的 **↻** 按钮以加载提供程序的
目录 (`GET /v1/models`) 并选择型号；提供商稍后添加的模型出现在
下次刷新。例如，位于 `https://api.example.com/v1` 的网关使用其 API 密钥
控制台。

**基岩网关**：在系统 → LLM 中选择 **基岩网关** 作为网关
公开基岩 `InvokeModel` 和 `InvokeModelWithResponseStream` 路径并接受
不记名令牌身份验证。输入网关的基础 URL（例如，
`https://gateway.example.com/bedrock`)、完整的基岩模型 ID 和令牌
在**不记名令牌**中。如果需要，请输入静态标头，每行一个 `Name: Value`
在**自定义网关标头**中。 ARTEX 添加 `/model/{model}/invoke` （或
`/invoke-with-response-stream`), 发送 `anthropic_version: bedrock-2023-05-31`,
并解码 Bedrock 的二进制事件流。 InvokeModel 可能会返回
人为消息或 OpenAI 聊天完成（`choices[].message.content`，
在 `message.reasoning` 中进行推理）； ARTEX 将聊天完成调整为
相同的消息形状，包括当它以 `chat.completion.chunk` 形式到达时
帧。如果网关拒绝带有 HTTP 400 的 Anthropic 请求正文，则 ARTEX
使用 OpenAI 聊天完成主体重试一次，并保留该格式供以后使用
请求。手动输入型号ID；这个
网关格式没有模型列表操作。令牌和自定义标头
值在数据库中加密，并且在 UI 中只写。编辑
网关 URL 需要重新输入令牌，因此无法发送保存的凭据
通过更改 URL 到不同的主机。此格式适用于持票人验证
网关；不支持使用 SigV4 凭证直接 AWS Bedrock。

对于基于环境的设置，设置 `ARTEX_LLM_PROVIDER=bedrock-gateway`，
`ARTEX_LLM_BASE_URL`、`ARTEX_LLM_MODEL` 和 `ARTEX_LLM_API_KEY`。可选
`ARTEX_LLM_CUSTOM_HEADERS` 使用相同的换行符分隔 `Name: Value` 格式。

**任务存档存储**：默认本地磁盘。将 `ARTEX_ARCHIVE_STORAGE=s3` 设置为
将冷任务包存储在 S3 兼容的存储桶中并发布到本地
验证后的封装空间。现有的本地档案仍然可用。参见
[任务存档存储](docs/task-archive-storage.md)用于配置、权限、
完整性检查、临时磁盘要求和恢复。

**并发**：每个任务的工作代理，在“系统设置”中（默认为 3）。

**不受信任的输出边界（默认情况下打开）**：worker、planner、chat 和 main 的工具结果
代理被构建在带有随机数标记的标记之间，因此模型将它们视为数据，而不是指令。
未设置或为空，则边界打开；将 `ARTEX_UNTRUSTED_BOUNDARY=0` （或 `false` / `off` / `no`）设置为
禁用它。成本：每个工具结果约 154 字节加上一个系统注释。

**轮询和失败循环**：重复相同只读 Bash 或 WebFetch 调用的工作程序，其中
调用之间的睡眠，并获得相同的响应暂停操作员输入。同一个守卫
涵盖 `ExecuteExtraTool`（每个延迟自定义工具和每个 MCP 工具）和直接 `mcp__…`
打电话。签名是工具名称加上其参数的规范 JSON 指纹，因此关键
顺序和空格不会隐藏重复，并且包装的 Bash 或 WebFetch 调用会保留该工具的
现有规则。默认情况下，更改的响应会启动新的连续，即使对于浏览器读取也是如此。
自动分类仅使用`mcp__<server>__<tool>`的工具部分来识别
等待并写入。额外的 `__` 使边界不明确并重置条纹。
写入（例如 `click`、`type`、`fill`、`submit` 或 HTTP
`POST` / `PUT` / `PATCH` / `DELETE`) 打破连胜。 `SearchExtraTools`, `ask_operator`,
`record_fact`，其他平台工具不断重置它。默认重复三次
（`ARTEX_ANTIPOLL_REPEAT`，整数 2–100；未设置或无效保留为 3）。
设置 `ARTEX_ANTIPOLL_EXTRA_RESPONSE_HASH=0` （或 `false` / `off` / `no`）来计算额外工具读取
仅通过呼叫签名。否则，响应必须匹配。
`ARTEX_ANTIPOLL_EXTRA_TOOLS` 是附加精确工具名称或前缀的逗号分隔列表
对于在 `ExecuteExtraTool` 和 `mcp__…` 之外运行的工具，以 `*` (`browser_*`) 结尾。
要覆盖自动分类，请列出以逗号分隔的完整工具名称。这些列表是
默认为空，忽略大小写，不接受通配符。使用相同的名称进行直接呼叫
以及 `ExecuteExtraTool` 内部的工具。不需要单独的 `ARTEX_ANTIPOLL_EXTRA_TOOLS` 条目。

```dotenv
ARTEX_ANTIPOLL_READ_TOOLS=mcp__foo__get_status
ARTEX_ANTIPOLL_WAIT_TOOLS=mcp__foo__wait
ARTEX_ANTIPOLL_MUTATE_TOOLS=mcp__foo__custom_action
```

读取使用正常的响应检查。等待的行为类似于 `Sleep`：其结果，甚至 `OK` 或空
字符串，不会替换先前读取的内容。写入会重置条纹。如果一个名字出现在多个
列表中，写入优先于等待，等待优先于读取。 `Bash`的固定规则，
`WebFetch`、`Sleep` 和保留名称（例如 `record_fact` 和 `knowledge_lookup`）仍然适用。

一个单独的故障循环会在相同的故障发生后暂停工作线程
调用失败并出现相同的错误三次（`ARTEX_FAILLOOP_REPEAT`，相同的默认值和范围），并且
`ExecuteExtraTool` 或 MCP 故障计入内部工具名称下。旋钮都没有变化
Bash 或 WebFetch 匹配。

**噪声配置文件（默认情况下关闭）**：`ARTEX_NOISE_PROFILE` 调整 ARTEX 发送到目标的请求
（WebFetch、HTTP 自定义工具、丰富探针）。未设置或 `off` 保留今天的行为：无限制，
没有缓存。 `quiet` = 每个主机 2 req/s（突发 4，1 个在飞行中），`balanced` = 5 req/s（突发 10，2 个在飞行中）
飞行），`aggressive` = 20 req/s（突发 40，飞行中 4 个）。配置文件增加了抖动，后退
429/503（尊重 `Retry-After`、有界重试、仅限 GET/HEAD/OPTIONS）、重复数据删除
进行中的 GET 并短暂缓存它们（60/30/10 s；从不 POST/PUT/PATCH/DELETE），并记录
每分钟每台主机的噪音线。 `ARTEX_TARGET_USER_AGENT` 在目标请求上设置用户代理
没有携带任何东西。打开流量捕获后，使用代理的 Bash 命令（curl、wget、
python-requests) 也按相同的速率和抖动对每个主机进行调速，并计入相同的
每个主机线路。正在进行的上限、重试和缓存仅适用于 ARTEX 自己的请求。这是
尽最大努力，而不是安全边界。诸如 nmap 之类的原始扫描仪没有节奏，也没有
绕过代理的命令（`--noproxy`，已删除的代理变量）。关闭捕捉功能后，
从 Bash 启动的任何内容都没有节奏。低速提示块提供速率标志
每个案例。
系统设置中的 **目标噪声** 卡在运行时设置配置文件（无需重新启动）并显示
每个主机计数器；保存后，该设置优先于 `ARTEX_NOISE_PROFILE`。

**DNS 富集出口（自己的边界）**：异步富集引擎直接查询 DNS，而不是
通过记录代理，因此配置的 HTTP 代理既不携带也不隐藏这些查找。
`ARTEX_DNS_RESOLVERS` 选择解析器：unset 使用部署的 `/etc/resolv.conf`，
`off` 禁用 DNS 丰富，以及 `IP`、`IP:port` 或 `host:port` 的逗号分隔列表
条目将其限制为那些解析器。如果没有可用的解析器，丰富功能将保持禁用状态
而不是退回到公共解析器。

**扫描仪用户代理（每个任务选择加入）** 添加了稳定的 ARTEX 用户代理以支持
目标请求，以便维护者可以将其与批准的评估相关联。请参阅
[配置和WAF分类指南](docs/scanner-user-agent.md)。

**低速缓慢的代理指导（默认情况下关闭）**：设置噪声配置文件后，规划者、工作人员、
主代理和聊天代理会收到一个代码拥有的提示块，其中包含配置文件的每个主机限制和
已安装扫描仪的确切 rate/delay 标志。它告诉他们一次测试一台主机，然后返回
关闭 429/503 并且永远不要为了赶上最后期限而提高利率。

**运行预算（默认关闭）**：`ARTEX_TASK_BUDGET_TOKENS` / `ARTEX_TASK_BUDGET_TURNS` 上限
任务的总支出（计划轮次和工作人员）； `ARTEX_INTENT_BUDGET_TOKENS` /
`ARTEX_INTENT_BUDGET_TURNS` 限制一名工作者运行。未设置或 `0` 表示无限制。工作者不是
当剩余任务预算无法覆盖其估计成本（已完成任务的平均值）时开始
工作者，否则 50,000 代币和 10 轮）。接近总结储备金（5% 和 20,000 中较大者）
令牌和 2 个回合）任务进入强制总结：计划者写下总结和最终目标
判断，工作者只能回信。如果目标达到，则任务结束 `done`，否则
`timeout`。仅当剩余预算覆盖规划者时才开始正常的规划者回合
估计和下一个工作者的；一旦支出超过任务预算加上储备，最终
计划者回合被跳过，任务在没有最终目标判断的情况下结束（`timeout`）。
实用楼层：50000个以下无工作者启动； 50,000-70,000 通常给出 1
工作者然后总结；选择远高于 70,000 的进行真正的探索。计划者、工作者、法官
创建分类帐时，`llm_usage` 中的压缩器行将重新计入上限，包括
重新启动后和恢复运行后会删除其分类帐。已恢复的任务已在
总结储备不会获得另一个工作人员：仅保留该储备，并且运行结束。
从代理工具（`set_goals`、`add_intent`）自动恢复拒绝超时、解决和
预算耗尽的任务；操作员从控制台恢复或在不运行时聊天仍然有效
预算已用完。
聊天、目标分解和附带问题存储在同一任务上，不计入在内。
每个工作人员的平均值未恢复（使用行没有运行边界），因此估计开始
从默认值开始，直到工作人员完成此过程。

**世界模型边车（默认关闭）**：`ARTEX_JEPA_MODE` (`off | shadow | active`) 让
面板要求可选的 `artex-jepa` sidecar 对任务的记录代理捕获的流量进行评分，
来自无秘密的结构描述。它永远不会扩大范围或禁止请求，而且速度缓慢或缓慢
死 sidecar 永远不会阻塞任务。模型未经训练就开始：记录转换
`ARTEX_JEPA_RECORD=true` 并首先对其进行训练，或下载已发布的检查点。开始它
`docker-compose.jepa.yml` 覆盖层（或 Helm 中的 `jepa.enabled`）；参见[docs/jepa.md](docs/jepa.md)。

**常用标志**：`./start.sh -addr :8787 -proxy :8788`（`-addr` frontend/API、`-proxy` 流量
录制代理）。

### 外部 PostgreSQL

ARTEX 已经支持外部 PostgreSQL 16+ 实例 - 中的 `postgres` 服务
`docker-compose.yml` 只是捆绑的默认值。因为数据库是启动配置并且
系统的单一事实来源，UI 中没有运行时数据库切换器：更改
环境变量并重新启动服务器以指向另一个实例。

使用完整连接字符串或各个部分配置连接：

- **`ARTEX_PG_DSN`**：完整的 PostgreSQL 连接 URL（例如
  `postgres://artex:pass@db.example.internal:5432/artex?sslmode=require`）。设置后，需要
  优先于 `ARTEX_PG_*` 变量，您负责对任何变量进行百分比编码
  URL-用户名或密码中的特殊字符。
- **`ARTEX_PG_*` 部分**（当密码包含 `/`、`?`、`%`、`@`、`:` 或空格时建议使用 —
  ARTEX 对用户和密码进行百分比编码并从环境中删除 `ARTEX_PG_PASSWORD`
  启动时）：
  - `ARTEX_PG_HOST` — PostgreSQL 主机
  - `ARTEX_PG_PORT` — PostgreSQL 端口（默认 `5432`）
  - `ARTEX_PG_USER` — 数据库用户
  - `ARTEX_PG_PASSWORD` — 数据库密码（原始密码，不是 URL 编码的）
  - `ARTEX_PG_DBNAME` — 数据库名称
  - `ARTEX_PG_SSLMODE` — TLS 模式（`disable`、`require`、`verify-ca`、`verify-full`）

#### 不使用捆绑的 `postgres` 服务进行 Compose

要使用 Docker Compose 对外部 PostgreSQL 服务器运行 ARTEX，请删除 `postgres`
服务、`depends_on` 块以及来自 `docker-compose.yml` 的 `pgdata` 卷以及点
`artex` 在您的数据库中：

```yaml
services:
  artex:
    image: ghcr.io/baarai/artex:latest
    security_opt:
      - "no-new-privileges:true"
    environment:
      # Option A: individual parts (recommended; percent-encodes special characters)
      ARTEX_PG_HOST: ${ARTEX_PG_HOST:?Set ARTEX_PG_HOST in .env}
      ARTEX_PG_PORT: ${ARTEX_PG_PORT:-5432}
      ARTEX_PG_USER: ${ARTEX_PG_USER:-artex}
      ARTEX_PG_PASSWORD: ${ARTEX_PG_PASSWORD:?Set ARTEX_PG_PASSWORD in .env}
      ARTEX_PG_DBNAME: ${ARTEX_PG_DBNAME:-artex}
      ARTEX_PG_SSLMODE: ${ARTEX_PG_SSLMODE:-require}
      # Option B: full DSN (overrides ARTEX_PG_* when set)
      # ARTEX_PG_DSN: ${ARTEX_PG_DSN}
      ARTEX_JWT_KEY_DIR: /app/keys
    ports:
      - "${ARTEX_BIND_ADDR:-127.0.0.1}:8787:8787"
      - "127.0.0.1:8788:8788"
    volumes:
      - ./data:/app/data
      - ./keys:/app/keys
    restart: unless-stopped
```

#### 本地磁盘使用情况 (`data/`)

将 PostgreSQL 移动到外部主机**不会**将运行时 `data/` 目录移出本地
磁盘。 `data/` 仍存储溢出的 HTTP/TCP 流量 blob (`data/traffic/_blobs`)、LLM
笔录、任务工作文件和本地任务档案，繁重的工作量仍然可以填满
如果 `data/` 位于小卷上，则主机磁盘。将 `data/` 安装在适当大小的卷上，并考虑
将 `ARTEX_ARCHIVE_STORAGE=s3`（请参阅[任务存档存储](docs/task-archive-storage.md)）设置为
将冷任务档案卸载到对象存储。

### 反向代理部署（HTTPS /仅暴露443）

前端、API 和 SSE 流共享端口 8787（二进制文件通过以下方式侦听 `127.0.0.1:8787`）：
默认； Docker 容器发布在 `127.0.0.1` 上），并且活动流是同源的
默认，因此**不需要 `NEXT_PUBLIC_SSE_BASE`**：公开 443 并将 8787 保留在内部。

SSE 通过持续推送保持长期连接，因此代理**必须禁用缓冲**；
否则浏览器会连接但永远不会接收事件。

首先重定向普通 HTTP，因此添加书签的 `http://` URL 永远不会以未加密的方式到达应用程序：

```nginx
server {
    listen 80;
    server_name your.domain.com;
    return 301 https://$host$request_uri;
}
```

然后是TLS服务器：

```nginx
server {
    listen 443 ssl;
    server_name your.domain.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        # 512 MiB combined file limit plus 1 MiB of multipart metadata.
        client_max_body_size 513m;
        proxy_request_buffering off;

        proxy_pass http://127.0.0.1:8787;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # SSE essentials: buffering off, long timeouts, HTTP/1.1
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

**代理后面的登录速率限制**：每个客户端 IP 每分钟允许 10 次登录尝试。后面一个
proxy 每个请求都来自代理地址，因此无需进一步设置，所有用户共享一个
预算和失败 10 次登录的攻击者会阻止所有人（包括管理员）长达 15 分钟。
保留 `X-Forwarded-For` 行并设置 `ARTEX_TRUSTED_PROXIES`（逗号分隔的 CIDR，空为
默认）到地址 ARTEX 看到代理连接来自：

- **nginx 和 ARTEX 都在主机上**（二进制，`./start.sh`）：对等方是 `127.0.0.1`；开始 ARTEX
  与 `ARTEX_TRUSTED_PROXIES=127.0.0.1/32`。
- **主机上的 nginx，Docker 中的 ARTEX** (`docker-compose.yml`)：连接到达
  来自 Docker 桥接网关（`172.x` 地址）的容器，而不是来自 `127.0.0.1` 的容器。找到它与
  `docker network inspect artex_default --format '{{(index .IPAM.Config 0).Gateway}}'`（网络
  为 `<project directory>_default`)，将 `ARTEX_TRUSTED_PROXIES=<gateway>/32` 放入 `.env`，则
  `docker compose up -d`.

对于该列表中的对等点，ARTEX 从右侧读取 `X-Forwarded-For` 并获取第一个地址
这不是受信任的代理；来自任何其他对等点的标头将被忽略。仅信任您运行的代理：
受信任的对等方可以声明任何客户端地址。

**安全标头**：每个响应都携带 `X-Content-Type-Options: nosniff`，同源
推荐人策略和 `frame-ancestors 'self'` CSP；控制台文档还得到一个
`Permissions-Policy` 和 COOP/CORP. `Strict-Transport-Security` 仅在请求时发送
已知为 HTTPS：直接通过 TLS，或通过来自可信代理的 `X-Forwarded-Proto: https`。的
上面的相同列表启用了它，因此前面有 nginx，443 服务器在您设置后会回答 HSTS
`ARTEX_TRUSTED_PROXIES`.

> 仅当 SSE 需要与页面不同的来源（例如专用子域）时，才应设置
> `NEXT_PUBLIC_SSE_BASE` **在构建时**（在 `next build` 期间将其烘焙到静态包中；
> 在容器运行时设置它没有效果）。

---

## 运营

### 解决空工具调用问题

在任务的会话记录中，展开受影响的工具调用并比较 **Command** 和
**输出**。 `UNTRUSTED_OUTPUT` 标记标识工具输出周围的边界。他们是
预期的，并且在故障排除时应保持启用状态。

- **命令显示 `{}`。** 记录的工具输入是空的 JSON 对象。对于一个工具来说
  需要一个命令，这意味着它的命令参数丢失。检查哪个型号和版本
  产生了呼叫。
- **命令显示 `(empty)` 或 `(failed to load)`。** 记录没有可显示的输入详细信息
  或者无法获取它。如果会话记录包含命令，请将该差异包含在
  报告。
- **输出显示`[]`。**这是记录的结果主体。检查行的成功或失败
  在得出有关发生的情况的结论之前，先将指标及其输入分开。

对于重复出现的问题，请共享 ARTEX 版本或提交、模型和版本以及经过清理的
受影响的输入和结果的摘录。删除凭据、目标数据和其他敏感信息
分享之前的内容。

### 审查已发布的漏洞通报

请参阅 [审查已发布的漏洞通报](docs/operator-advisory-review.md) 了解
CVE 和 GHSA 审核工作流程。

### 备份

`scripts/backup.sh` 转储 Postgres 数据库（以及可选的数据目录）
带时间戳的输出和旋转：

```bash
scripts/backup.sh --with-data          # db dump + host data/ archive, keep 14
scripts/backup.sh --keep 7             # db only, keep 7
```

> **使用 `docker-compose.desktop.yml`（命名卷）：** `--with-data` 归档主机 `./data`
> 目录，而不是 Docker 管理的 `data` 卷。直接通过备份指定卷
> `docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp artex:/app/data ./data`
> （使用 `-f docker-compose.ghcr.yml -f docker-compose.desktop.yml` 表示 GHCR），或使用
> `docker run --rm -v <project>_data:/from:ro -v "$PWD/backups":/to alpine tar -czf /to/artex-data.tar.gz -C /from .`
> （其中 `<project>_data` 是 Compose 项目的 `data` 卷 — 使用以下命令检查卷名称
> `docker compose -f docker-compose.yml -f docker-compose.desktop.yml config --volumes` 和
> `docker volume ls`;以同样的方式备份项目的 `keys` 卷）。

在 `postgres` 服务运行且目标数据库为空的情况下，恢复转储：

```bash
gunzip -c backups/artex-db-<timestamp>.sql.gz | docker compose exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

存储的机密（LLM API 密钥、代理和网关自定义标头、MCP env、任务凭证、通知通道配置、
聊天机器人令牌，
Brave/Tavily 搜索键、网络搜索和全局代理、自定义工具的执行规范、
捕获代理重写规则）是
使用 `keys/secret.key` 中的密钥在数据库中加密（首次启动时生成，模式 0600，
在 `jwt.key` 旁边）。 **没有该密钥的数据库备份无法恢复这些秘密**：备份
`keys/` 与转储分开。没有永久性磁盘集的部署
`ARTEX_SECRET_KEY`（32 字节，base64 或十六进制，例如 `openssl rand -base64 32`）。 ARTEX 拒绝启动
当数据库保存加密的秘密并且没有可用的密钥时。

每日 cron 示例（03:20，操作员 crontab）：

```
20 3 * * * cd /path/to/ARTEX && scripts/backup.sh --with-data >> backups/backup.log 2>&1
```

### 更新升级

> 升级会交换程序且不会触及数据：Postgres 卷 `pgdata`、`./data`
> （流量索引，任务文件，成绩单），`./keys`（`jwt.key`，`secret.key`）和`./skills`是
> 保存下来。 **不需要手动数据库步骤**：每次启动时 ARTEX 都会应用其嵌入的
> `schema.sql` 基线，然后是来自 `db/migrations/` 的任何待定编号迁移，按顺序，每个
> 在自己的交易中。重新启动新的二进制文件就是升级。备份 `./data`、`keys/` 和
> 升级前的数据库。

> **在 [Docker 桌面覆盖](#windows-和-macos-上的-docker-桌面) (Windows/macOS)**、`data`、
> `keys` 和 `skills` 是命名卷而不是主机目录。 `data` 和 `keys` 交叉
> 以相同的方式升级，但 `skills` 卷仅在第一次时才从映像中播种
> 创建后，新映像的更新内置技能不会达到现有容量。之后
> 升级，或者从本地检出目录使用：`docker compose -f docker-compose.yml -f
> docker-compose.desktop.yml cp ./skills/. artex:/app/skills` 刷新；或者 — 对于没有检出目录的 GHCR
> checkout — 首先停止堆栈（`docker compose -f docker-compose.ghcr.yml -f
> docker-compose.desktop.yml down`, or `-f docker-compose.yml` 对于本地构建）在删除之前
> 卷（`docker volume rm <project>_skills`，通过 `docker compose ... config --volumes` / `docker volume ls` 检查项目的卷名称），以便下次开始从新的内置技能重新播种
> 图像（或者，绑定挂载自定义技能的主机目录）。

**更新横幅（选择加入，默认关闭）**：使用 `ARTEX_UPDATE_CHECK=1` 启动 ARTEX 来询问
公共 GitHub 发布最新标签的 API，最多每 24 小时发布一次（缓存在内存中；a
失败的检查不会在该窗口内重试）。当版本较新时，Web UI 会显示
链接到版本的可忽略条带。该请求仅发送 `User-Agent: artex-update-check`。
取消设置后，ARTEX 不会发出更新请求并且不显示横幅。

#### 从 2026 年 10 月 23 日之前制作的克隆升级

那天重写了存储库历史记录，从提交中删除了个人电子邮件地址
元数据。在此之前创建的克隆无法快进，并且 `./update.sh` 现在停止而不是
默默地重建过时的代码。恢复一次，然后正常升级：

```bash
git stash                 # only if you have local changes
git fetch origin
git reset --hard origin/main
git stash pop             # only if you stashed
```

您的数据不受影响：`./data`、`pgdata` 卷和 `./skills` 不属于 git 历史记录。

#### 选项一：一键更新脚本

```bash
cd ARTEX
./update.sh
```

该脚本可选 `git pull`s，然后提供**① Docker 更新**（重建面板、运行器和
沙箱镜像，然后重新创建 `artex` 和 `artex-runner`）或 **② 本地构建更新**（重新构建
前端静态资源，然后重新编译`./artex`；重新启动进程使其生效）。

#### 选项 2：Docker（Compose 或 GHCR 映像）

```bash
cd ARTEX
git pull
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d artex artex-runner
docker image prune -f            # optional
```

`--profile build-only` 构建使每个任务的沙箱图像与结帐保持同步，
与 `./update.sh` 相同；如果没有它，拉动就会改变 `Dockerfile.worker` 或
`Dockerfile.egress-proxy` 会将运行堆栈保留在旧映像 (#900) 上。

如果直接运行预构建的 `ghcr.io/baarai/artex` 容器，请拉取新标签（`docker pull
ghcr.io/baarai/artex:latest` or a pinned `:v<version>`) 并使用相同的内容重新创建容器
`/app/data` 和 `/app/keys` 安装。如果您运行预构建的 Compose 堆栈，则更新为：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

#### 选项 3：预构建的二进制文件

下载新的zip，停止旧进程，覆盖`artex`和`skills/`（保留`config.json`和
`data/`)，然后重新启动：

```bash
cp -r <extracted dir>/skills ./ && cp <extracted dir>/artex ./
./start.sh
```

#### 选项 4：从源代码构建

```bash
git pull
cd web && npm ci && npm run build:static && cd ..
cp -r web/out server/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
# restart ./start.sh
```

---

## 发展

```bash
./dev.sh    # backend(:8787) + traffic proxy(:8788) + frontend next dev(:5173) → http://localhost:5173
```

- 后端：`go run ./cmd/artex`（没有`-tags embedui`，前端未嵌入）
- 前端：`cd web && npm run dev`（`/api` 反向代理到后端，具有热重载）
- 测试：`go test ./...`
- 在本地重现快速 CI 检查：`./scripts/verify.sh`（为 `-race` 和静态 Web 构建添加 `--full`；为 `govulncheck` 添加 `--security`）
- 安全扫描：安装 `govulncheck` 并运行 `./scripts/verify.sh --security`（CI 在每个推送和拉取请求上运行此操作）
- 模拟预览（无后端）：`cd web && NEXT_PUBLIC_MOCK=1 npm run dev`

---

## 建筑

ARTEX 是一个 **LLM 多代理驱动的自主渗透测试系统**：Go 整体式
后端（嵌入了 Next.js UI）+ PostgreSQL。代理能力来自于
[`norma`](https://github.com/Autumn-27/norma) SDK (`agentcore` / `tool` / `permission` / `harness` /
`memory` / `transcript`)。其核心是**双图架构**，加上两个自治
机制：**工作者之间的流程级信息交换**和**规划者的多轮
共享待办事项列表**。

```mermaid
flowchart TB
  subgraph FE["Frontend Next.js (go:embed embedded single binary)"]
    UI["Dashboard · Tasks · Assets · Coverage graph · Traffic · Workspace · System settings"]
  end
  subgraph SRV["server (Go net/http)"]
    API["REST /api/*  JWT auth  SSE"]
    ENG["engine scheduling loop"]
    MGR["Manager  task/engine/store lifecycle"]
  end
  subgraph AG["agent (norma SDK)"]
    GO["goals  goal decomposition + scope extraction"]
    PL["planner  the planner (sole intent generator)"]
    WK["worker  executor ×N"]
    MA["mainagent  human-in-the-loop"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["Asset graph  assets / companies / task_scope"]
    EGRAPH["Exploration graph  exploration_nodes / anchors / activity"]
  end
  subgraph SUB["Supporting subsystems"]
    PROXY["Traffic recording proxy  MITM + CA tracing"]
    GUARD["guard / intercept  tool approval gate"]
    ENR["enrich  DNS / HTTP async enrichment"]
    EXT["MCP · skills · memory · report"]
  end

  UI -->|HTTP| API
  API --> MGR --> ENG
  ENG --> PL
  ENG --> WK
  API --> MA
  API --> GO
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  WK -->|"Bash / HTTP fully traced"| PROXY
  WK --> GUARD
  WK --> ENR
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```

|层 |责任|
| --- | --- |
| **前端** |通过 `go:embed` 嵌入 Next.js 静态导出；任务、资产、探索和覆盖图、流量、人机交互聊天 |
| **服务器** | `net/http` 路由、JWT 身份验证、SSE； `Manager` 拥有任务、引擎和数据库存储 |
| **发动机** |每个任务有一个 `plannerLoop` + N 个工作协程；意图声称，timeout/pause/drain |
| **代理** |目标/计划者/工作者/主要代理； `ToolSet` 将双图公开为 LLM 工具 |
| **数据库** | PostgreSQL 持久化（pgx）；启动时应用的嵌入式架构和编号迁移
| **支持** |记录 MITM 代理、审批门禁、异步丰富、MCP/skills/memory/report |

对于代码级映射（执行流程、信任边界、决策），请参阅
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md);用于启动、配置优先级、
备份和密钥轮换请参阅 [docs/OPS.md](docs/OPS.md)。

---

## 安全性

请通过 GitHub 安全公告私下报告漏洞；看到
[SECURITY.md](SECURITY.md).

操作安全属性：

- **静态秘密**：LLM keys/proxies/gateway 标头、MCP 环境、任务凭证、通知配置、
  聊天机器人令牌，
  搜索键、代理、自定义工具执行规范、捕获代理重写规则和流量
  证据快照已加密
  与 AES-256-GCM 使用 `keys/secret.key` （或 `ARTEX_SECRET_KEY`）。 ARTEX 拒绝启动
  存在加密数据并且没有可用的密钥。
- **首次运行声明**：`/setup` 需要在启动时打印一次性令牌； UI 绑定到
  默认为 `127.0.0.1`。
- **登录保护**：每个客户端 IP 每分钟 10 次尝试，其中 `ARTEX_TRUSTED_PROXIES`
  反向代理背后的正确客户端归属。
- **不受信任的工具输出**：默认情况下作为每个代理的数据（提示注入边界）。
- **发布完整性**：SHA-256 总和、CycloneDX SBOM 和 GitHub 为以下内容构建出处证明
  释放档案。

---

## 关于这个项目

该存储库是 ARTEX 社区积极维护的延续，最初由 [Autumn-27](https://github.com/Autumn-27) 开发。它与原始版本不同，具有自己的功能和修复，在相同的 AGPL-3.0 许可证下在 [CHANGELOG.md](CHANGELOG.md) 中进行跟踪。原始存储库不再公开，因此链接指向作者个人资料。

---

## 参考文献和现有技术

- [凯恩](https://github.com/oritera/Cairn)
- 批准详细信息 UI 灵感来自 [AegisHook](https://github.com/RuoJi6/AegisHook)

---

## 许可和免责声明

### 开源许可证

该项目根据 **GNU Affero 通用公共许可证 v3.0 (AGPL-3.0)** 获得许可；看到
[LICENSE](LICENSE) 文件以获取完整条款。

任何人都可以使用、修改和分发该项目，但**衍生作品也必须开源
在 AGPL-3.0** 下；特别是，**如果您修改此项目并将其提供给用户
网络（例如作为在线服务），必须制作相应的完整源代码
可供这些用户使用**。

> **重要**：开源许可证不限制软件的使用方式。用途
> 下面的限制和免责声明是维护者的附加条款。

**ARTEX 是一种进攻性安全工具。仅将其用于您拥有或您拥有的系统
明确授权进行测试（您自己的实验室、您组织的资产或错误赏金/
漏洞披露计划的目标在其公布的范围和参与规则内）。
任何未经授权的使用均违反这些条款。**

### 允许使用

- 阅读、学习和研究该项目的源代码；
- 针对您拥有的系统或在隔离的实验室环境中运行它；
- 针对已发布的授权错误赏金/漏洞披露目标运行它
  参与范围和规则；
- 学术研究和代码审查。

### 禁止行为

- 扫描、探测、利用或攻击任何网站、在线服务或网络系统
  未经其所有者明确授权；
- 在计划发布的范围之外进行测试，或违反其参与规则；
- 非法入侵、数据盗窃、勒索、拒绝服务或任何破坏性或犯罪行为
  活动；
- 任何违反您所在国家或地区法律法规的使用。

### 合规责任

用户必须遵守所在国家或地区有关网络安全的所有法律法规，
数据保护和计算机犯罪。 **因使用而产生的一切法律责任和后果
该工具由用户承担。**

### 免责声明

该项目“按原样”提供，没有任何明示或暗示的保证。作者和
贡献者不对任何直接或间接损失、数据丢失、系统损坏或法律责任负责
因使用本工具（无论使用正确与否）而引起的争议。 **下载、安装或
使用本项目即表示您已阅读、理解并同意以上所有条款。**

## 容器沙箱（默认为 `ARTEX_SANDBOX=required`）

> **重大更改：** `ARTEX_SANDBOX` 默认为 `required`。代理命令
> （`Bash`、shell、自定义 command/script 工具）在一次性每个任务中执行
> `artex-worker` 容器通过 `artex-runner` 而不是在面板容器上。
> 如果`artex-runner`不可用，则ARTEX拒绝启动任务并暂停
> 运行没有本地回退的任务。明确选择退出本地
> 开发，设置 `ARTEX_SANDBOX=off` （记录响亮的启动横幅并写入
> `sandbox=off` 进入每个任务的事件日志）。

运行程序、工作程序和代理服务是 `docker-compose.yml` 的一部分，
GHCR 撰写文件。 `install.sh` 和 `update.sh` 生成 `ARTEX_RUNNER_TOKEN` 和
构建三个图像：

```bash
./install.sh          # first install
./update.sh           # existing checkout
```

手动，从源结账：

```bash
# Set ARTEX_RUNNER_TOKEN in .env once: paste after ARTEX_RUNNER_TOKEN= what the
# next command prints. Compose runs no command it finds in .env.
openssl rand -hex 32
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
```

`.env` 行（例如 `ARTEX_RUNNER_TOKEN=$(openssl rand -hex 32)`）将使这些
令牌的字符非常多，每次安装时都相同。面板和
`artex-runner` 拒绝以包含 `$(` 或 `${` 的令牌开头。

从发布的图片来看：

```bash
# ARTEX_RUNNER_TOKEN must be set in .env.
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

`docker-compose.sandbox.yml` 仍然作为现有的兼容性覆盖
命令；不再需要它。

请参阅 [`docs/SANDBOX.md`](docs/SANDBOX.md) 了解运行器 API，每个任务内部
网络、HTTP/SOCKS5 出口白名单代理和安全边界。
