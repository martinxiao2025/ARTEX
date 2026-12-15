# 执行后端决定：Docker 取代 bubblewrap 方案

状态：**原 Go/bubblewrap 实现前提已被取代**。
2026-12-02 与 main
[`8f91643`](https://github.com/martinxiao2025/ARTEX/tree/8f91643) 对齐核对。
保留历史文件名，以便现有 PR/issue 链接继续有效。
配套文档：[范围/审计设计与完成度矩阵](managed-execution-scope-and-audit.md)。

## 决定

使用并加固上游已经交付的 Docker 后端。不要仅仅为了字面实现旧计划，就引入外部 `bwrap` 二进制、
第二套监管器/私有桥接或新的运行时选择依赖。需求是一个受管的执行边界；Docker 用不同的实现满足了其中
相当大的一部分。它并不会自动满足所有提议的策略、审计、动作授权或平台要求。

早先的计划保留在
[先前的设计修订](https://github.com/renaesop/ARTEX/blob/bd3547a3d65a609a2d5483a3593ce1113f7c8de7/docs/bubblewrap-backend-plan.md) 中。
它是历史，不是替换当前 Docker 默认值的指令。未来的替代后端需要具体且未满足的需求，并单独验收。

## 已实现的执行边界

main 的 [Compose 配置](../../docker-compose.yml) 与
[沙箱模式契约](../../internal/runtime/sandbox/types.go) 默认 `ARTEX_SANDBOX=required`。
`off` 是带有警告的显式降级模式，而不是 Docker 失败时的回退。
面板向 `artex-runner` 鉴权；runner 通过其套接字控制 Docker。
worker 既拿不到该套接字，也拿不到 runner 的 bearer token。

对每个任务，[DockerBackend](../../internal/runtime/sandbox/docker.go) 会创建：

- 一个执行该任务命令的 worker 容器，包括并发的逻辑 worker。它以 UID/GID 10001 运行，根文件系统只读，
  所有能力被丢弃，启用 no-new-privileges，带任务工作区和有界 tmpfs。
  main 基线挂载工作区；待定的 #596 仅额外增加公共 CA 包作为只读文件挂载。
- 一个内部任务网络。worker 没有通用的外网接入。
- 一个同时接入内部任务网络与出口网络的出口代理。它执行已批准的域名/CIDR 范围并固定上游拨号。
  其审计目录不会挂载进 worker。

模型调用、调度、审批与逻辑智能体循环仍在面板中。面板的 HTTP/WebFetch 使用独立的按任务范围检查。
浏览器、MCP 与文件服务必须按其实际执行路径评估，而不能因为 Bash 使用 Docker 就宣称它们已被隔离。
任务级隔离并不会让同一任务内的进程成为彼此不可信、各自拥有私有按次运行凭据/工作区的对等体。

## 现有契约与限制

| 领域 | main 的实现 | 剩余的验收边界 |
| --- | --- | --- |
| Runner API | Bearer 鉴权的 health、exec、kill 与 delete；结构化 argv、cwd、过滤后的环境、超时与范围字段 | 这是 [runner.go](../../internal/runtime/sandbox/runner.go) 与 [types.go](../../internal/runtime/sandbox/types.go) 中的实际 API，不是旧提案中带版本号的策略/能力/会话 API。 |
| 准入 | required 模式下的检查在没有可用 runner/Docker 时失败；不会自动回退到本地执行 | 需诊断缺失镜像、凭据、网络与有效的宿主机能力；仅启动成功并不能证明每一项隔离属性。 |
| Worker 限制 | 内存 2 GiB、2 CPU、PID 上限 512；执行输出由 runner 限制 | 设置是容器级的，由同级执行共享。它们不是端到端的任务网络预算，也不是面板/MCP 工作的聚合计量。 |
| 代理限制 | 内存 256 MiB、0.5 CPU、PID 上限 128 | 代理成本需单独归集；审计/网络饱和与故障行为仍需明确的契约。 |
| 出口 | 带范围与最终地址检查的 HTTP/CONNECT/SOCKS TCP | main 的 CONNECT/SOCKS 是不透明的。并不因此具备完整的端口/协议/路径/显式拒绝策略转换、通用浏览器/MCP 纳管或实时策略撤销保证。 |
| 证据 | 代理自有的连接 JSONL | 完整 URL 审计、任务代理凭据、CA 挂载与鉴权收集在 #596 中待定，不在 main 基线中。 |
| 身份 | 任务绑定的容器/网络/工作区、过滤后的执行环境 | 同一任务内的独立敌意 worker 没有被分别隔离；精确的运行/工具调用归因需要额外的可信关联。 |
| 维护 | 现有 runner/worker/代理镜像与 Go/Docker 集成 | 继续更新依赖/镜像、做有效限制测试与兼容回滚。不要把 bwrap 包/版本资格认定加为重复的发布阻塞项。 |

CPU/内存/PID 设置在命令执行之前通过 Docker 容器创建生效。支持矩阵仍须验证某个具体宿主机确实执行了它们。
现有的任务/意图 token、轮次与墙钟预算仍是权威；请使用它们的台账，而不要引入竞争性计量。
更大的预算契约见[主设计](managed-execution-scope-and-audit.md#remaining-policy-and-authorization-contract)。

## 现已合并的生命周期工作

[PR #764](https://github.com/martinxiao2025/ARTEX/pull/764) 已在本基线合并。
它串行化任务生命周期变更、拒绝未证实的 exec 完成、在超时/取消/失败后移除确切的 worker、
保护替换 worker 不被延迟清理误删，并在删除 worker 的网络之前先移除 worker。
移除失败会保留标识符以便重试。

整容器移除也会终止该任务的同级执行，同时保留其工作区且不影响其他任务的 worker。暂停/强杀可以使用
UID 进程扫描并保留代理/网络；删除路径是另一种操作。不要把进程清理测试说成“每次范围编辑都会同步撤销
所有现有代理隧道”。范围撤销、长连接通道以及控制面/策略故障仍是明确的测试用例。

相关回归测试：[exec 清理](../../internal/runtime/sandbox/exec_cleanup_test.go)、
[并发](../../internal/runtime/sandbox/exec_concurrency_test.go)、
[删除/强杀重试](../../internal/runtime/sandbox/docker_cleanup_test.go)、
[真实 Docker 隔离](../../internal/runtime/sandbox/docker_e2e_test.go) 以及
[exec 包装器实现](../../cmd/artex-exec-wrap/main.go)。

## 兼容性与资格认定

发布构建（`build.sh --release`）保留五个控制器发布目标，容器构建（`Dockerfile`）覆盖 Linux amd64/arm64。
这些是构建契约，不是原生 Windows/macOS 隔离的证据。Desktop/VM/远程守护进程上的 Linux 容器执行的是
Linux 工具；宿主机共享、凭据、挂载、网络、重启/撤销与有效限制需要分别测试。

早先的 cc01 x86_64 Docker 结果对被测分支是有用的限定证据，不是 ARM64/Desktop/集群的认证。
文档更新不会扩展该支持矩阵。本次修订不扩展内核/VM 比较与存储配额设计，也不在这些方面提出新保证。

网络兼容性的权衡依然明确：即使注入的动作被隔离，已批准的目的地仍可承载回调或数据外泄。
Docker 与 URL 日志并不承诺阻止反弹 shell。更强的动作或协议限制需要单独审查的策略与兼容性测试。

对于待定的 #596，请部署匹配的面板/runner/代理镜像，并保留其按任务仅挂载公共 CA 与独立的代理凭据。
固定（pinning）、mTLS 与仅 HTTP/2 的客户端无法使用其 HTTPS 检查路径；SOCKS 仍不透明。
回滚恢复的是兼容组件，而不是无沙箱执行，并保留留存的审计数据。

## 剩余工作，而不是第二个后端 PR

1. 对齐并完成 #596 的审计/调查验收，包括精确的动作/产物与次要目的地证据；不要宣称其 Draft 代码已合并，也不要把连接元数据当作完整 URL 证据。
2. 按主设计扩展当前范围/闸门，补齐剩余的策略、间接动作、预算、可信来源与撤销契约。
3. 维护合成的 Linux 回归测试，覆盖缺失代理变量、跨任务访问、清理失败、重启、超时对同级的影响、长连接通道、输出压力与有效资源限制。只有在实际平台测试之后才对其他平台做资格认定。

原来的四 PR 顺序已废弃。现有 Docker 实现与已合并的
#764 计入已交付工作；测试与打包随其验证的行为一同维护。不要为保留计划槽位编号而重建已完成的工作。