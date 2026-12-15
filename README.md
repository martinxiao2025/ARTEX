<div align="center">

<img src="web/public/logo.svg" width="84" alt="ARTEX logo" />

# ARTEX

**自主渗透测试，每一项结论都有据可查。**


自托管的多智能体攻击性安全平台。规划器（planner）负责探索，执行器（worker）运行真实工具，
每一个发现都与证明它的资产和 HTTP 流量绑定在一起。

[![Release](https://badgen.net/github/release/martinxiao2025/ARTEX?label=release&color=6b34db)](https://github.com/martinxiao2025/ARTEX/releases)
[![License](https://img.shields.io/github/license/martinxiao2025/ARTEX?color=6b34db)](LICENSE)
[![X](web/public/x-badge.svg)](https://x.com/racem_m3lm)
[![Go](https://img.shields.io/github/go-mod/go-version/martinxiao2025/ARTEX?color=6b34db)](go.mod)
[![Discord](https://img.shields.io/badge/Discord-join%20the%20server-5865F2?logo=discord&logoColor=white)](https://discord.gg/VKyvMTcgXh)

[快速开始](#quick-start) · [安装指南](INSTALL.md) · [界面截图](#screenshots) · [工作原理](#how-it-works) · [安装](#installation) · [配置](#configuration) · [安全](SECURITY.md)

[![Join us on Discord](https://img.shields.io/badge/JOIN%20US%20ON-DISCORD-5865F2?style=for-the-badge&logo=discord&logoColor=white)](https://discord.gg/VKyvMTcgXh) [![Follow me on X](web/public/x-badge-big.svg)](https://x.com/racem_m3lm)

</div>

---

ARTEX 是一个自托管、由 LLM 驱动的渗透测试平台。它不是套在扫描器外面的聊天外壳：
规划器把一个目标拆解成若干意图（intent），执行器用真实工具把它们跑完，结果写回**两张互相关联的图**：
一张记录你对目标已知了什么，另一张记录测试进行到哪一步。每个发现都可以附带证明它的
请求与响应原文，每一个自主动作都要经过范围规则、审批闸门和预算的约束。

- **它做的是探索，不是闲聊。** 目标拆解、意图派发、执行器执行、结果回写构成一个闭环，
  持续向前推进，直到目标被证明。
- **两张图，一条审计链。** 共享的资产图回答*存在什么*；每任务的探索图回答*尝试过什么、
  产出了什么、为什么这么做*。两者由锚点（anchor）连接。
- **带证据的发现。** 录制型 MITM 代理与浏览器扩展捕获真实流量；
  发现、证据引文和复测都绑定到精确的请求/响应。
- **自主但有刹车。** 人在回路审批、argv 前缀规则、范围/拒绝闸门、
  token 与轮次预算、目标噪声调节器，以及对工具输出做提示注入隔离框定。
- **自托管、模型无关。** 一个内嵌 Next.js 界面的 Go 二进制、PostgreSQL，
  可接你自己的 Anthropic/OpenAI 兼容端点，或本地 Ollama。

---

> **第一次安装 ARTEX？** [INSTALL.md](INSTALL.md) 里有三条命令的 Docker 部署方式、
> 用 setup token 完成首次登录，以及最常见安装错误的修复方法。

<a id="quick-start"></a>
## 快速开始

```bash
git clone https://github.com/martinxiao2025/ARTEX.git
cd ARTEX
cp .env.example .env            # 设置 POSTGRES_PASSWORD、ARTEX_RUNNER_TOKEN（可选再配一个 LLM 密钥）
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d            # 启动 PostgreSQL、面板和 runner
```

`artex-worker` 与 `artex-egress-proxy` 是仅构建（build-only）服务：runner 会按任务从 Docker
套接字即时实例化它们，而单纯执行 `docker compose up -d --build` 并不会构建它们，
因此全新安装后的第一个任务会以 `No such image: artex-egress-proxy:local` 失败（#900）。

打开 **http://localhost:8787**。首次访问时 `/setup` 会要求输入启动时打印的一次性 setup token：

```bash
docker compose logs artex | grep "Setup token"
```

> **在 Windows 或 macOS 的 Docker Desktop 上**，需要叠加 Desktop overlay 才能保住智能体隔离：
> 先执行上面两条构建命令，再用
> `docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d` 启动。不叠加的话，
> `artex` 容器会在隔离自检上反复崩溃重启。参见
> [Windows 与 macOS 上的 Docker Desktop](#docker-desktop-on-windows-and-macos)。

> 多架构发布镜像（`linux/amd64`、`linux/arm64`）发布在 GitHub Container
> Registry 的 `ghcr.io/baarai/artex`；`0.7.1` 及之后的版本可匿名拉取。拉取预构建镜像以及其他
> 所有安装方式（脚本、二进制、源码、发布压缩包）见[安装](#installation)。

---

## 多供应商执行器

在 **System → LLM** 中配置你要使用的配置档（profile）。在 **System → Settings** 中，
把并发执行器数量至少设为 **2**，然后开始任务（该数量只对之后启动的任务生效）。在
**System → Agents → Worker** 中，让模型保持“跟随任务”的设置；固定 Worker 模型会优先于轮换。

创建任务时，在 **LLM config chain** 中同时选中多个配置档，排好顺序，并开启
**Enable multi-LLM worker rotation**。对已有任务，打开它的 LLM 配置控件，改变开关或配置档顺序后保存。

轮换会按 A、B、A、B 的顺序依次把意图分配给执行器，与完成先后无关。不同的意图可以在不同供应商上
并发运行；每个意图保持自己选中的供应商，除非发生失败转移（failover）。规划器以及其他未绑定的角色
继续使用任务当前的配置档。关闭轮换即恢复按顺序的任务级失败转移。被排除的供应商会被跳过，
因此绑定在已耗尽配置档上的意图会回落到任务当前配置档，而不是反复重试它；
轮换会持续在整个列表上循环，不会围绕一个失效的供应商重新平衡。
保存配置链会重置它们的失败状态。变更不会打断正在进行中的调用。轮换游标在服务重启后会重新开始，
保存配置链也不会重置它；配置档顺序与开关则会被持久化。

任务创建接口和 `PUT /api/tasks/{id}/llm` 接口接受 `llm_rotate: true`，与有序的
`llm_profile_ids` 一起传入。更新时省略 `llm_rotate` 会保留原值。

<a id="screenshots"></a>
## 界面截图

| 任务 | 发现 |
| :---: | :---: |
| ![Tasks](docs/assets/screenshots/tasks.png) | ![Findings](docs/assets/screenshots/findings.png) |

| 任务执行：会话与工具调用 | 探索图 |
| :---: | :---: |
| ![Execution](docs/assets/screenshots/sessions.png) | ![Exploration graph](docs/assets/screenshots/graph.png) |

| 资产覆盖图 | 流量录制 |
| :---: | :---: |
| ![Asset coverage graph](docs/assets/screenshots/assets_test.png) | ![Traffic](docs/assets/screenshots/traffic.png) |

| 人在回路对话 | 拦截审批 |
| :---: | :---: |
| ![Chat](docs/assets/screenshots/chat.png) | ![Interception](docs/assets/screenshots/intercept.png) |

<details>
<summary>更多截图（资产、智能体、LLM、日志）</summary>

| 资产 | 智能体管理 |
| :---: | :---: |
| ![Assets](docs/assets/screenshots/assets.png) | ![Agent](docs/assets/screenshots/agents.png) |

| LLM 配置 | 后端日志 |
| :---: | :---: |
| ![LLM](docs/assets/screenshots/llm.png) | ![Logs](docs/assets/screenshots/logs.png) |

</details>

---

<a id="how-it-works"></a>
## 工作原理

### 双图架构：探索图 + 资产图

ARTEX 把*目标是什么*和*测试推进到哪一步*拆成两张独立的图，由锚点连接：

- **资产图（跨任务共享）。** `root_domain / subdomain / ip / service / app / endpoint` 的唯一事实来源，
  归公司所有。父子关系与去重键由程序计算；智能体只提交原始观测。
- **探索图（每任务）。** 任务的推理与进展：`goal / intent / fact / finding / hint` 节点，
  通过 `spawns / derived_from / yields / proves` 边连接成血统链。
- **锚点把两者连起来。** `exploration_anchors(node_id, asset_id)` 把意图、事实和发现
  绑定到具体资产：某个方向触及了哪些资产，哪些意图测试了给定资产。
  它同时驱动**资产测试覆盖率**与覆盖图。

```mermaid
flowchart LR
  subgraph EG["探索图（每任务 · 推进链）"]
    direction TB
    G["goal 目标"]
    I1["intent A 意图"]
    F1["fact 事实"]
    I2["intent B 意图"]
    FD["finding 发现（漏洞）"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["资产图（全局共享 · 唯一事实来源）"]
    direction TB
    RD["root_domain 根域名"]
    SD["subdomain 子域名"]
    SV["service 服务"]
    EP["endpoint 端点"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor 锚点 .-> SD
  F1 -. anchor 锚点 .-> SV
  I2 -. anchor 锚点 .-> EP
  FD -. anchor 锚点 .-> EP
```

**规划器**读取探索图、判断目标，只在存在未覆盖方向时派发意图；**执行器**认领一个意图、执行它，
把资产/事实/发现写回两张图，然后停止。

### 引擎主循环

引擎是事件驱动的：任何图变更都会唤醒规划器，执行器认领并执行意图，回写触发下一轮，
直到 `prove_goal` 结束任务。

```mermaid
sequenceDiagram
  autonumber
  participant EV as 图变更防抖
  participant P as 规划器
  participant FR as 前沿意图队列
  participant W as 执行器
  participant PX as 录制代理
  participant DB as 双图 + 活动记录

  EV-->>P: 唤醒
  P->>DB: 读取态势（graph_overview 预取 + 覆盖/范围）
  P->>FR: 派发 0..N 个意图（带 asset_ids）
  Note over P,FR: 大多数唤醒派发 0 个（没有新方向即视为完成）
  W->>FR: claimNext 认领一个意图
  W->>DB: 取出该意图 asset_ids 对应的原始资产
  W->>PX: 真实工具执行（Kali / Bash / HTTP）
  PX-->>W: 响应（完整留痕 + CA 校验）
  W->>DB: 回写 fact / asset / finding + 每步活动
  DB-->>EV: 图变更
  EV-->>P: 再次唤醒（闭环）
```

### 持久的攻击链，共享的执行器记忆

真实的攻击链是多步且有顺序的（找到注入点 → 拿到凭据 → 横向移动）。规划器维护一份
**按任务保留、跨唤醒存活的任务清单（todolist）**：一次记录整条链，之后只在前置条件被事实满足时
派发下一步。

执行器还可以**检索彼此的执行轨迹**（`search_all_worker_traces`、
`list_worker_traces`、`get_worker_trace`）。那些从未成为正式事实的观测（一条错误信息、
一段响应片段、一个隐藏参数）仍可被下一个执行器复用，而每个执行器依然被限制在它认领的意图之内。

---

## 特性

### 是证据，不是聊天记录

- **录制型 MITM 代理**（`:8788`），自带生成的 CA：每一次 Bash/HTTP 工具调用都会被留痕，
  请求/响应证据可以绑定到发现上。在沙箱模式下，执行器经代理的 HTTP(S) 流量同样会被录制：
  任务的出口代理先对照任务范围检查每个请求，再交给录制代理
  （[docs/SANDBOX.md](docs/sandbox/SANDBOX.md#traffic-capture-of-worker-commands)）。
- **浏览器扩展**（`integrations/browser-extension/`）用于需要登录的目标：登录一次（含验证码、邮箱 OTP、
  2FA），捕获会话，请求/响应进入同一个流量库。

  <details>
  <summary>使用流量捕获扩展</summary>

  - 从 `integrations/browser-extension/` 加载未打包扩展（Chrome/Edge：开发者模式 → 加载已解压的扩展程序）；
  - 在弹窗中填入 ARTEX 地址和 token，然后在正在浏览的标签页上点击 **Start capture**；
  - 正常使用站点；文本类请求/响应会批量发到 `POST /api/traffic/ingest`
    （需鉴权）。二进制响应体（图片、字体）会被跳过，正文截断于 256 KiB，
    单批最多 50 条；
  - 完成时点击 **Stop**。所有内容都留在你本地的流量库中。

  </details>
- **可选的共享浏览器与实时视图、人工接管**（Function → Browser）：默认关闭
  （每次智能体运行都会启动自己的私有无头浏览器）。用 `-shared-browser` 或
  `ARTEX_SHARED_BROWSER=true` 开启后，可以实时查看浏览器并干预验证码、邮箱/短信验证码、2FA
  或登录。不会施加反机器人隐身标志（不改写 `AutomationControlled` 或 `HeadlessChrome` 的 User-Agent）：
  一旦出现人工验证挑战，执行动作的工具会被拒绝，智能体通过 `ask_operator` 移交；点击 **Take over**，
  在视图中完成验证，再 **Hand back**，智能体就在同一个标签页继续（操作者锁或 `ask_operator`
  占用会在 `-shared-browser-lock-timeout` / `ARTEX_SHARED_BROWSER_LOCK_TIMEOUT` 到期后自动释放，
  默认 `15m`）。配置档按任务或对话会话隔离在 `<data>/browser-profiles/<scope>` 下，CDP 通过
  `--remote-debugging-pipe`（Unix）隔离，并置于一个按次运行 token 鉴权的服务端代理之后，
  使智能体的 `Bash` 无法直接驱动 Chromium；流量捕获只信任 ARTEX 录制 CA 的 SPKI pin，
  而不会关闭证书校验。残余风险：由于 Playwright MCP 与智能体 `Bash` 使用同一个执行器 UID 运行，
  Playwright MCP 的 `--cdp-endpoint` 参数中的按次运行 token 在运行期间可被同 UID 的智能体进程读取；
  运行结束时 token 立即吊销，Unix 上 Chromium 不绑定任何 TCP 端口，服务端 CDP 代理对每个 HTTP 请求
  和 WebSocket 消息都强制执行操作者占用与活动租约，因此人工接管无法被绕过。
  已知限制：在 Linux 上，共享浏览器与 Playwright MCP、`playwright-cli` 一样以 `--no-sandbox`
  运行 Chromium。镜像中没有 setuid 沙箱助手（setuid 位已被剥离，面板以 `no-new-privileges` 运行），
  而 Docker 默认的 seccomp 配置也不给执行器用户命名空间。因此渲染进程漏洞只能靠容器和执行器 uid
  隔离，而后者可以读取所有任务的会话记录与工作区：只打开你愿意暴露给这一层风险的页面，
  并让镜像跟上 Chromium 的安全版本。
- **经验证的发现**：发现带有 POE 等级、验证状态和备注；只有绑定了证明/响应以及逐字证据引文时，
  发现才是 `verified`。Gzip/deflate 正文会在引文校验前解码。发现表格支持批量更新状态，
  报告和导出会在状态旁展示每个发现的证明强度。
- **流量重放**：打开一条已捕获的交换，在流量详情中重放记录的请求（方法、URL、
  请求头与已存正文）；只加载了正文预览时重放保持禁用。
- **漏洞复测循环**：专用的 `retester` 智能体带着可选的固定版本/条件重跑一个发现，
  记录 `Still reproducible / Fixed / Cannot confirm`，并可自动把发现转为 `Fixed`。
  原始证据与报告会保留。
- **报告与导出**：发现、证据与任务归档，流量快照静态加密存储。

### 有管控，但不拖慢速度

- **拦截闸门**：每个工具调用都可以要求人工审批，规则支持 `string`、
  `regex` 或 **argv 前缀**。argv 规则是 1 到 8 个 token 的 JSON 数组（仅 Bash，例如
  `["git","push"]`）；它只匹配单条简单命令，且解析出的前缀必须与模式完全相等。
  管道、命令列表、重定向、前缀赋值、子 shell、后台任务、包装程序以及命令/参数替换都不匹配；
  标志位在构造上被忽略（`["git","push"]` 覆盖 `git push --force`，但 `git -C /repo push` 什么都不匹配）。
  每次审批都会记录由谁决定：`human`、`rule`、`model`、`system` 或 `turbo`。
- **范围与目标闸门**：范围条目定义覆盖分母；声明范围之外的资产不会被探索。目标闸门
  （任务关联了公司或资产规则时默认开启，否则关闭；可在创建时或任务概览中设置）可以拒绝
  未获批准的声明目标。它管的是工具调用声明的目标，而不是沙箱执行器的套接字——后者由沙箱出口清单决定。
  每次开关都会记入任务活动历史，包含操作者、客户端地址以及变更前后的设置。
- **Turbo 模式**：按任务的开关，默认关闭，在创建时或任务概览中设置。
  开启期间，该任务的审批请求（目标审批与拦截审批）会被自动接受，而不再等待操作者。
  每一项都走操作者点击所经过的同一套决策逻辑，并以 `decided_by: turbo` 记录；目标审批会像点击一样
  为任务固定地址，但不创建规则、也不产生豁免。Turbo 不是目标闸门开关：闸门保持开启，
  被阻断或拒绝规则拒绝的目标或调用依然被拒绝，沙箱出口、平台豁免和其他所有网络控制均不变。
  仍有两类请求会等待操作者：被拒绝规则匹配（或可能匹配）的命令审批（该询问代表拒绝规则，
  或优先级高于它），以及持久化变更的内置审批（自定义工具、MCP 服务、技能）。
  关闭 Turbo 会停止后续的自动决策；已记录的决策及其地址固定会保留，直到被撤销。
  每次开关都会像闸门开关一样记入任务活动历史。
- **预算**：`ARTEX_TASK_BUDGET_TOKENS` / `ARTEX_TASK_BUDGET_TURNS` 限制整个任务（规划器与
  执行器）；`ARTEX_INTENT_BUDGET_TOKENS` / `ARTEX_INTENT_BUDGET_TURNS` 限制单次执行器运行。
  接近上限时任务进入强制收尾；剩余预算不足以覆盖一个执行器时不会启动它。只有剩余预算同时覆盖
  规划器估算和下一个执行器时，才会开始正常的规划器轮次；超过任务预算加预留额度后，
  最终目标判定会被跳过，因此超预算任务无法再花钱。重启后 `llm_usage` 中已有的花费会被恢复。
  已经处于收尾预留额度内的任务只剩这部分预留，因此恢复后的运行会直接收尾，而不会启动新的执行器。
  单个执行器的成本估算在本进程内首个执行器完成前，从默认值（50,000 token 和
  10 轮）重新开始。
- **噪声调节器**：`ARTEX_NOISE_PROFILE=quiet|balanced|aggressive` 调节 ARTEX 发往目标
  的请求节奏（每主机速率、突发、并发上限、抖动、对 429/503 退避、短 GET 缓存）。
  设定档位后，智能体还会收到已安装扫描器的低频慢速（low-and-slow）参数提示。
- **不可信输出边界（默认开启）**：工具结果被 nonce 标记包裹，让模型把它们当作数据而非指令。
  用 `ARTEX_UNTRUSTED_BOUNDARY=0` 关闭。

### 资产与覆盖

- **覆盖台账与力导向覆盖图**：范围内的资产以已测/未测高亮，每个节点都关联意图、事实和发现。
- **公司级资产图**：跨任务共享，由程序去重，包含
  域名 → 子域名 → 服务 → 端点的包含关系。
- **ScopeSentry 同步**：按项目或任务从
  [ScopeSentry](https://github.com/Autumn-27/ScopeSentry) 实例拉取资产数据，按公司范围合并
  进资产图供智能体探索。

  <details>
  <summary>从 ScopeSentry 同步</summary>

  - 在 **Asset Sync** 页面填写 ScopeSentry 地址和 API key；
  - 按**项目**或**任务**选择目标与资产类型（域名 / 子域名 / IP /
    端口 / 站点 / 端点……）；
  - 导入：数据行按公司资产范围合并，成为资产图的一部分。

  </details>
- **任务分类、模板、关联与归档**，用于可重复执行的评估。

### 平台

- **带失败转移的 LLM 配置档**：Anthropic、OpenAI、OpenAI 兼容中转以及免密钥的 Ollama；
  每个任务可配多个配置档并自动失败转移。
- **Token 统计**：按任务、按会话的用量，缓存读写，以及每次调用的 LLM 记录视图。
- **MCP 服务、技能、记忆与工作区**：用远程工具和可复用的提示词/剧本素材扩展智能体。
- **可选的 Ghidra 静态分析**：一个自托管 sidecar 为智能体提供 `ghidra_*` 工具，
  用于反编译函数、提取字符串并评估原生二进制中的攻击面；见
  [`docs/integrations/ghidra.md`](docs/integrations/ghidra.md)。
- **Web 搜索**：智能体的搜索工具支持 Brave、Tavily 或需主动开启的 Keenable 后端，
  在 **System → Settings** 中配置，密钥静态加密；搜索也可以走自己的代理出口。
- **单二进制**：Next.js 界面通过 `go:embed` 内嵌；PostgreSQL 是唯一的外部依赖。

---

<a id="installation"></a>
## 安装

> 需要 **PostgreSQL**；探索功能需要 **LLM**（`ANTHROPIC_API_KEY` 或
> `OPENAI_API_KEY`，也可在界面中配置）。

### 方式一：一键安装脚本（推荐）

```bash
git clone https://github.com/martinxiao2025/ARTEX.git
cd ARTEX
./install.sh
```

脚本会检测或安装 Docker，然后提供两个选项：**① 全 Docker**（写入 `.env`，构建面板、runner 和沙箱镜像，
启动整套服务）或 **② 本地构建运行**（生成 `config.json`，构建内嵌二进制的可执行文件并启动）。

打开 **http://localhost:8787**；`/setup` 会要求输入启动时打印的一次性 setup token
（`docker compose logs artex | grep "Setup token"`）。

界面默认监听 `127.0.0.1`。若要从其他机器访问（或 ARTEX 跑在 WSL 里需要从 Windows 访问），
在 `.env` 中设置 `ARTEX_BIND_ADDR=0.0.0.0`（首轮认领仍由 setup token 保护），
或保持回环地址，使用反向代理或 SSH 隧道。

### 方式二：Docker（从检出构建或使用预构建 GHCR 镜像）

用 Docker Compose 从检出构建：

```bash
git clone https://github.com/martinxiao2025/ARTEX.git
cd ARTEX
cp .env.example .env            # 设置 POSTGRES_PASSWORD，可选设置 ANTHROPIC_API_KEY
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
# → http://localhost:8787
```

两条构建命令都需要：`artex-worker` 和 `artex-egress-proxy` 是仅供构建的服务，由 runner 按任务
实例化，而单纯的 `docker compose up -d --build` 会跳过它们
（随后第一个任务会因 `No such image: artex-egress-proxy:local` 失败，#900）。

从检出构建需要 Docker 的 **buildx** 插件（BuildKit）。Docker Desktop 和
get.docker.com 自带它；发行版软件包和 Homebrew 的 docker CLI（Colima）可能没有。如果
`docker buildx version` 报错，请安装 `docker-buildx-plugin` 或 `docker-buildx`，macOS 上可执行
`brew install docker-buildx`。缺少它时构建会在第一阶段停止并报
`failed to parse platform`。

发布流程会在每个 `v*` 标签上把多架构镜像（`linux/amd64`、`linux/arm64`）发布到 GitHub
Container Registry，标签为 `:latest`、`:v<version>` 和 `:<version>`。
`0.7.1` 已发布，下面的 `docker pull` 无需 GHCR 凭据即可工作；发布流程会校验每个已发布镜像
都能匿名拉取，否则任务失败。

独立容器需要一个可从容器访问的现有 PostgreSQL 数据库。
设置下面的 `ARTEX_PG_*` 变量。示例用 Docker Desktop 的
`host.docker.internal` 访问宿主机上的 PostgreSQL。在原生 Linux Docker Engine 上，若数据库在宿主机，
请给 `docker run` 加上 `--add-host=host.docker.internal:host-gateway`，或使用
数据库服务器可访问的主机名。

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
# → http://localhost:8787  （docker logs artex | grep "Setup token"）
```

在 `docker-compose.yml` 和 `docker-compose.ghcr.yml` 中，`POSTGRES_PASSWORD` 作为独立变量
传给 ARTEX。服务端会把百分号编码后写入连接 URL，因此密码可以包含
`/`、`?`、`%`、`@`、`:` 或空格。在 `.env` 中，含 `#` 的值要加引号，字面量 `$` 写成 `$$`。
`ARTEX_PG_*` 变量按原始值接收密码；在 shell 中请加引号。

镜像包含扫描器工具链（`nmap`、`nuclei`、`httpx`、`katana`、`ffuf`、`dalfox`、
`sqlmap`、`ripgrep`、`curl`、`npm` 等），内置 nuclei 模板
（`$NUCLEI_TEMPLATES_DIR=/opt/nuclei-templates`），捆绑 ffuf 字典
（`$WORDLISTS_DIR=/opt/wordlists`：`common.txt`、`api.txt`、`subdomains.txt`、
`params.txt` —— 见 `wordlists/README.md`；更大的上游字典集见
`wordlists/fetch-seclists.sh`）以及内置的 `/app/skills`。下面的 GHCR Compose 文件
持久化 `./keys` 与 `./data`；它不挂载宿主机的 `skills/` 目录，因此使用镜像内置技能。

<a id="compose-stack-from-the-prebuilt-image"></a>

#### 从预构建镜像运行 Compose 栈

`docker-compose.ghcr.yml` 用发布镜像运行同一套 ARTEX + PostgreSQL，无需从检出构建。
除非被 `ARTEX_IMAGE_TAG` 覆盖，否则它固定使用 `0.7.1`。先下载该文件和
`.env.example`：

```bash
curl -fsSLO https://raw.githubusercontent.com/martinxiao2025/ARTEX/main/docker-compose.ghcr.yml
curl -fsSLO https://raw.githubusercontent.com/martinxiao2025/ARTEX/main/.env.example
cp .env.example .env            # 设置 POSTGRES_PASSWORD、ARTEX_RUNNER_TOKEN（openssl rand -hex 32）
docker compose -f docker-compose.ghcr.yml --profile build-only pull
# --profile build-only 也会拉取 artex-worker 和 artex-egress-proxy。runner
# 会按任务启动它们；缺少它们时栈看起来健康，但第一个任务会失败。
docker compose -f docker-compose.ghcr.yml up -d
# → http://localhost:8787  （docker compose -f docker-compose.ghcr.yml logs artex | grep "Setup token"）
```

不依赖 git 检出更新整套服务：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
# --profile build-only 也会更新 artex-worker 和 artex-egress-proxy，runner
# 会按任务启动它们；单纯 pull 会留下旧的沙箱镜像。
docker compose -f docker-compose.ghcr.yml up -d
```

`ARTEX_IMAGE_TAG` 在 `docker-compose.ghcr.yml` 中默认为 `0.7.1`；可设为更新的标签（例如
`ARTEX_IMAGE_TAG=v0.7.2`）以显式固定，或设为 `latest` 跟随最新版。要使用自定义技能，
把它们复制到宿主机目录，并在 `artex` 的 volumes 中加入 `- ./skills:/app/skills`，
即可覆盖内置的 `/app/skills`。

<a id="docker-desktop-on-windows-and-macos"></a>
#### Windows 与 macOS 上的 Docker Desktop

Docker Desktop 在 Linux 虚拟机中运行容器，并把项目的 `./data`、`./keys` 和
`./skills` 宿主目录以绑定挂载方式提供给容器，服务端无法收紧其权限。智能体隔离自检
（fail-closed 的权限降级）随后会拒绝启动，`artex` 容器在启动时反复崩溃并报
`self-test failed ... Bash can create files in /app/data`。启动时服务端以 root 运行，对上述路径执行
`chown`/`chmod`，使 uid-10001 的智能体执行器无法写入；在 Docker Desktop 上做不到：
Windows/WSL 会强制把绑定挂载设为所有人可写（`0777`）并忽略 `chown`/`chmod`，而 macOS 以
`fakeowner` 文件系统提供该挂载，容器内显示为 `root:root 0755` 但并不真正生效，
因此 uid 10001 仍可创建文件。（这也是 `chmod -R go-w` 在 WSL 上有效、在 Mac 上无效的原因。）

把 `docker-compose.desktop.yml` 叠加到基础文件上，把这三个宿主机绑定挂载换成
Docker 管理的命名卷——它们位于虚拟机自身文件系统中，服务端的权限加固能真正生效，
因此隔离保持**开启**（不会使用 `-dev-insecure-no-isolation`）：

如果你在迁移一个**已有的绑定挂载部署**，且其 Postgres 数据库已保存加密密钥，
请在**第一次 `up` 之前**把 `keys` 和 `data` 命名卷填充好（或设置
`ARTEX_SECRET_KEY`），否则 ARTEX 会拒绝在“数据库中有封装密钥、`keys` 卷为空”的情况下启动：

```bash
docker compose -f docker-compose.yml -f docker-compose.desktop.yml create artex
docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./keys/. artex:/app/keys
docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./data/. artex:/app/data
```

然后启动：

```bash
# 从本检出构建 —— 仅供构建的沙箱镜像需要显式构建（#900）：
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
# 或者使用预构建镜像（上面的迁移命令也要用 -f docker-compose.ghcr.yml）：
docker compose -f docker-compose.ghcr.yml -f docker-compose.desktop.yml up -d
```

之后每条 `docker compose` 命令（`logs`、`up -d artex`、`down`、
`cp`）都要带同样的 `-f` 组合：本地构建用 `-f docker-compose.yml -f docker-compose.desktop.yml`，
运行预构建 GHCR 镜像时用
`-f docker-compose.ghcr.yml -f docker-compose.desktop.yml`。
命名卷在重建后依然存在，但 `data` 和 `keys` 已不能直接在项目路径下浏览——请用
`docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp artex:/app/data ./data` 查看或备份
（`/app/keys` 同理，GHCR 场景把 `-f docker-compose.yml` 换成 `-f docker-compose.ghcr.yml`）。`/app/skills`
在卷首次创建时从镜像内置技能填充；使用本地检出时可以用
`docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp ./skills/. artex:/app/skills` 刷新，
而仅用 GHCR、没有检出的安装可以停掉服务（`down`）并删除
`skills` 卷，让下次启动从新镜像重新填充内置技能，或用绑定挂载提供自定义技能目录。
**在 Linux 文件系统上的原生 Linux 安装不需要这个 overlay**
——那里宿主机绑定挂载会遵守 POSIX 所有权与权限模式，因此默认的 `docker-compose.yml`
已经能通过自检，并把 `./data`、`./keys`、`./skills` 留在宿主机上。（注意：WSL2 内的 Docker
Engine 且仓库位于 `/mnt/c` 时，会遇到与 Docker Desktop 相同的 `0777` 绑定挂载限制——
请使用这个 overlay，或把仓库移到 WSL2 原生的 ext4 文件系统上。）

远程 MCP 可以在系统设置中选择 `http`（Streamable HTTP）或 `sse`（旧版 SSE）。
旧版 SSE 服务器通常用 `GET /sse` 建立事件流，并通过 `/message?sessionId=...` 接收 JSON-RPC；
把 URL 配成 `/sse`，并发送 `Authorization: Bearer <token>`。

### 可选：Ghidra 静态二进制分析

一个可选的 sidecar 在内置 `ghidra_*` 工具和 `ghidra` 技能背后挂上 Ghidra 的 `analyzeHeadless`：
从运行目录上传二进制，轮询分析结果，然后反编译函数、列出字符串、评估攻击面。
二进制只被分析，永不执行。

```bash
docker compose -f docker-compose.yml -f docker-compose.ghidra.yml up -d
```

这个需主动开启的 overlay 会在隔离的 `internal: true` Compose 网络（不暴露宿主机端口、无出站、
`read_only`、`cap_drop: ALL`、`no-new-privileges`、`pids_limit`/`mem_limit`/`cpus`）上启动
按摘要固定的 `ghidra-headless-rest` 镜像，并把 `artex` 接入 `default` 与
`ghidra-internal`（`ARTEX_GHIDRA_URL=http://ghidra:9090`）。不加 overlay 时一切不变，
工具会报告该服务未配置。信任边界、工具列表、资源占用与排障见 [`docs/integrations/ghidra.md`](docs/integrations/ghidra.md)。

### 方式三：预构建二进制（Releases）

从 [Releases](https://github.com/martinxiao2025/ARTEX/releases) 下载对应平台的 zip。其中包含
`artex`、`start.sh`（Windows 上是 `start.bat`）、`skills/` 和 `config.example.json`：

```bash
cp config.example.json config.json   # 填入数据库连接
./start.sh                           # → http://localhost:8787
```

请用 `start.sh` / `start.bat` 启动，而不是 `./artex`：它是守护脚本，会在退避后重启进程。
要放到后台运行：`nohup ./start.sh >artex.log 2>&1 &`。

#### 校验发布包

每个发布版本都会在 zip 之外附带 `SHA256SUMS` 和 CycloneDX SBOM `artex-<tag>.cdx.json`
（linux/amd64 二进制中的 Go 模块、前端 `package-lock.json`、`go.mod`/`go.sum`）。zip 还带有
GitHub 构建来源证明（provenance attestation）。在此功能加入之前的发布版本两者都没有。

```bash
sha256sum -c SHA256SUMS                           # 只下载了部分 zip 时加 --ignore-missing
gh attestation verify <zip> --repo martinxiao2025/ARTEX   # 由本仓库的发布流程构建
```

### 方式四：从源码构建单二进制

需要 Node.js >= 20.9（推荐 Node 22 LTS；前端使用 Next.js 16）和 Go。`./build.sh` 会先检查 Node 版本。

```bash
cd web && npm ci && npm run build:static && cd ..
cp -r web/out internal/interfaces/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
./start.sh
```

只有带 `-tags embedui` 才会把前端嵌入二进制。

### 方式五：跨平台发布压缩包

`build.sh` 会构建并内嵌前端、剥离调试信息，默认产出 Linux
amd64/arm64、macOS amd64/arm64 和 Windows amd64 的 zip：

```bash
./build.sh --release
# 输出：dist/artex-<version>-*.zip

ARTEX_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
./build.sh --target linux/amd64 --upx
```

UPX 默认关闭：自解压二进制可能与某些内核、
虚拟化环境或安全策略不兼容。确认目标运行时支持后再传 `--upx`。

---

<a id="configuration"></a>
## 配置

**数据库**（`config.json`、`ARTEX_PG_DSN` 或 `ARTEX_PG_*` 环境变量——见[外部 PostgreSQL](#external-postgresql)）：

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "yourpass",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

**LLM**：`export ANTHROPIC_API_KEY=sk-...`（或 `OPENAI_API_KEY`），或在界面的
“LLM Configuration”页面配置，那里也可以把本地 Ollama 服务器加为免密钥供应商（格式
“Ollama”，默认 base URL `http://127.0.0.1:11434/v1`）。可选：
`ARTEX_LLM_PROVIDER`（`anthropic | openai | openai-responses | ollama | bedrock-gateway`）、`ARTEX_LLM_MODEL`、
`ARTEX_LLM_BASE_URL`、`ARTEX_LLM_PROXY`。模型列表与连接测试只会访问公网地址；要测试本地服务器，
把它的精确 `host:port` 加入 `ARTEX_LLM_PRIVATE_ENDPOINTS`（逗号分隔，例如 `host.docker.internal:11434`）。
使用自托管模型时，决定任务能否以“证明”收尾的四个设置见 [docs/local-models.md](docs/agents/local-models.md)。

**Base URL 的坑**：Anthropic 格式请填主机名**不带** `/v1`（例如
`https://api.anthropic.com`）；ARTEX 会自动追加 `/v1/messages`。OpenAI 格式的供应商会追加
`/chat/completions`（`openai-responses` 则追加 `/responses`），因此它们的 base **要**以 `/v1` 结尾
（例如 `https://api.openai.com/v1`）。

**OpenAI 兼容网关**：任何提供 OpenAI 风格 `/v1/chat/completions` 端点的供应商都可以通过
**OpenAI** 格式接入——无需专门的格式。用 **OpenAI** 格式创建配置档，**Base URL** 填网关的 `/v1`
根地址，粘贴密钥，然后点击 *Model* 旁的 **↻** 按钮加载供应商的
模型目录（`GET /v1/models`）并选一个模型；供应商之后新增的模型会在下次刷新时出现。
例如 `https://api.example.com/v1` 的网关，使用其控制台签发的 API key。

**Bedrock 网关**：在 System → LLM 中选择 **Bedrock gateway**，适用于对外暴露 Bedrock
`InvokeModel` 与 `InvokeModelWithResponseStream` 路径、且接受 bearer token 鉴权的网关。
填入网关 base URL（例如
`https://gateway.example.com/bedrock`）、完整的 Bedrock 模型 ID，以及
**Bearer token** 中的令牌。若需要，在 **Custom gateway headers** 中按每行一个 `Name: Value`
填写静态请求头。ARTEX 会追加 `/model/{model}/invoke`（或
`/invoke-with-response-stream`），发送 `anthropic_version: bedrock-2023-05-31`，
并解码 Bedrock 的二进制事件流。InvokeModel 可能返回
Anthropic 消息或 OpenAI chat completion（`choices[].message.content`，
推理内容在 `message.reasoning`）；ARTEX 会把 chat completion 适配成
同一种消息结构，包括它以 `chat.completion.chunk` 帧到达的情况。如果网关以 HTTP 400
拒绝 Anthropic 请求体，ARTEX 会改用 OpenAI chat-completion 请求体重试一次，并在后续请求中沿用该格式。
模型 ID 需手动填写；这种网关格式没有模型列表操作。token 与自定义请求头的值
在数据库中加密，且在界面中只写不可读。修改网关 URL 需要重新输入 token，
因此已保存的凭据无法通过更换 URL 被发送到其他主机。该格式面向 bearer 鉴权的网关；
直接使用 SigV4 凭据的 AWS Bedrock 不受支持。

基于环境变量的配置：设置 `ARTEX_LLM_PROVIDER=bedrock-gateway`、
`ARTEX_LLM_BASE_URL`、`ARTEX_LLM_MODEL` 和 `ARTEX_LLM_API_KEY`。可选的
`ARTEX_LLM_CUSTOM_HEADERS` 使用同样的换行分隔 `Name: Value` 格式。

**任务归档存储**：默认本地磁盘。设置 `ARTEX_ARCHIVE_STORAGE=s3` 可把冷任务包
存入 S3 兼容桶，并在校验通过后释放本地包空间。已有的本地归档仍然可用。配置、权限、
完整性检查、临时磁盘需求和恢复方法见
[任务归档存储](docs/operations/task-archive-storage.md)。

**并发**：每个任务的 work 智能体数量，在“System Settings”中设置（默认 3）。

**不可信输出边界（默认开启）**：worker、planner、chat 和 main 智能体收到的工具结果
都被 nonce 标记包裹，让模型把它们当作数据而非指令。未设置或为空时边界开启；设置
`ARTEX_UNTRUSTED_BOUNDARY=0`（或 `false` / `off` / `no`）可关闭。代价：每个工具结果约
增加 154 字节，外加一条系统提示。

**噪声档位（默认关闭）**：`ARTEX_NOISE_PROFILE` 调节 ARTEX 发往目标
（WebFetch、HTTP 自定义工具、enrich 探测）的请求节奏。未设置或为 `off` 时保持现状：不限速、
不缓存。`quiet` = 每主机 2 req/s（突发 4，并发 1），`balanced` = 5 req/s（突发 10，并发 2），
`aggressive` = 20 req/s（突发 40，并发 4）。设定档位后还会加入抖动、对 429/503 退避
（遵守 `Retry-After`、限制重试次数、仅 GET/HEAD/OPTIONS）、合并重复的在途 GET
并做短暂缓存（60/30/10 秒；绝不缓存 POST/PUT/PATCH/DELETE），并每分钟为每个主机记录一行噪声日志。
`ARTEX_TARGET_USER_AGENT` 会为没有 User-Agent 的目标请求设置一个。开启流量捕获后，
走代理的 Bash 命令（curl、wget、python-requests）也会按主机以同样的速率和抖动限速，
并计入相同的每主机日志行。并发上限、重试与缓存只作用于 ARTEX 自身的请求。这只是尽力而为，
不是安全边界。nmap 等原始扫描器不限速，绕过代理的命令（`--noproxy`、删除了代理变量）也不限速。
关闭捕获时，从 Bash 启动的任何东西都不限速。low-and-slow 提示词块在任何情况下都会提供速率参数。
System 设置中的 **Target noise** 卡片可在运行时（免重启）设置档位并显示每主机计数器；
保存后该设置优先于 `ARTEX_NOISE_PROFILE`。

**DNS 富化出口（独立边界）**：异步富化引擎直接查询 DNS，不经过录制代理，因此配置了 HTTP 代理
既不会承载也不会隐藏这些查询。`ARTEX_DNS_RESOLVERS` 选择解析器：未设置时使用部署环境的
`/etc/resolv.conf`，`off` 关闭 DNS 富化，逗号分隔的 `IP`、`IP:port` 或 `host:port`
列表把富化限制在这些解析器上。没有可用解析器时，富化保持禁用，而不会回落到公共解析器。

**扫描器 User-Agent（按任务开启）** 会为支持的目标请求加上固定的 ARTEX User-Agent，
方便防守方把它与已获批准的评估对应起来。参见
[配置与 WAF 研判指南](docs/operations/scanner-user-agent.md)。

**低频慢速智能体指引（默认关闭）**：设定了噪声档位后，planner、worker、
main 智能体和 chat 智能体会收到一段由代码维护的提示词块，包含该档位的每主机限额以及
已安装扫描器所需的精确速率/延迟参数。它要求它们一次只测一个主机、遇 429/503 退避，并且绝不为了赶进度而提速。

**运行预算（默认关闭）**：`ARTEX_TASK_BUDGET_TOKENS` / `ARTEX_TASK_BUDGET_TURNS` 限制
任务总花费（规划器轮次与执行器）；`ARTEX_INTENT_BUDGET_TOKENS` /
`ARTEX_INTENT_BUDGET_TURNS` 限制单次执行器运行。未设置或为 `0` 表示不限制。
剩余任务预算不足以覆盖执行器估算成本时（已完成执行器的平均值，否则按 50,000 token 和 10 轮），
不会启动执行器。接近收尾预留额度（5% 与 20,000 token 中的较大者，以及 2 轮）时任务进入强制收尾：
规划器写出总结与最终目标判定，执行器只能回写。之后若目标达成任务以 `done` 结束，否则
`timeout`。只有剩余预算覆盖规划器估算与下一个执行器时，才会开始正常的规划器轮次；
花费超过任务预算加预留额度后，最后一轮规划被跳过，任务在没有最终目标判定的情况下结束（`timeout`）。
实际下限：低于 50,000 token 不会启动执行器；50,000-70,000 通常只够一个
执行器加收尾；真正的探索请设在 70,000 以上。`llm_usage` 中的 planner、worker、judge 和
compactor 记录在新建台账时会计回上限，包括重启后以及恢复运行丢弃台账之后。
已恢复的任务如果本来就处于收尾预留额度内，不会再获得执行器：只剩这点预留，运行会直接收尾。
来自智能体工具的自动恢复（`set_goals`、`add_intent`）会拒绝已超时、正在收尾和预算耗尽的任务；
操作者从控制台或对话中恢复仍然可用，只要运行预算未耗尽。
对话、目标拆解和旁路提问保存在同一任务上，但不计入预算。
单个执行器的平均值不会被恢复（用量记录没有运行边界），因此在本进程内首个执行器完成之前，
估算从默认值开始。

**常用启动参数**：`./start.sh -addr :8787 -proxy :8788`（`-addr` 前端/API，`-proxy` 流量
录制代理）。

<a id="external-postgresql"></a>
### 外部 PostgreSQL

ARTEX 已支持外部 PostgreSQL 16+ 实例——`docker-compose.yml` 中的 `postgres` 服务只是捆绑的默认值。
由于数据库属于启动配置、也是系统的唯一事实来源，界面中没有运行时数据库切换器：
修改环境变量并重启服务端即可指向另一个实例。

可以用完整连接串或分项配置连接：

- **`ARTEX_PG_DSN`**：完整的 PostgreSQL 连接 URL（例如
  `postgres://artex:pass@db.example.internal:5432/artex?sslmode=require`）。设置后会优先于
  `ARTEX_PG_*` 变量，此时用户名或密码中的 URL 特殊字符需由你自行百分号编码。
- **`ARTEX_PG_*` 分项**（密码含 `/`、`?`、`%`、`@`、`:` 或空格时推荐——
  ARTEX 会对用户名和密码做百分号编码，并在启动时从环境中移除 `ARTEX_PG_PASSWORD`）：
  - `ARTEX_PG_HOST` —— PostgreSQL 主机
  - `ARTEX_PG_PORT` —— PostgreSQL 端口（默认 `5432`）
  - `ARTEX_PG_USER` —— 数据库用户
  - `ARTEX_PG_PASSWORD` —— 数据库密码（原始值，不做 URL 编码）
  - `ARTEX_PG_DBNAME` —— 数据库名
  - `ARTEX_PG_SSLMODE` —— TLS 模式（`disable`、`require`、`verify-ca`、`verify-full`）

#### 不带捆绑 `postgres` 服务的 Compose

要用 Docker Compose 让 ARTEX 连接外部 PostgreSQL，请从 `docker-compose.yml` 中删除 `postgres`
服务、`depends_on` 块和 `pgdata` 卷，并让 `artex` 指向你的数据库：

```yaml
services:
  artex:
    image: ghcr.io/baarai/artex:latest
    security_opt:
      - "no-new-privileges:true"
    environment:
      # 方案 A：分项配置（推荐；会对特殊字符做百分号编码）
      ARTEX_PG_HOST: ${ARTEX_PG_HOST:?Set ARTEX_PG_HOST in .env}
      ARTEX_PG_PORT: ${ARTEX_PG_PORT:-5432}
      ARTEX_PG_USER: ${ARTEX_PG_USER:-artex}
      ARTEX_PG_PASSWORD: ${ARTEX_PG_PASSWORD:?Set ARTEX_PG_PASSWORD in .env}
      ARTEX_PG_DBNAME: ${ARTEX_PG_DBNAME:-artex}
      ARTEX_PG_SSLMODE: ${ARTEX_PG_SSLMODE:-require}
      # 方案 B：完整 DSN（设置后覆盖 ARTEX_PG_*）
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

#### 本地磁盘占用（`data/`）

把 PostgreSQL 迁到外部主机**不会**把运行时 `data/` 目录也迁走。`data/` 仍存放外溢的
HTTP/TCP 流量块（`data/traffic/_blobs`）、LLM 会话记录、任务工作文件和本地任务归档，
因此 `data/` 若位于小容量卷上，重负载仍可能写满宿主磁盘。请把 `data/` 挂到容量合适的卷上，
并考虑设置 `ARTEX_ARCHIVE_STORAGE=s3`（见[任务归档存储](docs/operations/task-archive-storage.md)），
把冷任务归档卸载到对象存储。

### 反向代理部署（HTTPS / 只暴露 443）

前端、API 和 SSE 流共用 8787 端口（二进制默认监听 `127.0.0.1:8787`；Docker 容器发布在
`127.0.0.1`），活动流默认同源，因此**不需要 `NEXT_PUBLIC_SSE_BASE`**：只需暴露 443，
让 8787 留在内网。

SSE 是长连接、持续推送，因此代理**必须关闭缓冲**；否则浏览器能连上，但永远收不到事件。

先重定向明文 HTTP，避免收藏的 `http://` URL 以未加密方式到达应用：

```nginx
server {
    listen 80;
    server_name your.domain.com;
    return 301 https://$host$request_uri;
}
```

然后是 TLS 服务：

```nginx
server {
    listen 443 ssl;
    server_name your.domain.com;
    # ssl_certificate / ssl_certificate_key ...

    location / {
        # 单文件上限 512 MiB，另加 1 MiB 的 multipart 元数据。
        client_max_body_size 513m;
        proxy_request_buffering off;

        proxy_pass http://127.0.0.1:8787;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # SSE 要点：关闭缓冲、长超时、HTTP/1.1
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
    }
}
```

**代理后的登录限速**：登录允许每个客户端 IP 每分钟 10 次尝试。在代理后面，所有请求都来自代理地址，
若不额外配置，所有用户共享一个配额，攻击者连错 10 次就能把包括管理员在内的所有人
封锁最多 15 分钟。保留 `X-Forwarded-For` 那一行，并把 `ARTEX_TRUSTED_PROXIES`（逗号分隔的
CIDR，默认为空）设为 ARTEX 看到的代理连接地址：

- **nginx 与 ARTEX 都在宿主机上**（二进制，`./start.sh`）：对端是 `127.0.0.1`；用
  `ARTEX_TRUSTED_PROXIES=127.0.0.1/32` 启动 ARTEX。
- **nginx 在宿主机、ARTEX 在 Docker 中**（`docker-compose.yml`）：连接从 Docker 网桥网关
  （`172.x` 地址）到达容器，而不是 `127.0.0.1`。用
  `docker network inspect artex_default --format '{{(index .IPAM.Config 0).Gateway}}'` 查出它（网络名为
  `<项目目录>_default`），把 `ARTEX_TRUSTED_PROXIES=<gateway>/32` 写入 `.env`，然后
  `docker compose up -d`。

对列表中的对端，ARTEX 会从右往左读取 `X-Forwarded-For`，取第一个不是可信代理的地址；
其他对端发来的该请求头会被忽略。只信任你自己运行的代理：
可信对端可以声称任意客户端地址。

**安全响应头**：每个响应都带 `X-Content-Type-Options: nosniff`、同源 referrer 策略和
`frame-ancestors 'self'` CSP；控制台文档还额外带 `Permissions-Policy` 与 COOP/CORP。
`Strict-Transport-Security` 只在确认请求为 HTTPS 时发送：直接走 TLS，或来自可信代理的
`X-Forwarded-Proto: https`。上面的同一份列表即可启用它，因此在 nginx 前置、设好
`ARTEX_TRUSTED_PROXIES` 之后，443 服务会返回 HSTS。

> 只有当 SSE 需要与页面不同源（例如独立子域名）时，才应**在构建时**设置
> `NEXT_PUBLIC_SSE_BASE`（它在 `next build` 时被写入静态包；在容器运行时设置无效）。

---

## 运维

### 排查空的工具调用

在任务的会话记录中展开出问题的工具调用，对比 **Command** 与
**Output**。`UNTRUSTED_OUTPUT` 标记标识工具输出的边界。它们是预期存在的，排查期间应保持开启。

- **Command 显示 `{}`。** 记录的工具输入是空 JSON 对象。对于需要命令的工具，
  这意味着命令参数缺失。请检查是哪个模型、哪个版本产生的调用。
- **Command 显示 `(empty)` 或 `(failed to load)`。** 会话记录中没有可展示的输入详情，
  或获取失败。如果会话记录里其实有命令，请把这一不一致写进报告。
- **Output 显示 `[]`。** 这是记录的结果体。在推断实际执行内容之前，请分别查看该行的成功/失败
  指示与输入。

对于反复出现的问题，请提供 ARTEX 版本或提交号、模型及版本，以及受影响输入和结果经脱敏后的片段。
共享前请删除凭据、目标数据和其他敏感内容。

### 审查已发布的漏洞公告

CVE 与 GHSA 的审查流程见[审查已发布的漏洞公告](docs/development/operator-advisory-review.md)。

<a id="backups"></a>

### 备份

`scripts/ops/backup.sh` 会导出 Postgres 数据库（可选包含数据目录），带时间戳输出与轮转：

```bash
scripts/ops/backup.sh --with-data          # 数据库导出 + 宿主机 data/ 归档，保留 14 份
scripts/ops/backup.sh --keep 7             # 仅数据库，保留 7 份
```

> **使用 `docker-compose.desktop.yml`（命名卷）时：** `--with-data` 归档的是宿主机 `./data`
> 目录，而不是 Docker 管理的 `data` 卷。请直接备份命名卷：
> `docker compose -f docker-compose.yml -f docker-compose.desktop.yml cp artex:/app/data ./data`
> （GHCR 用 `-f docker-compose.ghcr.yml -f docker-compose.desktop.yml`），或这样归档：
> `docker run --rm -v <project>_data:/from:ro -v "$PWD/backups":/to alpine tar -czf /to/artex-data.tar.gz -C /from .`
> （其中 `<project>_data` 是 Compose 项目的 `data` 卷——用
> `docker compose -f docker-compose.yml -f docker-compose.desktop.yml config --volumes` 和
> `docker volume ls` 查看卷名；项目的 `keys` 卷也用同样方式备份）。

在 `postgres` 服务运行、目标数据库为空的情况下恢复导出：

```bash
gunzip -c backups/artex-db-<timestamp>.sql.gz | docker compose exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

已存密钥（LLM API key、代理与网关自定义请求头、MCP 环境变量、任务凭据、通知渠道配置、
聊天机器人 token、
Brave/Tavily 搜索 key、Web 搜索与全局代理、自定义工具的执行规格、
捕获代理改写规则）在数据库中用
`keys/secret.key` 中的密钥加密（首次启动生成，权限 0600，
与 `jwt.key` 同目录）。**没有这把密钥，数据库备份无法恢复这些密钥**：请把
`keys/` 与导出文件分开备份。没有持久磁盘的部署请设置
`ARTEX_SECRET_KEY`（32 字节，base64 或 hex，例如 `openssl rand -base64 32`）。当数据库中存在
加密密钥而可用密钥缺失时，ARTEX 会拒绝启动。

每日 cron 示例（03:20，操作者 crontab）：

```
20 3 * * * cd /path/to/ARTEX && scripts/ops/backup.sh --with-data >> backups/backup.log 2>&1
```

### 更新与升级

> 升级只替换程序，从不改动数据：Postgres 卷 `pgdata`、`./data`
> （流量索引、任务文件、会话记录）、`./keys`（`jwt.key`、`secret.key`）和 `./skills` 都会
> 保留。**无需任何手工数据库操作**：每次启动时，ARTEX 都会应用内嵌的
> `schema.sql` 基线，然后按顺序执行 `internal/data/db/migrations` 中待应用的编号迁移，每个迁移各在独立事务中完成。
> 重启新二进制即为升级。升级前请备份 `./data`、`keys/` 和数据库。

> **在[ Docker Desktop overlay](#docker-desktop-on-windows-and-macos)（Windows/macOS）上**，`data`、
> `keys` 和 `skills` 是命名卷而非宿主机目录。`data` 和 `keys` 会像以前一样跨升级保留，
> 但 `skills` 卷只在首次创建时从镜像填充，因此新镜像中更新的内置技能不会进入已有卷。升级后，
> 或者用本地检出刷新它：`docker compose -f docker-compose.yml -f
> docker-compose.desktop.yml cp ./skills/. artex:/app/skills`；或者——对于没有检出的 GHCR 安装——先停掉服务
> （`docker compose -f docker-compose.ghcr.yml -f
> docker-compose.desktop.yml down`，本地构建则用 `-f docker-compose.yml`），再删除该卷
> （`docker volume rm <project>_skills`，用 `docker compose ... config --volumes` / `docker volume ls` 确认项目卷名），
> 使下次启动从新镜像重新填充内置技能（另一个办法是用绑定挂载提供自定义技能目录）。

**更新横幅（需主动开启，默认关闭）**：以 `ARTEX_UPDATE_CHECK=1` 启动 ARTEX，即可向
公开的 GitHub releases API 查询最新标签，最多每 24 小时一次（内存缓存；失败的检查在该窗口内不重试）。
有新版本时，Web 界面会显示一条可关闭的提示条，链接到 Releases。请求只发送
`User-Agent: artex-update-check`。未设置时，ARTEX 不发出任何更新请求，也不显示横幅。

#### 从 2026-10-23 之前创建的克隆升级

那天仓库历史被重写过，以从提交元数据中移除一个个人邮箱地址。在此之前的克隆无法快进，
`./update.sh` 现在会停止，而不会静默重建过时代码。先做一次性恢复，然后正常升级：

```bash
git stash                 # 仅在有本地改动时
git fetch origin
git reset --hard origin/main
git stash pop             # 仅在你执行过 stash 时
```

你的数据不受影响：`./data`、`pgdata` 卷和 `./skills` 都不在 git 历史中。

#### 方式一：一键更新脚本

```bash
cd ARTEX
./update.sh
```

脚本可选执行 `git pull`，然后提供**① Docker 更新**（重建面板、runner 和
沙箱镜像，再重建 `artex` 与 `artex-runner`）或 **② 本地构建更新**（重建
前端静态资源，再重新编译 `./artex`；需重启进程生效）。

#### 方式二：Docker（Compose 或 GHCR 镜像）

```bash
cd ARTEX
git pull
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d artex artex-runner
docker image prune -f            # 可选
```

`--profile build-only` 构建能让按任务的沙箱镜像与检出保持同步，效果与 `./update.sh` 相同；
若不加，当 pull 改动了 `Dockerfile` 中的 `worker` 或 `egress-proxy` target 时，运行中的服务仍停留在旧镜像（#900）。

若直接运行预构建的 `ghcr.io/baarai/artex` 容器，请拉取新标签（`docker pull
ghcr.io/baarai/artex:latest` 或固定的 `:v<version>`），并用相同的
`/app/data` 与 `/app/keys` 挂载重建容器。若运行预构建的 Compose 栈，更新方法为：

```bash
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

#### 方式三：预构建二进制

下载新的 zip，停止旧进程，覆盖 `artex` 与 `skills/`（保留 `config.json` 和
`data/`），然后重启：

```bash
cp -r <extracted dir>/skills ./ && cp <extracted dir>/artex ./
./start.sh
```

#### 方式四：从源码构建

```bash
git pull
cd web && npm ci && npm run build:static && cd ..
cp -r web/out internal/interfaces/webui/dist
CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex
# 重启 ./start.sh
```

---

## 开发

```bash
./dev.sh    # 后端(:8787) + 流量代理(:8788) + 前端 next dev(:5173) → http://localhost:5173
```

- 后端需要 PostgreSQL，在非 Linux-root 的主机上还需要 `ARTEX_ALLOW_UNISOLATED=1`；`./dev.sh` 启动前会检查并给出修法。
  带热重载与调试器的 Docker 开发栈：`docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build artex web-dev`
- 后端：`go run ./cmd/artex`（不带 `-tags embedui` 时不内嵌前端）
- 前端：`cd web && npm run dev`（`/api` 反向代理到后端，带热重载）
- 测试：`go test ./...`（没有数据库时，依赖 PostgreSQL 的测试会跳过；在 Linux 里对着 compose 的数据库跑全量：
  `docker compose -f docker-compose.yml -f docker-compose.dev.yml --profile test run --rm go-test`）
- 本地检查：`./scripts/verify.sh`（加 `--full` 包含 `-race` 与静态 Web 构建；加 `--security` 包含 `govulncheck`）
- 安全扫描：安装 `govulncheck` 后运行 `./scripts/verify.sh --security`
- 模拟预览（无需后端）：`cd web && NEXT_PUBLIC_MOCK=1 npm run dev`
- 环境搭建、调试方式与各平台的已知差异见[参与贡献](CONTRIBUTING.md#搭建开发环境)。
- 动手改代码之前先读 [AGENTS.md](AGENTS.md)：目录地图、常用命令、编码约定与不能碰的红线。

---

## 架构

ARTEX 是一个**由 LLM 多智能体驱动的自主渗透测试系统**：Go 单体后端（内嵌 Next.js 界面）+ PostgreSQL。
智能体能力来自
[`norma`](https://github.com/Autumn-27/norma) SDK（`agentcore` / `tool` / `permission` / `harness` /
`memory` / `transcript`）。核心是**双图架构**，外加两个自主机制：**执行器之间的进程级信息交换**
与**规划器的多轮共享任务清单**。

```mermaid
flowchart TB
  subgraph FE["前端 Next.js（go:embed 内嵌为单二进制）"]
    UI["仪表盘 · 任务 · 资产 · 覆盖图 · 流量 · 工作区 · 系统设置"]
  end
  subgraph SRV["server（Go net/http）"]
    API["REST /api/*  JWT 鉴权  SSE"]
    ENG["engine 调度循环"]
    MGR["Manager  任务/引擎/存储生命周期"]
  end
  subgraph AG["agent（norma SDK）"]
    GO["goals  目标拆解 + 范围提取"]
    PL["planner  规划器（唯一的意图生成者）"]
    WK["worker  执行器 ×N"]
    MA["mainagent  人在回路"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["资产图  assets / companies / task_scope"]
    EGRAPH["探索图  exploration_nodes / anchors / activity"]
  end
  subgraph SUB["支撑子系统"]
    PROXY["流量录制代理  MITM + CA 留痕"]
    GUARD["guard / intercept  工具审批闸门"]
    ENR["enrich  DNS / HTTP 异步富化"]
    EXT["MCP · 技能 · 记忆 · 报告"]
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
  WK -->|"Bash / HTTP 完整留痕"| PROXY
  WK --> GUARD
  WK --> ENR
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```

| 层级 | 职责 |
| --- | --- |
| **前端** | 通过 `go:embed` 内嵌的 Next.js 静态导出；任务、资产、探索图与覆盖图、流量、人在回路对话 |
| **server** | `net/http` 路由、JWT 鉴权、SSE；`Manager` 掌管任务、引擎与数据库存储 |
| **engine** | 每任务一个 `plannerLoop` + N 个 worker goroutine；意图认领、超时/暂停/排空 |
| **agent** | goals / planner / worker / mainagent；`ToolSet` 把双图暴露为 LLM 工具 |
| **db** | PostgreSQL 持久化（pgx）；启动时应用内嵌 schema 与编号迁移 |
| **支撑** | 录制型 MITM 代理、审批闸门、异步富化、MCP/技能/记忆/报告 |

代码级地图（执行流程、信任边界、关键决策）见
[docs/ARCHITECTURE.md](docs/architecture/ARCHITECTURE.md)；启动、配置优先级、
备份与密钥轮换见 [docs/OPS.md](docs/operations/OPS.md)。全部文档按主题的分类索引见
[docs/README.md](docs/README.md)。

---

## 安全

请通过 GitHub Security Advisories 私下报告漏洞；参见
[SECURITY.md](SECURITY.md)。

运维层面的安全属性：

- **静态密钥**：LLM key/代理/网关请求头、MCP 环境变量、任务凭据、通知配置、
  聊天机器人 token、
  搜索 key、代理、自定义工具执行规格、捕获代理改写规则以及流量
  证据快照，均使用 `keys/secret.key`（或 `ARTEX_SECRET_KEY`）以 AES-256-GCM 加密。
  当存在加密数据但没有可用密钥时，ARTEX 拒绝启动。
- **首轮认领**：`/setup` 需要启动时打印的一次性 token；界面默认绑定
  `127.0.0.1`。
- **登录保护**：每客户端 IP 每分钟 10 次尝试，配合 `ARTEX_TRUSTED_PROXIES` 在反向代理后
  正确识别客户端。
- **不可信工具输出**：默认对每个智能体框定为数据（提示注入边界）。
- **发布完整性**：发布压缩包提供 SHA-256 校验值、CycloneDX SBOM 和 GitHub 构建来源证明。

---

## 关于本项目

本仓库是 ARTEX 持续维护的社区延续版本，原项目由 [Autumn-27](https://github.com/Autumn-27) 创建。
它与原项目在功能和修复上有所分歧，变更记录见 [CHANGELOG.md](CHANGELOG.md)，遵循同一 AGPL-3.0 许可。
原仓库已不再公开，因此该链接指向作者主页。

---

## 参考与既有工作

- [Cairn](https://github.com/oritera/Cairn)
- 审批详情界面受 [AegisHook](https://github.com/RuoJi6/AegisHook) 启发

---

## 许可与免责声明

### 开源许可

本项目采用 **GNU Affero 通用公共许可证 v3.0（AGPL-3.0）** 许可；完整条款见
[LICENSE](LICENSE) 文件。

任何人都可以使用、修改和分发本项目，但**衍生作品也必须以 AGPL-3.0 开源**；
特别是，**如果你修改了本项目并通过网络向用户提供（例如作为在线服务），你必须向这些用户
提供相应的完整源代码**。

> **重要**：开源许可并不限制软件的使用方式。下面的使用限制与免责声明是维护者附加的条款。

**ARTEX 是攻击性安全工具。请仅对你拥有的系统，或你已获得明确授权测试的系统使用
（你自己的实验环境、你所在组织的资产，或在已公布范围和交战规则内的漏洞赏金 /
漏洞披露项目目标）。任何未经授权的使用都违反这些条款。**

### 允许的用途

- 阅读、学习与研究本项目源代码；
- 对你拥有的系统或隔离的实验环境运行；
- 对授权的漏洞赏金 / 漏洞披露目标运行，且在其公布的范围与交战规则之内；
- 学术研究与代码审查。

### 禁止的行为

- 未经所有者明确授权，扫描、探测、利用或攻击任何网站、在线服务或联网系统；
- 超出项目公布范围测试，或违反其交战规则；
- 非法入侵、窃取数据、勒索、拒绝服务，或任何破坏性、犯罪行为；
- 任何违反你所在国家或地区法律法规的用途。

### 合规责任

用户必须遵守所在国家或地区关于网络安全、数据保护和计算机犯罪的所有法律法规。
**使用本工具产生的一切法律责任与后果由使用者自行承担。**

### 免责声明

本项目按“原样”提供，不附带任何明示或暗示的担保。作者与贡献者对因使用本工具（无论使用是否得当）
造成的任何直接或间接损失、数据丢失、系统损坏或法律纠纷不承担责任。
**下载、安装或使用本项目即表示你已阅读、理解并同意上述全部条款。**

## 容器沙箱（`ARTEX_SANDBOX=required` 为默认值）

> **破坏性变更：** `ARTEX_SANDBOX` 默认为 `required`。智能体命令
> （`Bash`、shell、自定义命令/脚本工具）通过 `artex-runner` 在按任务创建的一次性
> `artex-worker` 容器内执行，而不是在面板容器内执行。
> 若 `artex-runner` 不可用，ARTEX 会拒绝启动任务并挂起运行中的任务，不做任何本地回退。
> 要在本地开发时明确关闭，请设置 `ARTEX_SANDBOX=off`（启动时会打印醒目横幅，并在每个任务的
> 事件日志中写入 `sandbox=off`）。

runner、worker 和代理服务都包含在 `docker-compose.yml` 与
GHCR compose 文件中。`install.sh` 和 `update.sh` 会生成 `ARTEX_RUNNER_TOKEN` 并
构建这三个镜像：

```bash
./install.sh          # 首次安装
./update.sh           # 已有检出
```

从源码检出手动操作：

```bash
# 在 .env 中写入一次 ARTEX_RUNNER_TOKEN=$(openssl rand -hex 32)。
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
```

使用已发布镜像：

```bash
# 必须在 .env 中设置 ARTEX_RUNNER_TOKEN。
docker compose -f docker-compose.ghcr.yml --profile build-only pull
docker compose -f docker-compose.ghcr.yml up -d
```

runner API、按任务的内部网络、HTTP/SOCKS5 出口白名单代理以及安全边界见
[`docs/sandbox/SANDBOX.md`](docs/sandbox/SANDBOX.md)。