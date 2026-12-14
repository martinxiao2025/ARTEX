# ARTEX 中的递归自我改进

状态：仅限度量与影子记忆。本仓库没有 harness 搜索、没有自动采纳，也没有自我修改的代码。

本文定义了未来任何 harness 优化工作必须满足的契约，
以免第一个实验悄悄变成一个无护栏的重写循环。

## 三个回路

| 回路 | 对象 | 状态 |
|---|---|---|
| A. 任务内 | planner、worker、retester、对抗闸门 | 已存在 |
| B. 跨任务 | 来自已关闭任务、受证据约束的经验教训 | 影子模式，PR #104 |
| C. 作用于 harness | 提示词、技能、工具指引 | **尚未构建**；本文即其契约 |

回路 A 产生任务增益。回路 B 旨在产生留存增益：一条经验教训必须能跨越已关闭的任务存活，
并改变后来的任务。回路 C 是唯一能产生改进者增益的回路，也是唯一可能悄悄损害产品的回路，
因此它排在最后。

## 回路 C 契约

任何提出、探测或采纳 harness 改动的 PR 必须同时满足以下全部条件：

1. **真实任务只负责提议，基准测试负责采纳。** 一个成功的赏金任务可以生成候选经验或改动，
   但绝不能作为采纳的证据。采纳需要留出集（held-out）基准运行，因为真实任务不可复现，
   且被其目标污染。
2. **每次采纳都需所有者批准。** 回路可以准备提案分支并展示 diff，但不得改变正在生效的提示词。
   采纳是一次明确的所有者动作，如同固定基线。
3. **不可变表面。** 以下内容永不进入搜索空间：
   对抗与质量闸门、范围与授权检查、提示注入防御、工具允许列表，以及由代码维护的提示词尾部
   （流量工具、产物规则、经验块）。只有可编辑的提示词正文、技能 Markdown 和工具描述可以被提议。
4. **一步回滚。** 每一次被采纳的提示词改动都是一个新 `agent_prompts` 版本，因此回滚只是改指针。
   技能是 git 下的文件；任何采纳都不得绕过审查。
5. **默认关闭的功能开关。** 回路在功能开关之后运行。开启它需要所有者决定，且每次运行都会检查该开关。
6. **有界的编辑预算。** 一轮可以提议有限数量的改动（随轮次退火）。评审者只提议预期可迁移的改动；
   修剪者拒绝只适配探测任务的改动。此点遵循 RRSI（arXiv 2609.24972）。
7. **归因。** 探测结果与同一任务、同一随机种子下未改动的基线做对比。回归归因到具体模块，
   而不是整个回路；模块化故障定位的思路来自 ModularRSI（arXiv 2609.14857）。
   配对进行演化/非演化对比，以防把安全回归错误归因，遵循 SEABench（arXiv 2609.35596）。
8. **不得自我批准，不得有隐式状态。** 回路不能设置自身状态、修改自身的验收标准，
   或以 `adopted` 写入经验库。经验状态变更始终是所有者动作。

未来的回路 C PR 只有满足以下条件才可接受：

- 有基准适配器和留出任务集，且与用于提议改动的任务无关；
- 有基线运行与候选运行，二者模型、种子、预算和评审器相同；
- 评审器独立于被测模型，并配有证伪测试组（现有 L3 runner 已强制这一点）；
- 给出各闸门带分母的结果，而不是单一总分；
- 有书面回滚路径和开关名称。

## 当前各层做了什么

- `GET /api/tasks/{id}/outcome`（PR #102）记录任务产出了什么、花了多少：
  按处置与严重度划分的发现、复测结论、token、工具调用、技能未命中、实际耗时。
- `ARTEX_RSI_LESSONS=off|shadow|inject`（PR #104）从终态任务中提取受证据约束的经验，
  在 `inject` 模式下，在规划器与执行器系统提示词之后追加一个由代码维护的“数据而非指令”块。
  状态保持为 `candidate`。
- `GET /api/skill-gaps`（PR #106）把已有的未命中台账转成能力待办清单。

这些都不会自行改变智能体的指令。影子模式的作用是在尝试任何 harness 改动之前，
度量检索是否有帮助。

## 致谢

准入规则（没有线索、动作和证据就不算经验）以及 propose/probe/compose 的形态来自：

> Harness^2: Recursive Agent Harnessing for an Open World.
> Ruiyao Xu, Yanfei Chen, Zhongying CuiZhu, Bhavana Dalvi Mishra, Yifei Ming,
> Han Yu, Rujun Han, Chen-Yu Lee, Tomas Pfister. arXiv:2610.14224, 2026.
> Google Research. Apache-2.0. https://github.com/google-research/harness2

设计中使用的证据分类法（任务增益、留存增益、改进者增益）及实现线索来自：

> awesome-rsi, lobehub. https://github.com/lobehub/awesome-rsi

上文引用的具体思路：

- RRSI: Regularized Recursive Self-Improvement of Agent Harnesses,
  arXiv:2609.24972（退火编辑预算、评审者与修剪者）。
- ModularRSI: Modular and Generalizable Recursive Harness Self-Improvement,
  arXiv:2609.14857（基于成功/失败对比的模块级故障定位）。
- SEABench: Benchmarking Endogenous Misalignment in Self-Evolving Agents,
  arXiv:2609.35596（配对演化/非演化归因）。
- Agentic Harness Engineering: Observability-Driven Automatic Evolution of
  Coding-Agent Harnesses, arXiv:2604.25850（可观测的改动，其预测稍后验证，与本文的基准闸门同一纪律）。
- A Safety in Self-Evolving Agents survey, arXiv:2610.00093（为何属性必须在累积和跨上下文复用中存活，
  而不只是入口筛查）。

只借鉴了思路。ARTEX 代码是独立的 Go 与 Python；没有复制 harness2 或所引用项目的任何源码。