# 重复运行 Go 传输层与冷却测试

在仓库根目录用 `go.mod` 指定的 Go 版本运行以下包。
这些测试使用本地夹具，不需要任何在线服务或账号。

```sh
go test -count=20 -shuffle=101 -cpu=1,4 -timeout=90s ./internal/messaging/chatbridge ./internal/integrations/mcphttp ./internal/llm/llmpool
go test -race -count=3 -shuffle=101 ./internal/messaging/chatbridge ./internal/integrations/mcphttp ./internal/llm/llmpool
```

在 PowerShell 中请给 `'-cpu=1,4'` 加引号。竞态检测器需要支持 cgo 和 C 编译器的平台。
可用 `-shuffle=on` 尝试其他顺序，并用 `-shuffle=<seed>` 重放打印出的种子。
若失败依赖前一个测试，请先重复整个包。

## 夹具边界

- `newLocalMCPServer` 拥有自己的回环监听器，并用 `t.Setenv` 限定环境变更的作用范围。
  使用它的测试请保持串行。当父环境设置 `ARTEX_MCP_ALLOW_LOCAL=0` 时，该套件也应通过。
- MCP 超时测试在回环上执行发现。随后一个延迟的内存响应会在 `testing/synctest`
  时钟上检验客户端的截止时间。请让真实网络 I/O 留在该时钟之外。
- Telegram 取消测试在夹具收到轮询时开始。五秒定时器为失败设置边界。
  同一夹具可以中止自身响应，从而在不依赖未使用端口的情况下制造传输错误。
- 模型池测试用虚拟时间在到期前一纳秒和到期时检查熔断器。回调测试直接探测注册表锁，
  因此其结果不依赖 goroutine 调度。