# AI PR回顾：REA分析和ARTEX整合计划

现状：研究+设计。此处不复制参考产品的源代码、提示或专有资产。该分析基于使用 REA 观察到的公共客户端包、试验组织的经过身份验证的 UI 以及供应商的公共文档和营销页面。下面的字段和枚举名称来自生成的客户端模式，是 wire/data 模型的证据，而不是服务器代码的副本。

日期：2026年10月22日
目标：参考 Web 应用程序
工具：REA 6.7.0（`analyze-web-bundle`、`analyze-javascript-application`、`capture-web-screenshot`、`list-browser-targets`）、Chrome 155 over CDP、供应商的公共文档。

## 1. 长话短说

参考 PR 检查不是单个“LLM 评论差异”提示。客户端数据模型公开了具有以下不同阶段的管道：

1. **Webhook 触发的、策略控制的 PR 扫描** — 在 PR/MR 打开或更新时运行，跳过 drafts/forks/outside 贡献者，将更改的文件上限限制为 500，并尊重存储库配置和排除。
2. **存储库上下文组件** — 存储库索引（符号、调用图、令牌计数）、自动生成的威胁模型、上传的上下文文档和存储库规则。
3. **候选发现** — 静态 data-flow/taint 分析加上 LLM 审查代理；结果包括 `taint_path`、`affected_code`、`affected_file`、`cwe_id` 和 `owasp_category`。
4. **验证** — 验证代理生成 `verified_claims` / `unverified_claims`，并可以在沙箱中执行可选的动态验证，生成 `dynamic_verdict` 和 `dynamic_evidence`。
5. **重复数据删除 + 分类** — fingerprint/embedding-based 重复处理、`detection_count` 以及 `true_positive`、`false_positive`、`accepted_risk`、`resolved` 等状态。
6. **GitHub 输出** — 内联 PR 评论以及带有注释或仅状态输出的检查运行；仅当配置了 `fail_on.severity` 并且 open/valid 结果满足该条件时，检查才会失败。
7. **修复** - 代理验证可利用性，编写最小修复，运行测试，添加回归测试，并打开 PR。稍后重新测试标记修复了 `verified_fixed` 或 `not_fixed`。

对于 ARTEX，价值最高的添加是 **PR eligibility/diff 层**、**代码上下文索引 + 污点候选者**、**验证器通行证**、**dedup/triage 生命周期**和 **检查运行发布者**。自主渗透测试图和现有的 finding/retest 机制可以重复使用而不是重复。

### 1.1 平台上下文

该供应商的公共主页销售三种产品。 PR 检查只是第一步；另外两个很重要，因为它们共享发现、分类和验证模型。

|面积 |提供|什么是公开 |
| --- | --- | --- |
|代码安全 |公关审查 |审查每个 PR/MR，在合并、内联注释和检查之前验证漏洞。本文档对其进行了重构。 |
|产品安全 |白盒渗透测试 |将存储库上下文与针对目标 URL 和身份验证指令的主动测试相结合；一次免费复试；大量使用动态验证。 |
|组织安全|持续红队 | “模拟一个顽固的对手。”作为产品领域进行宣传，但没有公共技术文档描述调度、范围、代理或输出。 |

该主页还销售两个跨产品循环：auto-triage/autofix 用于验证结果并准备经过测试的修复程序，以及基于分类反馈的自我改进威胁模型。两者都与下面的客户端架构和修复工作流程一致，但从公开证据中无法观察到红队内部结构。

## 2. 证据和信心

|证据|它建立了什么|
| --- | --- |
|经过身份验证的应用程序上的 REA `analyze_web_bundle`（135 个脚本，64 个路由），证据 `ev_455acd3a8b10796167f2499ac63b1e131a63e48e9696065a8b6633c6f9a47b3b` |路线图、脚本清单、经过身份验证的应用程序 shell、设置和复制 |
| REA `analyze_javascript_application`（127 个文件，6,877 个结果），证据 `ev_f0d14c017237436a907624c1d8f4db8b7a81ee9309cfa2eb9cead52f6e9dcf9b` |静态模块图和 endpoint/storage 观察结果 |
|在 `_nuxt/ba334sRx.js` 中生成 protobuf-es parsers/serializers |用于发现、扫描、PR 检查、修复、验证和回购索引的完整客户端线模型 |
|公共文档：`code-review/overview`、`code-review/config`、`code-review/rules`、`code-review/findings-feedback`、`platform/automations/remediation`、`white-box-pentest/overview`、`api-reference/scans/create-scan` |触发行为、门控语义、审查限制、修复阶段、扫描请求字段 |
|经过验证的 UI 副本 |空状态措辞、设置、triage/fix/retest 操作、授权指令处理 |
|供应商营销主页 (EN/FR) |三个产品领域，包括持续红队；跨产品 auto-triage/autofix 和自我改进的威胁模型声明；没有红队内部人员|

**证明：**路线和场地存在；枚举和状态名称； PR check/comment/gating 行为如记录；补救阶段； 500 个文件限制； config/rules 行为； validation/dynamic-verification 字段。

**推断：** 静态污点分析、LLM 提示和验证的确切顺序和实现；是否每次PR扫描都进行动态测试；其中 parsing/static-analysis 引擎用于服务器端。

**未知：** 服务器实现、模型提供程序、提示文本、规则引擎内部结构、内部 scoring/ranking 公式以及连续红队管道（调度、范围、代理拓扑、输出）。客户端仅公开 `Default` / `Legacy` 模型集和 cost/token 会计，而不公开提供程序名称。

## 3. PR 检查的作用是什么

### 3.1 触发条件和资格

- 在 GitHub 上，集成的是 GitHub App； GitLab/Bitbucket/Azure DevOps 具有等效的流程。 Webhooks 在 PR/MR 打开或更新时提供。 UI 中显示交付状态模型 (`Webhooks delivering` / `failing` / `Webhook status unavailable`)。
- 每个存储库都启用 PR 审查。来自分叉或外部贡献者的草稿和 PR 可以在没有评论的情况下跳过；其他跳过者在启用评论的情况下在 PR 上发布原因。
- 每次 PR/MR 扫描支持**最多 500 个更改的文件**；较大的 PR 会被跳过（公共文档）。
- 当配置排除 PR 时，强制审查提及命令（例如，PR 评论中提及的机器人）会强制进行审查。
- 检查记录包含`checkRunId`、`headSha`、`installationId`、`prNumber`、存储库owner/name、PR作者身份、`prReviewReactionId`和`pending / in_progress / completed / failed / cancelled / skipped`的状态枚举。

### 3.2 配置和门控

存储库配置文件是从 **默认分支** 读取的，因此 PR 无法更改自己的规则。它支持：

- `exclude.{branches,labels,keywords,paths,authors}` 和 `include.{branches,labels,...}`。仅当**每个**更改的文件都匹配时，路径排除才适用。
- `fail_on.severity`：`critical | high | medium | low | info`。如果没有它，扫描完成后支票将保持绿色；调查结果仅供评论。有了它，当**开放或确认有效**结果达到或高于阈值时，检查就会失败。
- 每个类别的回购配置获胜；未设置的类别继承组织默认值； `[]` 清除组织默认值。
- 无效的配置无法打开（忽略 missing/malformed；跳过未知键；类型不匹配会丢弃文件）。

存储库规则文件与范围分开：它提供特定于应用程序的上下文（可信服务、授权模式、风险区域、范围排除）以减少误报。

Triage 立即更新检查：标记门控发现 `false_positive` 或 `accepted_risk` 可以使检查通过；重新打开它会再次失败。 GitHub/GitLab 上的反馈命令包括 `!fp`、`!accepted_risk`、`!valid`、`!fixed`。

### 3.3 查看输出

- 默认情况下，内联注释会发布在受影响的代码上。
- GitHub 检查输出模式是 `annotations` 或 `status-only`。
- 以公关评论形式发布的调查结果；当源代码控制注释关闭时，结果会保留在平台中，而扫描和检查状态仍会更新。
- 对于公共存储库，外部差异结果隐藏敏感细节（标题、描述、PoC、文件位置）；更改代码的内联结果仍然可见。
- 扫描记录跟踪 `pr_number`、`pr_url`、`pr_lines_added`、`pr_lines_removed`、`scan_type`（`pr` 或 `full`）。

### 3.4 与其他产品领域的关系

- **白盒渗透测试**使用相同的查找和验证词汇（`scan_type: full`、目标 URL、身份验证指令、`dynamic_verdict`、`dynamic_evidence`、重新测试）。 PR 检查可以被视为通过同一平台的连续的、不同范围的路径。
- **持续红队**被宣传为“模拟持久的对手”，但没有公开的技术文档。它可能会共享发现、分类和威胁模型，但这尚未得到验证；不要在实现中假设其扫描仪或调度模型。
- 共享循环是寻找 -> 分类反馈 -> 威胁模型更新 -> 更好的 review/pentest 信号。客户端公开威胁模型时间戳和分类活动，而不是更新算法。

## 4. 重建漏洞检测管道

```mermaid
flowchart TB
  W["GitHub/GitLab webhook<br/>PR opened / updated"] --> E{"Eligibility<br/>draft? fork? excluded? >500 files?"}
  E -->|skip| SK["Check: skipped<br/>(reason in status)"]
  E -->|run| CTX["Assemble context<br/>diff @ head SHA + repo index<br/>+ threat model + rules.md + prior triage"]
  CTX --> SA["Static analysis<br/>symbols, call graph,<br/>taint/data-flow rules"]
  CTX --> LLM["LLM review agents<br/>changed hunks + repository context"]
  CTX --> DEP["Dependency verdicts<br/>known-malicious / OSV feeds"]
  SA --> CAND["Candidate findings<br/>file, code, taint path, CWE/OWASP"]
  LLM --> CAND
  DEP --> CAND
  CAND --> VAL["Validator agent<br/>verified/unverified claims"]
  VAL --> DYN{"requires verification<br/>and auth/target available?"}
  DYN -->|yes| DVER["Sandbox/browser verification<br/>confirmed / partial / not reproduced / blocked"]
  DYN -->|no| DEDUP
  DVER --> DEDUP["Dedup + fingerprint<br/>detection_count, duplicate_of, similarity"]
  DEDUP --> PUB["Publish<br/>inline comments + check run<br/>(annotations or status-only)"]
  PUB --> GATE{"fail_on severity<br/>and open/valid finding?"}
  GATE -->|yes| RED["Check: failure"]
  GATE -->|no| GREEN["Check: success"]
  PUB --> TRIAGE["Triage / feedback<br/>!valid !fp !accepted_risk !fixed"]
  TRIAGE --> PUB
  TRIAGE --> FIX["Remediation agent<br/>validate → minimal fix → tests → PR"]
  FIX --> RETEST["Retest<br/>verified_fixed / not_fixed"]
```

### 4.1 上下文组件

扫描记录和客户端模型显示使用 `symbol_count`、`total_repo_tokens`、`unsupported_languages`、`commit_sha`、`from_cache`、预测成本和 provider/status 字段进行存储库索引。存在用于扫描的单独调用图下载。第一次在存储库中审查​​ PR 时（或上传上下文文档时）会自动生成威胁模型，并且可以跨存储库在应用程序级别进行合成。审核还使用存储库规则文件和之前的分类反馈。

可能的目的：为审阅者提供更改代码的紧凑、语义索引视图以及可访问性上下文（调用图、威胁模型），而不是原始存储库文本。

### 4.2 静态候选发现

发现模式是数据流分析最有力的证据：

- `affected_file`, `affected_code`
- `taint_path`（有序集合）
- `cwe_id`, `owasp_category`
- `category`, `title`, `description`, `recommendation`
- `proof_of_concept`
- `scan_pr_number`, `scan_pr_url`, `scan_type`

`taint_path` 加上可下载的调用图意味着源到接收器的数据流跟踪，而不仅仅是模式匹配。确切的规则引擎不公开；候选人可能来自内置规则、存储库规则和 LLM 审查。

### 4.3 LLM 审查和验证

客户端字符串和模式公开：

- “审核代理”、“代理”、“委托给子代理”、“委托给子代理”。
- “正在启动验证代理...”、“查看验证活动”、“在分类期间验证”。
- 验证对象：`verified_claims`、`unverified_claims`、`evidence_summary`、`validation_output`、`blocker_detail`。
- 使用 `conclusion`、`riskRating`、`riskRationale`、`narrativeMarkdown`、`nextSteps`、`severityCounts` 和 `model` 查看摘要。

最安全的重建是两遍设计：**审阅者**提出来自差异加存储库上下文的发现，而**验证者**尝试伪造或确认针对代码和证据的每个声明。只有经过验证的声明才有资格进行门控。

### 4.4 可选动态验证

扫描模型包含`requires_verification`、`has_auth_instructions`、`auth_verification_status` 和`auth_verification_failure_reason`。结果包含 `dynamic_verdict` (`confirmed`、`partially_confirmed`、`not_reproduced`、`blocked`) 和 `dynamic_evidence`。 UI 副本警告与 AI 代理共享身份验证指令以进行测试，并推荐测试环境。

这是sandbox/browser验证阶段。它是可选的，并且在白盒渗透测试中更为突出，但 PR 扫描模式支持它。

### 4.5 重复数据删除和分类

查找记录包括 `detection_count`、`duplicate_of`、`first_seen_at`、`last_seen_at`、`first_seen_scan_id`、`state`、`verification_status` 和 `latest_state_change`。一种变体包括 `embedding` 和 `similarity`，表示语义重复匹配。国家：

- 查找状态：`open`、`true_positive`、`false_positive`、`accepted_risk`、`resolved`、`closed`。
- 分类验证：`pending`、`approved`、`rejected`。
- 动态判决：`confirmed`、`partially_confirmed`、`not_reproduced`、`blocked`。

### 4.6 修复

修复文档和修复方案一致：

1. 验证发现：测试可利用性；如果 unreachable/sound，则标记 `false_positive` 而不是修补。
2. 实施最小的正确修复。
3. 运行存储库的测试套件，添加相关回归测试，并验证修复情况。
4. 提交到修复分支并打开 PR/MR.

修复记录：`base_commit_sha`、`unified_diff`、`commit_message`、`pr_title`、`pr_body`、`reason`、`summary`、`cost_usd`、`task_id_cli` 和验证 `{notes, reproduced, regression_test_added, test_command, test_output}`。修复状态：`dispatched`、`pr_created`、`no_fix`、`false_positive`、`failed`、`stopped_cap_exceeded`、`pr_closed`。验证：`not_requested`、`pending`、`verified_fixed`、`not_fixed`。

## 5. 值得在 ARTEX 中镜像的数据模型

这些是客户端字段名称，而不是服务器架构。它们仍然是一个有用的目标模型。

|概念 |重要领域|
| --- | --- |
| PR检查任务| `checkRunId`、`headSha`、`installationId`、`prNumber`、`repositoryOwner`、`repositoryName`、`pr_author_login`、`prReviewReactionId`、`status` |
|扫描| `scan_type` (`pr`/`full`)、`pr_number`、`pr_url`、`branch`、`commit`、`current_step`、`display_status`、`model` (`default`/`legacy`)、`requires_verification`、`has_auth_instructions`、`triage_enabled`、 `findings_summary`、`credits_used`、`pr_lines_added/removed` |
|寻找| `affected_file`、`affected_code`、`taint_path[]`、`cwe_id`、`owasp_category`、`severity`、`category`、`title`、`description`、`recommendation`、`proof_of_concept`、`detection_count`、`duplicate_of`、`state`、 `verification_status`、`dynamic_verdict`、`dynamic_evidence`、`scan_pr_number/url`、`first_seen_at`、`last_seen_at`、`resolved_at` |
|验证 | `verified_claims[]`、`unverified_claims[]`、`evidence_summary`、`validation_output`、`blocker_detail` |
|回顾总结| `conclusion`、`riskRating`、`riskRationale`、`narrativeMarkdown`、`nextSteps`、`severityCounts`、`model` |
|回购索引 | `symbol_count`、`total_repo_tokens`、`unsupported_languages[]`、`provider`、`from_cache`、`commit_sha`、预测成本范围 |
|修复 | `fix{base_commit_sha, unified_diff}`、`pr_title`、`pr_body`、`commit_message`、`status`、`verification{reproduced, regression_test_added, test_command, test_output, notes}` |

观察到的扫描状态值：`pending`、`running`、`completed`、`failed`、`stopped`、`cancelled`、`skipped`、`pending_verification`、`pending_triage`、`draft`、`estimating`、`estimated`。

## 6. 检查如何决定 pass/fail

该检查是有意的**默认为咨询**。已完成的扫描呈绿色；调查结果不会阻止。 `fail_on.severity` 选择门控。只有开放的或已确认有效的调查结果才算数。 Triage 立即重新计算检查，并从默认分支读取配置。

对于 ARTEX，这意味着检查运行程序必须分开：

- **扫描结果** (completed/failed/cancelled/skipped) 来自
- **门结果**（success/failure 基于政策 + 当前发现处置）。

保持这些独立性可以避免由于扫描仪崩溃而导致检查失败的常见错误，或者由于发现结果在平台中被驳回但未重新计算而通过检查的常见错误。

## 7. ARTEX 集成蓝图

今天的 ARTEX 是一个自治渗透测试系统：Go 后端、Next.js UI、PostgreSQL、双图（资产 + 探索）、planner/worker 代理、流量代理、发现和重新测试。它**没有**有 GitHub PR 审查子系统。以下设计添加了一个，但没有在第一天将 ARTEX 转变为完整的静态分析平台。

### 7.1 设计原理

- 重用findings/retests/notifications；不要创建并行的漏洞模型。
- 将存储库内容和 PR 文本视为不受信任的输入（提示注入、秘密）。
- 将确定性门（资格、配置、fail_on）与概率检测（LLM/static 候选）分开。
- 通过 `(repository, head_sha)` 使每次扫描都是幂等的。
- 默认保留检查建议；门控是明确的政策。
- 切勿在主机上执行不受信任的存储库代码。动态验证在现有的 sandbox/proxy 边界中运行。

### 7.2 建议的封装布局

```
codereview/
  webhook.go      GitHub/GitLab webhook verification and event normalization
  model.go        Scan, CheckRun, PullRequest, Finding, FixRun, enums
  diff.go         unified-diff parsing, hunk→file mapping, 500-file cap
  config.go       .artex/config.yaml (repository policy)
  index.go        repository snapshot + symbol/call-graph index
  rules.go        .artex/rules.md, org/repo rules, path/author/label filters
  analyze.go      deterministic rules + taint candidate extraction
  review.go       LLM reviewer agent (diff + context)
  validate.go     validator agent (claims, reachability, false-positive checks)
  dynamic.go      optional verification through ARTEX target/traffic tooling
  dedup.go        fingerprints + embeddings + duplicate_of
  publish.go      GitHub check run + inline annotations/comments
  fix.go          remediation run and fix-PR creation
  retest.go       post-fix verification and state transitions
```

每个包都应该公开接口，而不是全局状态，因此管道可以在现有引擎中运行或作为单独的工作线程运行。

### 7.3 存储

添加一个小的代码审查模式而不是重载 `findings`：

- `cr_repositories`：提供商、安装 ID、owner/name、已启用、默认分支、配置哈希、索引状态。
- `cr_pull_requests`：仓库 ID、编号、头 SHA、基础 SHA、作者、draft/fork 标志、状态、`check_run_id`、`check_conclusion`、`check_output_mode`、`last_event_at`。
- `cr_scans`：PR id、头 SHA、状态、当前步骤、模型集、token/cost 计数器、started/finished、错误。
- `cr_findings`：扫描 ID、指纹、文件、行范围、污点路径 JSONB、CWE、OWASP、严重性、标题、描述、建议、PoC、检测计数、duplicate_of、状态、验证状态、动态 verdict/evidence、resolved_at。
- `cr_fix_runs`：查找 id、状态、基本提交、统一差异、测试 command/output、reproduced/regression 标志、PR URL、成本。
- `cr_feedback`：查找 id、演员、command/state、原因、created_at、检查 recompulated_at。

或者，使用可为 null 的 `source`、`file`、`line`、`fingerprint`、`cwe`、`owasp`、`taint_path` 扩展 `findings`；但是一个单独的表可以使渗透测试结果和代码结果完全分开，并避免更改现有的 API 合约。

### 7.4 API 曲面

- `POST /api/webhooks/github` — 验证 `X-Hub-Signature-256`，标准化 `pull_request` 事件，入队。
- `POST /api/codereview/pull-requests/{id}/review` — 强制审核（相当于 PR 评论中提及的机器人）。
- `GET /api/codereview/pull-requests/{id}` — 状态、检查、发现。
- `GET /api/codereview/findings` — 过滤器：repo、PR、严重性、状态、CWE/OWASP.
- `PATCH /api/codereview/findings/{id}` — 分类状态、严重性、原因；重新计算检查。
- `POST /api/codereview/findings/{id}/fix` — 开始修复（幂等）。
- `POST /api/codereview/findings/{id}/retest` — 修复后。
- `GET /api/codereview/repos/{id}/index` — 索引统计信息和不支持的语言。

ARTEX中的服务器路由使用Go 1.22+ `mux.HandleFunc("METHOD /path/{id}", ...)`；遵循那种风格。

### 7.5 PR 生命周期

1. 验证 webhook 签名；使用交付 ID 拒绝重播交付。
2. 将 `cr_pull_requests` 更新为 `(repo, number)`；忽略已扫描的 `head_sha` 的事件。
3. 从 **base/default 分支**加载配置；评估 include/exclude；跳过 drafts/forks/outside 贡献者；强制执行更改文件上限。
4. 创建`cr_scan`，状态为`pending`；将检查设置为 `in_progress` 并具有稳定的 `details_url`。
5. 获取 diff 和 base/head 元数据；解析帅哥；将结果映射到更改的行范围。
6. Build/refresh 存储库索引（按提交增量；按 `(repo, commit)` 缓存）。
7. 运行确定性规则和污点提取；运行 LLM 审阅器；通过指纹合并候选者。
8. 验证每个候选人；删除 unreachable/false 候选者；可选择运行动态验证。
9. 重复数据删除、分配显示 ID、保留结果。
10. 发布内联注释（尊重公共存储库修订）和检查运行（`annotations` 或 `status-only`）。
11. 根据策略 + open/valid 结果计算门；转换检查到 `completed`。
12. 在分类时，重新计算门，并可选择 delete/update 过时的注释。
13. 在 `!fixed` 或新提交上，安排重新测试；在 `verified_fixed` 上标记 `resolved`。

### 7.6 代理角色和提示

- **审稿人** (`codereview/review.go`)：输入 = 更改的帅哥 + 文件摘要 + 调用图邻域 + 威胁模型 + 规则。输出 = 候选结果，包括 file/line、类别、严重性、CWE/OWASP 猜测、证据和建议的污点路径。
- **验证器** (`codereview/validate.go`)：输入 = 候选者 + 周围代码 + 可达性事实 + 先前的反馈。输出 = `verified_claims`、`unverified_claims`、`evidence_summary`、`validation_output`、`blocker_detail` 和最终处置建议。验证者必须能够说“不可利用”并压制这一发现。
- **修复程序** (`codereview/fix.go`)：输入=经过验证的发现+存储库快照。输出 = 最小统一差异、提交消息、PR title/body、测试命令和验证注释。
- **重新测试器** (`codereview/retest.go`)：针对固定提交重新运行复制或相关测试；产生 `verified_fixed` 或 `not_fixed`。

使用 ARTEX 的现有 `llmpool` 进行提供商选择、每次运行代币预算、重试和使用情况记录。存储 model/provider 元数据和每次扫描成本，与参考产品的 `LLM calls` / `Tokens (in/out)` 可见性相匹配。

### 7.7 Go 代码库的静态分析

务实的第一步：

- **Tree-sitter** 用于您支持的语言的解析器；保留符号、导入和调用边。
- **来自定义+引用的调用图**（启动内部存储库；将未解决的动态调度标记为未知）。
- **带有显式清理程序的常见 sources/sinks（HTTP 处理程序、SQL、模板渲染、命令执行、文件路径、反序列化）的污点规则**。
- 来自 `.artex/rules.md` 和 repo 配置的 **自定义规则**；允许 path/label/author 排除。
- **依赖关系判定**：可选的 OSV/advisory 查找加上已知的恶意包源，作为单独的查找类别出现。

当调用图是部分的时，不要声明完整程序的可达性。记录 `unknown` 为未解析的边；这反映了参考产品的 `unsupported_languages` 和调用图限制。

### 7.8 检查发布者

- 使用 GitHub 检查 API 与 `name`、`head_sha`、`status`、`conclusion`、`output.title`、`output.summary` 和注释（文件、start_line、end_line、annotation_level、消息）。
- `status-only` 模式省略注释，仅报告 summary/check 状态。
- `fail_on.severity` 映射到门；严重性顺序：`critical > high > medium > low > info`。
- 跳过时，在启用评论时发布 `conclusion: skipped` 并附上原因。
- 公共存储库：编辑 title/description/PoC/file 位置以查找差异之外的发现；保持更改行上的内联结果可见。
- 重新计算分类检查，而不仅仅是扫描完成情况。

### 7.9 修复和重新测试

- 只有经过验证的结果才有资格进行补救。
- 创建专门的分支机构；默认情况下不要推送到 PR 头。
- 在沙箱中运行存储库现有的测试命令；仅当存储库具有明确的测试约定时才添加回归测试。
- 存储统一的 diff、测试 command/output 和再现结果。打开 PR/MR，其正文将发现和证据联系起来。
- 如果源 PR 在运行中合并，请将修复重新定位到默认分支（供应商记录的行为）。
- 重新测试重新运行 reproduction/tests； `verified_fixed` 标记调查结果已解决，`not_fixed` 保持开放并提供证据。

### 7.10 安全性、成本和限制

- **提示注入**：仓库文件、PR描述、规则不可信；永远不要让他们覆盖系统指令。在发送给模型之前剥离秘密。
- **代码执行**：验证在ARTEX现有的sandbox/proxy边界内运行；不要在服务器主机上执行存储库代码。
- **公共回购**：在发布评论之前应用密文；公众评论可能会泄露漏洞。
- **幂等性**：`(repo, head_sha)` 是扫描密钥； finding/state. 分类命令是幂等的
- **成本控制**：每个 PR 代币和信用预算；当预算耗尽时，失败关闭到 `skipped`，而不是部分扫描并发布误导性检查。
- **配置信任**：从默认分支读取`.artex/config.yaml`，而不是PR头；无效配置无法打开。
- **审计**：存储检查结论、策略阈值、发现处置和重新计算时间戳。

### 7.11 ARTEX 的重用映射

| ARTEX 组件 |重复利用|
| --- | --- |
| `db/findings.go`、`findings` 表 |状态词汇、列表、分组、通知；在 `cr_findings` | 中扩展或镜像
| `db/finding_retests.go`, `agent/retester.go` |重新测试生命周期和 `reproduced`/`fixed`/`inconclusive` 判决 |
| `server/finding_workflow.go` |用于代理驱动的查找更新的工具连接 |
| `llmpool`, `agent/provider.go` |模型选择、重试、配额、代币记账 |
| `traffic/`, `intercept/` |动态验证证据和HTTP回放|
| `notify/` | Slack/email 就新的门控发现发出警报 |
| `guard/` |工具审批和执行边界|
| `web/` |新的代码审查页面和 PR 详细信息视图 |

### 7.12 分阶段交付

**阶段 0 — 摄取和发布（无检测）。**
GitHub App/webhook，存储库配置，资格，差异解析，使用 `skipped`/`in_progress`/`completed` 检查运行，头 SHA 的幂等性。接受：没有发现任何结果的 PR 会获得绿色支票；被排除的 PR 会得到 `skipped` 以及原因；重复的 Webhook 不会创建第二次扫描。

**阶段 1 — 确定性规则和注释。**
树保姆索引、小型污点规则集、内联注释、`fail_on` 门、分类重新计算。接受：在右侧 file/line 标记一个种子漏洞处理程序； `false_positive` 分类将支票变为绿色； `fail_on: critical` 策略仅在 critical/high. 上失败

**第 2 阶段 — LLM 审核者 + 验证者。**
评审员提出候选人；验证器生成 verified/unverified 声明；通过指纹合并； cost/token 会计。接受：错误的候选者被验证者压制；扫描保持绿色；每次扫描都会记录令牌使用情况。

**第 3 阶段 — 重复数据删除、反馈和操作。**
Embedding/fingerprint 重复数据删除、`detection_count`、重复链接、反馈命令（`!fp`、`!valid`、`!accepted_risk`、`!fixed`）、Slack 通知、仪表板。接受：跨提交的相同发现已被重复数据删除；反馈在重新扫描后仍然存在；仪表板显示修复率和抑制率。

**第 4 阶段 — 修复和重新测试。**
修复代理、统一 diff、测试执行、修复 PR、重新测试。接受：经过验证的发现通过回归测试产生 PR；复测分数`verified_fixed`；失败的修复保持打开状态并带有测试输出。

**阶段 5 — 动态验证。**
目标 URL + 身份验证指令、浏览器验证、动态 verdict/evidence、公共存储库编辑。接受：已标记的 SSRF/SQLi 候选者被确认或反对沙箱目标；附上证据；评论中不会泄露任何秘密。

### 7.13 “公关检查工作”的验收标准

- Webhook → 在限定时间内签到；幂等重试。
- 默认情况下检查是建议性的； `fail_on` 是唯一的拦截器。
- 结果映射到实际更改的行，包括文件、严重性、类别、证据。
- 无需访问平台即可从 GitHub 消除误报，并且检查会更新。
- 公众评论从未披露 PoC/secrets 的外部差异调查结果。
- 每次扫描都会记录模型、token/cost、提交和使用的策略。
- 没有存储库代码在沙箱之外执行。
- 所有状态转换都是可见且可审计的。

## 8. 映射：参考行为 → ARTEX 实现

|参考行为| ARTEX 实施 |
| --- | --- |
| GitHub App webhook + 检查运行 |新`codereview/webhook.go` + `publish.go`； GitHub 应用程序安装存储在 `cr_repositories` |
|回购索引 + 调用图 | `codereview/index.go`;树上的符号 + 调用边；坚持`cr_symbols`/`cr_call_edges` |
|威胁模型+规则|重用 ARTEX 上下文 documents/task 上下文；添加 `.artex/rules.md` 加载程序 |
|污染发现| `codereview/analyze.go` 污点规则；存储 `taint_path` JSONB |
| Reviewer/validator 代理 | `codereview/review.go` + `validate.go`;重用 `llmpool` |
|动态验证| `codereview/dynamic.go`;重用`traffic`/intercept + 沙箱|
|分类状态机 |重用 `findings` 状态词汇或具有相同状态的 `cr_findings` |
|修复| `codereview/fix.go`; branch/PR 创建；在沙箱中运行测试 |
|重新测试 |重用 `finding_retests` 模式；添加 `verified_fixed`/`not_fixed` |
|松弛通知 |重用 `notify` |

## 9. 开放式问题

- 参考产品在服务器端使用哪种静态分析引擎？客户端证明 taint/call-graph 数据，但不证明引擎。
- PR 扫描是否始终经过 LLM 审核，还是仅在存在静态候选者时进行？型号和代理字段显示LLM审核正常。
- 存储库嵌入如何存储和刷新？ `embedding`/`similarity` 存在于一种发现变体中，但索引内部结构未知。
- PR 风险的确切 ranking/scoring 公式是什么？仅公开 `riskRating`、`severityCounts` 和评论叙述。
- 动态验证如何向客户应用程序进行身份验证？ `auth_instructions`（最多 2,000 个字符）和 `auth_verification_status` 已公开；浏览器自动化则不然。
- `Default`/`Legacy` 背后的模型提供商是什么？不存在于客户端捆绑包中。
- 连续红队计划如何运行、选择范围并将结果进行分类？主页对其进行了广告，但没有公共文档或客户端界面对其进行解释。

## 10. 来源

- REA 证据：`ev_455acd3a8b10796167f2499ac63b1e131a63e48e9696065a8b6633c6f9a47b3b`（经过身份验证的捆绑包）、`ev_f0d14c017237436a907624c1d8f4db8b7a81ee9309cfa2eb9cead52f6e9dcf9b`（静态应用程序图）、`ev_bb2c67fec41a43f211b557d91c9aff64e11b349cf641ca34ebbcc624a81d2d99`（仪表板屏幕截图）。
- 供应商文档：`code-review/overview`、`/code-review/config`、`/code-review/rules`、`/code-review/findings-feedback`、`/platform/automations/remediation`、`/white-box-pentest/overview`、`/api-reference/scans/create-scan`、`/api-reference/hfw/get-package-verdict`。
- 客户端捆绑包：应用程序的 `_nuxt/ba334sRx.js` 捆绑包和相关块；生成的消息 fields/enums 静态提取。缩小的函数名称不是原始类型名称。

## 11. 许可和使用

本文档是针对互操作性和研究的原始分析。参考产品是专有的；不要复制其代码、提示或资产。重建的字段名称是对公共客户端模式的事实观察。任何 ARTEX 实现都应根据此行为规范独立编写，并在重新分发之前检查 license/legal 兼容性。持续红队被宣传为第三种产品，但没有公开的技术文档；本文档将其内部结构视为未知且超出范围。
