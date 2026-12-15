# 对比授权测试流量

`diff_identity` 会比较在一次授权测试中用不同会话捕获的两段已录制 HTTP 交换。
它帮助排查对象级与功能级授权问题，而无需再次请求目标。在开启捕获时，该工具与其他流量工具一起
可用，并默认绑定到 worker；智能体绑定仍可在 System → Tools 中配置。

```json
{"baseline_id":"1700000000-0001","comparison_id":"1700000000-0002"}
```

用一个拥有该测试资源的账号捕获基线，再用另一个测试账号或不带会话捕获对比项，
方法与 URL、正文保持一致。用 `traffic_search` 找到它们的 ID，然后调用 `diff_identity`。它返回：

- 两个证据 ID 与状态码。
- `request_matches`：方法、URL、非凭证请求头与完整请求正文是否一致。
- `credentials`：`same`、`different` 或 `not_observed`，仅基于捕获到的
  Authorization、Cookie 与 X-API-Key 请求头。值永不返回。
- `body_equal`：响应是否完全相等，忽略 JSON 空白与键顺序。较大的数字型 JSON ID 保留精度。
- `changed_json_fields`：最多 20 个发生变化的顶层 JSON 字段名，不含值。
  `fields_truncated` 标记被省略或缩短的名称。
- `limitations`：证据不完整、请求不一致、会话可能已过期、代理改写或流握手。
  捕获不完整或被改写时，省略正文相等判断。

内联、blob 支撑与历史格式的正文都使用现有的证据读取器。请求、响应与解压后的响应正文各限制为 1 MiB。
Gzip、zlib（deflate）与 Brotli 响应会被解码；损坏或不支持的编码会作为限制项报告，
而不是按部分内容比较。

凭据不同并不能证明用户不同。请另行确认账号身份、
资源所有权与预期权限。共享的公开内容、登录页以及一对 HTTP 200 响应都不是未授权访问的证据。
请用 `traffic_get`/`traffic_blob` 查看实际的请求/响应，并通过现有的发现流程绑定相关证据。
该比较绝不给出漏洞结论、不验证发现，也不改变其状态。

该流程受 FailSafe ARTEX 的
[`diff_identity`](https://github.com/failsafe-security/artex/blob/main/traffic/traffic.go) 启发，
此处使用 ARTEX 现有的证据与工具目录接口实现。