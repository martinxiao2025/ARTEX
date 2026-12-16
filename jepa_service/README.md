# 阿尔泰克斯杰帕

ARTEX 面板的可选边车：小型预测世界模型
（JEPA 风格，PyTorch）对目标 Web 应用程序的答案进行评分
到一个请求。 Go 面板（包 `jepa`）向其发送规范描述
HTTP 交换并读回数字。

它不是什么：

- 它只是一个得分手。它以数字回答，从不以文本回答。
- 它永远不会看到 URL、标头值、主体或凭证：面板
  仅发送形状、散列和固定字。
- 该服务不打开任何类型的出站连接。正在下载
  发布的权重是一个单独的一次性命令（`fetch_weights`），
  服务永远不会运行。

**模型开始时未经训练，在经过训练之前是无用的
转换小组记录的，或给定发布的权重。**没有
检查点，或者没有 PyTorch，
该服务回答 `"model":"untrained"`、`"trained":false` 和全零，
并且专家组不会对其采取行动。

## 布局

- `src/jepa_service/features.py`：验证和特征化器（仅限 numpy）。
- `src/jepa_service/model.py`：模型 (PyTorch)。
- `src/jepa_service/train.py`：离线训练器。
- `src/jepa_service/serve.py`：HTTP 服务，仅推理。
- `src/jepa_service/fetch_weights.py`：已发布的一次性下载
  检查点（仅限标准库）。

电线合同（版本 1）由固定装置固定在
`../jepa/testdata/wire/`，Go 客户端测试和这些测试共享。

## 服务环境

|变量|默认 |意义|
| --- | --- | --- |
| `ARTEX_JEPA_TOKEN` | （必填）|不记名令牌，至少 16 个字符。如果没有它，或者使用包含 `$(` 或 `${` 的服务，服务将拒绝启动（退出代码 2）：未扩展的命令或变量。 |
| `ARTEX_JEPA_ADDR` | `127.0.0.1:8790` | TCP `host:port` 收听。 |
| `ARTEX_JEPA_UDS` |取消设置 | Unix 套接字路径；设置后，将使用它来代替 TCP。该路径上的陈旧套接字将被替换，任何其他文件都会被拒绝。该套接字是使用模式 0600 创建的。
| `ARTEX_JEPA_CHECKPOINT` | `/data/jepa/model.safetensors` |启动和重新加载时加载的检查点。 |
| `ARTEX_JEPA_DEVICE` | `cpu` |手电筒设备：`cpu`、`cuda`、`mps`（Apple Silicon）或 `auto`，即 `cuda`，否则为 `mps`，否则为 `cpu`。日志使用设备所服务的型号来命名设备。对于机器没有的设备，检查点不会加载，服务也不会经过培训。 |

每条路线（包括 `/v1/health`）都需要 `Authorization: Bearer <token>`。

## 火车

面板在打开记录的情况下每天附加一个文件到
`<data dir>/jepa/transitions-YYYYMMDD.jsonl`，面板用户专用。运行
培训师作为该用户（或在目录的私人副本上）：

```
python -m jepa_service.train --data <data dir>/jepa --out <data dir>/jepa/model.safetensors
```

选项：`--resume PATH`、`--epochs N` (30)、`--batch-size N` (256)、
`--lr F` (0.001), `--seed N` (0), `--per-host-cap N` (20000),
`--device auto|cpu|cuda|mps` (`cpu`), `--allow-collapsed`.

- 只有直接在 `--data` 中名为 `transitions-*.jsonl` 的常规文件才是
  读;链接不被关注。不解析或验证的行是
  跳过并计数。
- 每个主机最多保留 `--per-host-cap` 转换（水库
  采样），因此一个大目标无法占据主导地位。
- 大约十分之一的单元格（任务、资产、参与者、端点）被保留
  通过稳定的哈希进行验证。过渡太少了
  使用代码 2 拆分训练器退出。
- 最后它打印一行 JSON 诊断信息：`min_dim_std`，
  `val_latent_loss`、`auroc_block`、`auroc_noop`（当类为 null 时
  不存在）和校准常数。
- 塌陷防护：当`min_dim_std`时，最小每维标准
  验证潜伏的偏差低于 0.01 训练器退出时
  代码 3 并且不写入任何检查点，除非给出 `--allow-collapsed`。
- 检查点以模式 0600 原子方式写入。运行的服务
  作为培训师之外的另一个用户无法阅读其书面内容：
  `docker-compose.jepa.yml` 的 `jepa-train` 作业在以下组中运行
  服务并以 `chmod 0640` 结尾。
- `--device mps` 在 Apple Silicon Mac 的 GPU 上训练，`cuda` 用于
  NVIDIA GPU。`auto` 在可用时选择 `cuda`，否则选择 `mps`，再否则选择
  `cpu`；JSON 行会记录所使用的设备。检查点不
  取决于训练它的设备：服务自行加载它。
  `mps` 需要在 macOS 本身上运行：Mac 上的容器是 Linux，其中
  该设备不存在，并且该映像包含 PyTorch 的 CPU 版本。

## 检查站

检查点是一个安全张量文件：模型的张量加一
元数据条目，`artex_jepa`，格式版本 (2) 的 JSON 文本，
模型 ID、两个输入大小、校准常数和训练
诊断。

这里没有任何东西可以解开：没有 `torch.load`，没有 `torch.save` 也没有
pickle 导入到包中，`tests/test_no_pickle.py` 保持不变。一个
任何其他格式的文件（包括 pickle 或 PyTorch 存档）都会被拒绝
而不被解释。加载程序还会检查版本、尺寸、
模型 ID 和校准常数，拒绝不是的张量
与模型完全相同，并且不会打开超过 512 MiB 的文件。人
加载他们没有训练过的权重：检查点必须保留数据。

## 公布的权重

```
python -m jepa_service.fetch_weights --url URL --sha256 HEX --out PATH [--force]
```

下载已发布的检查点，并在 SHA-256 后将其安装在 `PATH`
是 `HEX`。该服务从不调用它：将其作为自己的短期进程运行
（`docker-compose.jepa.yml` 的 `jepa-fetch` 服务，Job
Helm 图表中的 `jepa.weights`）。

- 仅限 `https://`，对于 URL 和每个重定向（最多 5 个），不带
  URL 中的凭据。该命令没有其他方案的处理程序。
- 最多 512 MiB，检查公布的大小和接收的字节；
  30秒没有一个字节或者15分钟就全部结束了。
- 这些字节转到 `PATH` 旁边的临时文件，该文件是使用模式 0600 创建的
  在任何连接之前。只有当摘要匹配时才给出模式 0640
  并重命名为`PATH`。否则什么都不会安装。真是一场杀戮的奔跑
  剩下的会被下一个删除。
- 已位于 `PATH` 的文件被保留：具有相同的摘要，没有任何内容
  下载后，需要用另一个`--force`来替换它。
- 退出代码 0 当检查点已安装、已经存在或保留时为 1
  拒绝或下载失败，2 使用错误。它打印的一行
  从不持有 URL。

在线学习在成长的机器上再次运行训练器 `--resume`
存档，然后调用 `/v1/reload`。没有别的了。

## 发球

```
ARTEX_JEPA_TOKEN=... python -m jepa_service.serve
```

路线：`GET /v1/health`、`POST /v1/score_batch`、`POST /v1/observe`、
`POST /v1/reload`。一次调用最多 32 个项目，一个正文最多 4 MiB；
POST 上需要 `Content-Length`。

训练后重新加载：

```
curl -s -X POST -H "Authorization: Bearer $ARTEX_JEPA_TOKEN" -d '{}' http://127.0.0.1:8790/v1/reload
```

如果新的检查点未加载，则先前的模型将保持不变
答案是 500 `{"error":"reload_failed"}`。

日志中每个请求只有一行，包含方法、路径和状态，而不是
令牌、标头或正文。

## 数字代表什么意思

- `p_block`：目标拒绝请求的概率（速率限制，
  过滤器，不可用）。
- `p_noop`：没有任何变化的概率。
- `shift`：预测的下一个状态距当前状态有多远，除以
  通过验证转换的中位数。 1 是通常的班次。
- `uncertainty`：四个乐团负责人的分歧除以其
  验证中位数。 1 为通常的不确定度；更多意味着模型
  还没有见过像这一对的东西。
- `surprise`（仅观察）：真正的下一个状态距当前状态有多远
  预测除以验证时的第 95 个百分位。 1个或以上是
  最令人惊讶的第二十。

全部都是非负数，以 1e6 为界，绝不是 NaN 或无穷大。一个未经训练的
服务回答为零。

## 依赖关系和锁

该项目由 `uv` (`pyproject.toml`) 管理。运行时需要`numpy`；
额外的 `model` 添加 `torch` 和 `safetensors`； `dev` 组添加
`pytest`.

提交了两个锁文件：

- `uv.lock`，适用于每个平台。在 Linux 上，并且只有在 Linux 上，`torch` 来自
  PyTorch 的 CPU 索引（`pyproject.toml` 中的 `sys_platform == 'linux'`）：
  默认的 Linux 轮子捆绑了 CUDA 库，几个 GB
  仅 CPU 服务从不使用。其他平台保持着包的轮子
  索引，因此 Apple Silicon Mac 上的 `uv sync --extra model` 会安装
  使用 Metal (MPS) 支持进行构建。
- `requirements.lock`，`uv.lock` 的哈希固定导出
  `Dockerfile.jepa` 与 `pip install --require-hashes` 一起安装。

更改为`pyproject.toml`后，具有网络访问权限，再次写入两者
使用 `uv` 版本的 CI 作业引脚（`UV_VERSION` 在
`.github/workflows/ci.yml`):

```
uv lock
uv export --frozen --no-dev --extra model --no-emit-project --no-header --format requirements-txt -o requirements.lock
```

当任一文件不匹配时，CI 的 `jepa` 作业将失败。

## 测试

```
uv sync --extra model
uv run pytest
```

或者，使用已经具有依赖项的解释器：

```
PYTHONDONTWRITEBYTECODE=1 python -m pytest -p no:cacheprovider
```

需要PyTorch的测试（`test_model.py`，`test_checkpoint.py`，这两个
如果没有它，则会跳过 `test_train.py` 的训练运行。
