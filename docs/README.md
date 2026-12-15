# 文档索引

ARTEX 的全部文档都在仓库里，按主题分组如下。每篇后面的一句话说明它回答什么问题。
文档正文用简体中文；代码、命令、标识符和界面上的英文保持原样。各文档标题前的
`<a id="…"></a>` 是保留的英文锚点，改标题时不要删。

第一次接触这个仓库，建议按这个顺序读：

1. [README.md](../README.md) —— 项目是什么、怎么装。
2. [ARCHITECTURE.md](architecture/ARCHITECTURE.md) —— 代码怎么分层、信任边界在哪。
3. [OPS.md](operations/OPS.md) 与 [SANDBOX.md](sandbox/SANDBOX.md) —— 怎么配置和运维，面板、runner、worker 怎么分工。
4. 要改代码：[CONTRIBUTING.md](../CONTRIBUTING.md) 与 [AGENTS.md](../AGENTS.md)。

## 入口文档

| 文档 | 内容 |
| --- | --- |
| [README.md](../README.md) | 项目介绍、快速开始、五种安装方式、配置、运维、架构鸟瞰、容器沙箱说明 |
| [INSTALL.md](../INSTALL.md) | 三种安装途径（一键脚本、Docker Compose、二进制或源码构建）的环境要求与常见错误 |
| [CONTRIBUTING.md](../CONTRIBUTING.md) | 贡献流程与 PR 规则、开发环境搭建、调试、跑测试 |
| [AGENTS.md](../AGENTS.md) | 给在这个仓库里工作的编码智能体的事实速查：目录地图、常用命令、编码约定、红线 |
| [SECURITY.md](../SECURITY.md) | 支持的版本与漏洞报告渠道 |
| [RSI.md](architecture/RSI.md) | 递归自我改进的契约：目前只有度量与影子记忆，没有 harness 搜索，也没有自我修改的代码 |
| [CHANGELOG.md](../CHANGELOG.md) | 面向用户的变更记录 |

## 架构与运维

| 文档 | 内容 |
| --- | --- |
| [ARCHITECTURE.md](architecture/ARCHITECTURE.md) | 代码级地图：资产图与探索图、包地图、执行流程、信任边界 |
| [OPS.md](operations/OPS.md) | 启动、配置优先级与环境变量、备份与恢复、密钥轮换、诊断 |
| [local-systemd-deployment.md](operations/local-systemd-deployment.md) | 用示例 unit 在 systemd 下部署二进制：系统用户、目录权限、单元设置 |
| [task-archive-storage.md](operations/task-archive-storage.md) | 任务归档默认在本地磁盘；可选的 S3 兼容后端把冷任务包迁到对象存储 |
| [scanner-user-agent.md](operations/scanner-user-agent.md) | 用 `task_user_agents` 给受支持的目标请求打上评估标识，便于 SOC 在 WAF 日志里关联 |

## 沙箱与执行

| 文档 | 内容 |
| --- | --- |
| [SANDBOX.md](sandbox/SANDBOX.md) | 面板、runner、worker 的分工；runner 内部 API；沙箱模式下的目标闸门与审批 |
| [MCP-CONTAINERS.md](sandbox/MCP-CONTAINERS.md) | `ARTEX_SANDBOX=required` 下，stdio MCP 按任务、按名称运行在专用容器里 |
| [network-access.md](sandbox/network-access.md) | `network_access` 工具：智能体如何为范围外的主机申请访问 |
| [runtime-script-targets.md](sandbox/runtime-script-targets.md) | 沙箱模式下，Bash 与自定义脚本的目标提取何时可以跳过 |
| [managed-execution-scope-and-audit.md](sandbox/managed-execution-scope-and-audit.md) | 托管执行的设计范围与完成度矩阵（部分实现；Docker 是当前后端） |
| [bubblewrap-backend-plan.md](sandbox/bubblewrap-backend-plan.md) | 执行后端决定：采用并加固 Docker，取代早先的 bubblewrap 方案（历史文件名保留） |
| [sandbox-runtime-evaluation.md](sandbox/sandbox-runtime-evaluation.md) | 沙箱运行时的评估结论与带日期的历史研究 |

## 流量录制与证据

| 文档 | 内容 |
| --- | --- |
| [traffic-har.md](traffic/traffic-har.md) | HAR 1.2 格式的流量导入与导出 |
| [traffic-rewrite-rules.md](traffic/traffic-rewrite-rules.md) | 捕获代理里的声明式重写规则：匹配、执行顺序、fail-open 语义 |
| [traffic-tamper-hooks.md](traffic/traffic-tamper-hooks.md) | 仅限运维人员的 Go 篡改钩子：受限的 Go 子集、资源上限、fail-open |
| [traffic-socks5.md](traffic/traffic-socks5.md) | 可选的 SOCKS5 入站代理与原始 TCP 录制 |
| [traffic-socks5-udp.md](traffic/traffic-socks5-udp.md) | 可选的 SOCKS5 `UDP ASSOCIATE` 与原始 UDP 录制 |
| [traffic-transparent.md](traffic/traffic-transparent.md) | 可选的 Linux 透明 TCP 入站（`REDIRECT`）与原始 TCP 录制 |
| [identity-diff.md](traffic/identity-diff.md) | `diff_identity`：对比不同会话录到的两段请求，排查对象级与功能级授权问题 |
| [vulnerability-traffic-evidence.md](traffic/vulnerability-traffic-evidence.md) | 漏洞的多流量证据：手动绑定与"智能体自动流量绑定"开关 |

## 智能体、模型与记忆

| 文档 | 内容 |
| --- | --- |
| [local-models.md](agents/local-models.md) | 在自托管模型上让任务以证明收尾的四项设置，以及常见症状的原因 |
| [maas-cache-affinity.md](agents/maas-cache-affinity.md) | 供应商层的缓存亲和：会话头、提示词缓存键与过期路由绑定的恢复 |
| [context-telemetry.md](agents/context-telemetry.md) | 每次 LLM 调用的上下文大小遥测（默认开启，只记大小，不记内容） |
| [dreamer-proposal.md](agents/dreamer-proposal.md) | Dreamer 的原始提案：只展示的记忆整合 |
| [dreamer-background.md](agents/dreamer-background.md) | Dreamer 当前的后台整合行为：节奏、预算、脱敏与关闭后的保留 |
| [dreamer-settings.md](agents/dreamer-settings.md) | Dreamer 的任务级设置标签页与修订号冲突处理 |
| [rsi-lessons.md](agents/rsi-lessons.md) | 跨任务的经验层（`ARTEX_RSI_LESSONS`）：off、shadow、inject 三种模式 |
| [chat-bridge.md](agents/chat-bridge.md) | 入站聊天桥：用 Telegram 机器人对话、下任务命令、远程审批 |

## 集成与外部工具

| 文档 | 内容 |
| --- | --- |
| [ghidra.md](integrations/ghidra.md) | 可选的 Ghidra sidecar：上传二进制、反编译、评估攻击面，不执行文件 |
| [MCP_SERVER.md](integrations/MCP_SERVER.md) | `artex-mcp-server`：把运行中的 ARTEX 暴露给外部 MCP 客户端与 IDE |
| [vedas-catalog.md](integrations/vedas-catalog.md) | 一次性 CLI：浏览本地 VEDAS 目录，校验摘要并读取 Nuclei 元数据 |

## 设计、评估与流程

| 文档 | 内容 |
| --- | --- |
| [XBOW_BENCHMARK.md](development/XBOW_BENCHMARK.md) | 用 XBOW 验证基准的黑盒题衡量 ARTEX（`scripts/benchmark/xbow_bench.py`） |
| [ai-pr-review-technology.md](development/ai-pr-review-technology.md) | AI PR 审查的流水线分析与 ARTEX 集成方案（状态：研究与设计） |
| [external-surface-methodology.md](development/external-surface-methodology.md) | 黑盒外部攻击面方法论：线索 → 动作 → 原因 |
| [operator-advisory-review.md](development/operator-advisory-review.md) | 发现引用 CVE 或 GHSA 编号时，操作者如何核对公告 |
| [go-test-isolation.md](development/go-test-isolation.md) | 重复运行传输层与冷却测试的命令，排查测试间的顺序依赖 |
| [browser-navigation.md](development/browser-navigation.md) | 页面导航如何用查询参数表示，以及前进/后退的处理 |
| [install-video-script.md](development/install-video-script.md) | 安装视频的分镜脚本；命令必须与 INSTALL.md 一致 |

## 各目录内的说明

| 文档 | 内容 |
| --- | --- |
| [internal/contract/sidequestion/README.md](../internal/contract/sidequestion/README.md) | `/btw` 旁路提问：实现边界、持久化与恢复、HTTP 契约 |
| [internal/contract/sidequestion/CONTEXT_BUDGET.md](../internal/contract/sidequestion/CONTEXT_BUDGET.md) | 旁路提问的上下文预算：token 估算、回放与滚动摘要、溢出恢复 |
| [internal/contract/sidequestion/VALIDATION.md](../internal/contract/sidequestion/VALIDATION.md) | `/btw` 的验证记录（2026-09-10） |
| [hardening/README.md](../hardening/README.md) | 可选加固：智能体获取第三方代码前要操作者审批的拦截规则 |
| [egress-guard/README.md](../egress-guard/README.md) | 可选的出口守卫容器：按 DNS 解析结果维护出口允许列表 |
| [wordlists/README.md](../wordlists/README.md) | 随附的 ffuf 字典、许可证，以及按需拉取社区字典的脚本 |
| [internal/agent/knowledge/README.md](../internal/agent/knowledge/README.md) | 内嵌的安全分类知识包（ATT&CK、WSTG、CWE）及其生成方式 |
| [scripts/benchmark/README.md](../scripts/benchmark/README.md) | L3 基准：衡量产品能否在真实应用里自主发现并证明漏洞 |
| [scripts/sql/README.md](../scripts/sql/README.md) | 一次性上线两个任务查询索引（`CREATE INDEX CONCURRENTLY`）及其回滚 |
| [scripts/submission_review/README.md](../scripts/submission_review/README.md) | 提交漏洞报告前的审查循环 |
| [web/src/i18n/README.md](../web/src/i18n/README.md) | 界面本地化：英文原文即键名，如何新增一种语言 |

`skills/` 下的是运行时提示词，不是给人读的文档，保持英文，不在本索引之内。
