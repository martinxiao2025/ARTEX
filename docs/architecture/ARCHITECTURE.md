# ARTEX 架构（代码级配套文档）

README 的[架构](https://github.com/martinxiao2025/ARTEX#architecture)一节给出了组件图与整体鸟瞰。本文记录
代码级的地图、执行流程，以及单独阅读各个包时容易忽略的信任边界。

## 1. 两张图

ARTEX 维护两张互相关联的图，都存放在 PostgreSQL 中（`internal/data/db/schema.sql`）：

| 图 | 回答的问题 | 主要表 | 代码 |
| --- | --- | --- | --- |
| **资产图** | *存在什么？* | `companies`、`company_scope`、`assets`、`task_scope` | `internal/data/db/assets.go`、`internal/data/db/companies.go`、`internal/data/db/company_scope.go`、`internal/data/db/task_assets.go` |
| **探索图** | *尝试过什么、结果如何、为什么？* | `explorations`、`exploration_nodes`、`activity`、`intent_*`、`coverage_*` | `internal/data/db/exploration.go`、`internal/data/db/coverage_ledger.go`、`internal/data/db/finding_assets.go` |

锚点把一个发现与证明它的资产绑定起来（`internal/data/db/finding_assets.go`）。流量快照单独归档，并由发现引用
（`internal/data/db/finding_traffic.go`、`internal/data/db/finding_traffic_archive.go`、`internal/traffic/archive.go`）。

`db.Open` 在每次启动时执行幂等的 `schema.sql`，然后应用 `internal/data/db/migrations/*.sql` 中待执行的编号迁移，
把名称 + SHA-256 记录到 `schema_migrations`。已发布的迁移绝不修改；请用新的迁移向前修复。

## 2. 包地图

所有 Go 包都在 `cmd/` 或 `internal/` 下，模块外无法 import。目录按业务域增加一层分组，
但 Go 包名保持不变；例如 `internal/data/db` 的包名仍是 `db`，`internal/runtime/sandbox`
的包名仍是 `sandbox`。

| 域 | 路径 | 职责 |
| --- | --- | --- |
| 启动与接口 | `cmd/*` | 各二进制入口；`cmd/artex` 只做装配，runner、执行包装、nmap、MCP bridge、出口代理和独立工具位于对应子命令 |
|  | `internal/interfaces/httpapi` | HTTP 层与编排：约 300 条路由、JWT、SSE、handler、`Manager`、`Engine` 和智能体宿主工具；权限常量在 `interfaces/httpapi/perm` |
|  | `internal/interfaces/webui` | `-tags embedui` 时内嵌前端静态产物，否则使用空实现 |
| 智能体 | `internal/agent` | goals、planner、worker、mainagent、retester；`ToolSet`、工具目录与工具执行逻辑 |
|  | `internal/agent/knowledge` | 内嵌 ATT&CK、WSTG、CWE 分类数据及生成脚本产物 |
|  | `internal/contract/sidequestion` | `/btw` 旁路提问的领域契约、持久化接口和恢复模型 |
| 数据与证据 | `internal/data/db` | PostgreSQL schema、迁移和全部存储；包含 AES-256-GCM 密钥列 |
|  | `internal/data/evidence` | 发现引用的请求/响应快照与导出校验 |
|  | `internal/data/enrich` | DNS、Web 探测等资产自动补全 |
|  | `internal/data/report` | Markdown、CSV、JSON 报告渲染 |
|  | `internal/data/archivestore` | 本地或 S3 兼容的冷任务归档 |
| 安全闸门 | `internal/security/intercept` | 审批判定器、目标闸门、地址固定、风险评分和 `PreToolUse` 钩子 |
|  | `internal/security/guard` | 把 `intercept` 决策接入 Norma 钩子注册表 |
|  | `internal/security/egress` | 出口噪声调节：令牌桶、并发上限、退避和默认严格直通策略 |
| 执行与沙箱 | `internal/runtime/sandbox` | 按任务隔离的执行沙箱、runner 客户端、Docker/Kubernetes 后端和出口代理 |
|  | `internal/runtime/isolation` | 进程与文件安全：降权、killswitch、envseal、路径限制、任务目录和启动自检 |
|  | `internal/runtime/managementnet` | 沙箱管理网络与地址分配 |
|  | `internal/runtime/sharedbrowser` | 智能体与操作者共享的常驻 Chromium；HTTP handler 仍在 `httpapi` |
|  | `internal/runtime/dnslog` | Interactsh 兼容的 DNS/HTTP 回调服务；HTTP handler 仍在 `httpapi` |
| 流量录制 | `internal/traffic` | MITM 代理、重放、改写规则、篡改钩子、正文归档；子包 `rewrite`、`hookvm` 与 `trafficconv` |
| 消息与协作 | `internal/messaging/notify` | 邮件、webhook、Telegram、Slack、Teams、飞书、钉钉、企业微信等出站通知 |
|  | `internal/messaging/chatbridge` | Telegram 等入站聊天桥、远程命令与审批交互 |
| 集成 | `internal/integrations/mcphttp` | MCP HTTP/SSE 客户端传输 |
|  | `internal/integrations/ghidra` | Ghidra sidecar 客户端 |
|  | `internal/integrations/vedascatalog` | VEDAS 目录浏览、摘要校验与 Nuclei 元数据读取 |
| 模型供应商 | `internal/llm/llmpool` | 供应商池、轮换与健康状态 |
|  | `internal/llm/llmrec` | 用量与原始请求/响应记录 |
|  | `internal/llm/llmpolicy` | 端点能力和默认参数策略 |
| 平台基础 | `internal/platform/config` | 配置文件、环境变量、数据/密钥/技能目录解析与脱敏 |
| 领域契约 | `internal/contract/notification` | 通知事件快照、渠道、过滤器等不依赖投递实现的叶子契约 |
| 测试支撑 | `internal/testsupport/testrepo`、`testfs`、`testnet` | 仓库定位、文件系统测试辅助和本地测试地址 |
|  | `internal/runtime/isolation/isolationtest`、`internal/runtime/dnslog/dnslogtest` | 对应子系统的测试辅助包 |
| 架构守卫 | `internal/layering` | 读取实际依赖图并固定包依赖方向 |

`skills/` 是运行时提示词目录，每个子目录一个 `SKILL.md`，从 `config.SkillDir()` 加载；它不是 Go 包。

包之间无环，依赖方向由 `internal/layering` 的测试固定。关键约束是：`cmd/artex` 只做装配，
`interfaces/httpapi` 位于最上层；`internal/data/db` 只依赖 `platform/config`、
`llm/llmpolicy`、`contract/notification` 与 `contract/sidequestion`，不依赖通知投递、
HTTP 客户端或编排层。安全、执行和流量包不得反向依赖 `httpapi` 或智能体编排实现。

已知的例外是 Unix 上的 `runtime/isolation`：它调用 `agent` 登记特权目录的创建器与文件工具身份，
并复用 `traffic` 里基于 `os.Root` 的文件限制函数（`OpenRealDir`、`RestrictFile`、
`RestrictCAKey`、`LockDownIndex`），所以隔离包在 Unix 上不是纯叶子。要消除这个例外，需要把文件
限制函数抽成独立包，并把接入 `agent` 的方式改成回调；后者改的是只有 Linux root 测试才能覆盖的
特权代码。

前端位于 `web/`（Next.js 16、React 19）：`src/app/` 是路由，`src/features/<领域>/` 是跨路由的业务代码，
`src/components/` 只放与业务无关的组件，`src/lib/` 是基础设施（`api/`、`types/`、`auth`、`sse` 等）。

## 3. 端到端流程：目标 → 带证据的发现

1. **创建任务。** `httpapi.createTask` → `Manager.CreateTaskWithOptions` 写入
   任务、其范围与种子目标，并创建探索图（`internal/data/db/tasks.go`）。
2. **启动循环。** `Engine.Run`（`internal/interfaces/httpapi/engine.go`）在任务级上下文下启动一个规划器循环和 N 个 worker
   goroutine。循环的存在不需要配置 LLM；在配置之前它们只是空转。
3. **目标拆解。** `goals` 角色通过
   `set_goals` / `set_constraints` 写入目标与操作约束（`internal/agent/toolcatalog.go`、`internal/agent/tools.go`）。
4. **规划。** `Planner.Plan`（`internal/agent/planner.go`）读取路由、查询资产图、
   判断目标并发出意图（`addOneIntent`）。每个意图都是一个
   探索节点，因此和其他活动一样可审计。
5. **执行。** `Worker.Execute`（`internal/agent/worker.go`）认领一个意图，在挂载了 guard 钩子的情况下运行工具，
   并把观测到的事实写回探索图。
6. **工具与流量。** Shell 与 HTTP/WebFetch 调用经过录制代理和出口调节器。
   平台自有的 HTTP 客户端使用 `intercept.PinnedDialer`
   与 `intercept.RedirectCheck`，因此重定向或直接重试都会在拨号时重新校验。
   当某次调用的流量经过代理时，闸门只按名称检查其固定项：连接由代理发起，因此无法声称 IP 绑定。
   这一点按每次检查决定，绝不存储在固定项上：平台自己发起的连接（`PinnedDialer`：目标指纹、资产富化、
   无代理的 http 工具）总是只连到它比对过的地址，无论设置了什么代理。
7. **发现。** `addFinding`（`internal/agent/tools.go`）记录严重度、类别、置信度与资产引用；
   `internal/data/db/findings.go` 负责去重并维护状态流转。证据与捕获的流量关联
   （`internal/traffic/evidence.go`、`internal/data/db/finding_traffic.go`）。
8. **完成。** `prove_goal` 标记目标达成；最后一个达成的目标使任务完成。
   `goal_met` 默认刻意不绑定，因为它会绕过逐目标的证明。

### 流量保留

录制的交换可能超出磁盘容量；绑定在发现上的证据不可以。`traffic_retention_days` 设置
（System → Settings，`0` = 永久保留，为默认值）驱动每小时的服务端清理以及按需的
`POST /api/traffic/retention/run`（“Prune now”）。清理调用
`traffic.DeleteOlderThan(cutoff)`（`internal/interfaces/httpapi/traffic_retention.go`），复用人工删除时的
分阶段主机树删除、blob 回收与增量索引回收。证据快照存放在证据存储中，不受影响，
因此原始捕获消失后发现依然保留其凭证。

## 4. 执行控制

- **任务级上下文：** 暂停/取消/强杀通过
  `context.WithCancelCause` 附带命名的原因，使活动轨迹记录是谁发起的停止。
- **意图级控制：** 界面可以暂停/取消单个意图；`steerBox` 排队一条规划器纠偏，
  由 worker 的 `PreToolUse` 钩子在下一次工具调用前取出，从而在不终止运行的前提下重新规划。
- **删除屏障：** `Engine.BeginDelete` 使安装屏障与登记在途操作成为原子操作；
  它返回后不再接纳该任务的新写入，并在现有写入者排空后取消任务上下文。
- **静默模式：** 未变化的未完成目标指纹会抑制多余的规划轮次，即使仍有工作在途。

## 5. 信任边界

| 边界 | 实现 |
| --- | --- |
| 工具输出 → 模型 | Norma 的不可信输出边界：工具结果被 nonce 标记包裹。默认开启；`ARTEX_UNTRUSTED_BOUNDARY=0` 关闭。见 `internal/agent/untrusted_boundary.go` |
| 命令 → 宿主机 | 允许规则只匹配具有精确前缀的单条 Bash 简单命令：管道、重定向、包装程序（`env`、`sudo`、`xargs`、`find -exec`、shell `-c`）、替换或展开都不继承允许。拒绝与询问规则还会检查包装程序、命令列表和管道内的每一条简单命令。`ArgvPrefixOf` 推导出人类可读的前缀 |
| URL → 网络 | 目标闸门 + `PinnedDialer` + `RedirectCheck`：范围判定在拨号时基于新的 DNS 查询重新做出，自行拨号的客户端只连接它比对过的地址；经过代理的流量仅按名称检查 |
| 密钥 → 磁盘/日志 | `internal/data/db/secrets.go` 用 AES-256-GCM 封装 API key、代理凭据、MCP 环境变量、任务凭据和捕获的鉴权头，每个值独立 nonce，AAD 为 `table.column`。JWT 密钥位于 `KeyDir()`，绝不在可浏览的数据目录中。启动快照只记录 `config.Redact(dsn)` |
| 审批 → 审计 | 每个决策都记录审批者、来源与决策。在面板中或通过 API 做出的决策，审批者是请求主体的用户名（`internal/interfaces/httpapi/principal.go` 中的 `requestPrincipal`）。聊天桥在其中记录聊天应用与用户 id。Turbo 决策把 `turbo` 记为决策者，不记审批者；历史可通过 `/api/intercept/history` 与 `/api/intercept/history/{id}` 查询（审计详情用 `/execution`）。`/api/tasks/{id}/intercept-rules` 管理的是规则，不是历史 |

## 6. 关键决策

- **ADR-001 —— nonce 标记的不可信输出。** 工具输出用每次运行的 nonce 框定，
  而不是指望模型自己区分指令与数据。
- **ADR-002 —— 拨号时固定地址。** 仅对一个 URL 做判定是不够的：DNS 可能在
  钩子与连接之间变化，因此拨号器重新解析并只连接比对过的地址。
- **ADR-003 —— 按列 AAD 的 AES-GCM。** 封装值与其表和列绑定（设置与其键绑定），
  因此密文无法被移到另一个字段。

## 7. 接下来看什么

- `docs/operations/OPS.md`：启动、配置优先级、备份与密钥轮换。
- `docs/traffic/vulnerability-traffic-evidence.md`：发现如何保留凭证。
- `docs/traffic/traffic-rewrite-rules.md`：改写引擎。
- `scripts/verify.sh`：提交前的本地检查。