# ARTEX 架构（代码级伴侣）

README 的 [Architecture](https://github.com/BaaRai/ARTEX#architecture) 部分有
组件图和 10,000 英尺视图。这个文档记录了代码级别的映射，
阅读时容易错过的执行流程和信任边界
隔离的包裹。

## 1. 两张图

ARTEX 保留两个链接图，都在 PostgreSQL 中 (`db/schema.sql`)：

|图|答案 |主表|代码|
| --- | --- | --- | --- |
| **资产图** | *存在什么？* | `companies`、`company_scope`、`assets`、`task_scope` | `db/assets.go`、`db/companies.go`、`db/company_scope.go`、`db/task_assets.go` |
| **探索图** | *尝试了什么，结果如何，为什么？* | `explorations`、`exploration_nodes`、`activity`、`intent_*`、`coverage_*` | `db/exploration.go`、`db/coverage_ledger.go`、`db/finding_assets.go` |

锚点将发现与证明其合理性的资产联系起来 (`db/finding_assets.go`)。交通
快照单独存档并从调查结果中引用
(`db/finding_traffic.go`, `db/finding_traffic_archive.go`, `traffic/archive.go`).

**任务层与项目。** 任务（`tasks`，`db/tasks.go`）不属于两张图：它们驱动
探索图的创建，通过 `task_scope` 行挂进资产图。`projects`
(`db/projects.go`) 记录被测系统及其资源——仓库、部署与生产地址
（见 [projects.md](projects.md)）；项目是上下文，不是授权，资源只有经操作者
在建任务时勾选才作为已审批范围写入 `task_scope`（`source='manual'`）。任务与
发现各带可空的 `project_id`（迁移 `0046`、`0047`，删除项目时置空、行保留），
让任务列表、发现列表与导出能按项目筛选；两条发现的写入路径都从记录它的任务
带出项目。

`db.Open` 在每次启动时执行幂等 `schema.sql`，然后应用挂起的
来自 `db/migrations/*.sql` 的编号迁移，记录名称 + SHA-256
`schema_migrations`。已发布的迁移永远不会被编辑；用一个新的修复前进。

## 2. 包地图

| 包 | 职责 | 备注 |
| --- | --- | --- |
| `cmd/artex` |进程入口点|标志（`-addr`、`-data`、`-proxy`）、启动配置快照、信号处理、优雅耗尽 |
| `config` |解析配置文件+env | `Path`、`Load`、`PostgresDSN`、`SkillDir`、`KeyDir`、`Redact`。环境胜过文件 |
| `db` |所有的坚持| `DB`、`Manager`独立存储； AES-256-GCM `secrets.go` 中的秘密列 |
| `agent` | LLM 角色和工具 | `goals`、`planner`、`worker`、`mainagent`、`retester`； `tools.go` 中的 `ToolSet`； `toolcatalog.go` 中的工具目录 |
| `android` | Android 应用包静态分析 | manifest 组件与深链、存储与传输标志、内嵌端点与密钥、原生库、DEX 代码锚点、签名；从不执行包内代码，也不发起网络连接 |
| `server` | HTTP API + 编排 | `net/http` 多路复用器（约 270 条路由）、`Manager`、`Engine`、JWT 身份验证、SSE 广播 |
| `traffic` |录音代理| MITM 代理构建于 `go-mitmproxy`、重放、重写规则、正文存档 |
| `evidence` |证据存储|持久化调查结果使用的 request/response 快照 |
| `intercept` |审批门禁|法官、argv 语法、目标门、引脚、风险评分（`PreToolUse` 挂钩）|
| `guard` |挂钩接线|将 `intercept` 决策绑定到 Norma 的钩子注册表中； `NewTargetOnly` 为 planner/mainagent |
| `egress` |噪音调节器|每主机令牌桶、抖动、并发上限、429/503 退避；默认配置文件是严格直通|
| `llmpool` / `llmrec` |供应商池/记录器|旋转、生命值、使用 + 原始线捕获 |
| `mcphttp` | MCP 客户端 |用于配置的 MCP 服务器的 HTTP/SSE 传输 |
| `notify` |出站通知 |电子邮件、webhook、Telegram、Slack、Microsoft Teams、飞书、钉钉、WeCom 带屏蔽和 SSRF 防护 |
| `report` |可交付成果 | Markdown、CSV 和 JSON 渲染结果 |
| `sidequestion` |运营商问答 |在运行中询问人类并暂停意图直至得到答复 |
| `codesource` | 代码源 | 把操作者声明的 Git 仓库或上传的压缩包变成任务沙箱中的检出；`Run`（一次拉取）、`Extract`（一次上传）、`CopyTree`（复测用的副本）；见 [code-sources.md](code-sources.md) |
| `skills/` |技能定义 |每个子目录一个 `SKILL.md`，从 `SkillDir()` | 加载

前端位于 `web/` (Next.js 16, React 19) 中并嵌入到 Go 中
当使用 `-tags embedui` 构建时，通过 `server/webui_embed.go` 进行二进制。

## 3. 端到端流程：目标→发现证据

1. **创建任务。** `server.createTask` → `Manager.CreateTaskWithOptions` 写入
   任务、其范围和种子目标，并创建探索图 (`db/tasks.go`)。
2. **循环开始。** `Engine.Run` (`server/engine.go`) 启动一个规划器循环和 N 个工作线程
   任务范围上下文下的 goroutine。不需要为 LLM 配置任何内容
   循环存在；他们闲着，直到有人闲着。
3. **分解。** `goals`角色通过写入目标和操作约束
   `set_goals` / `set_constraints` (`agent/toolcatalog.go`, `agent/tools.go`).
4. **规划。** `Planner.Plan` (`agent/planner.go`) 读取路线，查询资产
   图表，判断目标并发出意图（`addOneIntent`）。每一个意图都是一个
   探索节点，因此它像任何其他活动一样是可审计的。
5. **执行。** `Worker.Execute` (`agent/worker.go`) 声明意图，运行工具
   附加防护钩并将观察到的事实写回到探索图中。
6. **工具和流量。** Shell 和 HTTP/WebFetch 调用通过录制代理
   和出口州长。平台拥有的 HTTP 客户端使用 `intercept.PinnedDialer`
   和 `intercept.RedirectCheck`，因此重新检查重定向或直接重试
   拨号时间。当呼叫流量通过代理时，网关会通过以下方式检查其引脚：
   仅名称：代理进行出站连接，因此无法声明 IP 绑定。
   这是根据检查决定的，从不存储在引脚上：平台打开的连接
   本身（`PinnedDialer`：目标指纹、资产丰富、没有的http工具
   代理）始终会转到它比较的地址，无论设置什么代理。
7. **结果。** `addFinding` (`agent/tools.go`) 记录严重性、类别、置信度和
   资产参考； `db/findings.go` 进行重复数据删除并保持状态工作流程。证据是
   链接到捕获的流量（`traffic/evidence.go`、`db/finding_traffic.go`）。每条
   发现带其任务的项目（`findings.project_id`）。
8. **完成。** `prove_goal` 标志着目标已实现；最后达到的目标完成了任务。
   `goal_met` 默认情况下故意未绑定，因为它绕过了每个目标的证明。

### 流量留存

记录的交换可能会超出磁盘空间；有限的证据不能。这
`traffic_retention_days` 设置（系统→设置，`0` = 永久保留，默认）
驱动每小时一次的服务器端扫描和按需
`POST /api/traffic/retention/run`（“立即修剪”）。扫荡召唤
`traffic.DeleteOlderThan(cutoff)` (`server/traffic_retention.go`)，它重用了
分阶段主机树删除、blob GC 和增量索引回收手册
删除。证据快照存在于证据存储中且未受影响，因此调查结果
原始捕获消失后保留收据。

## 4. 执行控制

- **每个任务上下文：** pause/cancel/kill 通过附加命名原因
  `context.WithCancelCause` 因此活动跟踪记录谁发起了停止。
- **每意图控制：** UI 可以 pause/cancel 一个意图； `steerBox` 将 a 排队
  规划器路线修正，工作者的 `PreToolUse` 钩子在下一个钩子之前耗尽
  工具调用，重新规划而不终止运行。
- **删除屏障：** `Engine.BeginDelete` 使安装屏障原子化
  登记飞行中的操作；返回后，没有新的任务拥有的写入
  一旦现有的编写者耗尽，任务上下文就会被取消。
- **安静模式：**不变的开放目标指纹抑制冗余规划
  工作仍在进行中的情况下进行巡查。

## 5. 信任边界

|边界 |实施 |
| --- | --- |
|工具输出→模型| Norma 的不受信任输出边界：工具结果周围的随机数标记标记。默认开启； `ARTEX_UNTRUSTED_BOUNDARY=0` 禁用它。参见 `agent/untrusted_boundary.go` |
|命令→主机|允许规则与具有确切前缀的一个 Bash 简单命令相匹配：管道、重定向、包装器（`env`、`sudo`、`xargs`、`find -exec`、shell `-c`）、替换或扩展不会继承允许。拒绝和询问规则还检查包装器、列表和管道内的每个简单命令。 `ArgvPrefixOf` 派生出人类可读的前缀 |
| URL → 网络 |目标门 + `PinnedDialer` + `RedirectCheck`：在拨号时针对新的 DNS 查找重新做出范围决策，并且拨打目标本身的客户端仅连接到它比较的地址；仅按名称检查通过代理的流量 |
|秘密 → disk/log | `db/secrets.go` 使用 AES-256-GCM、每个值的随机数、AAD `table.column` 密封 API 密钥、代理凭据、MCP env、任务凭据和捕获的身份验证标头。 JWT 密钥位于 `KeyDir()` 中，而不位于可浏览数据目录中。启动快照仅记录 `config.Redact(dsn)` |
|批准→审核|每个决策都会记录批准人、来源和决策。对于在面板中或通过 API 做出的决策，批准者是请求主体的用户名（`server/principal.go` 中的 `requestPrincipal`）。聊天桥记录了聊天应用程序和用户的 ID。 Turbo 决策将 `turbo` 记录为决策者，没有批准者；历史记录可通过 `/api/intercept/history` 和 `/api/intercept/history/{id}` 查询（`/execution` 用于审核详细信息）。 `/api/tasks/{id}/intercept-rules` 管理规则，而不是历史 |

## 6. 决定

- **ADR-001 — 带随机数标记的不可信输出。** 工具输出以每次运行为框架
  随机数而不是信任模型来区分指令和数据。
- **ADR-002 — 在拨号时固定。** URL 决定还不够：DNS 可以在
  钩子和连接，因此拨号器重新解析并仅连接到比较
  地址。
- **ADR-003 — AES-GCM，每列 AAD。** 密封值绑定到其表，并且
  列（及其密钥的设置），因此密文无法移动到另一个字段。

## 7. 下一步该看哪里

- `docs/OPS.md` 用于启动、配置优先级、备份和密钥轮换。
- `docs/vulnerability-traffic-evidence.md` 了解调查结果如何保留其收据。
- `docs/traffic-rewrite-rules.md` 为重写引擎。
- `scripts/verify.sh` 在本地重现 CI 检查。
