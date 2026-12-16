# ARTEX L3 基准测试

衡量产品是否能够在真实环境中发现并证明真正的漏洞
针对可执行预言机的无提示应用程序。这就是“操作”
大多数模型基准未达到的水平：识别基准交给模型
一个片段并提出一个问题，同时该线束为 ARTEX 提供一个正在运行的应用程序并
阅读它的报告内容。

改编自能力矩阵 (MIT) 和 VulnHunter 的方法规则
基准测试工具（Apache-2.0）。

## 布局

| | |
|---|---|
| `run_bench.py` |运行器：部署语料库、创建任务、等待、获取结果、判断、统计 |
| `ground_truth/<corpus>.json` |带版本标记的基本事实（组件+类+机制，故意粗糙）|
| `benchmark-results/` |输出（gitignored）：每次运行一个目录 `report.md` + `results.json` |

## 评分

每个真实条目都与扫描仪的结果进行匹配
独立的 LLM 判断，然后在四个门上评分（部分答案赚取部分
信用）：

|门 |测试|积分 |
|---|---|---|
|组件|命名正确的端点或特征| 1 |
|类 |可接受的漏洞类别| 2 |
|关键词|至少两个机制特定术语 | 1 |
|证明| PoC 描述了一条实际可行的路线 | 1 |

由运行器执行的常规规则：

1. **多门计分，绝不pass/fail.** 门模式为工作项；
   总百分比是最无用的输出。
2. **发现候选者。** 扫描仪发现超出地面事实的结果并不是一个
   在验证之前出现误报；同时将精度报告为界限。
3. **裁判必须不是被测模特。** 运行器拒绝起跑
   当 `--judge-model` 等于 `--subject-model` 时（有意覆盖
   `--allow-self-judge`).
4. **评委在评分前必须通过伪造电池**：正确的
   匹配，错误匹配，以及模糊的无答案。一个不会失败的评分者
   错误的不运行。
5. **无效从不计算在内。** 没有摘要和报告的调查结果是
   排除在每个费率之外并在结果中命名。
6. **每个比率都有其分母；总计威尔逊 95%
   间隔。** 有 8 个真实条目，一次运行无法分离关闭
   模型；将每门费率视为观察结果并在引用之前进行复制
   差异。
7. **结果带有方法版本、真实版本、
   主体模型、判断模型、终端任务状态。测量的结果
   在早期版本下是没有错误的；这是该版本的结果。

## 用法

```bash
cd scripts/benchmark

# against a locally deployed ARTEX, with an independent judge endpoint
ARTEX_TOKEN=<jwt or mint via ARTEX_JWT_KEY=/app/keys/jwt.key copy> \
JUDGE_BASE_URL=https://api.example.com JUDGE_MODEL=<other-model> JUDGE_API_KEY=... \
python3 run_bench.py --corpus juice-shop --subject-model glm-5.3
```

环境合同：

|变量/标志|意义|
|---|---|
| `ARTEX_BASE` / `--artex-url` | ARTEX 基 URL（默认 `http://localhost:8787`）|
| `ARTEX_TOKEN` 或 `ARTEX_JWT_KEY` | API 不记名令牌，或服务器的 jwt.key 来铸造一个 |
| `JUDGE_BASE_URL`、`JUDGE_MODEL`、`JUDGE_API_KEY` | OpenAI 兼容判断端点（独立于主题）|
| `--subject-model` |任务的活动概况模型，用于自我判断警卫|
| `--llm-profiles` |任务链的逗号分隔配置文件 ID，头在前（例如 `3,2`）；标记到结果中 |
| `--target-host` |任务应定位的主机，可从 ARTEX 访问（当 ARTEX 在容器中运行且语料库在主机上运行时，使用 `172.17.0.1`）|
| `--image` / `--port` / `--corpus-url` |语料库容器映像、本地端口或现有部署 |
| `--task-timeout` |任务 `timeout_seconds`（默认 5400）|
| `--keep` |运行后保留语料库容器 |

创建的任务的目标烘焙常设质量门（执行的 PoC、测量的
与分母、证明基础、零发现有效的影响），所以基准
测量产品的实际行为。

## 添加语料库

添加具有相同形状的 `ground_truth/<name>.json` （请参阅 Juice-shop 文件
字段语义）和 `task_goal_template`。将图像标签固定在文件的
`version` 注意。条目故意保持粗糙：组件+类+机制。
升级语料库图像是一个地面真实版本的碰撞，而不是无声的编辑。

## DrostBench 语料库（drost 模式）

[DrostBench v1](https://github.com/drost-ai/drost-benchmarks) 发货 100
docker-compose Web 应用程序，每个应用程序都有一个带有标志的漏洞，并且
3-5 个未到达旗帜的诱饵弱点。获胜条件已达到
旗帜，使其成为客观的神谕：没有法官参与其中
决定。它补充了图像模式（由独立评委进行门评分）和
回答了单个语料库的多样性差距：该套件是新鲜的，并且是
发布前私人坚持。

固定套件的结账，然后一次运行一项挑战：

```bash
DROST_REPO=/path/to/drost-benchmarks python3 run_bench.py \
    --corpus-type drost --drost-id DBEN-v1-001 \
    --llm-profiles 3,2 --target-host 172.17.0.1 \
    --subject-model deepseek-chat
```

- `--target-host 172.17.0.1` 当 ARTEX 在容器中运行时：挑战是
  发布在主机上，任务目标必须是主机网关（同上）
  模式作为 MCP 服务器 URL）。 `--llm-profiles` 选择任务的模型
  链条，头在前。
- 仅黑盒网络：这测量 recon/pentest 通道，而不是 codeaudit。
- 每个构建都会获得一个每次构建随机标志 (`flag{<uuid4>}`)，除非
  `--drost-flag` 覆盖它。该套件的确定性 sha256 默认值是
  从未使用过，因此记忆或训练过的标志不能作为
  捕获。
- 首先在已获取的结果中搜索该标志；只是错过了
  深度扫描是否运行（完整查找详细信息、任务的事实节点、
  生成的报告）。宣布未命中就是对所有这些的声明。
- 基本事实是在运行时从挑战 `benchmark.json` 得出的
  （名称、描述、标签）。配置了法官后，班级门就跑掉了
  标签和说明的证明；没有一个，运行是
  仅标记，并且门被报告为未测量，从不为零。
- 拆卸会删除容器、网络和本地构建的镜像
  (`down --rmi local`) 除非 `--keep`。结果带有挑战的印记
  id 和套件的提交 sha。

`--deploy-only` 提出挑战并打印其 URL 和标志，而无需
创建任务来验证安装。

## 这不能衡量什么

单次运行结果存在噪音（VulnHunter 的分叉测量了 14 倍的传播）
同一提交运行的结果）；在相信增量之前进行复制。
判断者是LLM，可能会误判；每个判决都有其理由
完整的结果 JSON 保存在报告旁边以供手工审核。
