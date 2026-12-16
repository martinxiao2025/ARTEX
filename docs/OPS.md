# ARTEX 操作

## 1. 启动

Docker（推荐）：

```bash
cp .env.example .env          # set POSTGRES_PASSWORD and ARTEX_RUNNER_TOKEN; optionally an LLM key
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose logs artex | grep "Setup token"
```

需要 `--profile build-only` 构建：`artex-worker` 和 `artex-egress-proxy` 是
运行程序实例化每个任务的仅构建服务，以及一个普通的 `docker compose up -d --build`
跳过它们（第一个任务失败并显示 `No such image: artex-egress-proxy:local`、#900）。

打开`http://localhost:8787`。第一次访问 `/setup` 要求进行一次性设置
令牌打印到服务器的启动控制台（stderr）。 Compose 收集了这个
上述命令的流。持久化的应用程序日志仅记录
发行了一个令牌。在共享之前删除包含令牌的行
启动日志或屏幕截图。

来自源代码（无嵌入式 UI）：

```bash
go run ./cmd/artex                       # backend only, 127.0.0.1:8787
cd web && npm run dev                    # UI on :5173, /api proxied to the backend
# or: ./dev.sh                           # both, plus the traffic proxy on :8788
```

该进程在启动时打印 `[config] snapshot {...}` 行。这是权威的
有效配置的记录：配置路径、DSN 源和**编辑** DSN，
data/skill/key 目录、监听地址、代理、噪声配置文件、不受信任的输出
边界和可信代理。那里从未记录过密码或令牌值。

## 2. 配置优先级

|设置|决议顺序 |代码|
| --- | --- | --- |
|配置文件 | `ARTEX_CONFIG` → `./config.json` → `config.json` 位于二进制 | `config.Path` |
| PostgreSQL DSN | `ARTEX_PG_DSN` → `ARTEX_PG_HOST` / `ARTEX_PG_PORT` / `ARTEX_PG_USER` / `ARTEX_PG_PASSWORD` / `ARTEX_PG_DBNAME` / `ARTEX_PG_SSLMODE` → `database.dsn` → 组装 `host/port/user/password/dbname` | `config.PostgresDSN` |
|技能目录| `ARTEX_SKILL_DIR` → `skill_dir` → `<binary dir>/skills` | `config.SkillDir` |
| JWT / 密钥目录 | `ARTEX_JWT_KEY_DIR` → `<binary dir>` 当 `jwt.key` 或 `secret.key` 已经存在时（从默认 `keys/` 之前安装）→ `<binary dir>/keys`（绝不是可浏览的数据目录）| `config.KeyDir` |
|秘密加密密钥 | `ARTEX_SECRET_KEY` → `<key dir>/secret.key` → 新生成的密钥文件 | `db.InitSecrets` |
|噪音概况| `ARTEX_NOISE_PROFILE`（`off` 默认值；`quiet`、`balanced`、`aggressive`），也可在 UI | 中设置`egress.ProfileFromEnv` |
|不可信输出边界 |默认开启； `ARTEX_UNTRUSTED_BOUNDARY=0\|false\|off\|no` 禁用它 | `agent/untrusted_boundary.go` |
|登录速率限制的可信代理| `ARTEX_TRUSTED_PROXIES`（逗号分隔的 IPs/CIDRs；空不信任任何）| `server.ParseTrustedProxies` |
|目标用户代理 | `ARTEX_TARGET_USER_AGENT`（由非 `off` 噪声配置文件应用）| `egress.ProfileByName` |
|预算| `ARTEX_TASK_BUDGET_TOKENS` / `_TURNS`、`ARTEX_INTENT_BUDGET_TOKENS` / `_TURNS` | `agent/budget.go` |
|世界模型边车 | `ARTEX_JEPA_MODE`（`off` 默认值；`shadow`、`active`；任何其他值都是启动错误）、`ARTEX_JEPA_URL` 和 `ARTEX_JEPA_TOKEN`（必需，除非 `off`；持有 `$(` 或 `${` 的令牌是启动错误）、`ARTEX_JEPA_TIMEOUT`（`25ms`、 `1ms` 至 `1s`)、`ARTEX_JEPA_TAU_SURPRISE` (`1`) / `ARTEX_JEPA_TAU_UNCERTAIN` (`0.5`)；参见 `docs/jepa.md` | `jepa.FromEnv` |
|世界模型转变档案| `ARTEX_JEPA_RECORD`（`false` 默认值；在每种模式下，`true` 附加到 `<data dir>/jepa/transitions-YYYYMMDD.jsonl`）| `jepa.FromEnv` |
|真人模特评委测试| `ARTEX_REVIEW_LIVE_CONFIG`（仅限选择加入集成测试）| `server/intercept_live_test.go` |

数据库中存在代理配置文件、提供程序、通知和其他运行时设置
并在**系统→LLM /设置/通知**中编辑，而不是在`config.json`中编辑。

## 3. 备份和恢复

```bash
scripts/backup.sh                       # database dump only, 14 rotations
scripts/backup.sh --with-data --keep 30 # also archive the data/ bind mount
```

转储在 `postgres` 撰写服务内部运行，因此不需要主机 `psql`。恢复到空数据库：

```bash
gunzip -c backups/artex-db-<ts>.sql.gz | docker compose exec -T postgres \
  sh -c 'exec psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

还要备份密钥目录：没有它，JWT 无法被验证和密封
秘密无法解密。将其保留在数据库备份之外，但位于相同的目录下
访问控制。

架构迁移是仅向前的（`db/migrations/`，`db/db.go` 中的规则）：有
没有向下迁移。较旧的二进制文件拒绝针对具有以下内容的数据库启动
迁移它不运送。要回滚升级，请在升级之前进行转储，
然后将该转储恢复到空数据库并启动以前的版本。

当使用 v0.7.0 演练恢复时，如果恢复后，请保持 ARTEX 服务器停止
任务和集成必须保持空闲状态。此版本没有只读控制台模式。
在启动过程中，服务器启动调度程序，恢复符合条件的任务，
并使用空工具缓存启动启用的 MCP 服务器的工具发现。
要验证保存的记录而不开始这项工作，请检查恢复的 PostgreSQL
复制到只读事务中。

## 4. 钥匙轮换

- **`jwt.key`** — 7 天 HS256 会话令牌的签名密钥。更换它
  使每个现有会话无效；所有用户都必须重新登录。现有密钥文件
  永远不会被启动覆盖（`loadOrCreateJWTKey`）。
- **`secret.key`** （或 `ARTEX_SECRET_KEY`） — AES-256-GCM 密钥用于 API 密钥，MCP env，
  任务凭证和捕获的身份验证标头。启动永远不会覆盖现有密钥。
  如果它发生变化，则无法解密旧密钥下密封的值（代码返回
  错误而不是将密文泄漏为明文）。重新输入这些秘密
  UI，或保持先前的密钥可用，直到迁移完成。

为任一轮换计划一个较短的维护时段。

## 5. 诊断和本地验证

- `GET /api/health` — 活跃度、构建版本和提供者健康状况。
- `GET /api/logs`, `GET /api/logs/stream` — 实时后端日志接收器；用户界面显示在下面
  **系统→日志**。启动快照行也在这里。
- 启动时，日志接收器允许 5 秒恢复最后 100 行。
  如果 stderr 报告 `[logsink] db restore`，则直播流仍然有效并且
  作者继续处理排队的条目。每个数据库插入都有自己的
  五秒钟的期限。匹配 `[logsink] db write: timeout seq=…` 或
  `[logsink] db write: failed seq=…` 到同一条目内的实时条目的 `seq`
  过程。只有 `db_id` 能够在重新启动后幸存下来。超时插入可能已经
  已提交，因此编写器会跳过重试以避免重复行。
  队列已满或关闭也会在持久历史记录中留下间隙。
- `GET /api/logs/history` 首先返回最早的持久条目。使用第一个
  当 `has_more` 为 true 时，条目的 `db_id` 为 `before` 来读取下一个较旧的页面。
  数据库读取有五秒超时，包括等待的时间
  一个连接。 HTTP 504表示超时。对于 HTTP 500，检查服务器 stderr
  对于 `[logsink] history read`。断开连接会取消读取。
- `scripts/verify.sh` — 在本地重现 CI 检查（gofmt、build、vet、tests、
  Web 类型检查和单元测试、shellcheck、python 检查）。 `--full` 添加 `-race` 和
  网页静态构建； `--go-only` / `--web-only` 缩小了运行范围。
- `./scripts/backup.sh --help` — 备份选项。

当未配置 Postgres 时，依赖于数据库的测试会自行跳过；那就是
预期的。设置 `ARTEX_PG_DSN` 来运行它们。 CI 使用 `go test -p 1 ./...` 因为测试
包共享 Postgres 服务并使用后缀的每包数据库
(`SuffixTestDatabase`).

## 旋转 `jwt.key` 和 `secret.key`

每当密钥材料可能已暴露时运行 `scripts/rotate-secrets.sh`（例如
例如在单独运行后或发生事件后）：

```bash
# With PostgreSQL (re-encrypts all enc:v1:* rows and bumps auth.password_version atomically):
ARTEX_PG_DSN="$ARTEX_PG_DSN" scripts/rotate-secrets.sh --key-dir ./keys

# Inside Docker Compose:
docker compose exec artex /app/scripts/rotate-secrets.sh --key-dir /app/keys --dsn "$ARTEX_PG_DSN" --artex-bin /app/artex
docker compose restart artex
```

该脚本的作用：
1. 将 `--key-dir` 收紧至 `0700` 并暂存新的 `jwt.key` 和 `secret.key` 文件
   与 `umask 077` (`0600`) 位于同一目录中。
2. 从旧版本重新加密 PostgreSQL 中的每个密封列和秘密设置
   `secret.key` 到新的 `secret.key` 并递增 `auth.password_version`
   在单个数据库事务中**在**将 `secret.key` 移动到位之前。
   如果数据库事务失败，则两个密钥文件都不会更改。
3. 通过 `mv` 和 `fsync`s 目录自动替换 `secret.key` 和 `jwt.key`。
4. 使所有现有的 JWT 会话无效（通过替换 `jwt.key` 和
   递增 `auth.password_version`)。之后立即重新启动 ARTEX 所以
   正在运行的服务器加载新密钥。
