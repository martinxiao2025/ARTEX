# 供应商缓存亲和

供应商层会解析端点特定的缓存路由提示，并能恢复已过期的 TokenHub 路由绑定。配置档与连接测试 API
通过 `agent.Config.Options` 传入规范化设置；环境回退保持原有行为，不启用亲和。
省略新选项的直接调用方保留旧行为。

## 配置契约

`agent.Config` 中零值的 `llmpolicy.Options{}` 保留现有供应商路径：空的 `SessionHeaderKey` 不发送请求头，
非空键携带逻辑会话 ID。它不添加正文缓存键，也不做过期绑定恢复。`Config.CachePolicy()`
报告同样的旧策略。

调用方可以显式启用端点默认值：

```go
cfg.Options = llmpolicy.Options{
    SessionHeaderMode:   llmpolicy.Auto,
    SessionRecoveryMode: llmpolicy.Auto,
    PromptCacheKeyMode:  llmpolicy.Auto,
}
```

对于显式选择的策略，省略的模式规范化为 `off`，例外是：当请求头模式省略而旧式请求头名非空时，选择
`custom`。支持的模式为：

- `SessionHeaderMode`：`auto`、`custom` 或 `off`；`SessionHeaderKey` 指定自定义请求头。
- `SessionRecoveryMode`：`auto` 或 `off`；自动恢复仅限于下面的 TokenHub 响应。
- `PromptCacheKeyMode`：`auto`、`session` 或 `off`；显式会话键要求 Chat Completions 或 Responses 线格式。

这些控制彼此独立。关闭请求头会禁用基于请求头的恢复，但不会关闭正文键，也不会关闭供应商自身的隐式缓存。
`llmpolicy.Resolve` 与 `Config.CachePolicy()` 解析策略时不进行 DNS 或供应商请求。
其结果不包含凭据、提示词或会话标识值。

## 配置档配置

配置档持久化 `session_header_mode`、`session_recovery_mode` 与 `prompt_cache_key_mode`。
现有非空的自定义请求头迁移为 `custom`，空请求头迁移为 `off`。恢复与缓存键默认为
`off`，包括新行与读取回退。迁移可重复执行，并保留显式模式（包括 `auto`）。API 把同样的规范化策略
应用于活跃配置档、绑定配置档的供应商与连接测试。

省略的设置保留已保存的值。没有已保存的配置档时，省略的模式为
`off`（提供了旧式请求头仍会选择 `custom`）；只设置缓存键模式绝不会启用请求头路由或恢复。
新建配置档表单默认为 `off`，环境回退也不启用亲和。请在配置档中显式选择模式以启用。
旧客户端在未提供模式的情况下显式发送空的 `session_header_key` 会禁用请求头；显式选择 `auto` 则启用
端点默认值。旧式 `POST /api/llm` 更新会保留已保存的策略与输出 token 上限，保存前校验协议变更的
兼容性，并从完整的已保存配置档重建运行时。

## 设置预览

LLM 设置抽屉暴露请求头、恢复与正文键模式，并在端点、API 格式或选项变化时预览其解析后的策略。
它会区分已禁用的提示与不支持的自动默认值。识别出平台并不保证缓存命中。

需鉴权的只读端点 `POST /api/llm/policy` 使用与运行时相同的策略解析器和 SDK URL 默认值。
它不加载凭据、不访问数据库、不做 DNS 解析、不联系供应商，也不保存配置档。省略的草稿模式规范化为
`off`，与运行时选项一致；界面会显式提交其选择的模式。界面对请求做防抖，并忽略过期输入的响应；
草稿变更仍需保存。

## 默认值与证据

自动匹配要求 HTTPS、精确解析出的主机名、默认端口或 443、匹配的路径段，以及受支持的 API 格式。
更长的匹配路径优先。主机名子串、DNS 别名、模型名猜测与未识别的私有代理不会触发默认值。

| 端点 / 路径前缀 | API 格式 | 自动请求头 | 自动正文键 / 恢复 | 证据 |
| --- | --- | --- | --- | --- |
| `tokenhub.tencentmaas.com/v1` | Chat | `X-Session-ID` | 键；一次过期绑定恢复 | [缓存](https://cloud.tencent.com/document/product/1823/131410)、[Chat 字段](https://cloud.tencent.com/document/product/1823/135872)、[错误码](https://cloud.tencent.com/document/product/1823/131595) |
| `openrouter.ai/api` | Chat、Responses、Messages | `x-session-id` | 均无 | [粘性路由](https://openrouter.ai/docs/guides/best-practices/prompt-caching)、[Messages](https://openrouter.ai/docs/api/api-reference/anthropic-messages/create-a-message) |
| `api.fireworks.ai/inference/v1` | Chat | `x-session-affinity` | 均无 | [提示缓存](https://docs.fireworks.ai/guides/prompt-caching) |
| `api.modelarts-maas.com`、`api-ap-southeast-1.modelarts-maas.com` | Chat、Messages | `X-Session-ID` | 均无 | [MaaS 缓存指南](https://support.huaweicloud.com/bestpractice-maas/bestpractice_maas_0027_02.html) |
| `opencode.ai/inference/openai`、`/inference/go/openai` | Chat、Responses | `x-opencode-session` | 均无 | [Harness 集成](https://opencode.ai/docs/console/harnesses/) |
| `opencode.ai/inference/anthropic`、`/inference/go/anthropic` | Messages | `x-opencode-session` | 均无 | [Harness 集成](https://opencode.ai/docs/console/harnesses/) |
| `ark.cn-beijing.volces.com/api/v3` | Chat、Responses | 无 | 仅键 | [上下文缓存](https://console.volcengine.com/ark/region:cn-beijing/docs/context-cache) |
| `api.openai.com/v1` | Chat、Responses | 无 | 均无；可用显式会话键 | 保守默认；用户可主动开启 |

支持某个路由字段并不证明每个模型都会缓存，也不证明某次请求会命中。模型支持、前缀长度/稳定性、
淘汰与负载仍然重要。TokenHub 的 Responses/Anthropic 自动亲和、Ark Messages 元数据、Gemini 缓存资源与
未知网关被刻意排除在本初始表之外。OpenRouter 可以自行重新路由不可用的供应商；
ARTEX 不会为其他平台发明通用的客户端会话重置。

## 请求与恢复行为

现有的逻辑会话记录会话 ID 保持稳定。在启用处，请求级的 `prompt_cache_key` 是其 64 字符的 SHA-256
摘要；它不包含提示词、凭据或每次调用新生成的标识符。传输层只把它加到带会话 ID 的合格 Chat 与 Responses
生成请求上。其他 JSON 值（包括 token 上限与工具数据）按原始 JSON 保留。Anthropic 序列化不变。

在显式选择策略时，请求头只应用于生成类 POST 请求。TokenHub 恢复要求 HTTP 410 加结构化 code `410001`、
实际的 `X-Session-ID` 请求头、可重放的正文、活跃上下文以及未用完的单次调用恢复预算。
它只改路由请求头，用相同的正文/截止时间重试一次，并保留逻辑会话、正文缓存键与输出 token 上限。
包装器原样转发 `MaxTokens`，包括零（交由 SDK/供应商选择）；它不降低已配置的上限，也不改变所选的
token 上限字段。该预算在 SDK 的 HTTP 重试之间共享。通用 410 响应、429/5xx、普通网络错误与缓存未命中
都不会轮换会话。

被轮换的绑定按供应商实例与来源/逻辑会话保存，对并发调用者同步，最多 4096 条并在空闲 24 小时后过期。
进程重启/淘汰可能导致再一次可恢复的 410。跨源重定向仍被阻止，更严格的现有重定向策略保持不变。
恢复日志只包含平台/状态/代码，绝不包含请求头的值。

## 集成与依赖

供应商、配置档/API 与设置界面的改动是独立的审查单元。配置档与草稿预览输入会在构造或检查供应商之前
规范化选项；旧客户端保留其省略字段与显式清除请求头的语义。

这使用与 main 相同的官方 `github.com/BaaRai/Norma v0.4.13` 发布版。请求级缓存键由 ARTEX 传输层添加；
端点回退与该固定 SDK 版本一致，并显式传给 SDK。不存在个人 fork 或未发布的 SDK 前提。