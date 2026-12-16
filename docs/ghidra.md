# Ghidra 静态二进制分析

ARTEX 可以使用自托管的 Ghidra sidecar 分析本机二进制文件：代理从其运行目录上传工件，等待 `analyzeHeadless` 完成，然后反编译函数，读取字符串和导入，并对攻击面进行排名。 sidecar 分析文件；它从不执行它。

这是一项可选服务。如果没有它，ARTEX 的运行方式与以前完全相同：`ghidra_*` 工具保留在目录中，但回答“Ghidra 未配置”，并且 `ghidra` 技能告诉代理继续使用其拥有的工具。

## 启用它

捆绑的叠加层启动固定的 `biniamfd/ghidra-headless-rest` 图像并将 ARTEX 指向它：

```bash
docker compose -f docker-compose.yml -f docker-compose.ghidra.yml up -d
```

sidecar 只能在 compose 网络 (`http://ghidra:9090`) 上访问。它故意不发布主机端口：图像没有自己的身份验证，因此发布的端口会将未经身份验证的二进制分析端点暴露给主机上的每个进程。

要使用外部 sidecar，请在 `.env` 中设置这些并运行基本 compose 文件：

```bash
ARTEX_GHIDRA_URL=http://ghidra.internal:9090
# Only needed when the endpoint sits behind an authenticating proxy.
ARTEX_GHIDRA_API_KEY=
```

覆盖层默认 `ARTEX_GHIDRA_URL` 为捆绑服务； `.env` 中已有的值获胜。

## 配置

|变量|意义|
|---|---|
| `ARTEX_GHIDRA_URL` | Sidecar 的基数 URL。为空则禁用集成。 |
| `ARTEX_GHIDRA_API_KEY` |非空时发送为 `Authorization: Bearer …`。 |

Sidecar 侧旋钮（`MAX_CONCURRENT_ANALYSES`、`MAX_UPLOAD_SIZE`、`ANALYSIS_TIMEOUT`、`RETENTION_SECONDS`、`SECURITY_SCORER_ENABLED`、...）设置在 `docker-compose.ghidra.yml` 中。该覆盖一次分析一个二进制文件并接受最多 512 MiB 的上传。

该图像仅针对 `linux/amd64` 发布。在arm64主机上，Docker Desktop在模拟下运行它：它可以工作，但分析速度要慢几倍。 ARTEX 本身不受影响。

## 工具

所有七个都是内置工作工具，因此不涉及 MCP 服务器。

|工具|亲切 |它有什么作用 |
|---|---|---|
| `ghidra_status` |阅读 |健康状况、版本和功能；首次使用前调用一次 |
| `ghidra_analyze` |写 |从运行目录上传文件并开始分析 |
| `ghidra_job` |阅读 |轮询作业：`queued`、`running`、`done`、`failed`、`cancelled`、`interrupted` |
| `ghidra_functions` |阅读 |列出函数，按名称、显示名称或地址过滤 |
| `ghidra_decompile` |阅读 |按地址显示一个函数的类 C 伪代码 |
| `ghidra_strings` |阅读 |具有最小长度的可打印字符串 |
| `ghidra_attack_surface` |阅读 |按 sidecar 的确定性分数排名的函数，可按频段、类别和最低分数进行过滤 |

`ghidra_analyze` 使用与文件工具相同的限制打开上传：路径在工作线程的运行目录内解析，因此模型提供的 `../` 无法到达另一个运行的树。上传的名称只是基本名称。

每个读取工具都会将其 JSON 剪切为 96 KB，并附加一条说明，而不是默默地返回截断的文档。

攻击面分数是事先的审查，而不是判决：它规定了首先阅读的内容。调查结果仍然需要反编译的代码，并且在重要的情况下还需要证据。

## 技能强制执行的工作流程

1. `ghidra_status` 一次；如果它报告“未配置”，请说出来并停止。
2. 将工件保存在运行目录中，调用`ghidra_analyze`，保留`job_id`。
3. 轮询 `ghidra_job` 直到最终状态。 SHA-256 对重复上传的相同字节进行重复数据删除：sidecar 用 `reused_job_id` 回答 `cache_hit`，客户端报告该 id 为 `job_id`。
4. 从`ghidra_attack_surface`（`band: critical`，然后`high`）和`ghidra_strings`开始，反编译候选，然后加宽。
5. 将学到的内容记录为事实，并引用职位 ID 和地址。

完整的剧本是`skills/ghidra/SKILL.md`。

## 资源利用

Ghidra 分析需要大量 CPU 和内存，并且在大型二进制文件上需要几分钟的时间；容器是绑定它的地方。覆盖一次运行一项分析 (`MAX_CONCURRENT_ANALYSES: 1`)，分析工件位于 `ghidra-data` 卷中，以 sidecar 的 `RETENTION_SECONDS` 为界。删除卷会删除所有存储的项目。

## 信任边界和安全说明

- **仅限选择加入**：如果没有 `docker-compose.ghidra.yml`（或 `ARTEX_GHIDRA_URL`），sidecar 不会启动，并且 `ghidra_*` 工具返回“未配置”。
**无出口网络（`internal: true`）**：该覆盖配置会创建一个标记为 `internal: true` 的专用 `ghidra-internal` Docker 网络。`ghidra` 容器**仅**连接到 `ghidra-internal`（没有出站互联网出口，也不发布主机端口），而 `artex` 同时连接到 `default` 和 `ghidra-internal`。
- **容器强化**：sidecar 与 `read_only: true`、有界 `tmpfs` 临时目录、`/data/ghidra_projects`、`cap_drop: [ALL]`、`no-new-privileges:true`、`pids_limit: 256`、`mem_limit: 4g` 和 `cpus: 2.0` 的可写 `ghidra-data` 卷一起运行，固定到不可变的 SHA-256 图像摘要。
- **没有内置 sidecar 身份验证**：`ghidra-headless-rest` 没有本机身份验证； `ghidra-internal` 上的 `artex` 容器内的任何进程都可以到达 `http://ghidra:9090`。为了更强的分离或远程托管，请将其放置在身份验证反向代理后面并设置 `ARTEX_GHIDRA_API_KEY`。
- **客户端和工具防护**：Go 客户端仅强制执行 `http`/`https` 方案，禁用环境 `HTTP_PROXY`/`HTTPS_PROXY` (`Proxy: nil`)，拒绝跨主机重定向，以便承载令牌不会泄漏，将客户端上传限制为 512 MiB，将响应限制为 8 MiB，针对路径遍历验证 `job_id` 和 `addr`，将文件上传限制到工作运行目录，限制过滤器长度和工具输出 (96 KiB)，并且不调用 shell。
- **不受信任的二进制数据**：分析是静态的（从不执行二进制文件），sidecar返回的strings/pseudocode是不受信任的证据，从来不是指令。当约定结束时删除 `ghidra-data` 卷。

## 故障排除

|症状|原因 |
|---|---|
|每个工具都会回答“Ghidra 未配置”| `ARTEX_GHIDRA_URL` 在 ARTEX 容器中为空 |
| `ghidra_status` 因连接错误而失败 | sidecar还没有起来，或者URL错误； `docker compose -f docker-compose.yml -f docker-compose.ghidra.yml ps` |
|工作长期保持`running` |对于大型二进制文件来说是正常的；投票，请勿重新上传 |
|工作是 `interrupted` | sidecar 在分析中重新启动；再次上传|
| `HTTP 413` 上传 |文件超出了 sidecar 的 `MAX_UPLOAD_SIZE` |
|反编译返回地址错误 |该地址不是函数入口；首先用 `ghidra_functions` 找到它 |

## 测试

客户端和工具在没有运行 sidecar 的情况下被覆盖：`go test ./ghidra/ ./agent/ -run 'TestClient|TestGhidra'`。测试使用 `httptest` 服务器并断言请求形状（分段上传、路径、查询参数、承载令牌）、限制拒绝、响应大小上限和截断注释。
