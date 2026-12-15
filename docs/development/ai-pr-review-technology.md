# AI PR 审查：REA 分析与 ARTEX 集成方案

状态：研究与设计。本文不复制参考产品的任何源代码、提示词或专有资产。分析基于用 REA 观察到的公开客户端包、
试用组织的已认证界面，以及厂商的公开文档与营销页面。下文中的字段与枚举名来自生成的客户端 schema，
是线上模型/数据模型的证据，而非服务端代码的副本。

日期：2026-10-22
目标：参考 Web 应用
工具：REA 6.7.0（`analyze-web-bundle`、`analyze-javascript-application`、`capture-web-screenshot`、`list-browser-targets`）、
通过 CDP 控制的 Chrome 155、厂商公开文档。

## 1. 摘要

参考产品的 PR 检查不是单一"让 LLM 审查 diff"的提示词。客户端数据模型揭示了一条包含以下独立阶段的流水线：

1. **Webhook 触发、受策略约束的 PR 扫描**——在 PR/MR 打开或更新时运行，跳过草稿/来自 fork/外部贡献者的情况，变更文件上限 500，并遵循仓库配置与排除项。
2. **仓库上下文组装**——仓库索引（符号、调用图、token 计数）、自动生成的威胁模型、上传的上下文文档以及仓库规则。
3. **候选发现**——静态数据流/污点分析加上 LLM 审查智能体；发现携带 `taint_path`、`affected_code`、`affected_file`、`cwe_id` 与 `owasp_category`。
4. **校验**——校验智能体产出 `verified_claims` / `unverified_claims`，并可在沙箱中执行可选的动态校验，得到 `dynamic_verdict` 与 `dynamic_evidence`。
5. **去重 + 分诊**——基于指纹/嵌入的重复处理、`detection_count`，以及 `true_positive`、`false_positive`、`accepted_risk`、`resolved` 等状态。
6. **GitHub 输出**——行内 PR 评论，以及带注解或仅状态的 check run；只有在配置了 `fail_on.severity` 且存在满足阈值的开放/有效发现时，检查才失败。
7. **修复**——智能体校验可利用性、编写最小修复、运行测试、添加回归测试并开 PR。之后的复测把修复标记为 `verified_fixed` 或 `not_fixed`。

对 ARTEX 而言，价值最高的新增是 **PR 资格/diff 层**、**代码上下文索引 + 污点候选**、**校验器环节**、
**去重/分诊生命周期**与 **check-run 发布器**。自主渗透测试图与既有的发现/复测机制可以复用，无需重复建设。

### 1.1 平台背景

厂商公开主页推广三项产品。PR 检查只是第一项；另外两项重要，因为它们共享发现、分诊与校验模型。

| 领域 | 产品 | 公开内容 |
| --- | --- | --- |
| 代码安全 | PR 审查 | 审查每个 PR/MR、合并前校验漏洞、行内评论与检查。本文即重构该产品。 |
| 产品安全 | 白盒渗透测试 | 结合仓库上下文与针对目标 URL 和认证说明的主动测试；一次免费复测；更多使用动态校验。 |
| 组织安全 | 持续红队演练 | "模拟持续存在的对手。"作为产品领域宣传，但没有公开技术文档描述调度、范围、智能体或输出。 |

主页还宣传两个跨产品闭环：自动分诊/自动修复以校验发现并准备经过测试的修复，以及基于分诊反馈自我改进的威胁模型。
两者都与客户端 schema 及下文修复流程一致，但红队内部机制无法从公开证据观察。

## 2. 证据与置信度

| 证据 | 确立的内容 |
| --- | --- |
| 对已认证应用运行 REA `analyze_web_bundle`（135 个脚本、64 条路由），证据 `ev_455acd3a8b10796167f2499ac63b1e131a63e48e9696065a8b6633c6f9a47b3b` | 路由图、脚本清单、已认证应用外壳、设置与文案 |
| REA `analyze_javascript_application`（127 个文件、6,877 项发现），证据 `ev_f0d14c017237436a907624c1d8f4db8b7a81ee9309cfa2eb9cead52f6e9dcf9b` | 静态模块图与端点/存储观察 |
| `_nuxt/ba334sRx.js` 中生成的 protobuf-es 解析器/序列化器 | 关于发现、扫描、PR 检查、修复、校验与仓库索引的完整客户端线上模型 |
| 公开文档：`code-review/overview`、`code-review/config`、`code-review/rules`、`code-review/findings-feedback`、`platform/automations/remediation`、`white-box-pentest/overview`、`api-reference/scans/create-scan` | 触发行为、闸门语义、审查限制、修复阶段、扫描请求字段 |
| 已认证界面文案 | 空状态措辞、设置、分诊/修复/复测操作、认证说明处理 |
| 厂商营销主页（英文/法文） | 三个产品领域（含持续红队演练）；跨产品自动分诊/自动修复与自我改进威胁模型的说法；无红队内部机制 |

**已证明**：路由与字段存在；枚举与状态名；PR 检查/评论/闸门行为如文档所述；修复阶段；500 文件上限；
配置/规则行为；校验/动态校验字段。

**推断**：静态污点分析、LLM 提示与校验的确切顺序与实现；是否每次 PR 扫描都执行动态测试；服务端使用哪些解析/静态分析引擎。

**未知**：服务端实现、模型提供方、提示词文本、规则引擎内部、内部分值/排序公式，以及持续红队流水线（调度、范围、
智能体拓扑、输出）。客户端只暴露 `Default` / `Legacy` 模型集与成本/token 计量，不含提供方名称。

## 3. PR 检查做什么

### 3.1 触发与资格

- 在 GitHub 上，该集成是一个 GitHub App；GitLab/Bitbucket/Azure DevOps 有等价流程。Webhook 在 PR/MR 打开或更新时投递。界面会显示投递状态模型（`Webhooks delivering` / `failing` / `Webhook status unavailable`）。
- PR 审查按仓库启用。草稿以及来自 fork 或外部贡献者的 PR 可以被跳过且不发评论；其他跳过在评论启用时会在 PR 上发布原因。
- 每次 PR/MR 扫描支持**最多 500 个变更文件**；更大的 PR 被跳过（公开文档）。
- 有一个强制审查的提及命令（例如在 PR 评论中 @ 机器人），当配置本会排除该 PR 时强制审查。
- 检查记录携带 `checkRunId`、`headSha`、`installationId`、`prNumber`、仓库所有者/名称、PR 作者身份、`prReviewReactionId`，以及状态枚举 `pending / in_progress / completed / failed / cancelled / skipped`。

### 3.2 配置与闸门

仓库配置文件从**默认分支**读取，因此 PR 无法修改自己的规则。它支持：

- `exclude.{branches,labels,keywords,paths,authors}` 与 `include.{branches,labels,...}`。路径排除仅在**每个**变更文件都匹配时生效。
- `fail_on.severity`：`critical | high | medium | low | info`。不设置时，扫描完成后检查保持绿色；发现仅作为评论。设置后，当存在**开放或已确认有效**且达到或超过阈值的发现时，检查失败。
- 仓库配置按类别优先；未设置的类别继承组织默认值；`[]` 会清除组织默认值。
- 无效配置 fail open（缺失/格式错误被忽略；未知键被跳过；类型不匹配则丢弃整个文件）。

仓库规则文件与范围是分开的：它提供应用特定上下文（受信服务、授权模式、风险区域、限定范围内的排除项）以减少误报。

分诊会立即更新检查：把受闸门约束的发现标记为 `false_positive` 或 `accepted_risk` 可使检查通过；重新打开又会使它失败。
GitHub/GitLab 上的反馈命令包括 `!fp`、`!accepted_risk`、`!valid`、`!fixed`。

### 3.3 审查输出

- 默认在受影响代码上发布行内评论。
- GitHub 检查输出模式为 `annotations` 或 `status-only`。
- 发现以 PR 评论形式发布；关闭源码托管评论时，发现留在平台内，而扫描与检查状态仍会更新。
- 对于公开仓库，diff 之外的发现会隐藏敏感细节（标题、描述、PoC、文件位置）；变更代码上的行内发现仍然可见。
- 扫描记录跟踪 `pr_number`、`pr_url`、`pr_lines_added`、`pr_lines_removed`、`scan_type`（`pr` 或 `full`）。

### 3.4 与其他产品领域的关系

- **白盒渗透测试**使用相同的发现与校验词汇（`scan_type: full`、目标 URL、认证说明、`dynamic_verdict`、`dynamic_evidence`、复测）。PR 检查可视为同一平台上持续的、以 diff 为范围的路径。
- **持续红队演练**宣传为"模拟持续存在的对手"，但没有公开技术文档。它可能共享发现、分诊与威胁模型模型，但这未经证实；实现时不要假设其扫描器或调度模型。
- 共享闭环是：发现 -> 分诊反馈 -> 威胁模型更新 -> 更好的审查/渗透测试信号。客户端暴露威胁模型时间戳与分诊活动，但不暴露更新算法。

## 4. 重构的漏洞检测流水线

```mermaid
flowchart TB
  W["GitHub/GitLab webhook<br/>PR 打开 / 更新"] --> E{"资格<br/>草稿？fork？被排除？>500 文件？"}
  E -->|跳过| SK["检查：skipped<br/>（状态中含原因）"]
  E -->|运行| CTX["组装上下文<br/>head SHA 的 diff + 仓库索引<br/>+ 威胁模型 + rules.md + 既往分诊"]
  CTX --> SA["静态分析<br/>符号、调用图、<br/>污点/数据流规则"]
  CTX --> LLM["LLM 审查智能体<br/>变更 hunk + 仓库上下文"]
  CTX --> DEP["依赖判定<br/>已知恶意 / OSV 情报源"]
  SA --> CAND["候选发现<br/>文件、代码、污点路径、CWE/OWASP"]
  LLM --> CAND
  DEP --> CAND
  CAND --> VAL["校验智能体<br/>已校验/未校验主张"]
  VAL --> DYN{"需要校验<br/>且认证/目标可用？"}
  DYN -->|是| DVER["沙箱/浏览器校验<br/>confirmed / partial / not reproduced / blocked"]
  DYN -->|否| DEDUP
  DVER --> DEDUP["去重 + 指纹<br/>detection_count、duplicate_of、similarity"]
  DEDUP --> PUB["发布<br/>行内评论 + check run<br/>（注解或仅状态）"]
  PUB --> GATE{"fail_on 严重度<br/>且存在开放/有效发现？"}
  GATE -->|是| RED["检查：failure"]
  GATE -->|否| GREEN["检查：success"]
  PUB --> TRIAGE["分诊 / 反馈<br/>!valid !fp !accepted_risk !fixed"]
  TRIAGE --> PUB
  TRIAGE --> FIX["修复智能体<br/>校验 → 最小修复 → 测试 → PR"]
  FIX --> RETEST["复测<br/>verified_fixed / not_fixed"]
```

### 4.1 上下文组装

扫描记录与客户端模型显示仓库索引包含 `symbol_count`、`total_repo_tokens`、`unsupported_languages`、`commit_sha`、
`from_cache`、预测成本，以及提供方/状态字段。扫描另有独立的调用图下载。首次在仓库中审查 PR 时（或上传上下文文档时）
会自动生成威胁模型，并可在应用层面跨仓库综合。审查还会消费仓库规则文件与既往分诊反馈。

可能的目的：为审查者提供变更代码的紧凑、语义索引视图以及可达性上下文（调用图、威胁模型），而不是原始仓库文本。

### 4.2 静态候选发现

发现 schema 是数据流分析最强的证据：

- `affected_file`、`affected_code`
- `taint_path`（有序集合）
- `cwe_id`、`owasp_category`
- `category`、`title`、`description`、`recommendation`
- `proof_of_concept`
- `scan_pr_number`、`scan_pr_url`、`scan_type`

`taint_path` 加上可下载的调用图，意味着从源到汇的数据流跟踪，而不只是模式匹配。确切的规则引擎未暴露；
候选可能来自内置规则、仓库规则与 LLM 审查。

### 4.3 LLM 审查与校验

客户端字符串与 schema 暴露了：

- "Review agent"、"Agents"、"Delegating to subagent"、"Delegated to subagent"。
- "Starting validation agent..."、"View validation activity"、"Validated during triage"。
- 校验对象：`verified_claims`、`unverified_claims`、`evidence_summary`、`validation_output`、`blocker_detail`。
- 审查摘要：`conclusion`、`riskRating`、`riskRationale`、`narrativeMarkdown`、`nextSteps`、`severityCounts` 与 `model`。

最稳妥的重构是两遍设计：**审查者**基于 diff 加仓库上下文提出发现，**校验器**尝试对照代码与证据反驳或确认每项主张。
只有已校验的主张才有资格进入闸门。

### 4.4 可选的动态校验

扫描模型包含 `requires_verification`、`has_auth_instructions`、`auth_verification_status` 与
`auth_verification_failure_reason`。发现携带 `dynamic_verdict`（`confirmed`、`partially_confirmed`、`not_reproduced`、`blocked`）
与 `dynamic_evidence`。界面文案警告认证说明会与 AI 智能体共享用于测试，并建议使用测试环境。

这是一个沙箱/浏览器校验阶段。它是可选的，在白盒渗透测试中更常用，但 PR 扫描 schema 支持它。

### 4.5 去重与分诊

发现记录包含 `detection_count`、`duplicate_of`、`first_seen_at`、`last_seen_at`、`first_seen_scan_id`、`state`、
`verification_status` 与 `latest_state_change`。某个变体还包含 `embedding` 与 `similarity`，表明存在语义重复匹配。状态：

- 发现状态：`open`、`true_positive`、`false_positive`、`accepted_risk`、`resolved`、`closed`。
- 分诊校验：`pending`、`approved`、`rejected`。
- 动态判定：`confirmed`、`partially_confirmed`、`not_reproduced`、`blocked`。

### 4.6 修复

修复文档与修复 schema 一致：

1. 校验该发现：测试可利用性；若不可达/判断可靠，则标记 `false_positive` 而不是打补丁。
2. 实现最小的正确修复。
3. 运行仓库测试套件、添加相关回归测试，并校验修复。
4. 提交到修复分支并开 PR/MR。

修复记录：`base_commit_sha`、`unified_diff`、`commit_message`、`pr_title`、`pr_body`、`reason`、`summary`、`cost_usd`、
`task_id_cli`，以及校验信息 `{notes, reproduced, regression_test_added, test_command, test_output}`。
修复状态：`dispatched`、`pr_created`、`no_fix`、`false_positive`、`failed`、`stopped_cap_exceeded`、`pr_closed`。
校验：`not_requested`、`pending`、`verified_fixed`、`not_fixed`。

## 5. 值得在 ARTEX 中沿用的数据模型

这些是客户端字段名，不是服务端 schema。但它们仍是可用的目标模型。

| 概念 | 重要字段 |
| --- | --- |
| PR 检查任务 | `checkRunId`、`headSha`、`installationId`、`prNumber`、`repositoryOwner`、`repositoryName`、`pr_author_login`、`prReviewReactionId`、`status` |
| 扫描 | `scan_type`（`pr`/`full`）、`pr_number`、`pr_url`、`branch`、`commit`、`current_step`、`display_status`、`model`（`default`/`legacy`）、`requires_verification`、`has_auth_instructions`、`triage_enabled`、`findings_summary`、`credits_used`、`pr_lines_added/removed` |
| 发现 | `affected_file`、`affected_code`、`taint_path[]`、`cwe_id`、`owasp_category`、`severity`、`category`、`title`、`description`、`recommendation`、`proof_of_concept`、`detection_count`、`duplicate_of`、`state`、`verification_status`、`dynamic_verdict`、`dynamic_evidence`、`scan_pr_number/url`、`first_seen_at`、`last_seen_at`、`resolved_at` |
| 校验 | `verified_claims[]`、`unverified_claims[]`、`evidence_summary`、`validation_output`、`blocker_detail` |
| 审查摘要 | `conclusion`、`riskRating`、`riskRationale`、`narrativeMarkdown`、`nextSteps`、`severityCounts`、`model` |
| 仓库索引 | `symbol_count`、`total_repo_tokens`、`unsupported_languages[]`、`provider`、`from_cache`、`commit_sha`、预测成本区间 |
| 修复 | `fix{base_commit_sha, unified_diff}`、`pr_title`、`pr_body`、`commit_message`、`status`、`verification{reproduced, regression_test_added, test_command, test_output, notes}` |

观察到的扫描状态值：`pending`、`running`、`completed`、`failed`、`stopped`、`cancelled`、`skipped`、
`pending_verification`、`pending_triage`、`draft`、`estimating`、`estimated`。

## 6. 检查如何决定通过/失败

该检查被有意设计为**默认仅作提示**。扫描完成即为绿色；发现不会阻断。`fail_on.severity` 才开启闸门。
只统计开放或已确认有效的发现。分诊会立即重算检查，配置从默认分支读取。

对 ARTEX 而言，这意味着检查运行器必须区分：

- **扫描结果**（completed/failed/cancelled/skipped）与
- **闸门结果**（基于策略 + 当前发现处置的成功/失败）。

保持两者独立，可避免常见错误：因扫描器崩溃而使检查失败，或因发现已在平台中被驳回但未重算而使检查通过。

## 7. ARTEX 集成蓝图

ARTEX 目前是一个自主渗透测试系统：Go 后端、Next.js 界面、PostgreSQL、双图（资产 + 探索）、规划器/执行器智能体、
流量代理、发现与复测。它**没有** GitHub PR 审查子系统。以下设计在第一天不把 ARTEX 变成完整静态分析平台的前提下加入该能力。

### 7.1 设计原则

- 复用发现/复测/通知；不要建立平行的漏洞模型。
- 把仓库内容与 PR 文本视为不可信输入（提示词注入、密钥）。
- 区分确定性闸门（资格、配置、fail_on）与概率性检测（LLM/静态候选）。
- 让每次扫描按 `(repository, head_sha)` 幂等。
- 检查默认仅作提示；闸门是显式策略。
- 绝不在宿主机上执行不可信仓库代码。动态校验在既有沙箱/代理边界内运行。

### 7.2 建议的包布局

```
codereview/
  webhook.go      GitHub/GitLab webhook 校验与事件归一化
  model.go        Scan、CheckRun、PullRequest、Finding、FixRun、枚举
  diff.go         unified-diff 解析、hunk→文件映射、500 文件上限
  config.go       .artex/config.yaml（仓库策略）
  index.go        仓库快照 + 符号/调用图索引
  rules.go        .artex/rules.md、组织/仓库规则、路径/作者/标签过滤
  analyze.go      确定性规则 + 污点候选提取
  review.go       LLM 审查智能体（diff + 上下文）
  validate.go     校验智能体（主张、可达性、误报检查）
  dynamic.go      通过 ARTEX 目标/流量工具的可选校验
  dedup.go        指纹 + 嵌入 + duplicate_of
  publish.go      GitHub check run + 行内注解/评论
  fix.go          修复运行与修复 PR 创建
  retest.go       修复后校验与状态迁移
```

每个包都应暴露接口而非全局状态，使流水线可在既有引擎中运行，或作为独立 worker 运行。

### 7.3 存储

新增一个小型代码审查 schema，而不是让 `findings` 过载：

- `cr_repositories`：provider、installation id、所有者/名称、enabled、默认分支、配置哈希、索引状态。
- `cr_pull_requests`：repo id、编号、head SHA、base SHA、作者、草稿/fork 标记、状态、`check_run_id`、`check_conclusion`、`check_output_mode`、`last_event_at`。
- `cr_scans`：PR id、head SHA、状态、当前步骤、模型集、token/成本计数器、开始/结束时间、错误。
- `cr_findings`：scan id、指纹、文件、行范围、污点路径 JSONB、CWE、OWASP、严重度、标题、描述、建议、PoC、检测次数、duplicate_of、状态、校验状态、动态判定/证据、resolved_at。
- `cr_fix_runs`：finding id、状态、base commit、unified diff、测试命令/输出、reproduced/regression 标记、PR URL、成本。
- `cr_feedback`：finding id、操作者、命令/状态、原因、created_at、check recomputed_at。

另一种做法是给 `findings` 增加可空的 `source`、`file`、`line`、`fingerprint`、`cwe`、`owasp`、`taint_path`；
但独立表能让渗透测试发现与代码发现清晰分离，并避免改动既有 API 契约。

### 7.4 API 面

- `POST /api/webhooks/github` —— 校验 `X-Hub-Signature-256`、归一化 `pull_request` 事件并入队。
- `POST /api/codereview/pull-requests/{id}/review` —— 强制审查（等价于在 PR 评论中 @ 机器人）。
- `GET /api/codereview/pull-requests/{id}` —— 状态、检查、发现。
- `GET /api/codereview/findings` —— 过滤器：repo、PR、严重度、状态、CWE/OWASP。
- `PATCH /api/codereview/findings/{id}` —— 分诊状态、严重度、原因；重算检查。
- `POST /api/codereview/findings/{id}/fix` —— 启动修复（幂等）。
- `POST /api/codereview/findings/{id}/retest` —— 修复之后。
- `GET /api/codereview/repos/{id}/index` —— 索引统计与不支持的语言。

ARTEX 中的服务端路由使用 Go 1.22+ 的 `mux.HandleFunc("METHOD /path/{id}", ...)`；请遵循该风格。

### 7.5 PR 生命周期

1. 校验 webhook 签名；用 delivery id 拒绝重放投递。
2. 按 `(repo, number)` 更新或插入 `cr_pull_requests`；忽略已扫描过 `head_sha` 的事件。
3. 从**基线/默认分支**加载配置；评估 include/exclude；跳过草稿/fork/外部贡献者；执行变更文件上限。
4. 创建状态为 `pending` 的 `cr_scan`；把检查置为 `in_progress`，使用稳定的 `details_url`。
5. 获取 diff 与 base/head 元数据；解析 hunk；把发现映射到变更行范围。
6. 构建/刷新仓库索引（按 commit 增量；按 `(repo, commit)` 缓存）。
7. 运行确定性规则与污点提取；运行 LLM 审查者；按指纹合并候选。
8. 校验每个候选；丢弃不可达/错误的候选；可选执行动态校验。
9. 去重、分配展示 ID、持久化发现。
10. 发布行内评论（遵守公开仓库脱敏）与 check run（`annotations` 或 `status-only`）。
11. 依据策略 + 开放/有效发现计算闸门；把检查转为 `completed`。
12. 分诊时重算闸门，并可选删除/更新过时评论。
13. 收到 `!fixed` 或新 commit 时安排复测；在 `verified_fixed` 时标记 `resolved`。

### 7.6 智能体角色与提示词

- **审查者**（`codereview/review.go`）：输入 = 变更 hunk + 文件摘要 + 调用图邻域 + 威胁模型 + 规则。输出 = 候选发现，含文件/行、类别、严重度、CWE/OWASP 猜测、证据与建议的污点路径。
- **校验器**（`codereview/validate.go`）：输入 = 候选 + 周边代码 + 可达性事实 + 既往反馈。输出 = `verified_claims`、`unverified_claims`、`evidence_summary`、`validation_output`、`blocker_detail` 与最终处置建议。校验器必须能够说"不可利用"并压制该发现。
- **修复者**（`codereview/fix.go`）：输入 = 已校验发现 + 仓库快照。输出 = 最小 unified diff、提交信息、PR 标题/正文、测试命令与校验备注。
- **复测器**（`codereview/retest.go`）：针对修复后的 commit 重跑复现或相关测试；产出 `verified_fixed` 或 `not_fixed`。

使用 ARTEX 既有的 `llmpool` 进行提供方选择、逐运行 token 预算、重试与用量记录。按扫描记录模型/提供方元数据与成本，
与参考产品 `LLM calls` / `Tokens (in/out)` 的可见性对齐。

### 7.7 面向 Go 代码库的静态分析

务实的第一版：

- **Tree-sitter** 解析器覆盖你支持的语言；持久化符号、导入与调用边。
- **调用图** 由定义 + 引用构建（先做仓库内；未解析的动态分派标记为 unknown）。
- **污点规则** 覆盖常见源/汇（HTTP 处理函数、SQL、模板渲染、命令执行、文件路径、反序列化），并显式定义净化器。
- **自定义规则** 来自 `.artex/rules.md` 与仓库配置；允许路径/标签/作者排除。
- **依赖判定**：可选的 OSV/公告查询加上已知恶意包情报源，作为独立的发现类别呈现。

当调用图不完整时，不要声称全程序可达性。对未解析的边记录 `unknown`；这与参考产品的 `unsupported_languages`
与调用图限制一致。

### 7.8 检查发布器

- 使用 GitHub Checks API，携带 `name`、`head_sha`、`status`、`conclusion`、`output.title`、`output.summary`，以及注解（file、start_line、end_line、annotation_level、message）。
- `status-only` 模式省略注解，只报告摘要/检查状态。
- `fail_on.severity` 映射到闸门；严重度顺序：`critical > high > medium > low > info`。
- 跳过时，在评论启用的情况下发布 `conclusion: skipped` 并附原因。
- 公开仓库：对 diff 之外的发现脱敏标题/描述/PoC/文件位置；变更行上的行内发现保持可见。
- 在分诊时重算检查，而不只在扫描完成时。

### 7.9 修复与复测

- 只有已校验的发现有资格进入修复。
- 创建专用分支；默认绝不推送到 PR head。
- 在沙箱中运行仓库既有测试命令；只有当仓库有明确测试约定时才添加回归测试。
- 存储 unified diff、测试命令/输出与复现结果。开 PR/MR 时在正文中链接该发现与证据。
- 若源 PR 在运行中途合并，把修复重定向到默认分支（厂商文档记载的行为）。
- 复测重跑复现/测试；`verified_fixed` 把发现标记为已解决，`not_fixed` 保留其为开放并附证据。

### 7.10 安全、成本与限制

- **提示词注入**：仓库文件、PR 描述与规则都是不可信的；绝不让它们覆盖系统指令。发送给模型前先剥离密钥。
- **代码执行**：校验在 ARTEX 既有沙箱/代理边界内运行；不要在服务器宿主机上执行仓库代码。
- **公开仓库**：发布评论前应用脱敏；公开评论可能泄露漏洞。
- **幂等性**：`(repo, head_sha)` 是扫描键；分诊命令按发现/状态幂等。
- **成本控制**：逐 PR 的 token 与额度预算；预算耗尽时 fail closed 到 `skipped`，而不是部分扫描并发布误导性检查。
- **配置信任**：从默认分支而非 PR head 读取 `.artex/config.yaml`；无效配置 fail open。
- **审计**：存储检查结论、策略阈值、发现处置与重算时间戳。

### 7.11 ARTEX 复用表

| ARTEX 组件 | 复用方式 |
| --- | --- |
| `internal/data/db/findings.go`、`findings` 表 | 状态词汇、列表、分组、通知；在 `cr_findings` 中扩展或镜像 |
| `internal/data/db/finding_retests.go`、`internal/agent/retester.go` | 复测生命周期与 `reproduced`/`fixed`/`inconclusive` 判定 |
| `internal/interfaces/httpapi/finding_workflow.go` | 智能体驱动发现更新的工具接线 |
| `llmpool`、`internal/agent/provider.go` | 模型选择、重试、配额、token 计量 |
| `internal/traffic/`、`internal/security/intercept/` | 动态校验证据与 HTTP 重放 |
| `internal/messaging/notify/` | 新增受闸门约束发现时的 Slack/邮件告警 |
| `internal/security/guard/` | 工具审批与执行边界 |
| `web/` | 新增 Code Review 页面与 PR 详情视图 |

### 7.12 分阶段交付

**阶段 0 —— 接入与发布（不含检测）。**
GitHub App/webhook、仓库配置、资格、diff 解析、带 `skipped`/`in_progress`/`completed` 的 check run、按 head SHA 幂等。
验收：无发现的 PR 得到绿色检查；被排除的 PR 得到附原因的 `skipped`；重复 webhook 不会创建第二次扫描。

**阶段 1 —— 确定性规则与评论。**
Tree-sitter 索引、小型污点规则集、行内注解、`fail_on` 闸门、分诊重算。
验收：预置的易受攻击处理函数在正确的文件/行被标记；`false_positive` 分诊使检查转绿；`fail_on: critical` 策略只在 critical/high 时失败。

**阶段 2 —— LLM 审查者 + 校验器。**
审查者提出候选；校验器产出已校验/未校验主张；按指纹合并；成本/token 计量。
验收：错误候选被校验器压制；扫描保持绿色；按扫描记录 token 用量。

**阶段 3 —— 去重、反馈与运维。**
嵌入/指纹去重、`detection_count`、重复链接、反馈命令（`!fp`、`!valid`、`!accepted_risk`、`!fixed`）、Slack 通知、仪表盘。
验收：跨 commit 的同一发现被去重；反馈在重扫后仍保留；仪表盘显示修复率与压制度。

**阶段 4 —— 修复与复测。**
修复智能体、unified diff、测试执行、修复 PR、复测。
验收：已校验发现产出带回归测试的 PR；复测标记 `verified_fixed`；失败的修复保持开放并附测试输出。

**阶段 5 —— 动态校验。**
目标 URL + 认证说明、浏览器校验、动态判定/证据、公开仓库脱敏。
验收：被标记的 SSRF/SQLi 候选能对沙箱目标确认或反驳；证据被附加；评论中不泄露任何密钥。

### 7.13 "PR 检查可用"的验收标准

- Webhook → 在有界时间内出检查；重试幂等。
- 检查默认仅作提示；`fail_on` 是唯一的阻断因素。
- 发现映射到真实变更行，并包含文件、严重度、类别、证据。
- 误报无需访问平台即可从 GitHub 驳回，且检查随之更新。
- 公开评论绝不为 diff 之外的发现披露 PoC/密钥。
- 每次扫描记录模型、token/成本、commit 与所用策略。
- 任何仓库代码都不在沙箱之外执行。
- 所有状态迁移都可见且可审计。

## 8. 映射：参考行为 → ARTEX 实现

| 参考行为 | ARTEX 实现 |
| --- | --- |
| GitHub App webhook + check run | 新增 `codereview/webhook.go` + `publish.go`；GitHub App 安装信息存于 `cr_repositories` |
| 仓库索引 + 调用图 | `codereview/index.go`；tree-sitter 符号 + 调用边；持久化到 `cr_symbols`/`cr_call_edges` |
| 威胁模型 + 规则 | 复用 ARTEX 的上下文文档/任务上下文；新增 `.artex/rules.md` 加载器 |
| 污点发现 | `codereview/analyze.go` 污点规则；存储 `taint_path` JSONB |
| 审查者/校验器智能体 | `codereview/review.go` + `validate.go`；复用 `llmpool` |
| 动态校验 | `codereview/dynamic.go`；复用 `traffic`/intercept + 沙箱 |
| 分诊状态机 | 复用 `findings` 状态词汇，或用相同状态的 `cr_findings` |
| 修复 | `codereview/fix.go`；分支/PR 创建；在沙箱中运行测试 |
| 复测 | 复用 `finding_retests` 模式；新增 `verified_fixed`/`not_fixed` |
| Slack 通知 | 复用 `notify` |

## 9. 待解问题

- 参考产品服务端使用哪个静态分析引擎？客户端证明了污点/调用图数据，但未证明引擎。
- PR 扫描总是经 LLM 审查，还是只在存在静态候选时？模型与智能体字段表明 LLM 审查是常态。
- 仓库嵌入如何存储与刷新？某个发现变体中存在 `embedding`/`similarity`，但索引内部未知。
- PR 风险的确切排序/评分公式是什么？只暴露了 `riskRating`、`severityCounts` 与审查叙述。
- 动态校验如何向客户应用认证？暴露了 `auth_instructions`（最大 2,000 字符）与 `auth_verification_status`，但浏览器自动化未暴露。
- `Default`/`Legacy` 背后是哪些模型提供方？客户端包中不存在。
- 持续红队演练如何调度运行、选择范围并把发现交给分诊？主页宣传了它，但没有公开文档或客户端界面解释。

## 10. 来源

- REA 证据：`ev_455acd3a8b10796167f2499ac63b1e131a63e48e9696065a8b6633c6f9a47b3b`（已认证包）、`ev_f0d14c017237436a907624c1d8f4db8b7a81ee9309cfa2eb9cead52f6e9dcf9b`（静态应用图）、`ev_bb2c67fec41a43f211b557d91c9aff64e11b349cf641ca34ebbcc624a81d2d99`（仪表盘截图）。
- 厂商文档：`code-review/overview`、`/code-review/config`、`/code-review/rules`、`/code-review/findings-feedback`、`/platform/automations/remediation`、`/white-box-pentest/overview`、`/api-reference/scans/create-scan`、`/api-reference/hfw/get-package-verdict`。
- 客户端包：应用的 `_nuxt/ba334sRx.js` 包及相关分块；生成的 message 字段/枚举为静态提取。压缩后的函数名不是原始类型名。

## 11. 许可与使用

本文是为互操作与研究而做的原创分析。参考产品为专有软件；不要复制其代码、提示词或资产。
重构出的字段名是对公开客户端 schema 的事实观察。任何 ARTEX 实现都应依据本行为规范独立编写，
并在再分发前就许可/法律兼容性进行审查。持续红队演练作为第三项产品宣传，但没有公开技术文档；
本文将其内部机制视为未知且不在范围内。