# 提供者缓存关联性

提供者层解析特定于端点的缓存路由提示，并可以恢复过期的 TokenHub 路由绑定。配置文件和连接测试 API 通过 `agent.Config.Options` 传递标准化设置；环境回退保留其现有行为而不启用关联性。省略新选项的直接调用者保留旧行为。

## 配置合约

`agent.Config` 中的零 `llmpolicy.Options{}` 保留现有的提供者路径：空的 `SessionHeaderKey` 不发送标头，非空密钥携带逻辑会话 ID。它不添加主体缓存密钥或过期绑定恢复。 `Config.CachePolicy()` 报告相同的旧策略。

调用者可以显式启用端点默认值：

```go
cfg.Options = llmpolicy.Options{
    SessionHeaderMode:   llmpolicy.Auto,
    SessionRecoveryMode: llmpolicy.Auto,
    PromptCacheKeyMode:  llmpolicy.Auto,
}
```

对于显式选择的策略，省略的模式标准化为 `off`，但当省略标头模式时，非空旧标头名称会选择 `custom`。支持的模式有：

- `SessionHeaderMode`：`auto`、`custom` 或 `off`； `SessionHeaderKey` 命名自定义标头。
- `SessionRecoveryMode`: `auto` 或 `off`;自动恢复仅限于下面的 TokenHub 响应。
- `PromptCacheKeyMode`：`auto`、`session` 或 `off`；显式会话密钥需要聊天完成或响应有线格式。

这些控制是独立的。关闭标头会禁用基于标头的恢复，但不会关闭主体密钥或提供程序自己的隐式缓存。 `llmpolicy.Resolve` 和 `Config.CachePolicy()` 在没有 DNS 或提供者请求的情况下解析策略。他们的结果不包含凭据、提示或会话标识符值。

## 配置文件配置

配置文件持续存在 `session_header_mode`、`session_recovery_mode` 和 `prompt_cache_key_mode`。现有的非空自定义标头迁移到 `custom`；空标头迁移到 `off`。恢复和缓存键默认为 `off`，包括新行和读取回退。迁移是可重复的并保留显式模式，包括 `auto`。 API 将相同的规范化策略应用于活动配置文件、配置文件绑定提供程序和连接测试。

省略的设置保留保存的值。如果没有保存的配置文件，省略的模式为 `off`（提供的旧标头仍选择 `custom`）；仅设置缓存键模式永远不会启用标头路由或恢复。新配置文件表单默认为 `off`，并且环境回退不会启用关联性。在配置文件中显式选择模式以选择加入。较旧的客户端显式发送不带模式的空 `session_header_key` 会禁用标头；显式选择 `auto` 启用端点默认值。旧版 `POST /api/llm` 更新保留已保存的策略和输出令牌限制，在保存之前验证兼容协议更改，并从完整保存的配置文件重建运行时。

## 设置预览

LLM 设置抽屉公开标头、恢复和主体密钥模式，并在端点、API 格式或选项更改时预览其已解析的策略。它将禁用的提示与不支持的自动默认值区分开来。公认的平台不保证缓存命中。

经过身份验证的只读 `POST /api/llm/policy` 端点使用与运行时相同的策略解析器和 SDK URL 默认值。它不会加载凭据、访问数据库、解析 DNS、联系提供商或保存配置文件。省略的草稿模式标准化为 `off`，匹配运行时选项； UI 明确提交其选择的模式。 UI 会消除请求并忽略对过时输入的响应；草稿更改仍需要保存。

## 默认和证据

自动匹配需要 HTTPS、精确解析的主机名、默认端口或 443、匹配的路径段以及支持的 API 格式。较长的匹配路径优先。主机名子字符串、DNS 别名、模型名称猜测和无法识别的私有代理不会触发默认值。

|端点/路径前缀 | API 格式 |自动标头 |自动机身钥匙/恢复|证据|
| --- | --- | --- | --- | --- |
| `tokenhub.tencentmaas.com/v1` |聊天 | `X-Session-ID` |钥匙; 1.过期绑定恢复| [缓存](https://cloud.tencent.com/document/product/1823/131410)，[聊天字段](https://cloud.tencent.com/document/product/1823/135872)，[错误代码](https://cloud.tencent.com/document/product/1823/131595) |
| `openrouter.ai/api` |聊天、回复、消息 | `x-session-id` |都不是 | [粘性路由](https://openrouter.ai/docs/guides/best-practices/prompt-caching), [消息](https://openrouter.ai/docs/api/api-reference/anthropic-messages/create-a-message) |
| `api.fireworks.ai/inference/v1` |聊天 | `x-session-affinity` |都不是 | [提示缓存](https://docs.fireworks.ai/guides/prompt-caching) |
| `api.modelarts-maas.com`, `api-ap-southeast-1.modelarts-maas.com` |聊天、消息 | `X-Session-ID` |都不是 | [MaaS 缓存指南](https://support.huaweicloud.com/bestpractice-maas/bestpractice_maas_0027_02.html) |
| `opencode.ai/inference/openai`, `/inference/go/openai` |聊天、回复 | `x-opencode-session` |都不是 | [线束集成](https://opencode.ai/docs/console/harnesses/) |
| `opencode.ai/inference/anthropic`, `/inference/go/anthropic` |留言 | `x-opencode-session` |都不是 | [线束集成](https://opencode.ai/docs/console/harnesses/) |
| `ark.cn-beijing.volces.com/api/v3` |聊天、回复 |无 |仅钥匙 | [上下文缓存](https://console.volcengine.com/ark/region:cn-beijing/docs/context-cache) |
| `api.openai.com/v1` |聊天、回复 |无 |都不是；显式会话密钥可用 |保守默认；用户可以选择加入|

对路由字段的支持并不能证明每个模型都会缓存或特定请求会命中。模型支持、前缀 length/stability、驱逐和加载仍然很重要。 TokenHub Responses/Anthropic 自动关联、Ark Messages 元数据、Gemini 缓存资源和未知网关故意位于此初始表之外。 OpenRouter 可以自行重新路由不可用的提供商； ARTEX 没有为其他平台发明通用的客户端会话重置。

## 请求和恢复行为

现有逻辑转录会话 ID 保持稳定。启用后，请求级别 `prompt_cache_key` 是其 64 字符 SHA-256 摘要；它不包括提示、凭据或新生成的每次调用标识符。传输仅将密钥添加到具有会话 ID 的合格聊天和响应生成请求。其他 JSON 值（包括令牌限制和工具数据）保留为原始 JSON。人择序列化没有改变。

通过明确选择的策略，标头仅应用于生成 POST 请求。 TokenHub 恢复需要 HTTP 410 加上结构化代码 `410001`、实际的 `X-Session-ID` 标头、可重播主体、活动上下文和未使用的每次调用恢复预算。它仅更改路由标头，使用相同的 body/deadline 重试一次，并保留逻辑对话、正文缓存密钥和输出令牌限制。包装器转发 `MaxTokens` 不变，包括零（让 SDK/provider 选择）；它不会减少配置的上限或更改所选的令牌限制字段。预算在 SDK HTTP 重试之间共享。通用 410 响应、429/5xx、普通网络错误和缓存未命中不会轮换会话。

轮换绑定按提供程序实例和 origin/logical 会话保存，为并发调用者同步，限制为 4096 个条目，并在 24 小时空闲后过期。进程 restart/eviction 可能会导致另一个可恢复的 410。跨源重定向仍然被阻止，并且保留更严格的现有重定向策略。恢复日志仅包含 platform/status/code，从不包含标头值。

## 整合与依赖

提供程序、profile/API 和设置 UI 更改是单独的审核单位。在构建或检查提供程序之前，配置文件和草稿预览输入会标准化选项；旧客户端保留其省略字段和显式清除标头语义。

这使用与 main 相同的官方 `github.com/BaaRai/Norma v0.4.13` 版本。请求范围的缓存键由 ARTEX 传输应用；端点回退镜像固定 SDK 版本并显式传递到 SDK。没有个人分叉或未发布的 SDK 先决条件。
