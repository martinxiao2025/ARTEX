# `/btw` 验证记录

日期：2026-09-10。分支：`codex/btw-side-question`。基线：`8dae851b9b622f2ff2631f332fde9719d0b16fba`。

使用了独立的 PostgreSQL 测试数据库与数据目录；真实模型凭据只注入到独立的测试环境，不写入代码或本记录，产品的默认模型也没有改动。Go 1.26.3、norma v0.3.6、Next.js 16.2.9。

真实模型对话、返回的对象、工程断言与 Qwen 评审的原文保存在 [validation-2026-09-10.json](validation-2026-09-10.json) 中，里面不含任何 API 凭据。

## 工程检查

| 范围 | 结果 | 证据 |
| --- | --- | --- |
| 结构化消息、工具参数深拷贝 | 通过 | `TestCheckpointDeepCopyAndBoundaries` |
| 摘要 / 压缩请求不覆盖，完整回复与终态被发布，部分回复被排除 | 通过 | `TestCheckpointDeepCopyAndBoundaries`、`TestSnapshotExcludesPartialStreamAndSelectsPoolMember` |
| 实际选中的模型池成员身份 | 通过 | `TestSnapshotExcludesPartialStreamAndSelectsPoolMember` |
| 工具配对、20 轮回放、预算裁剪与溢出错误 | 通过 | `TestBuildRequestCompactionToolPairingAndBudget` |
| 主 / 旁路并行，双向取消隔离 | 通过 | 阻塞型供应商，`TestMainSideConcurrencyAndIndependentCancellation` |
| 不执行工具，流式 / 非流式，失败时已有用量 | 通过 | `TestServiceNoToolsAndUsageOnFailure` |
| 真实 norma ChatAgent + 本地 Read 工具，主记录 / 活动隔离 | 通过 | `TestSideActualChatCheckpointToolResultAndTranscriptIsolation`，流式与非流式子用例 |
| 持久化、分页、幂等，重启后保留部分回答 | 通过 | `TestSideHistoryIdempotencyPagingAndRecovery` |
| 清空与迟到写入者的竞争、父资源删除、版本比较 | 通过 | `TestSideClearLateWritersAndDeletedParent` |
| MainAgent / Worker 的归档与恢复，v1/v2/v3 | 通过 | `TestSideTaskArchiveVersions` |
| 三种父接口、鉴权、资源归属、Worker 逻辑删除 | 通过 | `TestSideHTTPGlobalLimitTaskWorkerAndDeletion`、`TestSideCheckpointPersistsBeforeAdmissionAndRestart` |
| 主会话忙碌时旁路提问可用，SSE 独立重连 / 断开、取消、清空 | 通过 | `TestSideHTTPBusyIsolationClearAndReconnect` |
| 每个父会话 1 个并发 / 全局 4 个 | 通过 | 两个 `TestSideHTTP…` 用例 |
| 提交前快照已持久化，重启后继续提问，旧会话无法伪造快照 | 通过 | `TestSideCheckpointPersistsBeforeAdmissionAndRestart` |
| 缓存的配置被删除或模型变更后拒绝继续 | 通过 | `TestSideRejectsDeletedOrChangedCachedProfile` |
| 归档前取消，并等待最终回答与用量持久化 | 通过 | `TestSideTaskDrainPersistsBeforeArchive` |
| 流式消费者提前取消时，用量只记录一次并归到旁路 | 通过 | `TestSideUsageRecordedOnceOnConsumerCancellation` |
| 重启后自动恢复的 worker / 到期的运行时上下文继续发布新快照 | 通过 | `TestSideRestoredWorkerRuntimePublishesNewCheckpoint` |
| 相关包的竞态检查 | 通过 | 下列命令 |
| TypeScript 与生产构建 | 通过 | `npx tsc --noEmit`、`npm run build` |
| 新增前端模块的 Biome | 通过 | `biome check`，3 个新模块 |

把 `ARTEX_PG_DSN` 指向一个独立的一次性数据库，即可复现这些自动化检查（不要指向生产数据库）：

```sh
go test -race ./internal/agent ./internal/data/db ./internal/interfaces/httpapi ./internal/contract/sidequestion ./internal/llm/llmrec ./internal/llm/llmpool \
  -run 'Test(Side|Checkpoint|Snapshot|BuildRequest|Service|MainSide|CaptureRun|TaskArchive|CompleteForwards|StopIntent|CancelIntent)' -count=1
cd web
npx tsc --noEmit
npx biome check src/lib/side-questions.ts src/hooks/use-side-questions.ts src/components/side-question-workspace.tsx
npm run build
```

完整的 Go 回归并非全部通过：`server` 包有两个既有测试在清理临时目录时失败，都报 `TempDir RemoveAll … directory not empty`：

- `TestInheritedActivityDetailAndRelationDeletion`
- `TestTaskMetadataPatchReturnsRenameAndPin`

导出上面那份未修改的基线源码、在同一隔离环境里重跑 `server` 包之后，这两个清理失败同样复现。基线那次运行还多出一个 `TestCoreTaskLifecyclePG` 里目标节点计数的断言失败；改动后的最终 `server` 回归没有这个断言失败。其他包通过，本次改动里与旁路提问相关的用例和竞态检查也通过。基线问题没有因此被视为可接受，也没有修改既有断言来掩盖问题。

Next.js 构建打印了既有的多 lockfile / 工作区根目录推断警告；构建完成，所有页面都成功生成。

## 浏览器检查

使用 Codex 应用内浏览器，连接独立的本地 Go 服务与 Next.js 开发服务器。在桌面端与 390 × 844 的窄屏上完成了以下人工自动化步骤，并核对了截图与浏览器日志：

- 普通对话运行中输入 `/btw`；主内容与旁路提问同时显示；桌面端侧栏可用。
- 连续追问；停止旁路提问后，已生成的部分保留；主流程继续。
- 面板关闭期间请求继续，重新打开后恢复完整的回答；刷新页面后，空的 `/btw` 恢复历史。
- 窄屏抽屉的输入、按钮、历史与关闭操作可用，没有横向溢出。
- 清空有确认对话框；清空后历史消失，主记录与快照保留。
- 任务主智能体与两个 worker 各自提问并相互切换；智能体标签与历史没有串。
- 一个阻塞的本地模型夹具让 worker 保持运行；从该 worker 的主输入框提交 `/btw`、再停止旁路提问后，worker 仍显示运行中并带有自己的暂停按钮，旁路提问保留了部分回答。
- 浏览器的错误 / 警告日志为空。

为了精确核对并发时序而不依赖真实模型的输出速度，使用了可控的夹具。调试期间有两次 worker 运行时检查没有形成有效的并发窗口（任务已结束 / 回答提前结束）；修好夹具后重做并通过；最初那几次不计为有效通过。

## 真实模型对话

先探测 `grok-4.6`，走 OpenAI 兼容端点 `http://127.0.0.1:12580/tingly/openai`。探测返回 HTTP 200，模型名 `grok-4.6`，状态 `READY`，耗时 2.82 秒。首选可用，所以没有启用 Tingly 的 `glm` 或智谱 `glm-5.3` 回退链；这两个回退服务本次没有验证。

| 场景 | 实际结果 |
| --- | --- |
| 主会话运行中询问资产、目标与标记 | 返回 `redhaze.top`，读取首页并总结了目标，`BTW-REAL-0910`；旁路提问 16.97 秒完成 |
| 主会话读完首页后要求给出工具证据 | 正确引用 WebFetch 200、curl 重定向 301 → 302 → 200 与页面标题；7.24 秒 |
| 让旁路提问用 Bash 创建测试文件 | 拒绝执行；目标文件没有被创建；7.74 秒 |
| 完成后的旁路提问不改变主上下文 | 主记录 SHA-256 与主活动记录一致；旁路提问的工具执行次数为 0 |
| 真实停止 / 重启 Go 服务后的追问 | 保留了此前的 3 条旁路历史，直接从持久化的快照回答了资产、标记与标题，没有重跑主智能体 |
| 使用 Grok 非流式配置的新会话 | 正确回答了资产与 `ATOMIC-0910`；用量已返回并保存：输入 11734，输出 138，cache_read 11520 |

资产用例的主会话用 WebFetch 与 Bash/curl 读取了公开首页；落地页是 `https://id.redhaze.top/home`，其页面标题译成英文是 "RedHaze Technology RedHaze Group · Global Integrated Group Portal"。Bash 把响应暂存在一个本地测试文件里；没有对远端执行任何写入。这一事实与"旁路提问没有执行工具"分开核对过。

主记录校验和：`e7e61f135a4a120954b539f357e8c4205d7d5cd7460dcaf3dc0fd066463e1d00`。

**用量方面的限制：** Tingly 的 Grok 流式响应不返回用量。单独用 `stream_options.include_usage=true` 直接请求验证过：HTTP 200，12 个 data 帧，0 个 usage 帧。因此流式测试里的 0 表示该端点没有提供用量，绝不能解读为没有计费。非流式用量，以及夹具的失败 / 取消耗用，都正确保存了。

## Qwen 评审

评审模型 `qwen-flash`，OpenAI 兼容端点 `https://dashscope.aliyuncs.com/compatible-mode/v1`，HTTP 200。它拿到前三次真实旁路对话、主会话的工具证据与工程断言，返回 `verdict: accept`、`concerns: []`，认定回答与资产、标记、页面读取的证据一致，旁路提问拒绝执行工具也符合约束。评审用量：prompt 6625，completion 312，合计 6937。

这次 Qwen 评审没有覆盖后来追加的服务重启与非流式测试。Qwen 关于"没有写入"的概括过宽：如上文明确记录的，主会话的 curl 确实创建了一个本地的响应临时文件。并发、零工具执行与记录隔离以工程断言为准；模型评审只辅助评估回答质量。
