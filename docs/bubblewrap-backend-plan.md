# 执行后端决策：Docker 取代 bubblewrap 计划

状态：**以前的 Go/bubblewrap 实施先决条件已被取代**。
2026-12-02 与主要协调
[`8f91643`](https://github.com/BaaRai/ARTEX/tree/8f91643).
保留历史文件名，以便现有的 PR/issue 链接继续工作。
同伴：[scope/audit 设计和完成矩阵](managed-execution-scope-and-audit.md)。

## 决定

使用并强化上游已发布的 Docker 后端。不介绍了
外部 `bwrap` 二进制文件、第二个 supervisor/private 桥或新的运行时
选择依赖只是为了从字面上执行旧计划。要求
是受管理的执行边界； Docker 使用以下方式满足了它的大部分要求：
不同的实现。它不会自动满足每个提议
政策、审计、行动授权或平台要求。

早期的计划仍然可用
[之前的设计修订](https://github.com/renaesop/ARTEX/blob/bd3547a3d65a609a2d5483a3593ce1113f7c8de7/docs/bubblewrap-backend-plan.md)。
这是历史，而不是取代当前 Docker 默认设置的指令。未来
替代后端需要具体的未满足需求和单独接受。

## 实施的执行边界

Main的[Compose配置](../docker-compose.yml)和
[沙箱模式合约](../sandbox/types.go) 默认为 `ARTEX_SANDBOX=required`。
`off` 是一种带有警告的显式降级模式，而不是 Docker 失败时的后备模式。
面板向 `artex-runner` 进行身份验证；运行器通过其套接字控制 Docker。
工作人员既不会收到该套接字，也不会收到运行者的不记名令牌。

对于每个任务，[DockerBackend](../sandbox/docker.go) 创建：

- 一个工作容器用于该任务的命令执行，包括并发
  逻辑工作者。它以 UID/GID 10001 运行，具有只读根文件系统，
  所有功能均已删除，无新权限、任务工作区和有界 tmpfs。
  主基线安装工作空间；挂起的 #596 仅添加公共 CA
  捆绑作为附加只读文件安装。
- 一个内部任务网络。该工作人员没有一般的外部网络连接。
- 一个出口代理连接到内部任务网络和出口
  网络。它强制执行批准的 domain/CIDR 范围并固定上游拨号。
  它的审计目录未安装到工作程序中。

模型调用、调度、批准和逻辑代理循环仍保留在面板中。
面板 HTTP/WebFetch 使用单独的任务范围检查。浏览器、MCP 和文件服务
必须通过其实际执行路径进行评估，而不是声明为隔离的，因为
Bash 使用 Docker。任务级分离并不使进程处于同一状态
使用私有每次运行 credentials/workspaces. 来执行相互不信任的对等方的任务

## 现有合同和限制

|面积 |主要实施 |剩余接受边界|
| --- | --- | --- |
|运行器 API |持有者验证的健康状况、执行、终止和删除；结构化 argv、cwd、过滤环境、超时和范围字段 |这是 [runner.go](../sandbox/runner.go) 和 [types.go](../sandbox/types.go) 中的实际 API，而不是旧建议版本的 policy/capability/session API。 |
|入场 |如果没有可用的 runner/Docker，必需模式检查就会失败；没有自动本地执行回退|诊断丢失的图像、凭证、网络和有效的主机功能；仅仅启动成功并不能满足所有隔离属性的要求。 |
|工作者限制 | 2 GiB 内存，2 个 CPU，PID 限制 512； exec 输出受运行器限制 |设置是容器级别的，由同级执行共享。它们不是端到端任务网络预算或 panel/MCP 工作的汇总核算。 |
|代理限制 | 256 MiB 内存，0.5 CPU，PID 限制 128 |单独归属代理费用； audit/network 饱和和失败行为仍然需要明确的契约。 |
|出口 | HTTP/CONNECT/SOCKS TCP 具有范围和最终地址检查 | Main 的 CONNECT/SOCKS 是不透明的。不存在完整的 port/protocol/path/explicit-deny 策略转换、通用 browser/MCP 注册或立即实时策略撤销保证。 |
|证据|代理拥有的连接 JSONL |完整的 URL 审核、任务代理凭证、CA 挂载和经过身份验证的收集在 #596 中待处理，而不是在此主基线中。 |
|身份 |任务绑定container/network/workspace，过滤执行环境|一项任务中的独立敌对工作者不会被单独收容；准确的 run/tool-call 归因需要额外的可信关联。 |
|保养|现有的 runner/worker/proxy 映像和 Go/Docker 集成 |继续 dependency/image 更新、有效限制测试和兼容回滚。不要添加 bwrap package/version 资格作为重复发布阻止程序。 |

CPU/memory/PID 设置是通过之前创建的 Docker 容器应用的
命令执行。支持矩阵仍然必须验证特定主机
实际上强制执行它们。现有的 task/intent 代币、回合和挂钟预算
保持权威；使用他们的分类账而不是引入竞争性会计。
较大的预算合同在[主要设计](managed-execution-scope-and-audit.md#剩余保单及授权合同)中。

## 生命周期工作现已合并

[PR #764](https://github.com/BaaRai/ARTEX/pull/764) 在此基线处合并。
它序列化任务生命周期更改，拒绝未经验证的执行完成，删除
timeout/cancellation/failure 之后的确切工作者，保留替代工作者
避免延迟清理，并在删除网络之前删除工作人员。
删除失败会保留标识符以供重试。

整个容器删除也会终止该任务的同级执行，而
保留其工作空间并让其他任务的工作人员独处。 Pause/Kill 可以
使用UID进程扫描并保留proxy/network；删除路径是
不同的操作。不要将流程清理测试变成一个声明
现有代理隧道通过范围编辑同步撤销。范围撤销，
长期存在的通道和 control-plane/policy 故障仍然是明确的测试用例。

相关回归：[exec cleanup](../sandbox/exec_cleanup_test.go)，
[并发](../sandbox/exec_concurrency_test.go),
[delete/kill重试](../sandbox/docker_cleanup_test.go)，
[真正的 Docker 遏制](../sandbox/docker_e2e_test.go) 和
[执行包装器实现](../cmd/artex-exec-wrap/main.go)。

## 兼容性和资格

保留五个控制器版本目标和 Linux amd64/arm64 容器
构建在[发布工作流程](../.github/workflows/release.yml) 中。这些是构建
合同，而不是本机 Windows/macOS 隔离的证据。 Linux 容器上
Desktop/VM/remote 守护进程执行 Linux 工具；主机共享、凭据、安装、
网络、restart/revocation 和有效限制需要单独测试。

早期的 cc01 x86_64 Docker 结果对于测试来说是有用的范围证据
分支，而不是 ARM64/Desktop/fleet 认证。文档更新不
扩展该支持矩阵。 Kernel/VM 比较和存储配额设计是
本次修订没有扩大范围，也没有在这些领域提出新的保证。

网络兼容性权衡仍然很明确：批准的目的地可以
即使在注入操作受到限制后，也会进行回调或数据泄露。
Docker 和 URL 日志记录不承诺防止反向 shell。行动更强
或协议限制需要单独审查策略和兼容性测试。

对于挂起的 #596，部署匹配的 panel/runner/proxy 映像并保留其
每个任务仅限公共 CA 挂载和独立代理凭据。固定、mTLS 和
HTTP/2-only 客户端无法使用其 HTTPS 检查路径； SOCKS 保持不透明。
回滚恢复兼容的组件，而不是非沙箱执行，并保留
保留审计数据。

## 剩下的工作而不是第二个后端 PR

1. 协调并完成 #596 的 audit/investigation 验收，包括准确的验收
   action/artifact 和次要目的地证据；不要调用它的草稿代码
   合并或将连接元数据视为完整的 URL 证据。
2. 用剩余的政策、间接行动、预算来扩展当前的 scope/gates，
   主要设计中的可信来源和撤销合约。
3. 维护缺少代理变量的综合 Linux 回归、跨任务
   访问、清理失败、重新启动、对兄弟姐妹的超时影响、长寿命
   渠道、产出压力和有效资源限制。获得额外资格
   仅进行实际平台测试的平台。

原来的四PR令已退役。现有的 Docker 实现和合并
#764 算作已交付的工作；测试和包装保持其行为
验证。不要重新创建已完成的工作以保留计划时段编号。
