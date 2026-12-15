# LLM 上下文大小遥测（P3.5 阶段 A）

仅测大小的逐调用遥测会为每次 `llmrec` 的 `Stream` 与 `Complete` 调用运行。它**默认开启**；
`ARTEX_CONTEXT_TELEMETRY=0|false|off|no` 可显式关闭，关闭后不再计算请求大小，也不向 PostgreSQL 写入任何行。

本阶段只测量上下文构成，不改变任何提示词、压缩策略或模型行为，因此阶段 B（`ARTEX_BOUNDED_CONTEXT`）与
阶段 C（`ARTEX_CACHE_PREFIX` / `ARTEX_COMPACTION_MEMO`）可以先基于真实数据评估。

---

## 配置

| 环境变量 | 取值 | 默认 |
|---|---|---|
| `ARTEX_CONTEXT_TELEMETRY` | `0`、`false`、`off`、`no` 关闭（不区分大小写）；其他任何值或未设置则保持开启 | 开启 |

遥测独立于 `llm_record`（`recordBodies`）运行：即使关闭了完整请求/响应正文记录，它仍然开启，且**不存储任何提示词、工具或消息内容**——
只存字节长度、计数、token 用量与元数据。

### 停止、保留与写入成本

遥测开启期间（默认），每次 LLM 调用都会向 `llm_context` 插入一行轻量记录（约 200 字节/行加索引项，不含正文），
因此该表每次补全调用增长一行。测量活动结束后，设置 `ARTEX_CONTEXT_TELEMETRY=0`（并重启）以停止所有写入与测量工作，
或定期清除旧行：

```sql
DELETE FROM llm_context WHERE ts < now() - interval '30 days';
```

---

## 测量语义（`llmrec.MeasureContext`）

每次启用的 `Stream` 与 `Complete` 调用都会在把组装好的 `llm.CompletionRequest` 交给内层提供方之前测量它，
并在完成或出错时向 `llm_context` 持久化一行（迁移 `0009_llm_context.sql`）：

- **`system_static_bytes` 与 `system_dynamic_bytes`**：
  - `norma` 的 `CompletionRequest.System` 是一组片段，`llm.joinSystem` 会对它们执行裁剪（`strings.TrimSpace`）、丢弃空片段，
    并用空行（`"\n\n"`）连接。`MeasureContext` 对每个切片应用完全相同的裁剪、丢空与 `"\n\n"` 连接规则。
  - 当 `DynamicBoundary > 0` 时，`System` 在 `b = min(DynamicBoundary, len(System))` 处切分：`System[:b]` 计入
    `system_static_bytes`，`System[b:]` 计入 `system_dynamic_bytes`。
  - 当 `DynamicBoundary <= 0` 时，没有提供方可见的缓存切分，因此整个 `System` 切片作为一个块计入
    `system_static_bytes`，`system_dynamic_bytes` 为 `0`。
  - **如此选择的原因**：把未切分的单块放入 `system_static_bytes`，可确保 `system_static_bytes + system_dynamic_bytes`
    始终等于系统总字节数，且 `system_dynamic_bytes` 只度量位于缓存断点之后的内容。该边界覆盖智能体的所有片段
    （`internal/agent/deferred.go` 设为 `len(system)`；目标分解器为其单个片段设为 1）。规划器、执行器、chat 与主智能体回合
    都开启不可信输出边界（默认开启），因此其后那一个片段是 `norma` 追加的常量说明（约 270 字节）；
    目标分解器不开启，因此其 `system_dynamic_bytes` 为 0。可选的 `ARTEX_CACHE_PREFIX` 执行器切分也把逐意图尾部移到边界之后。
- **`tool_count` 与 `tools_bytes`**：`len(req.Tools)` 与 `len(json.Marshal(req.Tools))`（无工具时为 `0`）。Go 的 `encoding/json` 会确定性排序 map 键。
- **`message_count`、`messages_user_bytes`、`messages_assistant_bytes`、`messages_other_bytes`、`last_message_bytes`**：
  每条 `llm.Message` 用 `len(json.Marshal(msg))` 度量并按角色（`user`、`assistant` 或其他）累加；
  `last_message_bytes` 是最后一条消息的序列化字节大小。
- **`tool_result_bytes`**：消息内 `tool_result` 内容块的序列化字节长度。作为 `messages_user_bytes` 的**信息性子集**报告
  （不计入划分分母，避免重复计数）。

### 按比例归因 token

本项目没有为每个提供方分别引入分词器，而是按字节比例逐调用计算各部分的真实 `input_tokens` 份额：

```text
total_bytes(call) = system_static_bytes + system_dynamic_bytes + tools_bytes
                  + messages_user_bytes + messages_assistant_bytes + messages_other_bytes

share(section) = SUM(input_tokens * (section_bytes / total_bytes))
               / SUM(input_tokens)          -- 仅统计 total_bytes > 0 且 input_tokens > 0 的调用
```

六个划分份额之和为 `1.0`。`cache_read_ratio = SUM(cache_read) / NULLIF(SUM(input_tokens), 0)`
（在 ARTEX/Norma 中，`input_tokens` 已包含缓存 token）。

---

## 查询与聚合

### HTTP 端点（需管理员 JWT，阶段 A 无界面）

```text
GET /api/llm/context/summary?days=30&top=20&task=<optional-task-id>
```

返回 `enabled`、`by_worker_model`（调用数、总计、`cache_read_ratio`、`input_p50`/`p90`/`p99`/`max`、
工具/消息/末条消息的平均大小，以及按比例计算的 `shares`），以及按总 `input_tokens` 排序的 `top_tasks`。

### 独立 SQL 查询（`psql`）

```sql
WITH base AS (
    SELECT *,
           (system_static_bytes + system_dynamic_bytes + tools_bytes
            + messages_user_bytes + messages_assistant_bytes + messages_other_bytes) AS total_bytes
    FROM llm_context
    WHERE ts >= now() - interval '30 days'
)
SELECT COALESCE(NULLIF(worker,''), '(unknown)') AS worker,
       COALESCE(NULLIF(model,''), '(unknown)')  AS model,
       COUNT(*)                                  AS calls,
       SUM(input_tokens)                         AS input_tokens,
       ROUND((SUM(cache_read)::numeric / NULLIF(SUM(input_tokens), 0))::numeric, 3) AS cache_read_ratio,
       PERCENTILE_CONT(0.50) WITHIN GROUP (ORDER BY input_tokens) AS p50_input,
       PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY input_tokens) AS p90_input,
       PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY input_tokens) AS p99_input,
       ROUND((SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens * (system_static_bytes::double precision / total_bytes) ELSE 0 END)
             / NULLIF(SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens::double precision ELSE 0 END), 0))::numeric, 3) AS share_sys_static,
       ROUND((SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens * (system_dynamic_bytes::double precision / total_bytes) ELSE 0 END)
             / NULLIF(SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens::double precision ELSE 0 END), 0))::numeric, 3) AS share_sys_dynamic,
       ROUND((SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens * (tools_bytes::double precision / total_bytes) ELSE 0 END)
             / NULLIF(SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens::double precision ELSE 0 END), 0))::numeric, 3) AS share_tools,
       ROUND((SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens * (messages_user_bytes::double precision / total_bytes) ELSE 0 END)
             / NULLIF(SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens::double precision ELSE 0 END), 0))::numeric, 3) AS share_user,
       ROUND((SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens * (tool_result_bytes::double precision / total_bytes) ELSE 0 END)
             / NULLIF(SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens::double precision ELSE 0 END), 0))::numeric, 3) AS share_tool_result_subset,
       ROUND((SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens * (messages_assistant_bytes::double precision / total_bytes) ELSE 0 END)
             / NULLIF(SUM(CASE WHEN total_bytes > 0 AND input_tokens > 0 THEN input_tokens::double precision ELSE 0 END), 0))::numeric, 3) AS share_assistant
FROM base
GROUP BY 1, 2
ORDER BY input_tokens DESC;
```

---

## 阶段 A 基线报告与对阶段 B、C 的建议

> **测量范围说明**：本次本地验证环境未执行任何真实生产的 LLM 运行。下列数字来自 `internal/data/db/llm_context_test.go` 中
> 可复现的代表性夹具（`TestLLMContextRepresentativeFixtureReport`），参数取自 ARTEX 真实的 `plannerSystem`（约 12.5 KiB）、
> `workerSystem`（约 11 KiB）、工具 schema 集合（14–16 个工具，约 9–10.5 KiB）、5 轮规划（每轮 2 个回合）、
> 以及 2 个执行器意图（每个 10 个回合，含 3.5–8.5 KiB 的 Bash/工具输出），并结合对 `internal/agent/planner.go`、`internal/agent/worker.go`、
> `internal/agent/prompt.go` 与 `internal/agent/deferred.go` 的静态审计。运维人员应在默认开启阶段 B 或 C 之前，
> 先用 `ARTEX_CONTEXT_TELEMETRY=1` 采集 3–5 个真实任务。

### 代表性夹具分解

| 通道 / 模型 | 调用数 | 输入总量 | p50 / p90 / 最大值 | 缓存读取比 | `sys_static` | `sys_dynamic` | `tools` | `user`（`tool_result` 子集） | `assistant` |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `worker` / `claude-sonnet-4` | 20 | 299,000 | 15,075 / 21,535 / 22,525 | 84.9% | 18.4% | 0.0% | 17.6% | 57.3%（`46.4%`） | 6.8% |
| `planner` / `claude-sonnet-4` | 10 | 79,060 | 7,906 / 8,971 / 9,387 | 48.5% | 39.5% | 0.0% | 29.1% | 29.2%（`0.7%`） | 2.2% |

### 明确的建议

#### 阶段 B —— 有界上下文（`ARTEX_BOUNDED_CONTEXT`）
- **建议：推进（先以可选方式开启），对深度 `worker` 运行的收益最大。**
- **预期收益**：在代表性 worker 轨迹中，`messages_user` 占总输入 token 的 **57.3%**，其中**仅 `tool_result` 输出就占 46.4%**
  （且在长 Bash/扫描器会话中随回合呈二次增长）。对执行器上的旧工具输出做有界/压缩（保留近期回合原文，
  对陈旧 `tool_result` 载荷做摘要/截断）直指最大的单一 token 消耗源（10–30 回合的执行器上现实可减少 25–45% 输入 token，
  并降低 p90/p99 时延）。
- **风险**：激进裁剪早期工具输出可能丢掉利用链衔接或证据绑定所需的凭据、端点或精确错误行；在活跃的多回合会话中
  修改早期消息**会使提示词缓存前缀失效**（若触发过于频繁，会把廉价的 `cache_read` 回合变成未缓存的重预填充）。
  请只在显式压缩边界处做有界处理，或在插入时就把大的 `tool_result` 正文外置到缓存前缀之外。

#### 阶段 C —— 缓存前缀稳定化（`ARTEX_CACHE_PREFIX` / `ARTEX_COMPACTION_MEMO`）
- **建议：对 `worker` 做精准的前缀切分（`ARTEX_CACHE_PREFIX`）可以推进；修改之前，先用真实的 `ARTEX_CONTEXT_TELEMETRY=1`
  数据验证 `planner` 的跨轮缓存行为与 `ARTEX_COMPACTION_MEMO`。**
- **各通道系统提示词的实际波动（内置提示词）**：

  在生产中，`system_dynamic` 只包含那条常量不可信输出说明（约 270 字节，限开启该边界的通道），因为
  `internal/agent/deferred.go` 总是设置 `DynamicBoundary = len(system)`；可选的 `ARTEX_CACHE_PREFIX` 执行器切分把它设为 1，
  并把逐意图尾部移到其后。表中的 0.0% 来自代表性夹具（`TestLLMContextRepresentativeFixtureReport`），该夹具未建模
  `system_dynamic`。审计 `internal/agent/worker.go` 与 `internal/agent/planner.go` 中的内置模板与组装逻辑，可以看出实际变化的部分：

  | 通道 | 任务内稳定 | 逐意图 / 逐轮波动 |
  |---|---|---|
  | `worker` | 基础 `workerDefaultTmpl`（`ProxyAddr`、`DataDir`）、`untrustedContentTail`、`workerTrafficBlock`、`noiseProfileBlock`、`frameLessonsBlock`（任务级）、`constraintBlock`（任务级，除非运维人员修改约束）、`def.FindingGuidance`、`<available-deferred-tools>` | `workerArtifactSpec(runDir)`（`tasks/<id>/i<intentID>`）、`renderIntentTask(intent)`、意图目标资产 JSON 块、收尾启动指令 |
  | `planner` | `plannerSystem`（`goal`、`dataDir`、`workDir`/`taskDir`、`untrustedDataRules`、`artifactSpec(taskDir)`、`noiseProfileBlock`）、`frameLessonsBlock`、`def.FindingGuidance`、`<available-deferred-tools>` | `constraintBlock(ts)` 每轮重新计算（除非运维人员修改约束，否则稳定；情境图概览已在用户回合中） |
  | 仅自定义提示词 | — | `{{.Now}}`（`internal/agent/prompt.go:46`，1 秒分辨率）。内置模板**不**引用 `{{.Now}}`（Go 的 `text/template` 会忽略未使用的 `Now` 字段）；只影响显式使用 `{{.Now}}` 的运维自定义提示词。 |

- **预期收益**：
  - **`worker` 第 1 回合缓存复用（真实、有代码支撑）**：目前 `workerArtifactSpec(runDir)` 被拼接进单个 `sysBody`，
    位于 `noiseProfileBlock`、经验教训、约束、`renderIntentTask(intent)` 与目标资产块之前，因此每个同级 worker 生成
    都会从 `runDir` 起破坏提示词缓存。阶段 C 中交付的最小 `ARTEX_CACHE_PREFIX=1` 切分把前缀放在
    `workerArtifactSpec(runDir)`（`body` + `untrustedContentTail` + `workerTrafficBlock`）之前，位于 `DynamicBoundary = 1`（`system_static`）**之前**，
    并把从 `workerArtifactSpec(runDir)` 起的全部内容（`workerArtifactSpec(runDir)` + `noiseProfileBlock` + 经验教训 + 约束 +
    `renderIntentTask(intent)` + 目标资产 JSON + 收尾启动行 + `def.FindingGuidance` + `<available-deferred-tools>`）
    按原始顺序放在 `DynamicBoundary = 1`（`system_dynamic`）**之后**。这使可见的拼接提示词逐字节不变，
    并让意图在 `System` 内免于被压缩，同时允许同一任务中的同级 worker 在第 1 回合共享缓存的
    `system_static + tools` 前缀（在夹具中，`system + tools` 占执行器输入总量的 36.0%，占第 1 回合输入的约 76.8%，
    即 21.5 KiB / 28.0 KiB，但夹具未单独隔离逐意图后缀；请在线测量实际可共享前缀）。把其余任务稳定块
    （`noiseProfileBlock`、经验教训、约束、`def.FindingGuidance`、`<available-deferred-tools>`）移到边界之前
    需要相对 `workerArtifactSpec(runDir)` 重排章节，属于本 PR 之外的潜在未来优化。
  - **`planner` 跨轮缓存比例（未验证假设）**：上述夹具假设每个规划轮次第 1 回合都缓存未命中（得到 48.5%），
    这**并未**被内置代码证实，因为 `plannerSystem` 在任务内是稳定的。真实的跨轮未命中仍可能来自提供方缓存 TTL
    在轮次间过期、约束修改或工具 RAG 工具列表变动——请把任何规划器缓存收益当作需要先用 `ARTEX_CONTEXT_TELEMETRY=1`
    在真实任务上度量的假设，而不是已证明的节省。
- **风险**：`worker` 的 `ARTEX_CACHE_PREFIX` 切分风险低（使用 `norma` 既有 `DynamicBoundary` 契约的纯边界切分，
  零文本重排；使用 `{{.Now}}` 的自定义提示词仍是显式边界情况）。`ARTEX_COMPACTION_MEMO` 风险中等（注入压缩备忘会改变
  模型推理连续性，且只在反复触发压缩的任务上才有收益——请先用真实的 `ARTEX_CONTEXT_TELEMETRY=1` 数据验证）。

---

## 阶段 C：执行器缓存前缀切分（`ARTEX_CACHE_PREFIX`）

`ARTEX_CACHE_PREFIX`（**默认开启**；设为 `0`、`false`、`off` 或 `no`，不区分大小写，即可关闭）仅对 **`worker`** 通道
启用最小化、零重排的系统提示词切分，使同一任务中的同级 worker 共享可缓存的静态前缀，同时不改变模型可见文本：

- **静态片段（`System[0]`，位于 `DynamicBoundary = 1` 之前）**：`body + untrustedContentTail + workerTrafficBlock`。
- **动态片段（`System[1]`，位于 `DynamicBoundary = 1` 之后）**：`workerArtifactSpec(runDir) + noiseProfileBlock + lessons + constraints + renderIntentTask(intent) + target assets + launch instruction + FindingGuidance + <available-deferred-tools>`（保持原始顺序）。`workerArtifactSpec` 开头的前导 `"\n\n"` 被吸收，因为提供方以 `"\n\n"` 连接片段，使 `strings.Join(System, "\n\n")` 与旧版未切分提示词逐字节一致。
- **关闭 / 不变**：设置 `ARTEX_CACHE_PREFIX=0` 会恢复旧版未切分片段与 `DynamicBoundary`。`planner`、`mainagent`、`chat` 与 `goals` 无论该开关如何都完全不变。
- **自定义提示词注意事项**：切分只覆盖从 `workerArtifactSpec(runDir)` 开始的内置后缀。若运维人员在数据库中把 `worker` 提示词自定义为包含 `{{.Now}}`（1 秒分辨率），该时间戳仍留在 `System[0]` 内，会使静态前缀在多次生成之间波动。
- **测量实际影响**：在真实任务上启用 `ARTEX_CONTEXT_TELEMETRY=1`，并通过 `GET /api/llm/context/summary` 比较 `system_static` / `system_dynamic` 份额与 `cache_read_ratio`。