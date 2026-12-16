# 世界模型边车（artex-jepa）

`artex-jepa` 是一个可选的控制平面 sidecar，它包含一个小型预测“世界模型”（PyTorch 中的 JEPA 样式网络）。对于一项任务，该小组向其发送其捕获的 HTTP 交换的无秘密规范描述，并收到返回的数字：答案有多么令人惊讶，模型有多么不确定，请求不改变任何内容或被拒绝的可能性有多大。它只是一个得分手。

这是一项可选服务，默认情况下处于关闭状态。如果没有它，ARTEX 会像以前一样运行：如果未设置 `ARTEX_JEPA_MODE` 或 `off`，面板永远不会调用该服务。

**模型在未经训练的情况下启动。** 如果没有检查点，服务会用中性零回答“未经训练”，并且面板不会执行任何操作。在记录转换并对其进行模型训练之前（请参阅[收集数据和训练](#收集数据和培训)），或者在下载已发布的检查点（请参阅[从发布的权重开始](#从公布的权重开始)）之前，全新安装没有任何用处。

## 信任边界

- **仅在面板旁边。** 该服务在面板旁边运行，绝不在工作人员或沙箱容器内运行。只有小组与其对话。它不能从 `runner-net`、`egress-net`、`capture-net` 或任何 `artex-task-*` 网络访问，并且根本不需要出站网络访问。下载发布的权重是一个单独的一次性命令，在它自己的容器或 Pod 中：服务从不运行它并且没有出口。
- **检查点是数据，而不是代码。**检查点是 [safetensors](https://github.com/huggingface/safetensors) 文件。服务和训练器都不会解压任何内容，因此加载其他人发布的权重无法运行代码（请参阅[检查点](#检查站)）。
- **每条路由上的不记名令牌。** 每个请求都携带 `Authorization: Bearer <token>`。面板和服务被赋予与 `ARTEX_JEPA_TOKEN` 相同的秘密，并且服务在每条路线上以固定时间对其进行比较，包括运行状况。该面板从每个子进程的环境中删除令牌，并且从不记录它或从 API 返回它。
- **没有秘密到达模型。** 模型永远不会看到 URL、标头值、cookie、令牌、密码或正文：只有结构散列、分桶大小、枚举和数字。
- **它什么也不决定。** 它从不命名主机，从不扩大任务范围，从不批准拦截规则，并且它返回的任何内容都不会作为事实存储。
- **它可能导致什么，仅在 `active` 模式下：**
  - 任务探索图中的咨询提示节点，锚定到现有的范围内资产，来源为 `jepa` 和 `source: "jepa_world_model"`。它的文本仅根据键入的值构建：资产 ID、不透明的参与者标签、存档交换的 ID、原因代码和两个分数。 `prove_goal` 拒绝将提示作为证据。
  - 一次，它有信心阻止一个 `WebFetch` 电话，不会改变任何事情或被拒绝。工作人员被告知如此，并且重复的相同调用被允许通过：模型永远不能禁止请求。保留是守卫的最后一步，在目标门和拦截规则之后：它仅适用于本来会运行的呼叫，而不适用于法官或操作员决定的规则，并且它在任务的守卫审核中显示为带有建议文本的块。
- **失败开放。** 对服务的调用有很短的期限（默认 25 毫秒）。第一次出现故障时，断路器会打开 30 秒，然后让一个探头通过。死掉或缓慢的服务永远不会阻止或暂停任务。

## 模式

| `ARTEX_JEPA_MODE` |会发生什么 |
|---|---|
| `off`（默认）|该服务永远不会被调用。 |
| `shadow` |每次记录的任务交换都会在事后发送到服务，将预测与发生的情况进行比较，并存储每个任务的校准。对结果没有任何影响：没有提示，没有保留的呼叫，没有计划员唤醒。本来应该是暗示的东西现在仍然被列为惊喜。 |
| `active` |由于 `shadow` 以及已验证的意外结果成为咨询提示，并且自信的预测可以阻止 `WebFetch` 回调一次。 |

无效值是启动错误。

**从 `shadow` 和 `ARTEX_JEPA_RECORD=true` 开始。** 这是推荐的第一种模式，也是 Compose 覆盖和 Helm 图表默认设置的模式：面板记录模型训练的存档，将每个预测与发生的情况进行比较，并且不对结果产生任何影响。仅在模型经过训练并且一些任务的校准读取良好后才切换到 `active`（请参阅[状态](#状态)）。

当模型未经训练时，`active` 不会改变任何内容。只要服务回答“未经训练”（没有检查点，或者无法加载），面板就不会提出任何提示，也不会保留任何呼叫，在 `active` 中与 `shadow` 中完全相同：它只计算它看到的交换。

## 启用它（Docker Compose）

1. 在 shell 中生成令牌：

   ```bash
   openssl rand -hex 32
   ```

   并将其打印内容作为纯文本（至少 16 个字符）粘贴到 `.env` 中：

   ```bash
   ARTEX_JEPA_TOKEN=<the 64 hexadecimal characters it printed>
   ```

   Compose 不运行它在 `.env` 中找到的命令：诸如 `ARTEX_JEPA_TOKEN=$(openssl rand -hex 32)` 之类的行将使这些字符成为标记，在每次安装中都相同。面板和服务拒绝使用包含 `$(` 或 `${` 的令牌启动。

2. 开始覆盖：

   ```bash
   docker compose -f docker-compose.yml -f docker-compose.jepa.yml up -d --build
   ```

`Dockerfile.jepa` 使用 `pip install --require-hashes --only-binary :all:` 安装来自 `jepa_service/requirements.lock` 的 Python 依赖项：每个文件都会根据固定哈希进行检查，并且不会编译任何内容。该文件是 `jepa_service/uv.lock` 的导出，其中 PyTorch 是 Linux 上的 CPU 版本。 [jepa_service/README.md](../jepa_service/README.md#dependencies-and-locks) 说明如何更改依赖项。

覆盖层将该图像构建为 `artex-jepa:local`，就像 `docker-compose.yml` 构建自己的图像一样。版本还将其发布为 `ghcr.io/baarai/artex-jepa`，从具有 sidecar 的第一个版本开始，并带有面板图像的标签。要拉取它而不是构建，请在 `.env` 中设置 `ARTEX_JEPA_IMAGE` 并在不使用 `--build` 的情况下启动，例如在发布的映像上：

```bash
# .env: ARTEX_JEPA_IMAGE=ghcr.io/baarai/artex-jepa:<tag>
docker compose -f docker-compose.ghcr.yml -f docker-compose.jepa.yml up -d
```

使用面板图像的标签（`ARTEX_IMAGE_TAG`）：两者来自同一提交。该变量还命名了下面的一次性作业的图像。对于 `--build`，Compose 在变量给出的名称下构建 `Dockerfile.jepa`，而不是拉取它。

该覆盖层在标记为 `internal: true` 的专用 `jepa-internal` 网络上启动 `jepa` 服务，面板也加入该网络。它的网桥像任务的网桥 ([SANDBOX.md](SANDBOX.md)) 一样被隔离：IPv4 和 IPv6 网关模式是 `isolated`，网桥没有 IPv4 地址，因此在该网络上，服务到达面板，没有其他任何东西，包括 Docker 主机。与任务桥一样，这需要 Docker Engine 28 或更高版本。该服务不发布主机端口，也不连接到其他网络。它以 uid 10002 运行，`read_only: true` 是 `/tmp`、`cap_drop: [ALL]`、`no-new-privileges:true`、`pids_limit: 256`、`mem_limit: 2g` 和 `cpus: 1.0` 的有界 `tmpfs`，并将检查点卷 `jepa-model` 以只读方式安装在 `/data/jepa`。

该叠加层设置面板的 `ARTEX_JEPA_URL=http://jepa:8790`，传递 `ARTEX_JEPA_TOKEN`（未设置时 Compose 会停止并出现错误），并将 `ARTEX_JEPA_MODE` 默认为 `shadow`，将 `ARTEX_JEPA_RECORD` 默认为 `true`。 `.env` 中的值获胜。为第一个任务保留这两个默认值（请参阅[模式](#模式)）。

## 配置

### 面板

|变量|意义|
|---|---|
| `ARTEX_JEPA_MODE` | `off`（默认）、`shadow` 或 `active`（请参阅[模式](#模式)）。任何其他值都是启动错误。 |
| `ARTEX_JEPA_URL` | `http://host:port`、`https://host:port` 或 `unix:///absolute/path/to/socket`。没有凭据、路径或查询。当模式不是 `off` 时需要。 |
| `ARTEX_JEPA_TOKEN` |共同的秘密。当模式不是 `off` 时需要。包含 `$(` 或 `${` 的值是一个启动错误：它是一个没有扩展的命令或变量。从每个子进程的环境中删除，从未由 API 记录或返回。 |
| `ARTEX_JEPA_RECORD` | `true` 或 `false`（默认 `false`）。保留培训师阅读的转换档案。适用于各种模式，包括 `off`。 |
| `ARTEX_JEPA_TIMEOUT` |一次调用的截止时间，从 `1ms` 到 `1s`（默认 `25ms`）的 Go 持续时间。 |
| `ARTEX_JEPA_TAU_SURPRISE` |信号计数的惊喜（默认 `1`）。 |
| `ARTEX_JEPA_TAU_UNCERTAIN` |最高的不确定性，惊喜仍然很重要（默认`0.5`）。 |

仅当模型的不确定性最多为 `ARTEX_JEPA_TAU_UNCERTAIN` 时，惊喜才会从 `ARTEX_JEPA_TAU_SURPRISE` 开始计数。该服务对两个分数进行了缩放，因此 1 的不确定性是通常的不确定性，而令人惊讶的 1 是最令人惊讶的第二十个验证转换的开始位置。

### 服务

|变量|意义|
|---|---|
| `ARTEX_JEPA_TOKEN` |必填，至少 16 个字符，不含 `$(` 或 `${`。与面板的值相同。 |
| `ARTEX_JEPA_ADDR` |要侦听的 TCP 地址（默认 `127.0.0.1:8790`）。图像集 `0.0.0.0:8790`。 |
| `ARTEX_JEPA_UDS` |可选的 Unix 套接字路径，用于代替 TCP。 |
| `ARTEX_JEPA_CHECKPOINT` |要加载的检查点（默认 `/data/jepa/model.safetensors`）。 |
| `ARTEX_JEPA_DEVICE` | PyTorch 设备：`cpu`（默认）、`cuda`、`mps` 或 `auto`（`cuda`，其他 `mps`，其他 `cpu`）。该映像包含 PyTorch 的 CPU 版本。 |

该服务作为 `python -m jepa_service.serve` 运行并侦听 TCP 端口 8790。

## 收集数据和培训

**记录。** 对于 `ARTEX_JEPA_RECORD=true`，面板将每次记录的任务交换附加一行到 `<data dir>/jepa/transitions-YYYYMMDD.jsonl`（使用 Compose 时为 `./data/jepa/`）。该目录的模式为 0700，文件为 0600，每天最多 256 MiB。在 Linux 和 macOS 上，面板附加到的目录和每个文件也必须属于面板运行的 uid，并且这样的文件必须有一个名称：硬链接会将相同的行发送到其他地方的文件。有界队列写入它们：在压力下，它会丢弃行并对它们进行计数，而不是减慢代理速度。该档案是培训师读取的内容，记录是在任何模型存在之前收集培训数据的方式：它适用于每种模式，包括 `off`。要在不调用服务的情况下进行录制，请保留覆盖并在 `.env` 中设置 `ARTEX_JEPA_MODE=off`。

流量捕获必须打开，否则没有任何记录（请参阅[限制](#限制)）。一条线包含模型训练所用的形状，加上主机名和任务 ID，训练器用它们来平衡主机并区分细胞。它不包含 URL 路径、标头值、cookie 或正文，但它确实说明了哪个主机正在对话的任务：将目录视为参与数据。工作区文件管理器没有列出它。如果面板无法创建目录或将其范围缩小到 0700，或者发现它由另一个 uid 拥有（如在恢复或重复使用的卷上），它将保持原样，记录原因，无论如何启动并且不记录任何内容。另一个 uid 拥有的当天的文件或具有第二个名称的文件不会被附加到：其行将被删除并计数（状态中的 `transitions_dropped`），直到文件被正确放置为止。

**训练。** 训练是一项一次性工作：

```bash
docker compose -f docker-compose.yml -f docker-compose.jepa.yml run --rm jepa-train
```

它从同一图像运行 `python -m jepa_service.train --data /archive --out /data/jepa/model.safetensors`。该作业仅看到存档目录（`./data/jepa`，只读）和 `jepa-model` 检查点卷，并且没有网络（`network_mode: none`）。面板以 root 身份写入存档，仅其所有者可读，因此该作业以 uid 0 运行，并且删除了所有功能：它读取 root 拥有的内容，而不读取其他内容。训练器以模式0600写入检查点；该作业在服务组 (10002) 中运行，并以 `chmod 0640` 结尾，这就是服务 uid 10002 读取它的方式。首先构建映像 (`up --build`)，除非 `ARTEX_JEPA_IMAGE` 指定已发布的映像。服务名称后面的参数将发送给训练器。要从当前模型继续：

```bash
docker compose -f docker-compose.yml -f docker-compose.jepa.yml run --rm jepa-train --resume /data/jepa/model.safetensors
```

在使用 `docker-compose.selinux.yml` 的 SELinux 主机上，数据目录带有面板容器私有的标签，并且训练作业无法读取存档。

**重新加载。** 服务在启动时加载检查点。训练后，重新启动它：

```bash
docker compose -f docker-compose.yml -f docker-compose.jepa.yml restart jepa
```

或者要求它从面板容器（唯一到达它的容器）中加载带有 `POST /v1/reload` 和不记名令牌的新检查点：

```bash
docker compose -f docker-compose.yml -f docker-compose.jepa.yml exec artex \
  sh -c 'curl -fsS -X POST -H "Authorization: Bearer $ARTEX_JEPA_TOKEN" http://jepa:8790/v1/reload'
```

## 检查站

检查点是一个安全张量文件：模型的张量，以及一个元数据条目，`artex_jepa`，一个小的 JSON 文本，其中包含格式版本、模型 ID、两个输入大小、校准常量和训练诊断。训练器写入该格式，而服务仅读取该格式。包中的任何位置都没有 `torch.load`、`torch.save` 和 pickle，并且没有回退到它们：任何其他格式的文件（包括 pickle 或较旧的 PyTorch 存档）都会在不被解释的情况下被拒绝。检查版本、尺寸、模型 ID 和校准常数，张量必须与模型完全相同，并且不会打开超过 512 MiB 的文件。

当检查点被拒绝时，服务无论如何都会启动并回答“未经训练”，并且 `POST /v1/reload` 保留已加载的模型。

检查点无法运行代码，但它仍然是其他人训练的模型。在 `shadow` 中运行它并在 `active` 之前读取校准，就像您自己的模型一样。

## 从公布的权重开始

已发布的检查点（例如项目的发布资产）会保存第一次训练运行。它是通过一次性命令下载的，而不是通过服务下载的：

```bash
docker compose -f docker-compose.yml -f docker-compose.jepa.yml run --rm jepa-fetch \
  --url <https URL of the checkpoint> --sha256 <its SHA-256, 64 hexadecimal characters>
```

从发布检查点的位置获取 SHA-256，而不是从同一下载中获取。首先构建图像（`up --build`），除非 `ARTEX_JEPA_IMAGE` 命名了一个已发布的图像，然后重新启动 `jepa` 或在训练后调用 `/v1/reload`（请参阅[重新加载](#收集数据和培训)）。

`jepa-fetch` 使用服务名称后给出的参数运行 `python -m jepa_service.fetch_weights --out /data/jepa/model.safetensors`：

- **它自己的容器。** 它是评分服务和面板均未加入的网络 (`jepa-fetch`) 上唯一具有出站访问权限的覆盖层容器。它以 uid 10002 运行，具有只读根文件系统，并且删除了所有功能，仅安装检查点卷，并在安装文件时结束。 `jepa` 服务不保留路由。
- **仅限 HTTPS。** URL 和每个重定向都必须是 `https://`，URL 中没有凭据。该命令没有任何其他方案的处理程序。它最多遵循 5 个重定向。
- **有界。** 最多 512 MiB，检查公布的大小和接收的字节。 30 秒没有一个字节，或者总共 15 分钟，结束下载。
- **在存在之前进行验证。**字节会转到检查点旁边的临时文件。仅当 SHA-256 等于 `--sha256` 时，该文件才会被赋予模式 0640 并重命名为检查点。如果发生任何故障，则不会安装任何内容，并且命令以代码 1 结束。
- **它永远不会替换您的模型。** 保留已存在的检查点，并且命令以代码 0 结尾（使用相同摘要进行第二次运行也是如此，不会下载任何内容）。添加 `--force` 以替换不同的检查点。

该命令在一行中说明了它所做的事情，并且从不打印 URL。

## 库伯内特斯（头盔）

设置`jepa.enabled: true`。然后图表需要：

- `ARTEX_JEPA_TOKEN` 位于以 `existingSecret` 命名的 Secret 中（至少 16 个字符，不含 `$(` 或 `${`）。图表从不将代币视为值。
- `images.jepa`：版本将映像发布为 `ghcr.io/baarai/artex-jepa`，从具有 sidecar 的第一个版本开始，`images.tag` 适用于它。对于较旧的标签或您自己构建的 `Dockerfile.jepa`，请使用标签或摘要设置其存储库。
- `persistence.jepa`：检查点声明（`existingClaim`，或新的 `size` 和 `storageClass`，默认为 1Gi），以只读方式安装在 `/data/jepa`。

该图表在端口 8790 上添加了一个 Deployment 和一个 ClusterIP 服务 `<release>-jepa`，调度在面板的节点上，以 uid 10002 运行，具有只读根文件系统，并且删除了所有功能。面板获取 `ARTEX_JEPA_MODE`（默认为 `jepa.mode`、`shadow`，或 `active`）、`ARTEX_JEPA_URL`、`ARTEX_JEPA_TOKEN` 和 `ARTEX_JEPA_RECORD`（默认为 `jepa.record`、`true`）。 `ARTEX_JEPA_TIMEOUT`，两个阈值可以在`panel.env`中设置；模式拒绝图表设置的名称。使用 `networkPolicy.enabled`（默认值）时，NetworkPolicy 仅允许面板 Pod 到达 8790 上的 sidecar，并且不为其提供出口，并且面板的出口规则恰好获得该目的地。对于 `networkPolicy.enabled: false`，sidecar 与面板和数据库一样不受网络限制。

**发布的权重。** 设置 `jepa.weights.url` 和 `jepa.weights.sha256`（默认情况下均为空；图表拒绝其中一个而没有另一个，以及任何不是 `https://` 的 URL）。然后图表添加：

- 一次性作业 `<release>-jepa-fetch-<digest>`，在面板节点上运行与上面的 `jepa-fetch` 相同的命令（uid 10002），检查点声明安装为可读写。它的名称带有其 Pod 的摘要：其他权重或另一个图像，在下一个 `helm upgrade` 上创建一个新作业。
- 对于 `networkPolicy.enabled`，仅适用于该作业的 Pod 的 NetworkPolicy：没有任何进出，只有公共地址上的集群 DNS 和 TCP 443。它的地址块比面板的地址块更严格，这使得集群外部的私有范围保持开放。除了元数据端点以及集群和 API 服务器地址之外，它们除了任务的出口代理远离的每个范围外：私有、共享、环回、本地链路、多播和保留的 IPv4 范围（其中包括 `10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`100.64.0.0/10`、`127.0.0.0/8`、`169.254.0.0/16`）和 `sandbox.proxyDeniedCIDRs`、每个 NAT64 形式，以及 IPv6 中的环回、链路本地和唯一本地地址 (`fc00::/7`) 以及整个本地使用的 NAT64 前缀 (`64:ff9b:1::/48`)。因此，从私有地址提供的检查点超出了作业的范围，并且 NAT64 使用本地使用前缀的群集上的纯 IPv4 主机也是如此：将文件复制到您自己的声明中。无法访问另一个端口上的 URL。
- sidecar 上的初始化容器等待检查点文件，以便服务在加载权重的情况下启动。它什么也不下载。

下载的内容并不是故意的 sidecar 的初始化容器：NetworkPolicy 适用于整个 pod，因此这也会向评分服务开放互联网。无论有没有权重，边车自己的策略都是相同的：只有面板进来，没有任何东西出去。

Job的pod有一个容器，以命令结束。它在面板的节点上运行，就像 sidecar 一样，因此 ReadWriteOnce 检查点声明可以同时服务于这两种情况：两个 Pod 将其一起安装在该节点上，并且 Job 不必先释放它。以 `persistence.jepa.existingClaim` 形式给出的 `ReadWriteOncePod` 声明不适合 `jepa.weights`，因为两个 pod 无法同时容纳它。

虽然作业尚未安装该文件，但 sidecar pod 仍保留在 `Init` 中，并且面板将其视为已关闭，这永远不会阻止任务。 `helm install --wait` 也在等待下载。如果作业失败（`kubectl logs job/<name>` 在一行中给出原因），请更正值，或清空它们以开始未经训练。声明中已经存在的检查点将被保留，因此在具有经过训练的模型的版本上设置 `jepa.weights` 不会改变任何内容。 URL 在作业中显示：不要使用签名或秘密的 URL。

该图表不运行训练器。将其作为一次性 pod 在面板节点上运行，无需网络，以 `subPath: jepa` 只读方式安装面板的数据声明，以读写方式安装检查点声明，并以 uid 0 和 gid 10002 运行，并删除每项功能（存档属于 root），最后在检查点上以 `chmod 0640` 结尾，就像 Compose 作业一样。然后重新启动 sidecar (`kubectl rollout restart deploy/<release>-jepa`)。

## 状态

两个只读端点，都需要经过身份验证的会话：

- `GET /api/jepa/status`：集成的全局状态。
- `GET /api/tasks/{id}/jepa`：一项任务的计数器、校准和最后的惊喜。

迁移 `0039_jepa_world_model.sql` 添加了两个小型的每任务表：计数器和校准以及意外分类帐。它们随任务一起被删除。

计数器和校准被收集在存储器中并批量添加到它们的表中。数据库拒绝的批次（例如超时）不会丢失：面板会保留它，同时添加任务收集的内容，并在最早 30 秒后或在读取任务状态时再次写入它。仅当面板在写入成功之前停止时，计数才会丢失。一次写入可以算两次：一次是数据库应用但响应太晚了。

## 限制

- **流量捕获必须打开。** 该模型仅查看记录代理捕获的内容（现有流量捕获设置），并且仅归因于任务的交换，这意味着沙箱流量。
- **仅保留 `WebFetch`。** 执行前保留涵盖 `WebFetch` 调用。工作人员在 shell 中运行的命令不是结构化请求，并且永远不会被保留。仅当其主机已根据过去几分钟记录的流量解析为任务范围内的资产时，才会对调用进行评分：不会在调用路径上进行任何查找。每次运行面板时，一个任务最多可保留 32 个调用（对于 32 个最近活动的任务，该计数保存在内存中）；在此之后，不再对模型进行调用。
- **无需重新排序。** 工作人员一次发送一个调用，因此没有一组候选调用可以进行排名。呼叫的效用（预测的变化加上不确定性，减去拒绝和不改变的可能性）仅决定该呼叫是否举行一次。
- **无编码功能。** 操作由其方法、内容类型类描述，其中参数为有效负载系列、参数计数、大小存储桶和身份验证层。编码故意没有任何功能：拒绝概率仅用于保留回叫或通知，从不搜索通过过滤器的请求的变体。
- **没有边界优先级。** 覆盖边界单元格没有从模型中获得优先级：边界今天没有优先级字段。
- **信号速率受到限制。** 每个路线和参与者（2 分钟的安静时间，最多 3 个）、资产上的每个参与者（20 秒，最多 8 个）和每个任务（最多 20 个）。没有可比结构的答案，或者每个答案都改变结构的路线，不会产生任何结果。

## 将其关闭

设置 `ARTEX_JEPA_MODE=off`（或不设置），主机永远不会调用该服务； `ARTEX_JEPA_RECORD=false`（默认值）停止存档。要删除 sidecar，请运行不带 `docker-compose.jepa.yml` 的基本 compose 文件（`docker compose up -d --remove-orphans` 还会删除 `jepa` 容器），或在 Helm 中设置 `jepa.enabled: false`。 `jepa-model` 卷、检查点声明（卸载时保留）和 `./data/jepa` 会一直保留，直到您删除它们。
