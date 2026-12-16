# LLM 上下文大小遥测（P3.5 A 阶段）

仅大小每次调用遥测针对每个 `llmrec` `Stream` 和 `Complete` 调用运行。它**默认开启**； `ARTEX_CONTEXT_TELEMETRY=0|false|off|no` 显式禁用它，然后不会运行请求大小调整，也不会向 PostgreSQL 写入任何行。

此阶段在不更改任何提示、压缩策略或模型行为的情况下测量上下文组合，因此可以首先根据实数评估阶段 B (`ARTEX_BOUNDED_CONTEXT`) 和 C (`ARTEX_CACHE_PREFIX` / `ARTEX_COMPACTION_MEMO`)。

---

## 配置

|环境变量 |价值观 |默认 |
|---|---|---|
| `ARTEX_CONTEXT_TELEMETRY` | `0`、`false`、`off`、`no` 禁用它（不区分大小写）；其他任何内容或未设置的内容都会使其保持打开状态 |上 |

遥测独立于 `llm_record` (`recordBodies`) 运行：即使禁用完整的 request/response 身体记录，它也会保持开启状态，并且存储 **不提示、工具或消息内容** — 仅存储字节长度、计数、令牌使用情况和元数据。

### 停止、保留和写入成本

当遥测打开（默认）时，每个 LLM 调用都会将一个轻量级 `INSERT` 引入 `llm_context`（约 200 个 bytes/row 加上索引条目，无主体），因此每次完成调用该表都会增长一行。测量活动完成后设置 `ARTEX_CONTEXT_TELEMETRY=0` （并重新启动）以停止所有写入和大小调整工作，或定期清除旧行：

```sql
DELETE FROM llm_context WHERE ts < now() - interval '30 days';
```

---

## 测量语义 (`llmrec.MeasureContext`)

每个启用的 `Stream` 和 `Complete` 调用都会在将组装的 `llm.CompletionRequest` 传递给内部提供程序之前测量它，并在完成或出错时将一行保留到 `llm_context`（迁移 `0009_llm_context.sql`）：

- **`system_static_bytes` & `system_dynamic_bytes`**:
  - `norma` 的 `CompletionRequest.System` 是 `llm.joinSystem` 修剪 (`strings.TrimSpace`)、空时删除并与空行连接 (`"\n\n"`) 的段切片。 `MeasureContext` 对每个切片应用完全相同的修剪、drop-empty 和 `"\n\n"` 连接规则。
  - 当 `DynamicBoundary > 0` 时，`System` 在 `b = min(DynamicBoundary, len(System))` 处拆分：`System[:b]` 被测量为 `system_static_bytes`，`System[b:]` 被测量为 `system_dynamic_bytes`。
  - 当 `DynamicBoundary <= 0` 时，没有提供者可见的缓存分割，因此整个 `System` 切片被测量为 `system_static_bytes` 中的一个块，并且 `system_dynamic_bytes` 是 `0`。
  - **为什么选择**：将单个未分割块放在 `system_static_bytes` 中可确保 `system_static_bytes + system_dynamic_bytes` 始终等于系统总字节数，并且 `system_dynamic_bytes` 仅测量缓存断点之后的内容。边界覆盖代理的所有段（`agent/deferred.go` 设置 `len(system)`；目标分解器为其单个段设置 1）。 Planner、Worker、Chat 和 Main Agent 打开不可信输出边界（默认情况下打开），因此它们后面的一段是附加的常量注释 `norma`（大约 270 字节）；目标分解器没有，所以它的 `system_dynamic_bytes` 是 0。选择加入的 `ARTEX_CACHE_PREFIX` 工作分割也会将每个意图的尾部移动到边界之后。
- **`tool_count` 和 `tools_bytes`**：`len(req.Tools)` 和 `len(json.Marshal(req.Tools))`（无工具时为 `0`）。 Go 的 `encoding/json` 确定性地对映射键进行排序。
- **`message_count`、`messages_user_bytes`、`messages_assistant_bytes`、`messages_other_bytes`、`last_message_bytes`**：每个 `llm.Message` 由 `len(json.Marshal(msg))` 测量并按角色累加（`user`、`assistant` 或其他）； `last_message_bytes` 是最终消息的序列化字节大小。
- **`tool_result_bytes`**：消息内 `tool_result` 内容块的序列化字节长度。报告为 `messages_user_bytes` 的**信息子集**（不添加到分区分母，避免重复计算）。

### 按比例分配代币归属

每个部分的实际 `input_tokens` 份额不是按提供者分词器交付，而是按字节比例在每次调用时计算：

```text
total_bytes(call) = system_static_bytes + system_dynamic_bytes + tools_bytes
                  + messages_user_bytes + messages_assistant_bytes + messages_other_bytes

share(section) = SUM(input_tokens * (section_bytes / total_bytes))
               / SUM(input_tokens)          -- over calls with total_bytes > 0 and input_tokens > 0
```

六个分区份额之和为 `1.0`。 `cache_read_ratio = SUM(cache_read) / NULLIF(SUM(input_tokens), 0)`（在 ARTEX/Norma 中，`input_tokens` 已包含缓存令牌）。

---

## 查询与聚合

### HTTP 端点（需要管理员 JWT，A 阶段没有 UI）

```text
GET /api/llm/context/summary?days=30&top=20&task=<optional-task-id>
```

返回 `enabled`、`by_worker_model`（调用、总计、`cache_read_ratio`、`input_p50`/`p90`/`p99`/`max`、平均 tool/message/last-message 大小和按比例 `shares`）和按总计 `input_tokens` 排序的 `top_tasks`。

### 独立 SQL 查询 (`psql`)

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

## A 阶段基线报告和 B 阶段和 C 阶段建议

> **测量范围注释**：在此本地验证环境中未执行实时生产 LLM 运行。下图来自 `db/llm_context_test.go` (`TestLLMContextRepresentativeFixtureReport`) 中的可重现代表性夹具，参数化自 ARTEX 的实际 `plannerSystem` (~12.5 KiB)、`workerSystem` (~11 KiB)、工具模式集（14–16 个工具，~9–10.5 KiB）、5 轮规划器（2 圈）每个），以及 2 个工作意图（每个具有 3.5–8.5 KiB Bash/tool 输出 10 个回合），并结合 `agent/planner.go`、`agent/worker.go`、`agent/prompt.go` 和 `agent/deferred.go` 的静态审核。在默认情况下打开阶段 B 或 C 之前，操作员应使用 `ARTEX_CONTEXT_TELEMETRY=1` 捕获 3-5 个实际任务。

### 代表性夹具分解

|车道/型号|来电 |总投入| p50 / p90 / 最大 |缓存读取比率| `sys_static` | `sys_dynamic` | `tools` | `user`（`tool_result` 子集）| `assistant` |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `worker` / `claude-sonnet-4` | 20 | 299,000 | 15,075 / 21,535 / 22,525 | 84.9% | 18.4% | 0.0% | 17.6% | 57.3% (`46.4%`) | 6.8% |
| `planner` / `claude-sonnet-4` | 10 | 79,060 | 7,906 / 8,971 / 9,387 | 48.5% | 39.5% | 0.0% | 29.1% | 29.2% (`0.7%`) | 2.2% |

### 明确的建议

#### B 阶段 — 有界上下文 (`ARTEX_BOUNDED_CONTEXT`)
- **建议：继续（首先选择加入），深度 `worker` 运行时最高 ROI。**
- **预期收益**：在代表性工作轨迹中，`messages_user` 占总输入代币的 **57.3%**，其中 **`tool_result` 输出单独代表 46.4%**（并且在长 Bash/scanner 会话的回合中呈二次方增长）。 Bounding/compacting 旧工具对工作人员的输出（逐字保留最近的轮次和 summarizing/truncating 陈旧的 `tool_result` 有效负载）目标是最大的单个令牌接收器（10-30 轮工作人员的实际输入令牌减少 25-45%，并降低 p90/p99 延迟）。
- **风险**：对早期工具输出的积极修剪可能会删除漏洞利用链或证据绑定所需的凭据、端点或确切错误行，并在实时多轮会话中改变早期消息**使提示缓存前缀无效**（如果触发过于频繁，则将廉价的 `cache_read` 变成未缓存的重新预填充）。仅在显式压缩边界处绑定，或者在插入时在进入缓存前缀之前溢出大型 `tool_result` 主体。

#### C 阶段 — 缓存前缀稳定 (`ARTEX_CACHE_PREFIX` / `ARTEX_COMPACTION_MEMO`)
- **建议：继续进行手术 `worker` 前缀分割 (`ARTEX_CACHE_PREFIX`)；在更改之前，使用实时 `ARTEX_CONTEXT_TELEMETRY=1` 数据验证 `planner` 跨轮缓存行为和 `ARTEX_COMPACTION_MEMO`。**
- **实际系统按泳道提示波动性（内置提示）**：

  在生产中，`system_dynamic` 仅保留恒定的不受信任输出注释（大约 270 字节，在打开该边界的通道上），因为 `agent/deferred.go` 始终设置 `DynamicBoundary = len(system)`；选择加入的 `ARTEX_CACHE_PREFIX` 工作线程分割将其设置为 1 并将每个意图尾部移到其后面。表中的 0.0% 来自代表性夹具 (`TestLLMContextRepresentativeFixtureReport`)，它不对 `system_dynamic` 建模。审核 `agent/worker.go` 和 `agent/planner.go` 中的内置模板和程序集会显示实际的差异：

  |车道 |每个任务都稳定 |每轮意向波动|
  |---|---|---|
  | `worker` | Base `workerDefaultTmpl` (`ProxyAddr`, `DataDir`), `untrustedContentTail`, `workerTrafficBlock`, `noiseProfileBlock`, `frameLessonsBlock` (任务级), `constraintBlock` (任务级, 稳定除非操作员编辑约束), `def.FindingGuidance`, `<available-deferred-tools>` | `workerArtifactSpec(runDir)` (`tasks/<id>/i<intentID>`)、`renderIntentTask(intent)`、意图目标资产 JSON 块、关闭启动指令 |
  | `planner` | `plannerSystem` (`goal`、`dataDir`、`workDir`/`taskDir`、`untrustedDataRules`、`artifactSpec(taskDir)`、`noiseProfileBlock`)、`frameLessonsBlock`、`def.FindingGuidance`、`<available-deferred-tools>` | `constraintBlock(ts)` 每轮都会重新计算（除非操作员更改约束，否则稳定；情境图概述已经存在于用户回合中）|
  |仅自定义提示 | — | `{{.Now}}`（`agent/prompt.go:46`，1 秒分辨率）。内置模板**不**引用 `{{.Now}}` （Go 的 `text/template` 忽略未使用的 `Now` 字段）；它仅影响显式使用 `{{.Now}}` 的操作员自定义提示。 |

- **预期收益**：
  - **`worker` 第 1 轮缓存重用（真实，代码支持）**：今天，`workerArtifactSpec(runDir)` 在 `noiseProfileBlock`、课程、约束、`renderIntentTask(intent)` 和目标资产块之前连接成单个 `sysBody`，因此每个同级工作线程生成都会从 `runDir` 开始破坏提示缓存。 C 阶段提供的最小 `ARTEX_CACHE_PREFIX=1` 拆分将前缀放在 `workerArtifactSpec(runDir)` (`body` + `untrustedContentTail` + `workerTrafficBlock`) **之前** `DynamicBoundary = 1` (`system_static`) 之前，并保留从 `workerArtifactSpec(runDir)` 开始的所有内容 (`workerArtifactSpec(runDir)` + `noiseProfileBlock` + 课程 + 约束 + `renderIntentTask(intent)` + 目标资产 JSON + 结束发射线 + `def.FindingGuidance` + `<available-deferred-tools>`) **在** `DynamicBoundary = 1` (`system_dynamic`) 之后，按其原始顺序。这使可见的连接提示字节保持相同，并保持意图免受 `System` 内部压缩，同时允许同一任务中的同级工作人员在第 1 轮共享缓存的 `system_static + tools` 前缀（在固定装置中，`system + tools` 是聚合工作人员输入的 36.0% 和第 1 轮输入的 ~76.8%，21.5 KiB / 28.0 KiB，尽管该装置不会隔离每个意图的后缀；实时测量确切的可共享前缀）。在边界之前移动剩余的任务稳定块（`noiseProfileBlock`、教训、约束、`def.FindingGuidance`、`<available-deferred-tools>`）将需要相对于 `workerArtifactSpec(runDir)` 重新排序部分，并作为此 PR 之外的潜在未来优化。
  - **`planner` 跨轮缓存比率（未经验证的假设）**：上面的装置假设每个规划器轮次都有第 1 轮缓存未命中（产生 48.5%），内置代码**未**证明这一点，因为 `plannerSystem` 每个任务都是稳定的。真正的跨轮次失误仍然可能因轮次之间的提供者缓存 TTL 到期、约束编辑或工具 RAG 工具列表搅动而发生 - 将任何规划器缓存增益视为在实际任务上使用 `ARTEX_CONTEXT_TELEMETRY=1` 进行测量的假设，而不是经过验证的节省。
- **风险**：`worker` `ARTEX_CACHE_PREFIX` 拆分的风险较低（使用 `norma` 的现有 `DynamicBoundary` 合约进行纯边界拆分，文本重新排序为零；使用 `{{.Now}}` 的自定义提示保持明确的边缘情况）。 `ARTEX_COMPACTION_MEMO` 的中等（注入压缩备忘录会改变模型推理的连续性，并且仅对重复触发压缩的任务有效 - 首先使用实时 `ARTEX_CONTEXT_TELEMETRY=1` 数据进行验证）。

---

## 阶段 C：工作线程缓存前缀分割 (`ARTEX_CACHE_PREFIX`)

`ARTEX_CACHE_PREFIX`（**默认打开**；设置为 `0`、`false`、`off` 或 `no`，不区分大小写，选择退出）仅对 **`worker`** 通道启用最小的零重新排序系统提示分割，以便同一任务中的兄弟工作人员共享可缓存的静态前缀，而不更改模型可见的文本：

- **静态段（`System[0]`，在 `DynamicBoundary = 1` 之前）**：`body + untrustedContentTail + workerTrafficBlock`。
- **动态段（`System[1]`，在`DynamicBoundary = 1`之后）**：`workerArtifactSpec(runDir) + noiseProfileBlock + lessons + constraints + renderIntentTask(intent) + target assets + launch instruction + FindingGuidance + <available-deferred-tools>`（完全按照原始顺序）。 `workerArtifactSpec` 中的前导 `"\n\n"` 被吸收，因为提供程序将段与 `"\n\n"` 连接，使 `strings.Join(System, "\n\n")` 字节与旧的未分割提示相同。
- **选择退出/不变**：设置 `ARTEX_CACHE_PREFIX=0` 会恢复旧版未分割段和 `DynamicBoundary`。无论标志如何，`planner`、`mainagent`、`chat` 和 `goals` 都完全不变。
- **自定义提示警告**：拆分仅涵盖从 `workerArtifactSpec(runDir)` 开始的内置后缀。如果操作员在数据库中自定义 `worker` 提示以包含 `{{.Now}}`（1 秒分辨率），则该时间戳保留在 `System[0]` 内，并且将使静态前缀在生成过程中保持易失性。
- **测量实时影响**：在实际任务中启用 `ARTEX_CONTEXT_TELEMETRY=1` 并通过 `GET /api/llm/context/summary` 比较 `system_static` / `system_dynamic` 份额和 `cache_read_ratio`。
