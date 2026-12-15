# ARTEX 架构（代码级配套文档）

README 的[架构](https://github.com/martinxiao2025/ARTEX#architecture)一节给出了组件图与整体鸟瞰。本文记录
代码级的地图、执行流程，以及单独阅读各个包时容易忽略的信任边界。

## 1. 两张图

ARTEX 维护两张互相关联的图，都存放在 PostgreSQL 中（`db/schema.sql`）：

| 图 | 回答的问题 | 主要表 | 代码 |
| --- | --- | --- | --- |
| **资产图** | *存在什么？* | `companies`、`company_scope`、`assets`、`task_scope` | `db/assets.go`、`db/companies.go`、`db/company_scope.go`、`db/task_assets.go` |
| **探索图** | *尝试过什么、结果如何、为什么？* | `explorations`、`exploration_nodes`、`activity`、`intent_*`、`coverage_*` | `db/exploration.go`、`db/coverage_ledger.go`、`db/finding_assets.go` |

锚点把一个发现与证明它的资产绑定起来（`db/finding_assets.go`）。流量快照单独归档，并由发现引用
（`db/finding_traffic.go`、`db/finding_traffic_archive.go`、`traffic/archive.go`）。

`db.Open` 在每次启动时执行幂等的 `schema.sql`，然后应用 `db/migrations/*.sql` 中待执行的编号迁移，
把名称 + SHA-256 记录到 `schema_migrations`。已发布的迁移绝不修改；请用新的迁移向前修复。

## 2. 包地图

| 包 | 职责 | 说明 |
| --- | --- | --- |
| `cmd/artex` | 进程入口 | 启动参数（`-addr`、`-data`、`-proxy`）、启动配置快照、信号处理、优雅排空 |
| `config` | 解析配置文件 + 环境变量 | `Path`、`Load`、`PostgresDSN`、`SkillDir`、`KeyDir`、`Redact`。环境变量优先于文件 |
| `db` | 全部持久化 | `DB`、与 `Manager` 无关的存储；`secrets.go` 中的 AES-256-GCM 密钥列 |
| `agent` | LLM 角色与工具 | `goals`、`planner`、`worker`、`mainagent`、`retester`；`tools.go` 中的 `ToolSet`；`toolcatalog.go` 中的工具目录 |
| `knowledge` | 安全知识库 | 内嵌 ATT&CK、WSTG 与 CWE 分类（`knowledge/data/`，由 `scripts/knowledge/build.py` 从官方来源生成），供规划器与 worker 工具使用 |
| `ghidra` | Ghidra 客户端 | `ghidra-headless-rest` 边车的精简客户端（`docs/ghidra.md`）；未设置 `ARTEX_GHIDRA_URL` 时相关工具报告"未配置" |
| `server` | HTTP API + 编排 | `net/http` mux（约 300 条路由）、`Manager`、`Engine`、JWT 鉴权、SSE 广播 |
| `traffic` | 录制代理 | 基于 `go-mitmproxy` 的 MITM 代理、重放、改写规则、正文归档 |
| `evidence` | 证据存储 | 发现所使用的持久化请求/响应快照 |
| `enrich` | 资产自动补全 | 非智能体的异步工作池：按发起调用的目标范围解析域名（dnsx）、经录制代理探测 Web 资产，把 IP/端口节点与 `attrs.dns`、`attrs.http` 写回资产图 |
| `archivestore` | 冷任务归档 | 把不可变的冷任务包存入 S3 兼容存储（`docs/task-archive-storage.md`） |
| `intercept` | 审批闸门 | 判定器、argv 语法、目标闸门、地址固定、风险评分（一个 `PreToolUse` 钩子） |
| `guard` | 钩子接线 | 把 `intercept` 的决策接入 Norma 的钩子注册表；planner/mainagent 使用 `NewTargetOnly` |
| `egress` | 噪声调节器 | 每主机令牌桶、抖动、并发上限、429/503 退避；默认档位为严格直通 |
| `sandbox` | 按任务的执行沙箱 | 面板侧的 runner 客户端（`client.go`），runner 的 Docker 与 Kubernetes 后端（`docker.go`、`kube.go`），出口代理与 never 列表（`proxy.go`、`never.go`）；约定见 `docs/SANDBOX.md` |
| `llmpool` / `llmrec` | 供应商池 / 记录器 | 轮换、健康状态、用量 + 原始线格式捕获 |
| `llmpolicy` | 端点策略 | 在不发起请求的前提下解析各端点特有的默认值（例如是否支持路由提示） |
| `mcphttp` | MCP 客户端 | 为已配置的 MCP 服务器提供 HTTP/SSE 传输 |
| `notify` | 出站通知 | 邮件、webhook、Telegram、Slack、Microsoft Teams、飞书、钉钉、企业微信，带掩码与 SSRF 防护 |
| `chatbridge` | 聊天应用桥（入站） | 操作者从聊天应用（先是 Telegram）与 ARTEX 对话：`Router` 持有聊天与用户白名单、命令解析，`Transport` 与具体应用无关；出站推送发现仍在 `notify` |
| `report` | 交付物 | 发现的 Markdown、CSV 与 JSON 渲染 |
| `sidequestion` | 操作者问答 | 运行中途询问真人，并挂起意图直到得到回答 |
| `skills/` | 技能定义 | 每个子目录一个 `SKILL.md`，从 `SkillDir()` 加载 |

包之间的依赖是严格分层且无环的：`cmd/artex` 只做装配，`server` 直接依赖 21 个内部包，`agent`
10 个；`intercept`、`egress`、`guard` 与 `db` 同时被 `agent` 和 `server` 依赖，`traffic` 只被
`server` 依赖。`db` 不是叶子——它为通知、侧问与 LLM 策略的存储 import 了 `notify`、`sidequestion`
与 `llmpolicy`，所以改这三个包会连带重编译 `db`、`agent` 与 `server`。

前端位于 `web/`（Next.js 16、React 19），使用 `-tags embedui` 构建时通过
`server/webui_embed.go` 内嵌进 Go 二进制。

## 3. 端到端流程：目标 → 带证据的发现

1. **创建任务。** `server.createTask` → `Manager.CreateTaskWithOptions` 写入
   任务、其范围与种子目标，并创建探索图（`db/tasks.go`）。
2. **启动循环。** `Engine.Run`（`server/engine.go`）在任务级上下文下启动一个规划器循环和 N 个 worker
   goroutine。循环的存在不需要配置 LLM；在配置之前它们只是空转。
3. **目标拆解。** `goals` 角色通过
   `set_goals` / `set_constraints` 写入目标与操作约束（`agent/toolcatalog.go`、`agent/tools.go`）。
4. **规划。** `Planner.Plan`（`agent/planner.go`）读取路由、查询资产图、
   判断目标并发出意图（`addOneIntent`）。每个意图都是一个
   探索节点，因此和其他活动一样可审计。
5. **执行。** `Worker.Execute`（`agent/worker.go`）认领一个意图，在挂载了 guard 钩子的情况下运行工具，
   并把观测到的事实写回探索图。
6. **工具与流量。** Shell 与 HTTP/WebFetch 调用经过录制代理和出口调节器。
   平台自有的 HTTP 客户端使用 `intercept.PinnedDialer`
   与 `intercept.RedirectCheck`，因此重定向或直接重试都会在拨号时重新校验。
   当某次调用的流量经过代理时，闸门只按名称检查其固定项：连接由代理发起，因此无法声称 IP 绑定。
   这一点按每次检查决定，绝不存储在固定项上：平台自己发起的连接（`PinnedDialer`：目标指纹、资产富化、
   无代理的 http 工具）总是只连到它比对过的地址，无论设置了什么代理。
7. **发现。** `addFinding`（`agent/tools.go`）记录严重度、类别、置信度与资产引用；
   `db/findings.go` 负责去重并维护状态流转。证据与捕获的流量关联
   （`traffic/evidence.go`、`db/finding_traffic.go`）。
8. **完成。** `prove_goal` 标记目标达成；最后一个达成的目标使任务完成。
   `goal_met` 默认刻意不绑定，因为它会绕过逐目标的证明。

### 流量保留

录制的交换可能超出磁盘容量；绑定在发现上的证据不可以。`traffic_retention_days` 设置
（System → Settings，`0` = 永久保留，为默认值）驱动每小时的服务端清理以及按需的
`POST /api/traffic/retention/run`（“Prune now”）。清理调用
`traffic.DeleteOlderThan(cutoff)`（`server/traffic_retention.go`），复用人工删除时的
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
| 工具输出 → 模型 | Norma 的不可信输出边界：工具结果被 nonce 标记包裹。默认开启；`ARTEX_UNTRUSTED_BOUNDARY=0` 关闭。见 `agent/untrusted_boundary.go` |
| 命令 → 宿主机 | 允许规则只匹配具有精确前缀的单条 Bash 简单命令：管道、重定向、包装程序（`env`、`sudo`、`xargs`、`find -exec`、shell `-c`）、替换或展开都不继承允许。拒绝与询问规则还会检查包装程序、命令列表和管道内的每一条简单命令。`ArgvPrefixOf` 推导出人类可读的前缀 |
| URL → 网络 | 目标闸门 + `PinnedDialer` + `RedirectCheck`：范围判定在拨号时基于新的 DNS 查询重新做出，自行拨号的客户端只连接它比对过的地址；经过代理的流量仅按名称检查 |
| 密钥 → 磁盘/日志 | `db/secrets.go` 用 AES-256-GCM 封装 API key、代理凭据、MCP 环境变量、任务凭据和捕获的鉴权头，每个值独立 nonce，AAD 为 `table.column`。JWT 密钥位于 `KeyDir()`，绝不在可浏览的数据目录中。启动快照只记录 `config.Redact(dsn)` |
| 审批 → 审计 | 每个决策都记录审批者、来源与决策。在面板中或通过 API 做出的决策，审批者是请求主体的用户名（`server/principal.go` 中的 `requestPrincipal`）。聊天桥在其中记录聊天应用与用户 id。Turbo 决策把 `turbo` 记为决策者，不记审批者；历史可通过 `/api/intercept/history` 与 `/api/intercept/history/{id}` 查询（审计详情用 `/execution`）。`/api/tasks/{id}/intercept-rules` 管理的是规则，不是历史 |

## 6. 关键决策

- **ADR-001 —— nonce 标记的不可信输出。** 工具输出用每次运行的 nonce 框定，
  而不是指望模型自己区分指令与数据。
- **ADR-002 —— 拨号时固定地址。** 仅对一个 URL 做判定是不够的：DNS 可能在
  钩子与连接之间变化，因此拨号器重新解析并只连接比对过的地址。
- **ADR-003 —— 按列 AAD 的 AES-GCM。** 封装值与其表和列绑定（设置与其键绑定），
  因此密文无法被移到另一个字段。

## 7. 接下来看什么

- `docs/OPS.md`：启动、配置优先级、备份与密钥轮换。
- `docs/vulnerability-traffic-evidence.md`：发现如何保留凭证。
- `docs/traffic-rewrite-rules.md`：改写引擎。
- `scripts/verify.sh`：提交前的本地检查。