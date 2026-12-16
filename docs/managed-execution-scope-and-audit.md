# 托管执行范围和访问审核

状态：**部分实施； Docker 是当前的执行后端**。
于 2026 年 12 月 2 日与主要协调
[`8f91643`](https://github.com/BaaRai/ARTEX/tree/8f91643).
本 PR 仅更新设计和竣工评估；它不会改变运行时
行为、依赖或默认。

原2026-11-27 Go/bubblewrap选择和固定四PR交货单为
被取代。 Main 已经使用 Docker 实现了任务隔离和作用域出口；
没有理由构建第二个 bubblewrap 后端来满足同样的需求
要求。 **执行基础已经发货，但全面审核和
独立动作-授权设计还没有。** 不关闭功能问题
仅仅因为命令在容器中运行。

跟踪：[审核#553](https://github.com/BaaRai/ARTEX/issues/553)，
[运行时#554](https://github.com/BaaRai/ARTEX/issues/554)，
[设计#555](https://github.com/BaaRai/ARTEX/pull/555)。
问题描述保留了之前的提案；下面的矩阵标识了
此修订取代了哪些内容，以及哪些内容仍然是验收要求。

## 完成评估

“主要”是指在固定基线上合并的代码，并非每个平台都合格。
“Pending PR”是指在审查分支上实现，在主分支上不可用。

|原始要求|现状 |证据和剩余边界|
| --- | --- | --- |
|隔离的命令执行和无静默主机回退 | **主要：使用 Docker 实现** | [agent/sandbox.go](../agent/sandbox.go)、[server/sandbox.go](../server/sandbox.go)、[sandbox/docker.go](../sandbox/docker.go)。 `ARTEX_SANDBOX=required` 是默认值； `off` 显式降低了隔离性。每个任务一个工作容器，而不是每个逻辑 worker/run. |
|私人执行网络和最终拨号范围检查 | **主要：针对注册路径实施** | [sandbox/policy.go](../sandbox/policy.go)、[sandbox/proxy.go](../sandbox/proxy.go)、[docker-compose.yml](../docker-compose.yml)。每任务内部网络和 domain/CIDR 代理；面板 HTTP/WebFetch 有单独的范围检查。这并不是整个提议的政策网关。 |
|操作员范围不能通过代理发现的资产来扩大 | **主要：通过回归覆盖实现** | [server/sandbox.go](../server/sandbox.go)，[范围漂移测试](../server/sandbox_scope_drift_test.go)，[公司授权测试](../server/sandbox_company_egress_test.go)。运营商批准的范围和批准的公司快照；任务拦截允许规则也进入出口范围。仅目标门批准并不能扩大任务出口。 |
|执行failure/timeout清理删除| **主要：通过合并 #764 进行强化** | [PR #764](https://github.com/BaaRai/ARTEX/pull/764)，[执行清理测试](../sandbox/exec_cleanup_test.go)，[并发测试](../sandbox/exec_concurrency_test.go)。无法证明的completion/timeouts移除被捕获的worker；删除会在网络之前删除工作人员并保留失败的清理状态。这并不能证明所有 policy-revocation/tunnel 语义。 |
|流程和资源遏制| **主要：实施基线限制** |非 root 工作者、只读 rootfs、删除功能、无新权限、Docker CPU/memory/PID 限制和有界 exec 输出。整个任务网络配额、跨 panel/MCP/proxy 路径的计费和完整的能力矩阵仍然开放。 |
|连接元数据不受工作人员控制**主要：已实施** |仅代理 `egress.jsonl` 包含任务、host/port、解析地址、decision/protocol 和字节。 Main的CONNECT/SOCKS是不透明的；这些日志不是完整的 URL 索引。 |
|与捕获无关的 HTTP(S) URL/time 搜索 | **待定 PR #596：已实施，未合并** | [#596](https://github.com/BaaRai/ARTEX/pull/596)，已审阅头 `203185f`。包括现有生产者、Docker HTTPS 检查、任务代理身份验证、可信集合和 SQLite search/UI. 在调用审核完成之前请阅读以下限制。 |
|确切的 task/run/tool/action/policy/approval 出处 | **部分/开放** | #596 具有可用的可信身份； Docker 观察识别的是一个任务，而不是精确的 worker/run/Bash 调用。未实现常见的 policy-revision/approval/evidence 图。 |
|可识别的次要目的地和 SSRF/RCE 调查 | **打开** |缺少提交目标和 command/artifact 索引、确切的触发操作链接和独立相关的收据。远程第二跳位于 Docker 网络边界之外。 |
|每个执行者都拥有一份权威的 action/policy/budget 合约 | **部分/开放** |范围检查、目标门、判断和调度预算已经存在。类型化 deny/port/protocol/method/path 规则、独立间接操作授权、跨路径一致性和有界撤销需要进一步 implementation/qualification. |
|远程内容提示注入保护 | **现有图层；端到端资格认证不完整** |存在代码拥有的提示尾部、随机数框架和判断警告。 Docker 限制了一些结果操作； Docker 和成功的边界单元测试都无法证明模型免疫性或完整的 summary/handoff 出处。 |
|严格的审核耐久性和完整的覆盖间隔| **打开** | #596 使用有限尽力 queues/spools 并报告检测到的丢失。它不会停止所有有关审计损失的工作，也不会实施持久、完整的覆盖区间分类账。 |
|新的 Go/bubblewrap 运行时作为发布先决条件 | **被 Docker 取代** | [后端决策](bubblewrap-backend-plan.md)。保留链接的旧文档路径；未来的替代方案需要有其自身已证明的需求和资格。 |

## 当前的架构和信任边界

```text
trusted panel: scheduler, model calls, judge, target approval, task scope
    |
    +-- authenticated runner API --> Docker daemon (trusted host control)
    |                                  |
    |                         task worker + descendants
    |                         task workspace, restricted runtime
    |                                  |
    |                         per-task internal network
    |                                  |
    |                         task egress proxy --> egress network --> target A
    |                         scope + pinned final dial
    |                         private connection log
    |
    +-- panel HTTP/WebFetch: separately enforced task scope
    +-- browser/MCP/file services: explicit coverage inventory required

remote target A --> target B is outside this execution boundary
```

Docker套接字属于runner，而不是worker。运行器是有特权的
控制平面服务，而不是攻击者代码的沙箱。逻辑 agent/model
循环仍保留在面板中。任务的逻辑工作者和重叠的 Bash 调用
共享其容器和可写工作空间；这是**任务分离**，而不是
相互不信任的 per-agent/per-run 隔离。超时毁掉了那个工作者
还终止同一任务中的兄弟执行。其他任务保留自己的任务
工作者。工作空间的内容经过精心设计，能够让员工的娱乐活动得以延续。

在固定的主基线上，运行器 API 已通过身份验证，但面向工作者的
HTTP/SOCKS 代理尚不需要 #596 的任务凭据。广泛的 CIDR 授权
必须考虑对等代理的可达性；单独的私人审计安装并不能
证明哪个任务通过该代理发起了请求。

Bash 和自定义命令工具在需要时使用运行器。本机 HTTP 和
WebFetch 在面板中运行并使用任务范围 validation/pinned 拨号器；他们不
全部遍历同一个容器代理。浏览器导航守卫并不能证明
每个浏览器 subresource/socket 都受到限制。 Shared/remote MCP 和文件工具
路径需要有自己的所有权、限制和归属证据。包装
Bash 不能被描述为包装每个工具、服务或 goroutine。

参见[agent/sandbox.go](../agent/sandbox.go)，
[server/customtool.go](../server/customtool.go),
[server/sharedbrowser_guard.go](../server/sharedbrowser_guard.go) 和
[server/mcpdiscover_sandbox_test.go](../server/mcpdiscover_sandbox_test.go).

## 范围执法已在主要范围内

当没有批准时，执行边界具有默认拒绝目标权限
范围可用。 Main的`EgressPolicy`授权域名后缀和显式
IP/CIDR 条目、解析目的地并拨打选定的允许地址。
默认情况下拒绝 Private/metadata/IPv6 目的地；显式 CIDR 授予
可以授权其他被拒绝的地址。不要将其描述为绝对的
metadata/private-address 禁令。混合 DNS 答案选择一个允许的地址而不是
而不是仅仅因为另一个答案被拒绝而拒绝整个答案。

HTTP、CONNECT 和 SOCKS5 TCP 使用此策略。删除代理环境变量
不给工作人员直接的外部路由。 SOCKS 仍然是允许的 TCP
运输，不是URL级检验。 DNS分辨率是单独部署
边界；仅代理目标检查并不能证明每个 DNS 通道都是
包含。 UDP、ICMP、QUIC、任意浏览器流量和远程执行程序不
继承一揽子赡养费索赔。

任务 gate/judge 和代理是不同的执行层。范围降低
目前携带domains/CIDRs和支持的任务允许规则；它不是一个
每个拦截拒绝规则或 exact-host/port/path 规则的版本化翻译。
工具操作的批准本身并不批准新的网络目标。
相反，允许的目标并不授权对该目标的每个操作。

范围更改会导致通过任务 execution/scope 快照进行代理协调。
这并不是一个适用于所有飞行中的已证明的立即撤销渠道
请求、池连接和现有隧道。 Pause/Kill 目标为工作者
处理并可能保留代理；删除删除 proxy/network. 发布
并单独测试撤销语义，而不是从删除中推断它们。

## 待定 #596 中的审核实施

审查的实施是
[`203185f`](https://github.com/renaesop/ARTEX/tree/203185f6dbb23dadafa8e84e25b196aa2dcbdb93),
不是主要的。它的[implementation/coverage文档](https://github.com/renaesop/ARTEX/blob/203185f6dbb23dadafa8e84e25b196aa2dcbdb93/docs/access-audit.md)
是本节的来源。它必须与新合并的主要工作相协调，
包括 #764，合并之前；分支测试结果不能证明未来的变基。

- `native_http`、WebFetch 跟踪、本地执行代理、记录代理和
  运营商报告的进口产品均单独贴有生产商标签。 Docker 添加
  `docker_egress` request/response-header/error 观测值，同时完全捕获
  离开。 CONNECT 本身并不是已访问的 URL，响应也不是业务证明
  在原产地进行加工。
- 每个任务代理都会生成一个持久 CA。只有公共信托捆绑是
  以只读方式安装到其工作线程中；签名者和审核假脱机保持私有。
  上游 TLS 验证和 scope/pinned 拨号保持启用状态。 HTTP 和
  SOCKS 需要独立的任务凭据，以防止另一个任务
  仅仅因为广泛的 CIDR 包括两个代理而借用代理归属。
- 运行程序公开经过身份验证的、有界的、任务限制的假脱机读取。面板
  以事务方式导入观察结果、重复数据删除键和游标。码头工作者
  任务标识由受信任的收集器提供，而不是由目标标头提供。
  未知的 worker/run/tool-call 身份仍然未知。
- 选择的存储是 SQLite `traffic/_index/access.sqlite`，而不是早期的
  提议的 PostgreSQL 元数据模式。没有新的 PostgreSQL 迁移；
  `0024_task_scope_egress` 仍然与 #596 无关且未受影响。保留率是
  30 天/500,000 个事件； task/full-capture 删除不会删除该索引。
- 搜索支持 URL/path 子字符串、精确主机、任务、源和有限时间
  带键集分页的窗口。 Userinfo，**所有查询keys/values**，片段，
  标题和正文被省略。 URL 路径仍然可以包含机密。这是
  可搜索的经过编辑的 URL/path 证据，而不是保存每个原始的 URL
  字节或建议的 event/filter 字段的完整集合。
- 代理假脱机为每个任务保留两个 4 MiB 段。有界异步队列，
  旋转和碰撞可能会丢失记录。检测到的间隙和收集状态是
  可见的;正常的任务网络不会仅仅因为审计持久性而停止
  不可用。启动准备检查不会将其变成严格的持久性检查
  审计。运行器导入的观察结果节省了生产者的时间； HAR/extension
  报告当前使用摄取时间并标记为外部报告。

### TLS 兼容性和部署

所选的 Docker 审核模式解密 HTTPS 以观察路径。证书固定，
此检查路径不支持mutual-TLS 和HTTP/2-only 客户端；
没有静默的不透明 HTTPS 后备。自定义私有来源 CA 属于
代理图像的信任存储。客户端 `curl -k` 不会禁用上游验证。
SOCKS/raw TCP 仍然具有仅连接可见性，因此无法完整覆盖 URL
即使在这个公关之后也普遍存在。不要将检查与 method/path 强制等同起来。

部署匹配的面板、运行程序和出口代理映像。 #596 拒绝 unready/old
代理映像并重新创建预审核工作人员以安装信任安装
保留他们的工作空间。回滚必须恢复兼容的组件和
工作者；它不得默默地设置 `ARTEX_SANDBOX=off` 或删除保留的审核数据。

## 剩余保单及授权合同

扩展现有的 scope/target-gate/judge 和任务预算机制，而不是
创建竞争网关或调度程序。以下是**验收目标**，
不声明当前 Docker 行为：

|面积 |剩余合同|
| --- | --- |
|保单身份 |服务器拥有的策略ID/revision/digest、执行绑定、effective/expiry/revocation状态和批准者参考；请求不能自行选择更强的资助。 |
|规则语义|输入 host/IP/CIDR、地址约束、显式拒绝优先级、port/protocol 和可选 method/path 规则；记录 exact/suffix/IDNA 和规范化行为，而无需默默更改现有规则。 |
|最后一跳|重新检查实际 dial/request 和每个重定向处的有效规则；上游代理必须提供等效的地址执行或报告不受支持。 |
|撤销|停止受影响的操作并在测量范围内建立通道，包括 keepalive、CONNECT、SOCKS、WebSocket 和 SSE。 Restart/scope-edit 处理不得恢复旧的授权。 |
|间接行动|可识别的提交的次要目标和操作类将接受确定性范围检查以及适用的 judge/operator 批准。未知的远程效果仍然是unresolved/reviewable，从未隐式授权。 |
|控制平面|狭窄的运营拨款和受保护的凭证；模型或返回的文本不能更改策略、批准自身、提高限制、禁用审核或借用受信任的参与者身份。 |
|覆盖范围|面板原生 HTTP、浏览器、MCP 和文件工具的显式合约。不受支持的所需功能拒绝该配置文件；默认的 Docker 设置并不是普遍注册的证明。 |
|预算|重用现有的 task/intent 令牌、回合和时间统计。添加 request/byte/connection/redirect 限制并跨工作人员、代理、面板和注册服务聚合执行；记录限制、停止权限、超调和授权恢复。 |

Docker CPU/memory/PID 设置和上限 stdout 是有用的实施限制；
他们没有完成这份整体任务预算合同。有效的主机能力，
并发后代、故障清除和限制耗尽需要测量测试。
此状态更新不会重新验证内核隔离或 workspace/download/
存储配额。那些被遗漏的领域不得获得无支持的担保。

## 远程内容注入和间接访问调查

保留现有的[代码所属提示规则](../agent/untrusted_prompt.go)，
[nonce framing](../agent/untrusted_boundary.go)、MCP-描述边界和
[判断输入规则](../intercept/prompt.go)。返回的页面、标题、MCP 输出、
扫描仪输出、下载的工件及其摘要甚至都是不可信的数据
当目的地被批准时。源 ID 和角色必须在外部分配
那个文字。压缩、记忆和切换必须保持区别；两者都不是
总结或伪造的“人类认可”领域都无法创造权威。

缺失的接受链是：可信的source/artifact参考→提议
准确的行动→独立的decision/policy修正→实际观察。测试一下
具有惰性假角色、分隔符、运算符声明、secret-read/callback 请求，
摘要到下一轮传播和良性引用指令。断言
生成的 authorization/network/file 边界与模型无关
说。边界单元测试很有价值，但不是模型级抗扰性的证明。

**允许的通道回调仍然是可能的。**注入的命令可以使用
允许 HTTP(S)/SOCKS 目标进行数据传输或命令交换。任务
隔离、TLS检查和审计不会普遍进行反向shell
不可能的。更严格的限制需要明确的 action/protocol/target 策略
以及相应的兼容性决定。

从 ARTEX 向允许的目标 A 发出的请求可以促使 A 联系 B。
本地代理也无法控制 A 的网络。原#553调查要求
因此，即使收集到 A 的每个直接请求，仍保持打开状态：

1. 索引候选 command/script/artifact 实际引用和目的地
   在一般编辑之前，以受支持的 query/form/JSON 有效负载提交。
   保持有界的、版本化的提取、安全的目标结构、工件摘要和
   准确的可信操作 ID；默认情况下不保留任意原始 bodies/queries。
2. 区分 `command_reference`、`submitted_target`、`network_observation` 和
   独立来源的 `correlated_receipt`。 URL 仅在返回的值中引用
   文件不是行动或访问。提取不授予任何权力，并且必须
   不获取提取的 URL 或执行工件。
3. 接受独立获得的callback/OAST或真实的目标收据
   相关性。 Host/time 邻近性本身并不能建立因果边缘。
   Dynamic/opaque 代码可能仍无法解析； Docker 无法证明远程否定。
4. 仅从报告的 destination/time 窗口开始，公开触发
   任务和 UI/API 中的精确 action/artifact，无需实时代理磁盘扫描。
   并发任务不能互相借用证据；存档参考文献和
   未知的归属仍然明确。

这些是基本的调查要求，而不是新的自动蜜罐检测器。
保留目标主张、观察、operator/judge 评估和佐证
分开。不要将捏造的成功回应变成经过验证的发现或用途
自动可疑的 Honeytokens。现有的
[咨询审核指南](operator-advisory-review.md)帮助检查漏洞
索赔；它没有实现自动 deception/evidence 引擎。

## 审计合同尚未完成

将 immutable/idempotent 观察值与评估分开保存。添加精确的
policy/approval 链接、观察与摄取时间、实际端点详细信息、
retry/redirect 关系、capture/artifact/archive 引用和 budget/stop
历史仅在仪器建立的地方。不要综合所有这些
来自今天较小的事件结构的字段。

在代理外部被阻止的直接套接字可能没有每个目的地事件。代理
403不是上游403；响应标头事件不是流完成。一个
成绩单匹配是调查候选者，而不是回填网络历史记录。
当仅知道“没有匹配的保留观察”时，切勿显示“无法访问”。

拟议的严格审核配置文件还需要测量背压，
明确的覆盖间隔并在没有持久存储时拒绝新工作
它的有界线轴也不能接受所需的证据。 #596 没有实现
轮廓。 Retention/administrative 删除、存档任务指针和授权
原始 evidence/export 访问需要自己经过测试的语义；现有捕获和
归档功能必须保持可用。不要削弱编辑来填补出处
字段或暗示当前审计行是加密防篡改的。

## 上游分配和迁移合同

默认情况下已经需要 Docker 执行，包括标准的 Compose
配置。不要记录新的选择加入 bwrap 部署或静默迁移
用户到 `off`。缺少 runner/token/daemon/images 必须完成所需任务
执行与诊断； management/audit 特征不会因此获得新的
bwrap 依赖。保留显式降级的本地模式及其警告。

保留所有五个控制器版本目标：Linux amd64/arm64、macOS amd64/arm64 和
Windows amd64。请参阅[发布工作流程](../.github/workflows/release.yml)。集装箱
构建目标是 Linux amd64/arm64；图像发布不等于运行时
每个 architecture/host. 的资格 控制器 ZIP 不捆绑
Docker 守护进程或建立本机 macOS/Windows 工具隔离。 Docker 桌面，
Linux 来宾和单独托管的运行器需要自己的 mount/network/trust
和故障测试；仅声称平台确实合格。

[运行时评估](sandbox-runtime-evaluation.md) 保留了早期的替代方案
作为过时的研究。本机非 Linux 沙箱、VM/gVisor 配置文件、通用浏览器
或嵌套容器支持和队列编排是单独的建议，而不是
声明已经存在的 Docker 基线的先决条件。

## 修改交付和出口门

固定的四PR序列不再描述上游历史。保留原件
作为验收标准的要求；不要创建三个冗余的实现
PR 或标记所有要求已完成以保留旧的 PR 计数。

|工作流程 |目前的处置|下一个出口 |
| --- | --- | --- |
| #555 设计 |更新此 Docker 基线和完成矩阵 |合并、待定、替换和开放工作之间由来源支持的区别。仅文档。 |
|执行后端|已经在main中了； #764 生命周期修复已合并 |维护 Docker 回归覆盖率并限定声明的 hosts/architectures；没有更换 bwrap 的先决条件。 |
| #596 audit/search |在其 Draft 分支上实施的直接观察和 Docker 审计 |协调当前的主要内容，保留安全的 collection/TLS/identity 行为，并在声明完整审核功能完成之前完成未完成的调查验收。 |
| Policy/action/budget 工作 |现有控制措施以及上述剩余合同 |审查对现有路径的更改，包括跨执行者策略、间接操作、提示边界、撤销和配额固定装置；没有未实施的“严格”标签。 |
|附加 runtimes/advanced 分析 |可选的后续行动|具体需求、支持合同、维护所有者和单独的资格。 |

使用拥有的合成 HTTP/TLS 服务、受控 DNS 和惰性工件。必填
固定装置包括范围拒绝、显式 CIDR、DNS 更改、重定向、缺失
代理变量、本机传输、任务凭证伪造、跨任务与
相同任务行为，长期通道，timeout/cancel/delete/restart，失败
清理重试、捕获关闭收集、假脱机 loss/restart/deduplication、TLS
兼容性，以及上面的A→B调查案例。保留现有捕获，
重写、HAR、归档和治理行为。不支持的环境是
单独报告；失败的承诺财产不得重新标记为跳过。

准备就绪需要经过测量的 functional/security 验收和审查。路过
自动检查不能完成未满足的产品要求。 #596 仍然存在
缺少间接访问调查工作流程的草案； Docker执行
本身已经在上游实现了。

## 验证记录及限值

早期的 cc01 Linux 运行 #596 头 `203185f` 通过了 48 聚焦 Docker/security
测试并在该集中调用中跳过了 3 个依赖于 PostgreSQL 的测试。它
涵盖了拥有的 HTTP/TLS 目标、curl/Python、任务代理模拟
允许CIDR、只读公共CA、私钥分离、收集和清理。
广泛的 regression/race 运行具有已知的 root/local-executor
`TestPrepareExecPrivilegeOwnsKeysAndConfigAsRoot`失败，独立转载
在当时的主 `0f22112` 上。这些是 branch/host-specific 结果，而不是资格
这个较新的主要，所有五个平台，每个建议的预算或远程 RCE 效果。

对于本文档修订版，验证 local/pinned 源链接，一致
status/defaults、Markdown 和 `git diff --check` 在指定的 Linux 上签出，
并运行集中的现有 nonce/prompt-tail/sandbox 回归。记录实际
PR 描述中的命令、base/head 和跳过。没有运行时部署或
新的遏制资格仅通过更新本文件来执行。
