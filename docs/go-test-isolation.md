# 重复 Go 传输和冷却测试

使用 `go.mod` 中的 Go 版本从存储库根运行这些包。
测试使用本地设备，不需要实时服务或帐户。

```sh
go test -count=20 -shuffle=101 -cpu=1,4 -timeout=90s ./chatbridge ./mcphttp ./llmpool
go test -race -count=3 -shuffle=101 ./chatbridge ./mcphttp ./llmpool
```

在 PowerShell 中，引用 `'-cpu=1,4'`。竞争检测器需要一个受支持的
带有 cgo 和 C 编译器的平台。使用 `-shuffle=on` 尝试另一个订单
并用 `-shuffle=<seed>` 重放打印的种子。重复整个包
首先，如果失败取决于先前的测试。

## 夹具边界

- `newLocalMCPServer` 拥有其环回侦听器并确定环境范围
  更改为 `t.Setenv`。使用它进行串行测试。套房还应该
  当父环境设置 `ARTEX_MCP_ALLOW_LOCAL=0` 时通过。
- MCP 超时测试通过环回执行发现。内存中的延迟
  响应然后执行客户在 `testing/synctest` 上的截止日期
  时钟。将真实网络 I/O 保持在该时钟之外。
- 当设备收到民意调查时，电报取消开始。的
  五秒计时器限制失败。相同的装置可以中止自己的装置
  响应产生传输错误而不依赖于未使用的端口。
- 模型池测试在到期前一纳秒检查断路器，并
  到期时使用虚拟时间。回调测试探测注册表锁
  直接，因此其结果独立于 goroutine 调度。
