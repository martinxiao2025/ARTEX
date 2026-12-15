# ARTEX L3 基准

衡量产品能否在真实应用里、无人提示地发现并证明真实漏洞，对照的是一个可执行的判定标准。
这是大多数模型基准够不着的"操作"层：识别类基准递给模型一段代码片段再提问，而这套测试台
递给 ARTEX 一个正在运行的应用，然后读它报告了什么。

方法纪律改编自 capability-matrix（MIT）与 VulnHunter 的基准测试台（Apache-2.0）。

## 布局

| | |
|---|---|
| `run_bench.py` | 运行器：部署题集、创建任务、等待、拉取发现、裁判、统计 |
| `ground_truth/<corpus>.json` | 带版本号的基准答案（组件 + 类别 + 机制，刻意粗粒度） |
| `benchmark-results/` | 输出（被 gitignore）：每次运行一个目录，内含 `report.md` + `results.json` |

## 评分

每个基准答案条目都由一个独立的 LLM 裁判与扫描器的发现进行匹配，然后按四道关卡评分
（部分正确得部分分）：

| 关卡 | 检验内容 | 分值 |
|---|---|---|
| component | 点名了正确的端点或功能 | 1 |
| class | 可接受的漏洞类别 | 2 |
| keywords | 至少两个机制特有的术语 | 1 |
| proof | PoC 描述了一条确实走得通的路径 | 1 |

由运行器强制执行的长期规则：

1. **多关卡评分，绝不只是通过/失败。** 关卡模式才是工作项；
   汇总百分比是最没用的输出。
2. **发现候选。** 超出基准答案的扫描器发现，在核实之前不算误报；
   在此期间精确率以区间形式报告。
3. **裁判不能是受测模型。** `--judge-model` 与 `--subject-model`
   相同时运行器拒绝启动（知情之下可用 `--allow-self-judge` 覆盖）。
4. **裁判在评分前必须通过一组证伪测试**：一个正确匹配、一个错误漏洞的匹配、
   一个含糊的不作答。连错误的都判不出来的评分器不会运行。
5. **无效项永不计入。** 没有摘要也没有报告的发现从每个比率中排除，
   并在结果里点名。
6. **每个比率都带着分母；汇总带 Wilson 95% 置信区间。** 只有 8 个基准答案条目时，
   一次运行区分不出相近的模型；把各关卡的比率当作观察值，引用差异之前先重复实验。
7. **结果盖戳**记录方法版本、基准答案版本、受测模型、裁判模型与任务的最终状态。
   在更早版本下测得的结果并不算错；它是那个版本下的一个结果。

## 用法

```bash
cd scripts/benchmark

# against a locally deployed ARTEX, with an independent judge endpoint
ARTEX_TOKEN=<jwt or mint via ARTEX_JWT_KEY=/app/keys/jwt.key copy> \
JUDGE_BASE_URL=https://api.example.com JUDGE_MODEL=<other-model> JUDGE_API_KEY=... \
python3 run_bench.py --corpus juice-shop --subject-model glm-5.3
```

环境变量约定：

| 变量 / 参数 | 含义 |
|---|---|
| `ARTEX_BASE` / `--artex-url` | ARTEX 的基础 URL（默认 `http://localhost:8787`） |
| `ARTEX_TOKEN` 或 `ARTEX_JWT_KEY` | API bearer 令牌，或服务端的 jwt.key（用它签发一个令牌） |
| `JUDGE_BASE_URL`、`JUDGE_MODEL`、`JUDGE_API_KEY` | OpenAI 兼容的裁判端点（独立于受测模型） |
| `--subject-model` | 任务当前配置档的模型，供自裁判防护使用 |
| `--llm-profiles` | 逗号分隔的配置档 id，任务链使用，第一个在前（例如 `3,2`）；盖戳进结果 |
| `--target-host` | 任务应当指向的主机，以从 ARTEX 可达为准（ARTEX 跑在容器里、题集跑在宿主机上时用 `172.17.0.1`） |
| `--image` / `--port` / `--corpus-url` | 题集容器镜像、本地端口，或一个已有的部署 |
| `--task-timeout` | 任务的 `timeout_seconds`（默认 5400） |
| `--keep` | 运行结束后保留题集容器 |

创建的任务目标里写入了长期的质量关卡（已执行的 PoC、带分母的量化影响、证明依据、
零发现也算有效），所以基准衡量的是产品真实的行为。

## 新增题集

添加 `ground_truth/<name>.json`，结构与现有文件相同（字段含义见 juice-shop
那个文件），并带上一个 `task_goal_template`。在文件的
`version` 说明里固定镜像标签。条目刻意保持粗粒度：组件 + 类别 + 机制。
升级题集镜像是基准答案的版本升级，绝不是悄悄的编辑。

## DrostBench 题集（drost 模式）

[DrostBench v1](https://github.com/drost-ai/drost-benchmarks) 附带 100
个 docker compose Web 应用，每个都有一个带 flag 的漏洞，外加 3-5 个够不到 flag
的诱饵弱点。获胜条件是拿到 flag，这使它成为一个客观的判定标准：这个判定没有任何
裁判参与。它补充了镜像模式（由独立裁判按关卡评分），并回答了单一题集的多样性缺口：
这套题是新的，发布之前是私有的保留集。

固定一份该题集的检出，然后一次跑一道题：

```bash
DROST_REPO=/path/to/drost-benchmarks python3 run_bench.py \
    --corpus-type drost --drost-id DBEN-v1-001 \
    --llm-profiles 3,2 --target-host 172.17.0.1 \
    --subject-model deepseek-chat
```

- ARTEX 跑在容器里时用 `--target-host 172.17.0.1`：题目
  发布在宿主机上，任务目标必须是宿主机网关（与
  MCP 服务器 URL 的写法相同）。`--llm-profiles` 选择任务的模型
  链，第一个在前。
- 只做黑盒 Web：这衡量的是 recon/pentest 这条线，不是 codeaudit。
- 每次构建都得到一个随构建随机生成的 flag（`flag{<uuid4>}`），除非
  用 `--drost-flag` 覆盖。题集确定性的 sha256 默认值从不使用，
  所以一个被记住或被训练过的 flag 无法当作一次通过来重放。
- 先在已经拉取到的发现里搜索 flag；只有没搜到时才运行深度扫描
  （完整的发现详情、任务的事实节点、生成的报告）。宣告未找到，
  是对上述所有内容的一个断言。
- 基准答案在运行时从题目的 `benchmark.json`
  推导（名称、描述、tags）。配置了裁判时，class 关卡依据 tags、proof 关卡依据描述来评；
  没有裁判时，运行只有 flag 一项，各关卡报告为未测量，绝不报告为零。
- 收尾会移除容器、网络与本地构建的镜像
  （`down --rmi local`），除非加了 `--keep`。结果盖戳题目的
  id 与题集的提交 sha。

`--deploy-only` 把一道题拉起来并打印它的 URL 与 flag，不创建任务，
用来验证一次安装。

## 这不衡量什么

单次运行的结果噪声很大（VulnHunter 的那个分支测得同一提交在不同运行间的发现数相差
14 倍）；相信一个差值之前先重复实验。
裁判是一个 LLM，可能误判；每个裁定都带有理由，
完整的发现 JSON 保存在报告旁边，供人工审计。
