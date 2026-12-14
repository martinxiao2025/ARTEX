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
token（`server/auth.go` 中的 `[auth] no admin password is set. Setup token for the /setup
page: ...`）。

从源码运行（不内嵌界面）：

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
| 不可信输出边界 | 默认开启；`ARTEX_UNTRUSTED_BOUNDARY=0\|false\|off\|no` 可关闭 | `agent/untrusted_boundary.go` |
| 登录限速的可信代理 | `ARTEX_TRUSTED_PROXIES`（逗号分隔的 IP/CIDR；为空则不信任任何代理） | `server.ParseTrustedProxies` |
| 目标 User-Agent | `ARTEX_TARGET_USER_AGENT`（由非 `off` 的噪声档位应用） | `egress.ProfileByName` |
| 预算 | `ARTEX_TASK_BUDGET_TOKENS` / `_TURNS`、`ARTEX_INTENT_BUDGET_TOKENS` / `_TURNS` | `agent/budget.go` |
| 实时模型评审测试 | `ARTEX_REVIEW_LIVE_CONFIG`（仅用于主动开启的集成测试） | `server/intercept_live_test.go` |

智能体配置档、供应商、通知与其他运行时设置存放在数据库中，并在 **System → LLM / Settings / Notify** 中编辑，
而不是在 `config.json` 中。

## 3. 备份与恢复

```bash
scripts/backup.sh                       # 仅数据库导出，保留 14 份轮转
scripts/backup.sh --with-data --keep 30 # 同时归档 data/ 绑定挂载
```

导出在 `postgres` compose 服务内运行，因此宿主机不需要 `psql`。恢复到空数据库：

```bash
gunzip -c backups/artex-db-<ts>.sql.gz | docker compose exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

同时备份密钥目录：没有它，JWT 无法验证，封装的密钥也无法解密。请把它放在数据库备份之外，
但施加同样的访问控制。

Schema 迁移是只进不退的（`db/migrations/`，规则见 `db/db.go`）：没有向下迁移。较旧的二进制在遇到它不包含的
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
- `scripts/verify.sh` —— 在本地复现 CI 检查（gofmt、build、vet、测试、
  Web 类型检查与单元测试、shellcheck、python 检查）。`--full` 额外包含 `-race` 与
  Web 静态构建；`--go-only` / `--web-only` 可缩小范围。
- `./scripts/backup.sh --help` —— 备份选项。

未配置 Postgres 时，依赖数据库的测试会自行跳过；这是预期行为。设置 `ARTEX_PG_DSN` 即可运行它们。
CI 使用 `go test -p 1 ./...`，因为测试包共享一个 Postgres 服务，并使用带后缀的按包数据库
（`SuffixTestDatabase`）。

## 轮换 `jwt.key` 与 `secret.key`

只要密钥材料可能已泄漏（例如在非隔离模式下运行之后，或发生安全事件之后），就应运行
`scripts/rotate-secrets.sh`：

```bash
# 配合 PostgreSQL（原子地重新加密所有 enc:v1:* 行并提升 auth.password_version）：
ARTEX_PG_DSN="$ARTEX_PG_DSN" scripts/rotate-secrets.sh --key-dir ./keys

# 在 Docker Compose 内：
docker compose exec artex /app/scripts/rotate-secrets.sh --key-dir /app/keys --dsn "$ARTEX_PG_DSN" --artex-bin /app/artex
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