# ARTEX 运维

## 1. 启动

Docker（推荐）：

```bash
cp .env.example .env          # 设置 POSTGRES_PASSWORD 与 ARTEX_RUNNER_TOKEN；可选设置 LLM key
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose logs artex | grep "Setup token"
```

`--profile build-only` 构建是必需的：`artex-worker` 与 `artex-egress-proxy` 是仅供构建的服务，由 runner
按任务实例化，而单纯的 `docker compose up -d --build` 会跳过它们（随后第一个任务会因
`No such image: artex-egress-proxy:local` 失败，#900）。

打开 `http://localhost:8787`。首次访问 `/setup` 会要求输入启动时打印的一次性 setup
token（`internal/interfaces/httpapi/auth.go` 中的 `[auth] no admin password is set. Setup token for the /setup
page: ...`）。

从源码运行（不内嵌界面）。后端需要 PostgreSQL（`ARTEX_PG_DSN`、`ARTEX_PG_*` 分量变量或 `config.json`），
在非 Linux-root 的主机上还需要 `ARTEX_ALLOW_UNISOLATED=1`，否则启动按设计 fail-closed；
`./dev.sh` 会在启动前检查这两项并给出修法：

```bash
go run ./cmd/artex                       # 仅后端，127.0.0.1:8787
cd web && npm run dev                    # 界面在 :5173，/api 代理到后端
# 或：./dev.sh                           # 同时启动两者，外加 :8788 上的流量代理
```

进程启动时会打印一行 `[config] snapshot {...}`。它是有效配置的权威记录：配置路径、DSN 来源与
**脱敏后的** DSN、数据/技能/密钥目录、监听地址、代理、噪声档位、不可信输出边界与可信代理。
该行绝不记录任何密码或 token 值。

<a id="2-configuration-precedence"></a>

## 2. 配置优先级

| 设置 | 解析顺序 | 代码 |
| --- | --- | --- |
| 配置文件 | `ARTEX_CONFIG` → `./config.json` → 二进制旁的 `config.json` | `config.Path` |
| PostgreSQL DSN | `ARTEX_PG_DSN` → `ARTEX_PG_HOST` / `ARTEX_PG_PORT` / `ARTEX_PG_USER` / `ARTEX_PG_PASSWORD` / `ARTEX_PG_DBNAME` / `ARTEX_PG_SSLMODE` → `database.dsn` → 拼装的 `host/port/user/password/dbname` | `config.PostgresDSN` |
| 技能目录 | `ARTEX_SKILL_DIR` → `skill_dir` → `<binary dir>/skills` | `config.SkillDir` |
| JWT / 密钥目录 | `ARTEX_JWT_KEY_DIR` → `<binary dir>`（绝不在可浏览的数据目录中） | `config.KeyDir` |
| 密钥加密密钥 | `ARTEX_SECRET_KEY` → `<key dir>/secret.key` → 新生成的密钥文件 | `db.InitSecrets` |
| 噪声档位 | `ARTEX_NOISE_PROFILE`（默认 `off`；`quiet`、`balanced`、`aggressive`），也可在界面中设置 | `egress.ProfileFromEnv` |
| 不可信输出边界 | 默认开启；`ARTEX_UNTRUSTED_BOUNDARY=0\|false\|off\|no` 可关闭 | `internal/agent/untrusted_boundary.go` |
| 登录限速的可信代理 | `ARTEX_TRUSTED_PROXIES`（逗号分隔的 IP/CIDR；为空则不信任任何代理） | `httpapi.ParseTrustedProxies` |
| 目标 User-Agent | `ARTEX_TARGET_USER_AGENT`（由非 `off` 的噪声档位应用） | `egress.ProfileByName` |
| 预算 | `ARTEX_TASK_BUDGET_TOKENS` / `_TURNS`、`ARTEX_INTENT_BUDGET_TOKENS` / `_TURNS` | `internal/agent/budget.go` |
| 实时模型评审测试 | `ARTEX_REVIEW_LIVE_CONFIG`（仅用于主动开启的集成测试） | `internal/interfaces/httpapi/intercept_live_test.go` |
| 有状态目标保护 | 默认开启；`ARTEX_STATEFUL_GUARD=off\|false\|0\|no` 关闭。按（任务, 主机）粒度执行两条不变量：对某主机完成至少一次只读 GET/HEAD 之前，拒绝变更型 HTTP 调用；同一时间只有一个意图持有该主机的变更租约，只读调用仍可并行 | `intercept.StatefulGuardEnabled` |
| 变更租约 TTL | `ARTEX_STATEFUL_LEASE_TTL_S`（整数秒；默认 900，有效范围 1–86400，其他值回落到 900）：持有者最后一次心跳之后多久，租约视为过期并可被其他意图接管 | `intercept.StatefulLeaseTTL` |
| LLM 流式输出 | 默认流式；`ARTEX_LLM_STREAM=false\|0\|off\|no` 改为非流式。只作用于来自环境变量的 LLM 配置，数据库中保存的配置优先 | `agent.FromEnv` |
| 目标指纹的额外探测 | `ARTEX_FINGERPRINT_PROBES`：`1\|true\|on\|yes` 总是探测，`0\|false\|off\|no` 从不探测；未设置时，仅当任务目标或描述命中 CTF/console 特征，才在创建任务时额外请求 `/login`、`/signup`、`/app`、`/docs` | `httpapi.allowFingerprintExtraProbes` |
| DNSLog 服务器 | 面板默认不连接环回、链路本地、组播、云元数据与 NAT64 等保留地址；DNSLog 服务自建在环回地址上时，设置 `ARTEX_DNSLOG_ALLOW_LOCAL=1\|true` 放行（仅放行环回） | `dnslog.dialControl` |
| 共享浏览器的可执行文件 | `ARTEX_BROWSER_EXECUTABLE`；未设置时依次查找 `PLAYWRIGHT_BROWSERS_PATH` 下最新的 Playwright Chromium、PATH 上的 `chromium`/`chromium-browser`/`google-chrome`/`chrome` | `sharedbrowser.findChromium` |
| 工具投影（Tool RAG） | 默认关闭；`ARTEX_TOOL_RAG=1\|true\|on\|yes` 开启。对智能体已绑定的工具列表按当前意图做一次 BM25 排序，保留核心工具、Norma 自带工具与延后加载的工具，再加 `ARTEX_TOOL_RAG_TOPK` 个其他工具（默认 12）。它只会删减，不会新增或改写；工具目录不足 20 个时整体放行 | `agent.applyToolRAG` |
| worker 启动时的任务概览 | 默认是按意图与主机裁剪的子图（`graph_overview`、`list_facts` 仍可按需拉取）；`ARTEX_WORKER_FULL_OVERVIEW=1\|true\|on\|yes` 恢复旧的全图概览，便于 A/B 对比 | `agent.workerFullOverviewEnabled` |
| 能力账本的严格模式 | 默认只告警；`ARTEX_CAPABILITY_STRICT=1` 时，`add_intent` 若消费了已关闭的能力，或没有在 `gains` 里声明至少一个能力，会被拒绝 | `agent.capabilityStrictEnabled` |
| 常量闸门（gate_constant）的严格模式 | `ARTEX_GATE_CONSTANT_STRICT`（别名 `ARTEX_CTF_STRICT`，前者优先）：`1\|true\|on\|yes` 严格，`0\|false\|off\|no` 只告警；未设置时，任务被判为 CTF 才严格（Turbo 任务在两个变量都未设置时固定只告警）。严格模式下，不带 `hypothesis_id` 或 `reopen_reason` 的扫值意图，以及撞上已有 gate_constant 事实的非只读意图（未同时给出 `reopen_reason` 与 `new_evidence`），都会被 `add_intent` 拒绝 | `agent.isGateConstantStrict` |
| 常量闸门的阈值 | `ARTEX_GATE_CONSTANT_N`（2–100，默认 5）：同一路由用不同输入得到这么多次相同响应后，记录 gate_constant 事实；`ARTEX_SWEEP_LOOP_N`（不小于前者、至多 200，默认前者 +3）：达到后判定为扫值循环并中止当前 worker（Turbo 任务在只告警模式下不中止） | `agent.gateConstantThreshold`、`agent.sweepLoopThreshold` |

智能体配置档、供应商、通知与其他运行时设置存放在数据库中，并在 **System → LLM / Settings / Notify** 中编辑，
而不是在 `config.json` 中。

### 面板与 runner

面板连接 runner、runner 启动每个任务的 worker 与出口代理，用的也是环境变量。`docker-compose.yml` 把其中几项
透传自 `.env`（见 `.env.example`）；其余在容器里固定。

| 变量 | 设置在 | 含义与默认值 | 代码 |
| --- | --- | --- | --- |
| `ARTEX_SANDBOX` | 面板 | `required`（默认）：智能体命令只在每任务的 worker 容器里执行；`off`：显式降级，见 [SANDBOX.md](../sandbox/SANDBOX.md) | `sandbox.ModeFromEnv` |
| `ARTEX_RUNNER_URL` | 面板 | runner 内部执行 API 的地址；默认 `http://artex-runner:8789` | `sandbox.PanelConfigFromEnv` |
| `ARTEX_RUNNER_TOKEN` | 面板、runner | 两端共享的 Bearer 令牌；runner 未设置时拒绝启动 | `cmd/artex-runner/main.go` |
| `ARTEX_RUNNER_BACKEND` | runner | `docker`（默认）或 `kubernetes` | `cmd/artex-runner/main.go` |
| `ARTEX_RUNNER_ADDR` | runner | 监听地址；默认 `:8789` | `cmd/artex-runner/main.go` |
| `ARTEX_WORKER_IMAGE`、`ARTEX_EGRESS_PROXY_IMAGE` | runner | 每个任务的 worker 镜像与出口代理镜像；默认 `artex-worker:local`、`artex-egress-proxy:local` | `cmd/artex-runner/main.go` |
| `ARTEX_TASK_NET_PREFIX`、`ARTEX_EGRESS_NET` | runner | 每个任务独享网络的名称前缀（默认 `artex-task-`，网络名是前缀加任务 ID）；所有任务的出口代理所在的网络（默认 `egress-net`） | `internal/runtime/sandbox/docker.go` |
| `ARTEX_WORKSPACE_ROOT`、`ARTEX_AUDIT_ROOT`、`ARTEX_KEYS_ROOT` | runner | 容器内的任务工作区、出口审计日志与密钥目录；默认 `/app/data/tasks`、`/app/data/egress-audit`、`/app/keys`。`ARTEX_HOST_WORKSPACE_ROOT`、`ARTEX_HOST_AUDIT_ROOT`、`ARTEX_HOST_KEYS_ROOT` 是它们在宿主机上的路径，runner 解析额外挂载的来源时需要 | `cmd/artex-runner/main.go` |

上两张表没有列的变量，按用途到各自的源头查：

- 构建参数（目标平台、输出路径、压缩方式等）列在 [`build.sh`](../../build.sh) 的文件头注释里。
- runner 启动 worker 与出口代理时注入的内部变量（`ARTEX_TASK_ID`、`ARTEX_SCOPE_DOMAINS`、`ARTEX_CAPTURE_TOKEN` 等）
  定义在 [`internal/runtime/sandbox/types.go`](../../internal/runtime/sandbox/types.go) 的常量块里，不需要人工设置。
- Kubernetes 后端的 `ARTEX_KUBE_*` 在 [`internal/runtime/sandbox/kube.go`](../../internal/runtime/sandbox/kube.go) 的 `KubeConfigFromEnv` 注释里逐项说明；
  Helm 部署的可调项在 [`deploy/helm/artex/values.yaml`](../../deploy/helm/artex/values.yaml)。
- 出口代理自身的监听端口与审计日志路径（`ARTEX_PROXY_PORT`、`ARTEX_SOCKS_PORT`、`ARTEX_EGRESS_LOG_PATH`、
  `ARTEX_DENY_RULES`）由 runner 传给 `artex-egress-proxy`，见 [`cmd/artex-egress-proxy/main.go`](../../cmd/artex-egress-proxy/main.go)。

## 3. 备份与恢复

```bash
scripts/ops/backup.sh                       # 仅数据库导出，保留 14 份轮转
scripts/ops/backup.sh --with-data --keep 30 # 同时归档 data/ 绑定挂载
```

导出在 `postgres` compose 服务内运行，因此宿主机不需要 `psql`。恢复到空数据库：

```bash
gunzip -c backups/artex-db-<ts>.sql.gz | docker compose exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

同时备份密钥目录：没有它，JWT 无法验证，封装的密钥也无法解密。请把它放在数据库备份之外，
但施加同样的访问控制。

Schema 迁移是只进不退的（`internal/data/db/migrations`，规则见 `internal/data/db/db.go`）：没有向下迁移。较旧的二进制在遇到它不包含的
迁移时拒绝启动。要回滚升级，请在升级前做一次导出，然后把该导出恢复到空数据库并启动上一个版本。

用 v0.7.0 演练恢复时，如果恢复的任务与集成必须保持空闲，请让 ARTEX 服务端保持停止。
本版本没有只读控制台模式。启动时服务端会启动调度器、恢复符合条件的任务，
并为已启用的 MCP 服务器启动工具发现（工具缓存为空）。
若要在不启动这些工作的情况下核对已保存记录，请在只读事务中查看恢复后的 PostgreSQL 副本。

## 4. 密钥轮换

- **`jwt.key`** —— 7 天 HS256 会话令牌的签名密钥。替换它会使所有现有会话失效；
  所有用户必须重新登录。启动时绝不覆盖已存在的密钥文件（`loadOrCreateJWTKey`）。
- **`secret.key`**（或 `ARTEX_SECRET_KEY`）—— 用于 API key、MCP 环境变量、
  任务凭据和捕获的鉴权头的 AES-256-GCM 密钥。启动绝不覆盖已存在的密钥。
  若它发生变化，旧密钥封装的值无法解密（代码返回错误，而不是把密文当明文泄漏）。请在界面中
  重新输入这些密钥，或在迁移完成前保留旧密钥可用。

任何一种轮换都应预留一个较短的维护窗口。

## 5. 诊断与本地验证

- `GET /api/health` —— 存活状态、构建版本与供应商健康。
- `GET /api/logs`、`GET /api/logs/stream` —— 实时后端日志汇；界面在
  **System → Logs** 中显示。启动快照行也在这里。
- 启动时日志汇有五秒钟恢复最近 100 行。若 stderr 报告 `[logsink] db restore`，实时流仍可工作，
  写入者会继续处理排队条目。每次数据库插入都有各自的五秒截止时间。请在同一进程内用实时条目的 `seq`
  匹配 `[logsink] db write: timeout seq=…` 或 `[logsink] db write: failed seq=…`。
  只有 `db_id` 能在重启后存活。超时的插入可能已经提交，因此写入者跳过重试以避免重复行。
  队列满或关闭也可能在持久化历史中留下缺口。
- `GET /api/logs/history` 按最旧优先返回持久化条目。当 `has_more` 为真时，用第一条的
  `db_id` 作为 `before` 读取更旧的下一页。数据库读取有五秒超时，包括等待连接的时间。
  HTTP 504 表示超时。若返回 HTTP 500，请检查服务端 stderr 中的 `[logsink] history read`。
  断开连接会取消读取。
- `scripts/verify.sh` —— 本地检查（gofmt、build、vet、测试、
  Web 类型检查与单元测试、shellcheck、python 检查）。`--full` 额外包含 `-race` 与
  Web 静态构建；`--go-only` / `--web-only` 可缩小范围。
- `./scripts/ops/backup.sh --help` —— 备份选项。

未配置 Postgres 时，依赖数据库的测试会自行跳过；这是预期行为。把 `ARTEX_PG_DSN` 或 `ARTEX_PG_*`
分量变量指向一个 PostgreSQL 即可运行它们。`go test -p 1 ./...` 让测试包依次运行（它们共享一个
Postgres 服务），每个包使用带后缀的按包数据库（`SuffixTestDatabase`）。对着 compose 的数据库跑全量的
命令见[参与贡献](../../CONTRIBUTING.md#跑测试)。

## 轮换 `jwt.key` 与 `secret.key`

只要密钥材料可能已泄漏（例如在非隔离模式下运行之后，或发生安全事件之后），就应运行
`scripts/ops/rotate-secrets.sh`：

```bash
# 配合 PostgreSQL（原子地重新加密所有 enc:v1:* 行并提升 auth.password_version）：
ARTEX_PG_DSN="$ARTEX_PG_DSN" scripts/ops/rotate-secrets.sh --key-dir ./keys

# 在 Docker Compose 内：
docker compose exec artex /app/scripts/ops/rotate-secrets.sh --key-dir /app/keys --dsn "$ARTEX_PG_DSN" --artex-bin /app/artex
docker compose restart artex
```

脚本做了什么：
1. 把 `--key-dir` 收紧到 `0700`，并以 `umask 077`（`0600`）在同一目录中暂存新的 `jwt.key` 与
   `secret.key` 文件。
2. 在**把 `secret.key` 就位之前**，在单个数据库事务中把 PostgreSQL 中每个封装列与密钥设置从旧的
   `secret.key` 重新加密到新的 `secret.key`，并递增 `auth.password_version`。
   若数据库事务失败，两个密钥文件都不变。
3. 通过 `mv` 原子替换 `secret.key` 与 `jwt.key`，并对目录执行 `fsync`。
4. 使所有现有 JWT 会话失效（既通过替换 `jwt.key`，也通过递增 `auth.password_version`）。
   随后请立即重启 ARTEX，使运行中的服务端加载新密钥。