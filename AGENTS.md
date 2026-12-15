# AGENTS.md

给在这个仓库里工作的编码智能体的事实速查。每一条都来自代码；发现与代码不一致时，以代码为准，
并回来改这里。全部文档的索引在 [docs/README.md](docs/README.md)。

## 项目与语言约定

ARTEX 是自托管的多智能体攻击性安全平台：Go 单体后端（模块名 `github.com/Autumn-27/artex`，
内嵌 Next.js 界面）加 PostgreSQL。规划器把目标拆成意图，worker 用真实工具执行，结果写回资产图与
探索图；每个发现都绑定证明它的资产与 HTTP 流量。许可证为 AGPL-3.0，仓库在
`https://github.com/martinxiao2025/ARTEX`（由上游仓库 fork 而来）。Go 模块名仍是
`github.com/Autumn-27/artex`，不要改。

| 对象 | 语言 |
| --- | --- |
| 文档（`README.md`、`docs/`、各目录的 `README.md`）与 `CHANGELOG.md` 的条目 | 简体中文 |
| 代码注释、提交说明 | 英文 |
| `skills/` 下的内容 | 英文。它们是运行时提示词，不是文档 |
| 命令、路径、标识符、界面上的英文 | 原样保留 |

## 目录地图

| 目录 | 作用 |
| --- | --- |
| `cmd/` | 可执行入口。`artex` 是面板（只做装配）；`artex-runner`、`artex-exec-wrap`、`artex-nmap`、`artex-mcp-bridge` 运行在沙箱一侧；`artex-egress-proxy` 是每个任务的出口代理；`artex-mcp-server`、`artex-evidence-verify`、`artex-archive-check` 是独立工具 |
| `internal/interfaces/httpapi/` | HTTP 层：`Server`、约 300 条路由（按资源分在 `routes_<资源>.go`）、JWT 鉴权、SSE、各资源的 handler；编排（`Manager`、`Engine`）与智能体宿主工具也还在这个包里。权限常量在 `internal/interfaces/httpapi/perm` |
| `internal/agent/` | LLM 角色与工具：goals、planner、worker、mainagent、retester；`ToolSet` 在 `tools.go`，工具目录在 `toolcatalog.go` |
| `internal/data/db/` | 全部 PostgreSQL 持久化：`schema.sql`、`migrations/`、各存储 |
| `internal/security/intercept/`、`internal/security/guard/` | 审批闸门（判定器、目标闸门、地址固定、有状态目标保护）与它到 Norma 钩子的接线 |
| `internal/security/egress/`、`internal/traffic/`、`internal/data/evidence/` | 目标噪声调节器；录制代理（MITM、重放、改写规则、篡改钩子）；发现引用的请求/响应快照 |
| `internal/runtime/isolation/` | 进程与文件安全：execpriv、killswitch、envseal、路径限制、任务运行目录、启动自检 |
| `internal/runtime/sharedbrowser/`、`internal/runtime/dnslog/` | 常驻服务：共享浏览器、Interactsh 兼容平台上的 DNS/HTTP 回调。它们的 HTTP handler 留在 `internal/interfaces/httpapi/` |
| `internal/data/enrich/` | 资产自动补全：DNS 解析与 Web 探测 |
| `internal/runtime/sandbox/` | 按任务的执行沙箱：面板侧的 runner 客户端、Docker 与 Kubernetes 后端 |
| `internal/llm/llmpool/`、`internal/llm/llmrec/`、`internal/llm/llmpolicy/` | 供应商池、LLM 调用记录、端点策略 |
| `internal/integrations/mcphttp/`、`internal/messaging/notify/`、`internal/messaging/chatbridge/`、`internal/contract/sidequestion/`、`internal/data/report/` | MCP 客户端、出站通知、入站聊天桥、`/btw` 旁路提问、报告渲染 |
| `internal/contract/notification/` | 通知领域的契约（`Snapshot`、过滤器、渠道与事件类型及过滤匹配）：`db` 与 `notify` 共同依赖的叶子包 |
| `internal/agent/knowledge/`、`internal/integrations/ghidra/`、`internal/data/archivestore/` | 内嵌的 ATT&CK / WSTG / CWE 分类；Ghidra 边车客户端；S3 兼容的冷任务归档 |
| `internal/platform/config/`、`internal/interfaces/webui/`、`internal/runtime/managementnet/`、`internal/integrations/vedascatalog/` | 配置文件与环境变量解析；内嵌的前端资源；其余内部包 |
| `internal/testsupport/testrepo/`、`internal/testsupport/testfs/`、`internal/testsupport/testnet/`、`internal/runtime/isolation/isolationtest/`、`internal/runtime/dnslog/dnslogtest/` | 测试辅助，只被测试 import |
| `internal/layering/` | 架构守卫测试，固定包之间的依赖方向 |
| `web/` | Next.js 16 前端，静态导出后由 `-tags embedui` 内嵌 |
| `integrations/browser-extension/` | 可选浏览器扩展的静态文件 |
| `skills/` | 运行时提示词，每个子目录一个 `SKILL.md` |
| `hardening/`、`egress-guard/`、`wordlists/` | 可选的拦截规则、可选的出口守卫 overlay、随附的 ffuf 字典 |
| `deploy/` | Helm chart（`deploy/helm/artex`）与开发容器的启动脚本 |
| `scripts/` | `verify.sh` 是稳定检查入口；其余脚本按 `ci/`、`ops/`、`release/`、`security/`、`benchmark/`、`knowledge/`、`sql/`、`submission_review/` 分类 |
| `docs/` | 专题文档，按 `architecture/`、`operations/`、`sandbox/`、`traffic/`、`agents/`、`integrations/`、`development/` 分组；索引在 `docs/README.md` |

全部 Go 包都在 `cmd/` 或 `internal/` 下，包之间无环且分层，规则由 `internal/layering/` 的测试固定：
`internal/data/db` 只依赖 `internal/contract/notification`、`internal/contract/sidequestion`、
`internal/llm/llmpolicy` 与 `internal/platform/config`；`internal/interfaces/httpapi` 在最上层，只被 `cmd/` 装配；
安全闸门、隔离与沙箱不依赖 HTTP/编排上层。已知的例外是 Unix 上的 `internal/runtime/isolation`：它把自己接入
`internal/agent`，并借用 `internal/traffic` 的文件安全函数。新增 import 之前先看
[docs/ARCHITECTURE.md](docs/architecture/ARCHITECTURE.md) 第 2 节。

## 常用命令

构建与本地检查：

```bash
go build ./...                                   # 全部包，不内嵌界面
go build -tags embedui -o artex ./cmd/artex      # 内嵌界面，需要先有 internal/interfaces/webui/dist
go vet ./...
bash scripts/verify.sh                           # 提交前跑它：gofmt、go mod、build、vet、test、Web、shellcheck、python
bash scripts/verify.sh --full --security         # 加 -race、Web 静态构建、govulncheck
bash scripts/verify.sh --web-only --keep-going   # 只查 Web，失败后继续并在末尾汇总
```

运行（后端需要 PostgreSQL；在非 Linux-root 的主机上还需要 `ARTEX_ALLOW_UNISOLATED=1`）：

```bash
./dev.sh                                         # 后端 :8787、流量代理 :8788、前端 :5173
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build artex web-dev   # Docker 开发栈
```

测试与 Web（脚本需要 bash；Windows 上用 Git Bash）：

```bash
go test ./...
go test ./internal/interfaces/httpapi -run TestName -v
docker compose -f docker-compose.yml -f docker-compose.dev.yml --profile test run --rm go-test            # 全量，带 PostgreSQL
docker compose -f docker-compose.yml -f docker-compose.dev.yml --profile test run --rm go-test ./internal/interfaces/httpapi -run TestName -v
cd web && npm ci && npx tsc --noEmit && npx biome ci . && npm run test:i18n
npm run build:static                             # 在 web/ 下；产物在 web/out
```

## 编码约定

- **Go**：遵守 gofmt。平台相关代码按构建约束拆文件：Unix 专用放 `_unix.go`（`//go:build unix`），
  其他平台的桩放 `_other.go`（`//go:build !unix`），Linux 专用用 `//go:build linux`。
- **路由**：在 `internal/interfaces/httpapi/` 里用 `s.handle(mux, "METHOD /path", perm.X, handler)` 注册（定义在
  `routes.go`），权限常量在 `internal/interfaces/httpapi/perm`。每个资源的注册放在 `routes_<资源>.go`。直接用 `HandleFunc` 注册的路由没有权限记录，
  会被 403 拒绝。
- **智能体工具**：处理逻辑永远在代码里（`internal/agent/tools.go`）。`internal/agent/toolcatalog.go` 在启动时把 ARTEX
  自己的工具按角色播种到数据库的 tools 表（SDK 自带的 Read、Bash 等不进表），数据库只能覆盖描述、
  schema 与参数默认值。新工具通过角色的工具集（`WorkerTools()`、`PlannerTools()` 等）进入目录；
  要让它默认不绑定任何角色，登记到 `defaultUnbound`。新工具是否触网或读写文件，决定它受哪些闸门约束。
- **Web 界面字符串**：写成 `t("英文原文")`，英文原文就是键。每新增一个 `t()` 调用，都要在
  `web/src/i18n/locales/` 下的 5 个字典（`tr`、`fr`、`pt-BR`、`zh-CN`、`vi`）里补上同一个键；
  `npm run test:i18n` 会校验键与占位符。`web/src/components/ui` 是 shadcn 生成的，不手改（Biome 已排除）。
- **主题预设**：新增 `web/src/styles/presets/*.css` 之后运行 `npm run generate:presets`。它只改写
  `web/src/lib/preferences/theme.ts` 里 `generated:themePresets` 标记之间的块。
- **Web 分层**：`web/src/app/` 只放路由与它专用的 `_components/`、`_state/`、`_tabs/`；跨路由的业务代码
  按领域放 `src/features/<领域>/`（组件、reducer、辅助函数及它们的测试）；`src/components/` 只放与业务
  无关的组件。`src/lib/` 是基础设施：`api/` 每个资源一个模块，`types/` 每个领域一个文件，另有 `auth`、
  `sse`、`polling`、`reducers`、`preferences`。演示模式的 mock 在 `src/mocks/`，导航与界面配置在
  `src/config/`。API 调用一律经 `@/lib/api`，会话 token 只经 `auth.readToken()` 读取。
- **配置**：环境变量优先于 `config.json`（`config` 包）。LLM 配置档、通知等运行时设置在数据库里，
  不在配置文件里。新增环境变量时同步补 [docs/OPS.md](docs/operations/OPS.md) 第 2 节与 `.env.example`；
  compose 要透传的还要加进 `docker-compose.yml`。
- **镜像**：`Dockerfile` 的每条 `FROM` 都固定为 `tag@sha256:…`，`internal/runtime/sandbox/dockerfile_pins_test.go` 会检查。
- 代码注释里的 `CONTRACT.md §N` 指什么，见 [docs/SANDBOX.md](docs/sandbox/SANDBOX.md) 开头。

## 数据库与种子

- `internal/data/db/schema.sql` 是幂等基线，每次启动都执行，保持与新安装一致。行为变更另写成编号迁移
  `internal/data/db/migrations/NNNNN_name.sql`，由 `internal/data/db/db.go` 在事务里按序应用，并把名字与 SHA-256 记进 `schema_migrations`。
  只前进：已发布的迁移绝不修改，没有向下迁移；较旧的二进制遇到不认识的迁移会拒绝启动。
- 种子不在原地改。默认拦截规则按版本号播种（`internal/data/db/db.go` 里的 `intercept_default_rules_vN` 标记），
  内置提示词由 `internal/interfaces/httpapi/orchestration.go` 的 `reseed*Prompt` 追加新版本。要改已发布的种子内容，就新增一个
  版本步骤，让已有数据库也能升级，同时保留运维人员改过的文本。
- 测试里的数据库：`db.SuffixTestDatabase("pkg")` 让每个包用自己的带后缀数据库；没有数据库可用时用
  `db.SkipPGUnavailable(t, err)` 或 `db.SkipNoPG(t)` 跳过。

## 测试

- 依赖 PostgreSQL 的测试在没有数据库时自行跳过：`db` 包约八成，`httpapi` 包四成多。要让它们真正运行，
  用上面 compose 的 `go-test` 服务。
- Windows 宿主机上有约二十二个测试会失败，它们断言只在 Linux 上成立的行为（POSIX 路径、权限位、符号链接），
  不是代码回归；另有少数对计时敏感的测试偶尔失败，重跑即可。需要符号链接的新用例用
  `internal/interfaces/httpapi/symlink_confinement_test.go` 的 `mustSymlink`，它在没有符号链接权限时跳过。
- 传输层测试怀疑有顺序依赖时，按 [docs/go-test-isolation.md](docs/development/go-test-isolation.md) 重复运行。
- 改了 `hardening/intercept-rules.sql`，`go test ./hardening` 必须通过。
- 改了 `internal/runtime/sandbox/` 的约定、runner 或 worker 镜像，同步更新 [docs/SANDBOX.md](docs/sandbox/SANDBOX.md)。
- 新增 import 之后跑 `go test ./internal/layering`：它读出两个目标平台的实际依赖图，检查包之间的依赖方向。

## 提交

- 提交说明用英文，格式 `type(scope): 摘要`。类型沿用 `git log`：`fix`、`feat`、`docs`、`test`、
  `chore`、`refactor`、`security`、`build`；scope 取子系统，如 `docker`、`traffic`、`intercept`、`web`、`db`。
- 本仓库没有 CI。提交前本地跑 `bash scripts/verify.sh`。
- pre-commit 钩子在 `web/.husky/`，需要 `npm`（`cd web && npm ci` 会安装它）。钩子先运行
  `npm run generate:presets` 并暂存 `theme.ts`，再对暂存的 JS/TS 文件运行 `biome check --write`。
- 面向用户的变更写进 `CHANGELOG.md` 的 `[未发布]`，放进对应的分节（安全、新增、变更、修复、移除），
  一条一个要点：一句加粗的结论，后跟原因与影响。
- 所有文本文件使用 LF（`.gitattributes` 已固定）。

## 红线

- 不提交 `.env`、`data/`、`keys/`。不把密钥、token、私有 URL 或敏感任务数据写进文档、提交说明、
  测试夹具。
- 不削弱隔离与闸门，除非任务本身就是改它并且说明理由：进程隔离（`internal/runtime/isolation/isolation.go`）、目标闸门与
  审批闸门（`intercept`、`guard`）、不可信输出边界（`internal/agent/untrusted_boundary.go`）、按任务的沙箱
  （`sandbox`）。拿不准时 fail-closed，不要 fail-open。
- 供应商支持保持通用：任何 OpenAI 或 Anthropic 兼容端点都通过模型配置档接入。不加厂商专用端点、
  环境变量或 logo；新供应商以中立预设或文档的形式加入。
- `skills/` 保持英文，保留每个 `SKILL.md` 的 frontmatter（`name`、`description`）与第三方署名。
- 新增依赖须与 AGPL-3.0 兼容。
- 文档标题前的 `<a id="…"></a>` 是保留下来的英文锚点，改标题时不要删。新增文档要登记到
  `docs/README.md`。

## 接下来读什么

- [docs/README.md](docs/README.md)：全部文档的分类索引。
- [docs/ARCHITECTURE.md](docs/architecture/ARCHITECTURE.md)：代码级地图、执行流程、信任边界。
- [docs/OPS.md](docs/operations/OPS.md)：启动、配置优先级、环境变量、备份与密钥轮换。
- [docs/SANDBOX.md](docs/sandbox/SANDBOX.md)：面板、runner、worker 的分工与内部 API。
- [CONTRIBUTING.md](CONTRIBUTING.md)：开发环境、调试、跑测试、PR 规则。
- [SECURITY.md](SECURITY.md)：漏洞报告渠道。
