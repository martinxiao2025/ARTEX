# ARTEX `/btw`

普通对话、任务主智能体，以及当前任务自己的 worker 都支持独立的旁路提问。在主输入框里输入 `/btw question` 提交；空的 `/btw` 或"旁路提问"按钮会打开历史。桌面端是一个可调整宽度的侧栏，移动端是抽屉（Drawer）。

旁路回答基于提交那一刻的智能体上下文快照生成，支持流式显示、追问、停止与清空。关闭面板、刷新页面或断开 SSE 不会取消模型请求。停止只影响当前的旁路提问；清空会取消旁路提问并删除旁路历史，同时保留主上下文快照。

## 实现边界

基于 Go、norma v0.3.7、Next.js，以及现有的 Markdown / ResizablePanel / Drawer / AlertDialog 组件实现；没有修改 norma 源码，也没有为旁路提问新增依赖。从其他任务继承来的规划器与 worker，以及工具型子任务的提升，都不在范围内。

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

- `capture.go` 只在 `Options.Deps.CallModel / CallModelSync` 里标记主循环请求。供应商装饰器位于具体模型内部、路由池外层选择之后，所以记录的是实际选中的模型；压缩与摘要请求不会覆盖快照。
- 快照在请求开始、模型完整回复以及运行进入终态时发布。生成到一半的回复不发布；工具调用通过 norma 的 `MessagesForAPI` 保持配对，工具结果在下一次主模型请求或运行终态时进入快照。流式中止时保留最后一个有效边界。
- 快照通过 JSON 深拷贝保留结构化消息、系统提示词、工具定义与生成参数。模型推理期间不持有快照锁，也不开数据库事务。
- `SideQuestionService` 调用具体供应商；必要时先生成旁路摘要，最终回答只在首次尝试于输出任何文本或工具调用之前遭遇上下文溢出时，允许在进一步缩减后重试一次。它不创建智能体会话，不接入工具执行器、主记录、活动流或任务图，也不接入任务的模型故障转移链。回答保留工具定义只是为了兼容现有的结构化工具上下文；摘要请求不带工具。新返回的工具调用没有执行路径。
- 每个父会话同一时间只运行一个请求，每个服务进程最多四个，每个请求超时 120 秒。旁路提问使用服务生命周期之下的独立取消上下文。
- 旁路请求只保留模型配置的引用和一个不含敏感信息的身份摘要；凭据在请求时取自当前配置。如果配置被删除，或者模型、协议、地址等身份字段发生变化，必须先运行一次主智能体来更新快照。测试不改变产品的默认模型。

## 持久化与恢复

`internal/data/db/schema.sql` 会自动创建 `side_question_sessions` 与 `side_question_requests`。前者存储父资源、最新快照、运行编号、版本号与清理代数；后者存储问题、累计回答、状态、模型、快照时间、用量、事件序号与分页序数。

父会话键使用对话 ID，或任务 ID + 探索 ID + 意图 ID。worker 不使用可复用的执行槽位命名。

快照按父会话合并写入，每 250 ms 刷盘一次；数据库比较 `(run_id, version)`，防止旧版本覆盖新版本。选中的快照会在旁路提交之前再保存一次。保存成功后，内存里的大快照随即释放；失败时保留待写入的版本。累计回答内容在流事件到达时最多每 250 ms 写入一次，进入终态时立即保存，数据库出错时有有限次重试。

服务启动时，遗留的 `running` 请求会被标记为 `interrupted`，保留已持久化的部分回答与用量，不会自动重放请求。最近保存的上下文可以直接用于下一个问题。旧会话没有快照时，必须先运行主智能体；上下文不会从界面活动记录重建。

清空会递增清理代数并删除请求；条件更新防止迟到的回调写回。父资源的物理删除依赖外键级联；worker 的逻辑删除在同一事务里删除旁路数据，并拒绝之后的迟到快照。任务归档先阻止新请求，等待主流程停止，再取消并等待旁路持久化完成；归档格式为 v3，并与不含旁路表的 v1/v2 归档保持兼容。

历史完整保留，按序数游标每页最多返回 20 条。模型请求逐字回放最近最多 20 轮成功的问答，回放量同时受 token 预算约束；更早的问答由一份单独的滚动摘要维护。主上下文超出预算时，只对旁路副本中较旧的部分做摘要，保留近期的结构化工具调用及其结果。摘要、准备进度与用量都受旁路提问的并发、取消与 120 秒超时约束。详见[上下文预算与开源参考](CONTEXT_BUDGET.md)。

## HTTP 契约

下列路径作为 `{parent}`，沿用现有的鉴权与资源校验：

- `/api/conversations/{id}`
- `/api/tasks/{id}/chat`
- `/api/tasks/{id}/intents/{iid}`

| 请求 | 响应与行为 |
| --- | --- |
| `GET {parent}/side-questions?before={ordinal}` | `items` 按从新到旧排序，`current` 为独立的运行中状态，`snapshot` 元数据，`next_cursor`；游标为 0 表示最新一页或没有下一页 |
| `POST {parent}/side-questions` | JSON `{ "question": "…", "client_request_id": "UUID" }`；新请求返回 202 与请求对象；相同 ID 与相同问题返回已有对象，状态码 200 |
| `DELETE {parent}/side-questions` | 取消并清空当前父会话的旁路问答 |
| `GET /api/side-questions/{requestID}/events` | `snapshot` SSE 事件；`id` 是递增的序号，`data` 是完整的累计请求对象；清空时发送 `cleared` |
| `POST /api/side-questions/{requestID}/cancel` | 显式取消；终态可从历史或 SSE 读取 |

问题上限 4000 个字符。没有快照、模型配置已变更、父会话忙碌或幂等 ID 冲突返回 409；达到全局并发上限返回 429。每条 SSE 连接先发送累计状态，不依赖客户端此前收到的文本片段。前端按请求 ID + 序号合并，并在切换父会话或清空时丢弃过期的回调。

## 验证与参考

自动化检查、真实模型使用情况与已知限制见 [VALIDATION.md](VALIDATION.md)。

独立请求的参考：[Grok CLI side-question.ts（固定提交）](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts)；运行隔离的参考：[OpenCode（固定提交）](https://github.com/anomalyco/opencode/tree/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b)。ARTEX 的上下文使用 norma 的结构化消息，而不是从前端日志里拼出来的文本。
