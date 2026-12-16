# 沙箱运行时评估：当前决策和历史研究

2026-12-02 与主要协调
[`8f91643`](https://github.com/BaaRai/ARTEX/tree/8f91643).
**当前执行后端：Docker，已集成到上游。**
同伴：[scope/audit 状态](managed-execution-scope-and-audit.md) 和
[后端决策](bubblewrap-backend-plan.md)。

## 证据和范围

较早的 2026-11-27 研究比较了 SRT、Go/bubblewrap 和其他运行时或
编排选项。它先于上游当前的 Docker 任务执行
架构并选择了新的气泡包装适配器。该选择已被取代；
不得将其作为未决的执行先决条件提出。

详细的、过时的研究保存在
[之前的评价](https://github.com/renaesop/ARTEX/blob/bd3547a3d65a609a2d5483a3593ce1113f7c8de7/docs/sandbox-runtime-evaluation.md)。
其 package/release 编号、供应商功能声明和 Windows 限制是
历史快照，不是当前版本建议或新资格。
此版本检查 ARTEX source/PR 状态；它不会重复每个供应商调查，
安装替代运行时或运行新的跨平台遏制基准测试。

## 为什么决定改变

Main 已经提供了经过身份验证的 Go 运行程序、每任务 Docker 工作人员以及
网络、范围执行代理、隔离默认值、图像打包和
生命周期清理。 [#764](https://github.com/BaaRai/ARTEX/pull/764) 现已合并。
构建并行 bubblewrap supervisor/private 网关桥会重复
大量交付的工作并引入另一个 lifecycle/support 合同。

剩下的工作主要是政策一致性、可信证据、调查、
撤销和资格。更改包含原语并不通过
本身就提供了这些功能。因此，有用的比较是是否
替代方案缩小了具体测量的差距，而不是它是否符合旧计划
或者碰巧使用Go。

Docker 并未被宣称具有普遍优越性，现有的集成也并非如此
完整的安全资质证明。继续强化当前实施
违反其声明的保证。 main和pending之间的确切区别
[#596](https://github.com/BaaRai/ARTEX/pull/596) 被维护在
[补全矩阵](managed-execution-scope-and-audit.md#完成评估)。

## 四种不同的便携性声明

1. 主机操作系统上的 ARTEX 控制器 compiles/runs。
2. 它的客户端可以从该操作系统联系运行程序或沙箱服务。
3. 后端实际上在那里创建并强制执行执行边界。
4. 该边界执行所需的 guest/tool 操作系统和工具集。

Go API 或 Windows ZIP 不会建立本机 Windows 隔离。码头Linux
即使控制器位于其他地方，容器也会执行 Linux 工具。构建
工件、源可用性和成功启动不是运行时接受。
保留 Linux amd64/arm64、macOS amd64/arm64 和 Windows amd64 控制器版本；
单独限定实际执行器平台。 x86_64 cc01 测试不
验证 ARM64、Desktop/WSL、嵌套容器或任意远程运行程序。

## 为已证实的需求而保留的替代方案

- 轻量级本地适配器，包括以前的气泡包装方向，可以
  如果受支持的部署确实无法使用 Docker，则需要重新考虑
  合同。它需要自己的生命周期、策略传输、功能和测试。
- 本机 macOS/Windows 后端必须满足实际的主机凭据、进程、文件、
  网络和工具要求。不要从 SDK 继承资格声明，
  helper 存在于存档或 Linux 实现中。
- 可以针对显式威胁模型评估更强的 VM/runtime 配置文件。
  它们不能替代政策、提示边界或证据来源。
- 车队平台和编排系统在调度时变得相关，
  快照或远程池是具体要求。他们不仅仅需要
  更新此设计或完成现有的 Docker 审核路径。

不再依赖 bwrap、Node/SRT、Fence、VMM 或编排服务
本次设计修订引入。现有的前端和工具依赖关系保留
他们自己的要求。任何未来的选择都必须重新检查候选人当前的情况
官方来源和支持的工件而不是重复使用历史调查
作为当今的安全背书。

## 接受任何支持的执行配置文件

- 命名 runtime/image/platform/capability 版本、维护所有者、支持
  安装路径和兼容的upgrade/rollback程序。
- 在没有静默主机的情况下测试准入失败和不支持的功能或
  特权后备。仅配置值并不能证明有效的限制。
- 验证任务分离、environment/credential 边界和实际执行
  所有权。说明一项任务中的并发工作人员是否共享边界。
- 检查最终拨号范围、重定向、DNS/address 规则、上游代理、实时
  所有声明的托管路径上的撤销和长期通道。
- 明确声明 TLS 可见性和兼容性。检查 HTTPS 不会
  其本身实施 URL/method 策略，并且不透明流量无法提供 URL 路径。
- 练习捕获元数据、归因、retries/restart、有限损失、
  从报告的目的地到行动的持久性语义和调查。
- 验证 timeout/cancel/delete 清理、保留的重试状态和聚合资源
  会计。保留现有的调度程序预算和批准语义。
- 使用惰性 prompt-injection/deception 和 A→B 夹具。区分观察结果
  来自目标要求和远程影响；不承诺模型免疫，自动
  蜜罐识别或完全阻止允许的通道回调。

这些标准仍然适用于 Docker。提供运行时机制和
未满足的 product/security 合同必须单独评估。旧的固定
四PR计划并不是今天上游的实施清单。
