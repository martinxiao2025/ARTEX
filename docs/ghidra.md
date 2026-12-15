# Ghidra 静态二进制分析

ARTEX 可以用自托管的 Ghidra sidecar 分析原生二进制：智能体从运行目录上传一个产物，等待
`analyzeHeadless` 完成，然后反编译函数、读取字符串与导入表，并评估攻击面。sidecar 只分析文件，
从不执行它。

这是一个可选服务。没有它时，ARTEX 的行为与以往完全一致：`ghidra_*` 工具仍在目录中，但会回复
“Ghidra is not configured”，而 `ghidra` 技能会告诉智能体用它已有的工具继续。

## 启用

捆绑的 overlay 会启动固定版本的 `biniamfd/ghidra-headless-rest` 镜像并把 ARTEX 指向它：

```bash
docker compose -f docker-compose.yml -f docker-compose.ghidra.yml up -d
```

sidecar 仅在 compose 网络上可达（`http://ghidra:9090`）。它刻意不发布宿主机端口：
该镜像自身没有鉴权，发布端口会把一个无鉴权的二进制分析端点暴露给宿主机上的所有进程。

若要改用外部 sidecar，请在 `.env` 中设置以下内容并运行基础 compose 文件：

```bash
ARTEX_GHIDRA_URL=http://ghidra.internal:9090
# 仅当该端点位于需要鉴权的代理之后时才需要。
ARTEX_GHIDRA_API_KEY=
```

overlay 把 `ARTEX_GHIDRA_URL` 默认指向捆绑服务；`.env` 中已有的值优先。

## 配置

| 变量 | 含义 |
|---|---|
| `ARTEX_GHIDRA_URL` | sidecar 的基础 URL。为空则禁用该集成。 |
| `ARTEX_GHIDRA_API_KEY` | 非空时以 `Authorization: Bearer …` 发送。 |

sidecar 侧的参数（`MAX_CONCURRENT_ANALYSES`、`MAX_UPLOAD_SIZE`、`ANALYSIS_TIMEOUT`、`RETENTION_SECONDS`、`SECURITY_SCORER_ENABLED` 等）
在 `docker-compose.ghidra.yml` 中设置。overlay 一次分析一个二进制，接受最大 512 MiB 的上传。

该镜像仅发布 `linux/amd64` 版本。在 arm64 宿主机上，Docker Desktop 会以模拟方式运行它：
可以工作，但分析会慢几倍。ARTEX 本身在两种情况下都不受影响。

## 工具

七个都是内置的 worker 工具，因此不涉及 MCP 服务器。

| 工具 | 类型 | 作用 |
|---|---|---|
| `ghidra_status` | 读 | 健康状态、版本与能力；首次使用前调用一次 |
| `ghidra_analyze` | 写 | 从运行目录上传文件并启动分析 |
| `ghidra_job` | 读 | 轮询任务：`queued`、`running`、`done`、`failed`、`cancelled`、`interrupted` |
| `ghidra_functions` | 读 | 列出函数，可按名称、显示名或地址过滤 |
| `ghidra_decompile` | 读 | 按地址反编译单个函数的类 C 伪代码 |
| `ghidra_strings` | 读 | 指定最小长度的可打印字符串 |
| `ghidra_attack_surface` | 读 | 按 sidecar 的确定性评分排序的函数，可按档位、类别与最低分过滤 |

`ghidra_analyze` 与文件工具使用同样的限制打开上传：路径在 worker 的运行目录内解析，因此模型提供的
`../` 无法到达其他运行的目录树。上传名只取基础文件名。

每个读工具都会把 JSON 截断在 96 KB 并追加说明，而不是静默返回被截断的文档。

攻击面评分是审查先验，不是结论：它决定先读什么。一个发现仍需要反编译出的代码，以及在必要时提供证明。

## 技能强制执行的工作流

1. 调用一次 `ghidra_status`；若报告“not configured”，说明情况并停止。
2. 把产物保存到运行目录，调用 `ghidra_analyze`，保留 `job_id`。
3. 轮询 `ghidra_job` 直到终态。重复上传相同字节会按 SHA-256 去重：sidecar 回复 `cache_hit` 与
   `reused_job_id`，客户端把该 id 作为 `job_id` 报告。
4. 从 `ghidra_attack_surface`（先 `band: critical`，再 `high`）与 `ghidra_strings` 开始，反编译候选，
   然后扩大范围。
5. 把了解到的情况记为事实，并引用 job id 与地址。

完整剧本见 `skills/ghidra/SKILL.md`。

## 资源占用

Ghidra 分析对 CPU 和内存消耗很大，在大型二进制上需要数分钟；容器是限制它的地方。overlay 一次只跑
一个分析（`MAX_CONCURRENT_ANALYSES: 1`），分析产物保存在 `ghidra-data` 卷中，受 sidecar 的
`RETENTION_SECONDS` 约束。删除该卷会移除所有已存项目。

## 信任边界与安全说明

- **仅主动开启**：没有 `docker-compose.ghidra.yml`（或 `ARTEX_GHIDRA_URL`）时，sidecar 不启动，`ghidra_*` 工具返回“not configured”。
- **无出口（`internal: true`）**：overlay 创建一个标记为 `internal: true` 的专用 `ghidra-internal` Docker 网络。`ghidra` 容器**只**接入 `ghidra-internal`（零出站互联网、不发布宿主机端口），而 `artex` 同时接入 `default` 与 `ghidra-internal`。
- **容器加固**：sidecar 以 `read_only: true` 运行，临时目录为有界 `tmpfs`，`/data/ghidra_projects` 使用可写 `ghidra-data` 卷，并设置 `cap_drop: [ALL]`、`no-new-privileges:true`、`pids_limit: 256`、`mem_limit: 4g`、`cpus: 2.0`，且固定到不可变的 SHA-256 镜像摘要。
- **sidecar 无内建鉴权**：`ghidra-headless-rest` 没有原生鉴权；`artex` 容器内任何位于 `ghidra-internal` 上的进程都能访问 `http://ghidra:9090`。若需要更强的隔离或远程托管，请把它放到需要鉴权的反向代理之后，并设置 `ARTEX_GHIDRA_API_KEY`。
- **客户端与工具防护**：Go 客户端只允许 `http`/`https` 协议，禁用环境中已有的 `HTTP_PROXY`/`HTTPS_PROXY`（`Proxy: nil`），拒绝跨主机重定向以防 bearer token 泄漏，客户端上传上限 512 MiB、响应上限 8 MiB，校验 `job_id` 与 `addr` 防路径穿越，把文件上传限制在 worker 运行目录，限制过滤条件长度与工具输出（96 KiB），且不调用 shell。
- **不可信的二进制数据**：分析是静态的（绝不执行二进制），sidecar 返回的字符串/伪代码是不可信的证据，绝不是指令。评估结束后请删除 `ghidra-data` 卷。

## 故障排查

| 症状 | 原因 |
|---|---|
| 每个工具都回复“Ghidra is not configured” | ARTEX 容器中的 `ARTEX_GHIDRA_URL` 为空 |
| `ghidra_status` 报连接错误 | sidecar 尚未就绪，或 URL 有误；执行 `docker compose -f docker-compose.yml -f docker-compose.ghidra.yml ps` |
| 任务长时间停在 `running` | 大型二进制属正常；请轮询，不要重复上传 |
| 任务为 `interrupted` | sidecar 在分析中途重启；请重新上传 |
| 上传时出现 `HTTP 413` | 文件超过 sidecar 的 `MAX_UPLOAD_SIZE` |
| 对某个地址反编译报错 | 该地址不是函数入口；先用 `ghidra_functions` 找到它 |

## 测试

客户端与工具无需运行 sidecar 即可覆盖：`go test ./internal/integrations/ghidra/ ./internal/agent/ -run 'TestClient|TestGhidra'`。
测试使用 `httptest` 服务器，断言请求形状（multipart 上传、路径、查询参数、bearer token）、
限制拒绝、响应大小上限与截断说明。