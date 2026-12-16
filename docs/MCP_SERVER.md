# ARTEX MCP Stdio 服务器 (`artex-mcp-server`)

`cmd/artex-mcp-server` 通过模型上下文协议 (MCP) JSON-RPC 2.0 stdio 传输公开正在运行的 ARTEX 实例，因此外部 MCP 客户端和 IDE 可以检查任务、覆盖范围、结果、出口状态和报告，或启动任务并通过 ARTEX 的经过身份验证的 HTTP 查找重新测试API。

## 构建

```bash
go build -trimpath -o artex-mcp-server ./cmd/artex-mcp-server
```

## 配置

|环境变量 |必填 |描述 |
| --- | --- | --- |
| `ARTEX_URL` |是的 | ARTEX 服务器的基 `http://` 或 `https://` URL（例如 `http://127.0.0.1:8787`）。 URL 中嵌入的凭据将被拒绝。 |
| `ARTEX_TOKEN` |推荐|操作员承载 JWT 在 `Authorization: Bearer <token>` 中发送。从未记录或回显错误。 |

## 安全边界

- **无批准旁路**：目标门和命令拦截批准在 ARTEX Web UI 中仍然仅限人类使用，并且有意不公开为 MCP 工具。
- **无重定向跟随**：HTTP 重定向被拒绝，因此承载令牌不会泄漏到另一个源。
- **严格的 ID 验证**：在构造 API 路径之前，`task_id` 和 `finding_id` 必须是正整数。
- **有界有效负载**：JSON-RPC 输入线的上限为 1 MiB，HTTP 响应的上限为 512 KiB。

## 可用工具

- 只读：`artex_health`、`artex_list_tasks`、`artex_get_task`、`artex_list_findings`、`artex_get_task_coverage`、`artex_get_task_frontier`、`artex_get_task_egress`、`artex_get_task_report`
- 操作员动作：`artex_create_task`、`artex_start_finding_retest`
