# 比较授权测试流量

`diff_identity` 比较在一次操作期间捕获的两个已记录的 HTTP 交换
不同会话的授权测试。它有助于调查对象和
无需再次获取目标即可解决功能级授权问题。工具
当启用捕获并绑定时，可与其他流量工具一起使用
默认为工作者；代理绑定仍然可以在“系统”→“工具”中进行配置。

```json
{"baseline_id":"1700000000-0001","comparison_id":"1700000000-0002"}
```

使用拥有测试资源的帐户捕获基线并进行比较
使用另一个测试帐户或没有会话，使用相同的方法，URL 和正文。
通过 `traffic_search` 找到他们的 ID，然后调用 `diff_identity`。它返回：

- 证据 ID 和状态代码。
- `request_matches`：方法、URL、非凭证标头和完整请求正文是否匹配。
- `credentials`：`same`、`different` 或 `not_observed`，仅基于捕获的
  授权、Cookie 和 X-API-Key 标头。值永远不会返回。
- `body_equal`：完全响应相等，忽略 JSON 空格和键
  订单。大数字 JSON ID 保留其精度。
- `changed_json_fields`：最多 20 个更改的顶级 JSON 字段名称，无
  价值观。 `fields_truncated` 标记省略或缩短的名称。
- `limitations`：证据不完整，请求不同，可能已过期
  会话、代理重写或流握手。身体平等被省略
  不完整或重写的捕获。

内联、blob 支持和遗留机构使用现有的证据读取器。请求，
响应和解压缩的响应主体各限制为 1 MiB。 Gzip、zlib
(deflate) 和 Brotli 响应被解码；损坏或不受支持的编码是
报告为局限性，而不是作为部分内容进行比较。

不同的凭证并不能证明不同的用户。建立账户身份，
资源所有权和预期权限分开。共享公共内容，
登录页面和一对 HTTP 200 响应并不能证明未经授权
访问。使用 `traffic_get`/`traffic_blob` 检查实际的 request/response 并
通过现有的调查流程绑定相关证据。比较
从不分配漏洞判定、验证发现或更改其状态。

该工作流程的灵感来自 FailSafe ARTEX
[`diff_identity`](https://github.com/failsafe-security/artex/blob/main/traffic/traffic.go),
这里使用ARTEX现有的证据和工具目录接口来实现。
