# 旁路对话与上下文预算

2026-09-11 修复。最初的实现把请求 JSON 的字符数直接当作 token 数，并继承了主任务 32K 的输出预留，于是含有大量 HTML、JS 与工具结果的快照会过早拒绝正常的旁路提问。

## 开源实现调研

- [Grok CLI 的旁路上下文](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/agent/agent.ts#L739)：从近期的用户与助手文本中摘录片段，字符预算约 2000，每条最多 400 个字符。这条路径上不维护连续的旁路问答历史。
- [Grok CLI 的独立请求](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/utils/side-question.ts)：独立的取消信号；模型支持时输出上限 2048 token；不提供工具。
- [Grok CLI 的主会话压缩](https://github.com/superagent-ai/grok-cli/blob/fb97af83f06dca873281d60168430f06c8de6324/src/agent/compaction.ts)：估算 token，保留近期内容，把新内容并入旧摘要，并处理跨轮截断。
- [OpenCode 的会话压缩](https://github.com/anomalyco/opencode/blob/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b/packages/core/src/session/compaction.ts)：按整个请求估算，预留输出与缓冲，近期内容加滚动摘要，摘要请求不带工具；该实现默认近期预算 8000，摘要输出上限 4096 token。
- [OpenCode 的溢出恢复](https://github.com/anomalyco/opencode/blob/b3f1a96c6dd7adeb28b36dd11add1998fc84d67b/packages/core/src/session/runner/llm.ts)：只在助手尚未开始输出时尝试溢出恢复；恢复后的调用不会再次进入同一条溢出恢复路径。

ARTEX 借鉴了独立的输出预算、近期内容加滚动摘要，以及有界的恢复。它保留 norma v0.3.6 的结构化消息与工具配对，不照搬 Grok 的文本摘录，也不把 OpenCode 的主会话压缩事件写进 ARTEX 的主记录。

## 请求预算与执行

- 消息使用 norma 按内容块给出的 UTF-8 字节估算，再乘 4/3 的系数；系统提示词、工具 schema 与消息框架开销也计入。估算值不等于模型的精确 token 数。
- 旁路输出默认最多 8192 token，且绝不超过主配置里已设置的输出上限。服务环境变量 `ARTEX_BTW_MAX_OUTPUT_TOKENS` 可以设一个 256–32768 之间的上限；它不修改产品的默认模型，也不修改主任务参数。
- 输入预算是上下文窗口减去输出上限与安全余量；窗口未知时使用平台默认的 200K。安全余量取窗口的 5%，最少 128、最多 8192 token。
- 成功的问答按序数升序加载，每批最多 20 轮。逐字保留的问答最多 20 轮，token 预算最多为输入预算的 1/4，且不超过 16K。
- 超出的问答并入一份滚动摘要。摘要带有历史出处与上下文时间；历史上的助手回答不等同于新的工具证据，冲突时以最新的主快照为准。
- 主上下文仍然过长时，只对副本中较旧的消息做摘要，最多保留 8K token 的近期内容；切点绝不会把工具调用与其结果分开。单个过大的分组整体进入摘要。
- 摘要输入按实际剩余窗口做 UTF-8 安全的分块，输出上限 2048 token；空摘要、被截断的摘要、带工具调用的摘要或超出摘要预算的摘要绝不写入缓存。一次旁路提问最多发起 12 次摘要调用，同样受 120 秒超时约束；达到上限时显式失败，不会无限循环。
- 如果模型首次返回上下文溢出，且尚未输出文本或工具调用，则在进一步缩减后最多重试一次；如果估算大小没有减小，恢复立即停止。其他模型错误与已输出的部分流式内容不会触发这一恢复。
- 得到的所有用量——包括摘要、失败的尝试以及取消时的用量——都累加到同一条旁路请求上。供应商不返回用量时只能记零；估算值不得冒充实际用量。

## 持久化与界面

`side_question_sessions.memory` 存储旧的问答摘要、已覆盖到的序数，以及按快照身份缓存的主上下文摘要。`side_question_requests.context_info` 存储准备阶段、实际回放的问答轮数、摘要用量与预算估算。

只有原请求仍在运行且清理代数匹配时才保存摘要；清空也会清掉缓存，迟到的写入不会让已清空的数据复活。新快照不复用旧快照的摘要。摘要字段随 v3 任务归档一起保存；恢复缺少这些字段的旧 v3 归档时补上空对象；v1/v2 保持兼容。

POST 先接受并返回请求；准备与压缩在后台运行，不持有准入锁，也不开数据库事务。SSE 与历史会显示准备中、整理问答、压缩副本、回答中这几个阶段；压缩失败保存为该旁路请求的失败终态。前端保留错误并恢复失败问题的草稿，而不是用一条浮动通知盖住输入框；历史轮询不再清掉提交错误。

## 验证记录

- 回放 19/20/21/50 轮问答、保留第 20 轮之前的旧结论、跨重启复用摘要缓存：自动化测试通过。
- 超长的中文回答与代码上下文、分块请求预算、工具配对、快照不可变、新快照使缓存失效：自动化测试通过。
- 摘要失败/取消/截断/过大/返回工具、清空竞争、调用上限、单次溢出恢复且部分流不重试：自动化测试通过。
- 独立 PostgreSQL 上的分页、重启、v1/v2/v3 归档、摘要缓存与预算元数据的归档恢复、旧 v3 缺少新字段、20 个父会话共享四个并发槽位：通过。
- Go 候选服务构建、前端 TypeScript 检查、所改组件的 Biome 检查，以及在独立目录里的 Next.js 生产构建：通过。
- 内置浏览器用独立的界面夹具在 1280×720 与 390×844 下核对了整理阶段、摘要范围提示、失败后恢复草稿、没有浮动错误通知、没有横向溢出、没有控制台错误。临时夹具已移除。
- 只读回放本机已有的 worker 快照通过了新的预算检查；例如 worker #3 那份 293085 个字符的快照不再被本地字符计数误拒。这一项没有发起外部模型调用。
- 本次本要把私有 worker 快照发给 Grok 的真实对话测试被自动审批拒绝，未执行，不计为通过。
- 2026-09-11 00:37：应用户要求重启了本地后端，保留原有数据库、数据目录与登录配置。运行中的文件与候选二进制的 SHA-256 相同；`/api/health` 从后端与前端代理都返回 OK。

验证命令（仅限独立的测试数据库）：

```sh
go test -race ./internal/contract/sidequestion ./internal/data/db ./internal/interfaces/httpapi -run 'TestSide|TestCheckpoint|TestSnapshot|TestBuildRequest|TestService|TestMainSide|TestTaskArchive' -count=1
go build ./cmd/artex
npx tsc --noEmit
npm run build -- --webpack
```

前端生产构建使用了一份独立副本，以免覆盖当前预览的 `.next`。候选服务位于 `/private/tmp/artex-btw-budget-candidate`，复制到 `/private/tmp/artex-btw-preview/artex` 后启动；原二进制备份为同一目录下的 `artex.before-context-budget`。
