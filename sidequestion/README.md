# ARTEX `/btw`

常规聊天、任务 MainAgents 和当前任务自己的 Workers 支持独立的附带问题。在主输入框中输入`/btw question`提交；空的 `/btw` 或“附带问题”按钮可打开历史记录。桌面使用可调整大小的侧边栏；移动设备使用抽屉。

侧面答案是根据提交时的座席上下文快照生成的，并支持流式显示、跟进、停止和清除。关闭面板、刷新页面或断开 SSE 的连接不会取消模型请求。停止只影响当前的支线问题； clear 取消附带问题并删除附带历史记录，同时保留主要上下文快照。

## 实施范围

基于 Go、norma v0.3.7、Next.js 以及现有的 Markdown / ResizingPanel / Drawer / AlertDialog 组件构建； norma 源代码没有被修改，也没有为附带问题添加依赖项。 Planner、从其他任务继承的 Workers 以及工具类型的子任务提升超出了范围。

```mermaid
flowchart LR
    A[main agent QueryDeps] --> B[actual provider binding]
    B --> C[immutable structured snapshot]
    B --> D[main agent normal tool loop]
    C --> E[(PostgreSQL latest snapshot)]
    E --> F[snapshot + recent successful side Q&A + question]
    F --> G[SideQuestionService single provider request]
    G --> H[(independent side history and usage)]
    H --> I[cumulative answer SSE / side panel]
```

- `capture.go` 仅标记 `Options.Deps.CallModel / CallModelSync` 中的主循环请求。提供者装饰器位于具体模型内部，在路由池外部选择之后，因此它记录了实际选择的模型；压缩和摘要请求不会覆盖快照。
- 快照在请求开始、完成模型回复和运行终端状态时发布。半生成的回复不会被发布；工具调用通过norma的`MessagesForAPI`保持配对，工具结果在下一个主模型请求或运行终端状态时进入快照。流中止保留最后一个有效边界。
- 快照通过 JSON 深度复制保留结构化消息、系统提示、工具定义和生成参数。模型推理不保留快照锁或数据库事务。
- `SideQuestionService` 调用具体提供者；它会在必要时首先生成一个侧面摘要，并且仅当第一次尝试在任何 text/tool-call 输出之前遇到上下文溢出时，最终答案才可以在缩减后重试一次。它不创建代理会话，也不挂钩工具执行器、主记录、活动流或任务图，也不挂钩任务模型故障转移链。答案保留工具定义只是为了与现有的结构化工具上下文兼容；摘要请求不提供任何工具。新返回的工具调用没有执行路径。
- 每个父会话运行一个请求，每个服务进程最多运行四个请求，每个请求超时 120 秒。附带问题在服务生命周期下使用独立的取消上下文。
- 侧请求保留模型配置引用和非敏感身份摘要；凭据是在请求时从当前配置中获取的。如果配置被删除，或者模型、协议或地址等身份字段发生更改，则主代理必须首先运行以更新快照。测试不会改变产品默认型号。

## 坚持与恢复

`db/schema.sql` 自动创建 `side_question_sessions` 和 `side_question_requests`。前者存储父资源、最新快照、运行号、版本、清理代；后者存储问题、累积答案、状态、模型、快照时间、用法、事件顺序和分页序号。

父会话密钥使用对话 ID，或任务 ID + 探索 ID + 意图 ID。 Worker 不使用可重用的执行槽命名。

快照按父会话合并和写入，每 250 毫秒刷新一次；数据库会比较 `(run_id, version)` 以防止旧版本被覆盖。在侧面提交之前再次保存所选快照。保存成功后，释放内存中的大快照；如果失败，则保留挂起的写入版本。当流事件到达时，累积答案内容最多每 250 毫秒写入一次，并立即保存在最终状态，并对数据库错误进行有限重试。

服务启动时，剩余的 `running` 请求被标记为 `interrupted`，保留持久的部分答案和使用情况，而不自动重播请求。最近保存的上下文可以直接用于下一个问题。当旧会话没有快照时，主代理必须先运行；上下文不是从 UI 活动记录重建的。

清除会增加清理生成并删除请求；条件更新可防止延迟回调写回。物理父资源删除依赖于外键级联； Worker 逻辑删除会删除同一事务中的辅助数据并拒绝后续的后期快照。任务归档首先阻塞新请求，等待主流程停止，然后取消并等待侧持久化；存档格式为 v3，并且与没有边表的 v1/v2 存档保持兼容。

历史记录被完全保留，按序号光标每页最多返回 20 个条目。模型请求最多逐字重播最近 20 次成功的问答交流，重播量也受代币预算限制；较旧的交换以单独的滚动摘要进行维护。当主要上下文超出预算时，仅总结副副本的旧部分，保留最近的结构化工具调用和结果。摘要、准备进度和使用情况都属于附带问题的并发、取消和 120 秒超时限制。有关详细信息，请参阅[上下文预算和开源参考](CONTEXT_BUDGET.md)。

## HTTP合约

以下路径用作 `{parent}`，使用现有的身份验证和资源验证：

- `/api/conversations/{id}`
- `/api/tasks/{id}/chat`
- `/api/tasks/{id}/intents/{iid}`

|请求 |反应和行为|
| --- | --- |
| `GET {parent}/side-questions?before={ordinal}` | `items` 按最新到最旧的顺序排列，独立的 `current` 运行状态、`snapshot` 元数据、`next_cursor`；光标 0 表示最新页/无下一页 |
| `POST {parent}/side-questions` | JSON `{ "question": "…", "client_request_id": "UUID" }`;新请求返回 202 以及请求对象；相同的 ID 和问题返回现有对象 200 |
| `DELETE {parent}/side-questions` |取消并清除当前家长会议的边问与答 |
| `GET /api/side-questions/{requestID}/events` | `snapshot` SSE 事件； `id`是递增序列号，`data`是完整累积请求对象； `cleared` 已明确发送 |
| `POST /api/side-questions/{requestID}/cancel` |明确取消；终端状态可以从历史记录或 SSE | 中读取

问题的字数上限为 4000 个字符。无快照、模型配置更改、父会话繁忙或幂等性 ID 冲突返回 409；全局并发限制返回 429。每个 SSE 连接首先发送累积状态，而不依赖于客户端之前收到的文本片段。前端通过请求 ID + 序列号进行合并，并在切换父会话或清除时丢弃旧的回调。

## 验证和参考

自动检查、真实模型使用和已知限制：请参阅 [VALIDATION.md](VALIDATION.md)。

独立请求参考：[Grok CLI side-question.ts (pinned commit)](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts)；运行隔离参考：[OpenCode（固定提交）](https://github.com/anomalyco/opencode/tree/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b)。 ARTEX 的上下文使用 Norma 的结构化消息，而不是从前端日志拼接的文本。
