# ARTEX MCP Stdio 服务器（`artex-mcp-server`）

`cmd/artex-mcp-server` 通过 Model Context Protocol（MCP）JSON-RPC 2.0 stdio 传输，把一个运行中的 ARTEX
实例暴露出来，使外部 MCP 客户端和 IDE 能够查看任务、覆盖情况、发现、出口态势和报告，
或通过 ARTEX 的鉴权 HTTP API 启动任务和发现复测。

## 构建

```bash
go build -trimpath -o artex-mcp-server ./cmd/artex-mcp-server
```

## 配置

| 环境变量 | 是否必需 | 说明 |
| --- | --- | --- |
| `ARTEX_URL` | 是 | ARTEX 服务器的基础 `http://` 或 `https://` URL（例如 `http://127.0.0.1:8787`）。URL 内嵌凭据会被拒绝。 |
| `ARTEX_TOKEN` | 建议 | 以 `Authorization: Bearer <token>` 发送的操作者 Bearer JWT。绝不写入日志，也不在错误中回显。 |

## 安全边界

- **不得绕过审批**：目标闸门与命令拦截审批在 ARTEX Web 界面中只允许人工处理，刻意不暴露为 MCP 工具。
- **不跟随重定向**：HTTP 重定向被拒绝，以免 Bearer token 泄漏到其他源。
- **严格的 ID 校验**：构造 API 路径之前，`task_id` 与 `finding_id` 必须是正整数。
- **有界载荷**：JSON-RPC 输入行上限 1 MiB，HTTP 响应上限 512 KiB。

## 可用工具

- 只读：`artex_health`、`artex_list_tasks`、`artex_get_task`、`artex_list_findings`、`artex_get_task_coverage`、`artex_get_task_frontier`、`artex_get_task_egress`、`artex_get_task_report`
- 操作者动作：`artex_create_task`、`artex_start_finding_retest`