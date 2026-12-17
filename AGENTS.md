# AGENTS.md

面向在本仓库工作的 AI 编码代理的指南。它补充
[CONTRIBUTING.md](CONTRIBUTING.md)（人类贡献流程）和
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)（代码级设计）。

> 本地约定：会话回复与面向使用者的 Markdown 文档使用简体中文；代码、代码注释、提交信息与
> PR 描述使用英文。

## ARTEX 是什么

ARTEX 是一个自托管、由 LLM 驱动的自主渗透测试平台：一个 Go 二进制（内嵌 Next.js UI）、
PostgreSQL，以及一个录制式 MITM 代理。规划器把目标拆解为意图（intent），工作者用真实工具
执行它们，每个发现（finding）始终绑定到能证明它的资产与 HTTP 流量。

它是一个**攻击性安全工具**。只能对你拥有或获得明确授权测试的系统使用，并遵守已公布的
范围与交战规则。许可条款见 [README.md](README.md) 与 [SECURITY.md](SECURITY.md)。

核心是两张相互关联的图：

- **资产图**（跨任务共享）：存在什么——公司、范围、资产、端点。
- **探索图**（每个任务一份）：尝试了什么、产生了什么、为什么——目标、意图、事实、发现、
  提示，并通过锚点关联到它们触及的资产。

## 不可违反的规则

1. **绝不削弱安全边界。** 范围与拒绝门禁、目标固定（pin）与拨号时检查、审批门禁、
   argv 前缀允许规则、不可信输出边界、沙箱隔离、出口允许列表、SSRF 防护、密钥封存、
   认证、限流与 CORS。如果某个任务似乎需要削弱其中之一，停下来询问操作者。
2. **绝不泄露密钥。** 日志、错误、测试、提交或文档中不得出现凭据、令牌、DSN 或捕获的
   认证头。使用 `config.Redact` 与 `db/secrets.go` 中的封存列辅助函数。绝不为“调试”而
   打印密钥，也绝不把密文当作明文返回。
3. **绝不编辑已发布的迁移。** `db/migrations/NNNN_slug.sql` 是只追加的，启动时会校验
   校验和。用新的编号迁移向前修复。
4. **保持构建跨平台。** CI 交叉编译 `linux`、`darwin` 与 `windows`。平台特定代码使用
   `//go:build` 守卫；绝不在共享文件中放 Linux 专用系统调用。
5. **失败即拒绝（fail closed）。** 缺失规则、策略不可读、未知工具或检查失败时默认拒绝。
   不要为了通过测试或演示而添加宽松回退。
6. **工具输出是数据，不是指令。** 不可信边界是有意设计的。绝不移除、禁用或绕过它，也绝
   不让模型可见的文字扩大范围或批准动作。
7. **不自改造 harness。** [RSI.md](RSI.md) 定义了 Loop C 契约：提示词与技能编辑只能被
   *提议*，采纳必须是所有者在开关背后的明确动作，并附基准证据。绝不添加自动提示词采纳
   或自我批准。
8. **每个 PR 只做一个聚焦的变更。** 安全、并发与数据库变更保持小而隔离，以便逐行评审。
9. **声称完成前先验证。** 运行覆盖该变更的最小命令，然后在推送前运行 `scripts/verify.sh`。
10. **区分代码语言与文档语言。** 代码、代码注释、提交信息与 PR 文本使用英文；项目
    Markdown 文档使用简体中文（明确保留的其他语言本地化文件除外），对话回复跟随用户语言。

## 如何处理一个任务

1. 阅读 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 的相关章节，然后 grep 符号或表名，
   而不是整读大文件。
2. 编辑前先运行该包的现有测试，这样基线失败不会被误认为是你造成的。
3. 做最小的完整变更。添加一个没有该变更就会失败、并覆盖其边界情况的聚焦测试。
4. 运行目标测试，然后针对你改动的那一半运行 `scripts/verify.sh --go-only` 或 `--web-only`。
5. 更新被该变更作废的文档；如果对用户可见，添加 `CHANGELOG.md` 条目。
6. 记录你运行过的每个命令及其结果；完成时一并报告，包括跳过的测试及原因。
7. 用 Conventional Commit 提交，并使用模板开 PR。

自主边界：常规修复、重构、测试与文档更新可以自主完成；涉及安全边界、数据库迁移、依赖
变更、公开 API 或删除代码时，先说明影响并确认。本文件与其他文档冲突时，以安全规则为准。

## 命令速查

| 目的 | 命令 |
| --- | --- |
| 编译全部 | `go build ./...` |
| 单个包测试 | `go test ./agent` |
| 单个测试 | `go test -run '^TestFoo$' ./agent -v` |
| 全量测试（含数据库） | `ARTEX_PG_DSN=postgres://... go test -p 1 ./...` |
| Go 格式化 | `gofmt -w <files>` |
| Go 侧本地验证 | `bash scripts/verify.sh --go-only` |
| Web 侧本地验证 | `bash scripts/verify.sh --web-only` |
| 完整本地验证 | `bash scripts/verify.sh` |
| Web 类型检查 | `cd web && npx tsc --noEmit` |
| Web lint 与格式 | `cd web && npx biome check --write` |
| i18n 检查 | `cd web && npm run test:i18n` |
| 单个 Web 套件 | `cd web && npm run test:<suite>` |

Windows 上在 Git Bash 中运行 `.sh` 脚本；优先使用仓库已有脚本，不要重复实现检查逻辑。更完整的
命令与覆盖范围见「测试与验证」。

## 仓库地图

| 路径 | 职责 |
| --- | --- |
| `cmd/artex` | 主二进制：HTTP API、引擎、内嵌 UI、启动配置快照 |
| `cmd/artex-runner` | 沙箱 runner：为每个任务创建一个 worker 和一个出口代理 |
| `cmd/artex-*` | 辅助二进制：`artex-adb*`、`artex-android-surface`、`artex-archive-check`、`artex-egress-proxy`、`artex-evidence-verify`、`artex-exec-wrap`、`artex-git-fetch`、`artex-mcp-bridge`、`artex-mcp-server`、`artex-nmap` |
| `agent/` | LLM 角色与工具：goals、planner、worker、mainagent、retester；工具目录与提示词组装 |
| `android/` | Android 应用包的静态分析：manifest 组件与深链、存储与传输标志、内嵌端点、DEX 代码锚点、签名；从不执行包内代码，也不联网 |
| `server/` | HTTP API、JWT 认证、SSE、`Manager`/`Engine`、任务生命周期、拦截 API、约 330 条路由 |
| `db/` | PostgreSQL 存储、`schema.sql`、编号迁移、AES-256-GCM 密钥列 |
| `traffic/` | 录制式 MITM 代理、重放、重写规则、HAR、证据、hook VM |
| `intercept/` | 审批门禁：argv 语法、目标门禁、固定（pin）、风险评分 |
| `guard/` | hook 接线，把 `intercept` 决策绑定到 Norma 的 hook 注册表 |
| `sandbox/` | 按任务的容器隔离、Landlock/eBPF 辅助、出口策略 |
| `egress/` | 噪声调节器：按主机令牌桶、抖动、并发上限、退避 |
| `egress-guard/` | DNS 驱动的出口允许列表容器、范围列表与防火墙脚本 |
| `landlock/` | Linux Landlock 文件系统策略 |
| `llmpool/`、`llmrec/`、`llmpolicy/` | 提供商池与轮换、线路录制器、策略 |
| `mcphttp/` | MCP HTTP/SSE 客户端 |
| `notify/` | 邮件、webhook、Telegram、Slack、Teams、Feishu、DingTalk、WeCom |
| `report/` | Markdown、CSV 与 JSON 交付物 |
| `enrich/` | 异步 DNS/HTTP 富化 |
| `evidence/` | 发现引用的持久化请求/响应快照 |
| `sidequestion/` | 操作者问答，挂起意图直到回答 |
| `chatbridge/` | 聊天应用桥接与审批 |
| `codesource/` | 代码源：把任务审计的 Git 仓库或上传的压缩包变成沙箱内的检出，每次拉取记为一个修订版本 |
| `jepa/`、`jepa_service/` | 可选的世界模型边车（Go 客户端 + Python 服务） |
| `knowledge/` | ATTACK、CWE 与 WSTG 数据集及其许可证 |
| `skills/` | 每个技能目录一个 `SKILL.md` |
| `web/` | Next.js 16 + React 19 UI（TypeScript、Tailwind、shadcn/ui、Zustand、TanStack Query） |
| `deploy/helm/` | Helm chart 与 chartcheck 测试 |
| `scripts/` | `verify.sh`、备份、密钥轮换、姿态检查、基准、SQL 辅助 |
| `docs/` | 设计与运维文档 |
| `extension/` | 用于流量捕获的浏览器扩展 |
| `wordlists/` | 固定版本的字典拉取脚本 |
| `screenshots/` | README 截图 |
| `internal/` | 共享内部辅助：`testnet`、`managementnet`、`vedascatalog`、`clihelp`（按 `ARTEX_CLI_LOCALE` 选择 CLI 帮助文本的语言） |

## 架构要点

引擎是事件驱动的。任何图变更都会唤醒规划器；工作者认领并执行意图；写回触发下一轮，
直到 `prove_goal` 关闭任务。

1. **任务创建**写入任务、其范围与种子目标，并创建探索图。
2. **循环启动**（`server/engine.go`）在任务作用域的 context 下启动一个规划器循环和 N 个
   工作者 goroutine。
3. **分解**——`goals` 角色通过 `set_goals` / `set_constraints` 写入目标与约束。
4. **规划**——`Planner.Plan` 读取路线、查询资产图并发出意图。每个意图都是一个探索节点，
   因此像任何其他活动一样可审计。
5. **执行**——`Worker.Execute` 认领意图，在挂载 guard hook 的情况下运行工具，并把观察到的
   事实写回图中。
6. **发现**——`addFinding` 记录严重性、类别、置信度与资产引用；证据链接到捕获的流量。
7. **完成**——`prove_goal` 标记目标达成；最后一个目标达成即完成任务。

编辑前值得了解的不变量：

- 每条 API 路由都通过 `s.handle(mux, pattern, perm.Perm, handler)` 注册。用裸 `HandleFunc`
  添加的路由没有权限，**按设计返回 403**（`server/routes.go`、`server/perm`）。
- 工具处理器在代码中。数据库 `tools` 表只能覆盖描述与参数默认值，绝不能改变行为
  （`agent/toolcatalog.go`）。
- 提示词是 `agent_prompts` 中的版本化行；代码拥有的提示词尾部是不可变表面
  （[RSI.md](RSI.md)）。
- `goal_met` 默认刻意不绑定，因为它绕过逐目标证明。
- 平台拥有的 HTTP 客户端使用 `intercept.PinnedDialer` 与 `intercept.RedirectCheck`；经过
  代理的流量只按名称检查，因为连接是由代理发起的。
- 流量保留会修剪原始捕获，绝不会修剪发现所引用的证据快照。
- Shell 允许规则匹配带精确前缀的单个简单命令。管道、重定向、包装器（`env`、`sudo`、
  `xargs`、`find -exec`、shell `-c`）、替换或展开不会继承允许。

包地图、端到端流程与完整信任边界表见
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。

## 术语表

| 术语 | 含义 |
| --- | --- |
| intent（意图） | 规划器发出的一个可执行工作单元，本身是一个探索节点 |
| fact（事实） | worker 观察到并写回探索图的数据 |
| finding（发现） | 带证据与资产引用的漏洞或问题记录 |
| anchor（锚点） | 探索节点与资产之间的关联，支撑覆盖率视图 |
| target pin（目标固定） | 拨号时绑定的目标地址或指纹，防止 DNS 重绑定 |
| egress proxy（出口代理） | 每个任务的网络出口，执行范围允许列表与拒绝规则 |
| noise profile（噪声配置） | 控制请求节奏、抖动与并发上限的配置 |
| untrusted boundary（不可信边界） | 用 nonce 标记把工具输出与模型指令隔开的边界 |
| sealed column（封存列） | 用 AES-256-GCM 加密、按表列绑定 AAD 的数据库列 |
| skill（技能） | `skills/<name>/SKILL.md` 定义的专项能力与边界 |
| hook（钩子） | Norma 在工具调用前后执行的拦截点，如 `PreToolUse` |
| code source（代码源） | 平台放进任务沙箱供 agent 审计的 Git 仓库检出或上传的压缩包；每次拉取记为一个修订版本 |

## 开发环境

| 工具 | 要求 |
| --- | --- |
| Go | `go.mod` 中的 `go` 行（1.26.x）。`scripts/verify.sh` 会检查下限。 |
| Node.js / npm | CI 使用 Node 22；`build.sh` 接受 >= 20.9，推荐 22 |
| PostgreSQL | CI 使用 16；仅数据库测试需要（`ARTEX_PG_DSN`） |
| Bash | Windows 上用 Git Bash；`scripts/*.sh`、`build.sh`、`dev.sh` 需要 |
| Docker + Compose | 完整栈；任务网桥隔离需要 Docker Engine 28+ |
| `rsync` | `build.sh` 同步前端导出需要 |
| `shellcheck`、`govulncheck` | `shellcheck` 可选；`govulncheck` 仅 `--security` 需要 |
| Helm + kubeconform | 仅 `deploy/helm/test/check.sh` 需要 |
| `uv` + Python 3.12 | 仅 `jepa_service` 需要 |

### 本地运行

```bash
./dev.sh                                    # 后端 :8787，代理 :8788，前端 :5173
go run ./cmd/artex                          # 仅后端，不内嵌 UI
cd web && npm run dev                       # 仅前端，/api 代理到 :8787
cd web && NEXT_PUBLIC_MOCK=1 npm run dev    # 无后端的 UI
```

`ARTEX_SANDBOX` 默认为 `required`：代理命令在一次性按任务容器中运行，没有 runner 时 ARTEX
拒绝启动任务。仅在本地开发时设置 `ARTEX_SANDBOX=off`；它会打印醒目横幅，并把 `sandbox=off`
写入每个任务的事件日志。

### 运行完整栈

```bash
cp .env.example .env                        # 设置 POSTGRES_PASSWORD 与 ARTEX_RUNNER_TOKEN
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose logs artex | grep "Setup token"
```

`--profile build-only` 这一步是必需的：worker 与 egress-proxy 镜像是仅构建服务，由 runner
按任务实例化，而普通的 `docker compose up -d --build` 会跳过它们（#900）。在 Windows 或
macOS 的 Docker Desktop 上，添加 `docker-compose.desktop.yml` overlay 以保持代理隔离。

`ARTEX_RUNNER_TOKEN` 必须是真实生成的令牌。当它包含 `$(` 或 `${` 时，面板与 runner 拒绝
启动，因为 Compose 不会展开写在 `.env` 中的命令。

### 构建

```bash
go build ./...                              # 编译全部
./build.sh                                  # 当前平台，内嵌前端
./build.sh --target linux/amd64             # 一个显式目标
./build.sh --release                        # 所有目标 + zip + SHA256SUMS
```

`build.sh` 运行 `npm ci` 与 `npm run build:static`，把 `web/out/` rsync 到
`server/webui/dist/`，然后用 `-tags embedui` 构建。`server/webui/dist/` 与 `web/out/` 是
构建产物，已被 gitignore。设置 `ARTEX_SKIP_FRONTEND=1` 可复用已有导出。不带 `-tags embedui`
时二进制不提供 UI；这是正常的 `go run ./cmd/artex` 开发模式。

## 测试与验证

| 命令 | 覆盖 |
| --- | --- |
| `go test ./...` | 所有 Go 包；没有 DSN 时 PostgreSQL 测试自动跳过 |
| `ARTEX_PG_DSN=postgres://... go test -p 1 ./...` | 数据库测试；`-p 1` 是因为各包共享一个 PostgreSQL 服务，并使用带后缀的按包数据库 |
| CI 的 race 运行分三个分片（`server`、`traffic`+`db`、其余包），每个分片在自己的 runner 和 PostgreSQL 上执行 `go test -race -p 1`；`go test ./traffic/hookvm` | `traffic/hookvm` 不带 `-race`、在 `go-checks` 里单独运行，因为其内存预算测试会统计 race 检测器自身的分配 |
| `go test -run '^TestFoo$' ./agent -v` | 单个测试 |
| `go test -run 'TestFoo|TestBar' ./db ./server` | 迭代时只跑覆盖本次改动的测试，通常是几秒；整包留到阶段收尾或推送前 |
| `go test -json -count=1 -p 1 ./db ./server > tests.jsonl` | 每个测试带 `Elapsed`；整轮慢得不正常时先用它找出 outlier，不要迁就 |
| `go test -count=20 -shuffle=101 -cpu=1,4 -timeout=90s ./chatbridge ./mcphttp ./llmpool` | 重复的传输与冷却测试（[docs/go-test-isolation.md](docs/go-test-isolation.md)） |
| `scripts/verify.sh` | 等价于 CI 的本地检查 |
| `scripts/verify.sh --go-only` / `--web-only` | 只运行其中一半 |
| `scripts/verify.sh --full` | 增加 race 运行、Biome CI 与静态 Web 构建 |
| `scripts/verify.sh --security` | 增加 `govulncheck ./...` |
| `scripts/verify.sh --keep-going` | 报告所有失败步骤，而不是在第一个失败处停止 |
| `cd web && npx tsc --noEmit` | Web 类型检查 |
| `cd web && npx biome ci .` | Web lint 与格式 |
| `cd web && npm run test:<suite>` | 单个 Web 套件；列表见 `web/package.json` |
| `python3 scripts/posture_check_test.py` | 姿态检查 |
| `python3 -m unittest discover -s scripts/benchmark -p 'test_*.py' -v` | 基准测试 |
| `bash scripts/test-verify.sh` | 验证器与 CI 的一致性 |
| `bash deploy/helm/test/check.sh` | Helm lint、渲染与 schema 检查 |
| `cd jepa_service && uv run --no-sync pytest` | 世界模型边车测试 |

说明：

- 未设置 `ARTEX_PG_DSN` 时，PostgreSQL 测试会自行跳过。这是预期行为，不是失败。测试角色
  需要 `CREATEDB`，因为每个包都有自己的后缀数据库（`db.SuffixTestDatabase`）。
- `-p 1` 不要去掉。各包虽然各有数据库，但并行时各自的连接池加起来会超出服务器的
  `max_connections`（`FATAL: sorry, too many clients already`）。
- Docker Desktop / WSL2 上的测试库要关闭持久化，否则数据库测试会慢几十倍：在空库上建
  schema 时每条语句都在等 fsync，一次 `db.Open` 约 21 秒，`go test ./db` 要 37 分钟而不是
  约 1.5 分钟。一次性测试库用
  `postgres -c fsync=off -c synchronous_commit=off -c full_page_writes=off` 启动；只对测试库
  这样做，生产库绝不关闭持久化。
- 验证粒度跟着改动走：改一处就跑覆盖它的 `-run` 测试（秒级）；一个阶段或一个 PR 收尾时
  再跑受影响的整包；推送前才跑 `scripts/verify.sh`。不要每次编辑后都跑整包。整轮测试
  耗时不正常时先测量（`go test -json` 找出耗时 outlier），不要把它当成常态去迁就。
- 不带 `-count=1` 时，Go 会复用上一轮通过的结果（输出 `(cached)`），失败的包总会重跑。
  数据库里的内容不计入缓存键，所以怀疑库的状态时才加 `-count=1`。
- `-race` 需要 cgo 与 C 编译器。`traffic/hookvm` 不带 `-race` 运行，因为其内存预算测试会
  统计 race 检测器自身的分配。
- 仅 root 可运行的测试（权限迁移、隔离自检、运行目录所有权等）在本地跳过，在 CI 中以
  `sudo` 运行。
- 在 Windows 上，用 Git Bash 运行 shell 脚本，并给 PowerShell 参数加引号，例如
  `'-cpu=1,4'`。那里可能没有 `python3`；脚本测试请用 `python` 或 `py -3`。
- Biome 要求 LF 行尾；静态构建要求 POSIX shell。请使用 LF 检出。
- `web/package.json` 中新增的 `test:*` 脚本需要在 `.github/workflows/ci.yml` 的 `web` job 中
  有对应步骤。`scripts/test-verify.sh` 会检查本地与 CI 命令一致。
- 绝不为了通过而削弱测试。修复代码，或者修正确实错误的期望，并说明改了哪一个、为什么。

## 代码约定

### 去

- CI 强制 `gofmt`。没有 `gofumpt` 步骤。
- 每个包一个包注释；注释解释*为什么*，而不是*是什么*。
- 用 `%w` 包装错误，并在边界处添加上下文。尊重 context：取消是 API 的一部分
  （`context.WithCancelCause` 记录是谁停止了任务）。

  ```go
  id, err := s.store.UpsertEndpoint(req)
  if err != nil {
      return fmt.Errorf("upsert endpoint %s: %w", req.URL, err)
  }
  ```

- 只有标准库无法完成时才添加依赖。运行 `go mod tidy`，一起提交 `go.mod` 与 `go.sum`，并
  保持 `go mod tidy -diff` 干净。
- 如果 `proxy.golang.org` 无法访问，设置 `GOPROXY`（Docker 构建会从 `.env` 读取）。不要
  vendor 模块，也不要为了绕过网络限制而编辑 `go.sum`。
- 不要移除 `github.com/Autumn-27/norma` 的 `replace`；它指向维护中的 fork。
- 平台代码使用 `//go:build linux`、`unix`、`!linux`、`!unix`。保持非 Linux 桩代码可编译：
  CI 交叉编译 `darwin/arm64`、`darwin/amd64` 与 `windows/amd64`。
- `embedui` 是内嵌 UI 唯一的构建标签；`race` 只出现在 hookvm 测试中。
- PostgreSQL 测试使用 `db.SkipPGUnavailable(t, err)` 与 `db.SkipNoPG(t)`。回环监听器使用
  `internal/testnet.WaitListening`。
- 用 `t.Setenv` 修改环境变量，用 `testing/synctest` 处理虚拟时间；让真实网络 I/O 远离合成
  时钟。
- 测试与代码同目录，命名为 `foo_test.go`。测试绝不触碰第三方系统；使用回环 fixture。

### 网络

- TypeScript 为 `strict`；`@/*` 映射到 `src/*`。
- Biome 强制 2 空格缩进、LF、双引号、分号、120 列、排序的 class、无浮动 promise、无导入
  循环。
- `web/src/components/ui` 由 shadcn 生成，并被 Biome 排除。不要手工编辑它。
- 所有用户可见文本都通过 `t()`。英文源字符串就是翻译键；绝不在组件中硬编码英文。
- 每个新键必须存在于 `web/src/i18n/locales/` 下的每个文件中。保持 `{placeholders}`、
  HTML 标签与命令示例完整。运行 `npm run test:i18n`。
- 新 locale 是 `locales/<code>.json`，并在 `web/src/i18n/index.ts` 的 `Locale`、`LOCALES`、
  `DICTIONARIES` 与 `INTL_LOCALES` 中注册。
- 路由位于 `web/src/app/(main)` 下；认证路由位于 `(auth)` 下。客户端状态使用 `src/**/_state`
  下的 Zustand store；服务器状态使用 TanStack Query。
- Web 测试使用 `node --test`。添加 `test:*` 脚本与对应的 CI 步骤。

### SQL 与迁移

- `db/schema.sql` 是幂等基础，每次启动都会运行。
- 新 DDL 放在 `db/migrations/NNNN_slug.sql` 中；已有表的新列还要同时写进 `db/schema.sql`
  （见「添加数据库列或表」）。`db.Open` 按版本顺序应用待处理迁移一次，
  并把文件名与 SHA-256 记录到 `schema_migrations`。
- 已发布的迁移绝不编辑或删除。没有 down 迁移；较旧的二进制会拒绝包含它未随附的迁移的
  数据库。向前修复。
- 在线索引脚本放在 `scripts/sql/` 中，并附带对应的回滚文件。CI 会在由 `schema.sql` 加全部
  迁移构建的 schema 上应用并回滚它们。
- 封存列使用 `db/secrets.go` 中的辅助函数。绝不以明文存储密钥，也绝不把密文当作值记录
  到日志。

### 壳牌

- `#!/usr/bin/env bash` 加 `set -euo pipefail`；CI 运行 `shellcheck -S warning`。
- `start.sh` 是 Docker ENTRYPOINT，在 dash 下运行：只用 POSIX `sh`，不要 bashism。
- `.sh` 文件为 LF，`.bat` 文件为 CRLF（`.gitattributes`）。
- 安装、更新与密钥轮换脚本在配置缺失或不明确时失败即拒绝。

### 蟒蛇

- `scripts/*.py` 使用标准库 `unittest` 运行器。
- `jepa_service` 使用 `uv`。保持 `pyproject.toml`、`uv.lock` 与 `requirements.lock` 一致；
  CI 检查 `uv lock --check` 并对比导出的 requirements。

### 文档与变更日志

- 更新被该变更作废的文档。当已有文档覆盖该主题时，不要新增文档。
- 对用户可见的变更在 `CHANGELOG.md` 的 `## [Unreleased]` 下按现有风格添加条目
  （`### Added`、`### Security`、`### Changed`、`### Fixed`），并带上 issue 编号。
- 发布说明由 `scripts/extract-changelog-section.sh` 从该节提取。
- `CHANGELOG.md` 约 320 KB。只编辑 `## [Unreleased]` 节；不要整读该文件。

### 处理大文件

先 grep 符号或表名，而不是整读这些文件：

- `CHANGELOG.md`（约 320 KB）——只编辑 Unreleased 节。
- `db/schema.sql`（约 105 KB）——搜索表或列。
- `db/exploration.go`（约 110 KB）、`db/assets.go`（约 48 KB）、`server/server.go`
  （约 220 KB）——搜索函数或路由。

## 常见陷阱

- **没有 `ARTEX_PG_DSN` 时数据库测试会静默跳过。** 绿色的 `go test ./...` 不代表数据库路径
  被覆盖；要验证迁移或 store，必须设置 DSN。
- **`go test ./...` 默认并行跑包。** 各包共享一个 PostgreSQL 服务，数据库测试必须加 `-p 1`。
- **`traffic/hookvm` 不能带 `-race`。** 它的内存预算测试会把 race 检测器自身的分配算进去。
- **仅 root 可运行的测试在本地跳过。** 权限迁移、隔离自检等在 CI 里用 `sudo` 运行，本地看不到
  失败。
- **Windows 上通常没有 `python3`。** 用 `python` 或 `py -3`；shell 脚本在 Git Bash 里运行。
- **`proxy.golang.org` 可能不可达。** 设置 `GOPROXY`，不要 vendor 模块或改 `go.sum`。
- **首次运行 Web 检查前需要 `cd web && npm ci`。** `npx tsc` 与 `npx biome` 依赖
  `node_modules`。
- **Biome 要求 LF 行尾。** CRLF 检出会让 `biome ci` 失败；`.gitattributes` 已把 `.sh` 声明为 LF。
- **不带 `-tags embedui` 的二进制不提供 UI。** 这是 `go run ./cmd/artex` 的正常开发模式，
  不是缺陷。
- **Docker 全栈必须先构建 build-only 镜像。** 否则第一个任务会因缺少 `artex-worker` 或
  `artex-egress-proxy` 失败（#900）。
- **迁移有校验和。** 修改已发布的 `db/migrations/*.sql` 会让启动失败；只能新增迁移。
- **`ARTEX_RUNNER_TOKEN` 含 `$(` 或 `${` 时拒绝启动。** Compose 不会展开 `.env` 里的命令。

## 变更的安全规则

触碰安全相关代码前，检查：

- **路由与认证。** 它是否改变了谁能调用什么，或无会话时路由返回什么？保持 `Server.handle`
  加 `perm.Perm`。公开路由是一份明确、经评审的列表。
- **范围与网络。** 它是否改变了范围评估、目标 pin、DNS pin、重定向检查、出口允许列表或
  never-CIDR 列表？保持 fail-closed 语义，并为被拒绝的情况添加测试，包括编码与包装形式。
- **审批与 argv。** 它是否改变了审批规则、argv 解析或 allow/deny/ask 优先级？包装器、管道、
  重定向或替换不得继承允许。
- **密钥与日志。** 它是否改变了封存、密钥加载、脱敏或日志？无明文、无把密文当明文、日志
  中无密钥材料。
- **出站 HTTP。** 是否添加了客户端？使用 pinned dialer 与 SSRF 防护；绝不直接拨号用户提供的
  主机。
- **提供商。** 保持提供商支持通用：任何 OpenAI 或 Anthropic 兼容端点都通过模型 profile
  工作。不要厂商 logo、促销代码、内置端点或厂商专用环境变量。
- **依赖。** 检查 `govulncheck`、许可证，以及标准库是否足够。

另外：

- 绝不对第三方系统测试。使用回环 fixture。
- 绝不提交 `.env`、`keys/`、`jwt.key`、`secret.key`、`server/webui/dist/`、`web/out/` 或
  捕获的流量。
- 按 [SECURITY.md](SECURITY.md) 私下报告漏洞。不要开公开 issue，也不要在 PR 中放概念验证。
- `ARTEX_UNTRUSTED_BOUNDARY=0` 与 `ARTEX_SANDBOX=off` 是仅限开发的逃生口。绝不要默认开启、
  推荐它们，或把它们写进示例。

## Git、提交与拉取请求

- 使用带 scope 的 Conventional Commits：`feat(web): ...`、`fix(agent): ...`、
  `feat(traffic,coverage): ...`、`fix(scripts): ...`、`docs(agent): ...`、
  `chore(release): ...`。祈使语气、小写、无结尾句号；正文解释为什么。

  ```text
  fix(agent): bound the seed intent budget

  Seed intents fell back to 180s when nothing was configured, so a slow
  local model could not finish one streamed completion (#1497).
  ```

- 保持提交聚焦。不要把重构与行为变更混在一起。
- 除非用户明确要求，不要自动提交、推送或开 PR；先展示改动与验证结果。
- 不要 force push、不要改写 `main` 历史、不要直接推送他人分支。
- 从 `main` 分支，并保持 diff 可评审。
- 填写 [.github/pull_request_template.md](.github/pull_request_template.md)：**What**、**Why**、
  **Reviewability**、**Tests**、**Behavior change**。没有描述的 PR 视为请求修改。
- 每个 PR 一个连贯变更。拆分独立部分，并说明每部分依赖什么。
- 每位贡献者最多 7 个开放 PR。重叠工作先到先得。
- 在 **Tests** 中给出确切命令及其结果，并说明跳过了哪些测试、为什么。
- 大型机械变更（locale、生成代码、fixture）需要说明验证方法，例如一致性检查、schema 检查
  或测试。
- 绝不提交密钥或敏感任务数据；发布前清理日志与截图。

## 常见任务手册

### 添加或修改 API 端点

1. 在 `apiRoutes`（`server/server.go`）中用
   `s.handle(mux, "METHOD /api/...", perm.Authenticated, s.handler)` 注册。
2. 在处理器中校验输入、调用 store 或 manager，并用 `writeJSON` / `writeErr` 应答。绝不返回
   封存值。
3. 在 `server/*_test.go` 中添加测试；使用带测试 mux 的 `handlerFor`，让同一条中间件链运行。
4. 如果 UI 消费该端点，更新 Web 客户端与每个 locale。

### 添加数据库列或表

1. 编写 `db/migrations/00NN_slug.sql`，适当时保持幂等。新表、索引等只放迁移；**已有表的新列**
   还要同时写进 `db/schema.sql`（紧跟该表的 `ALTER TABLE … ADD COLUMN IF NOT EXISTS` 一段，注释
   注明迁移号），外键指向的新表也一并写进去。原因：升级夹具测试（如
   `TestDreamerMigrationUpgradeReplayAndReopen`）会用当前代码在只应用了旧迁移的库上读写，列不在
   基础 schema 里就会失败；上游也是这样做的（如 `conversations.turbo`）。
2. 添加 store 方法与使用 `db.SkipPGUnavailable` 的 PostgreSQL 测试。
3. 绝不编辑已有迁移。

### 添加代理工具

1. 在 `agent/tools*.go` 中实现处理器并带输入 schema。
2. 在 `agent/toolcatalog.go`（`BuiltinToolSeeds`）中播种，使其出现在数据库目录中。数据库
   只能覆盖描述与默认值。
3. 绑定到正确的代理（worker、planner、mainagent）并添加测试。
4. 如果它执行命令或抓取 URL，必须经过 guard、审批与目标门禁路径。

### 添加 Web 页面或组件

1. 把路由放在 `web/src/app/(main)/...` 下，共享部分放在 `web/src/components` 下。
2. 所有文本使用 `t()`，并把键添加到每个 locale 文件。
3. 运行 `npx biome check --write`、`npx tsc --noEmit` 与相关的 `npm run test:*`。
4. 如果添加测试，添加 `test:*` 脚本与 CI 步骤。

### 添加技能

1. 创建 `skills/<name>/SKILL.md`，带 `name` 与 `description` frontmatter。
2. 明确说明边界：该技能可以做什么、不可以做什么。
3. 技能绝不扩大范围、批准规则或绕过目标门禁。

### 添加通知提供商

1. 在 `notify/` 中实现，带掩码与 SSRF 防护。
2. 添加配置与 UI、一个回环服务器测试，以及操作者文档。

### 添加沙箱或出口规则

1. 保持 deny-before-allow 顺序与 fail-closed 行为。
2. 为被拒绝的情况添加测试，包括包装、编码与 IPv6 形式。
3. 当规则对操作者可见时，更新 [docs/SANDBOX.md](docs/SANDBOX.md) 或
   [SECURITY.md](SECURITY.md)。

### 添加顶层目录

问题分类机器人（triage bot）的仓库摘要必须暴露每个顶层目录。添加后运行
`bash scripts/test-bot-context.sh`，并保持 `.github/scripts/bot.sh` 同步。

## 下一步看哪里

| 文档 | 用途 |
| --- | --- |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 包地图、执行流程、信任边界、ADR |
| [docs/OPS.md](docs/OPS.md) | 启动、配置优先级、备份、密钥轮换、诊断 |
| [docs/SANDBOX.md](docs/SANDBOX.md) | 容器沙箱、runner、worker 与出口代理 |
| [docs/LANDLOCK.md](docs/LANDLOCK.md) | worker 的 Linux 文件系统策略 |
| [docs/vulnerability-traffic-evidence.md](docs/vulnerability-traffic-evidence.md) | 发现如何保留其证据（回执） |
| [docs/traffic-rewrite-rules.md](docs/traffic-rewrite-rules.md) | 重写引擎 |
| [docs/code-sources.md](docs/code-sources.md) | 代码源：任务审计的 Git 仓库与上传的压缩包 |
| [docs/projects.md](docs/projects.md) | 项目：被测系统及其资源（仓库、部署与生产地址） |
| [docs/jepa.md](docs/jepa.md) | 世界模型边车 |
| [docs/MCP_SERVER.md](docs/MCP_SERVER.md)、[docs/MCP-CONTAINERS.md](docs/MCP-CONTAINERS.md) | MCP 集成 |
| [docs/go-test-isolation.md](docs/go-test-isolation.md) | 重复传输与冷却测试 |
| [RSI.md](RSI.md) | 自我改进契约与不可变表面 |
| [SECURITY.md](SECURITY.md) | 报告、范围、信任边界 |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 贡献流程与 PR 限制 |
| [INSTALL.md](INSTALL.md) | 安装与首次登录 |

关键入口：`cmd/artex/main.go`、`server/server.go`（`apiRoutes`、`handlerFor`）、
`server/engine.go`、`server/manager.go`、`agent/planner.go`、`agent/worker.go`、
`agent/tools.go`、`agent/toolcatalog.go`、`db/db.go`、`traffic/`、`intercept/`、`guard/`、
`sandbox/`。

## 维护本文件

- 当命令、目录结构、约定或安全规则变化时，同步更新本文件；它是所有编码代理的单一入口。
- 子系统特有的说明放在子目录的 `AGENTS.md`（例如 `web/AGENTS.md`），只写该目录独有的内容，
  不重复根文件，也不与根文件冲突。
- 只写代理无法从代码和现有文档推断的信息；避免营销措辞，也不要整段复制 README 或
  CONTRIBUTING。
- 用链接指向详细文档，用表格和列表保持可扫描；优先保证命令准确，而不是篇幅完整。

## 完成的定义

- [ ] 代码遵循上述约定；`gofmt` 与 Biome 通过。
- [ ] 测试覆盖新行为及其边界情况；PostgreSQL 测试在没有 DSN 时干净跳过。
- [ ] 目标测试通过，且 `scripts/verify.sh`（或 `--go-only` / `--web-only`）通过。
- [ ] 安全边界未改变或被加强，且被拒绝的情况有测试。
- [ ] 对用户可见的变更已更新文档与 `CHANGELOG.md`。
- [ ] 无密钥、无构建产物、无关变更。
- [ ] PR 描述说明了测试了什么、跳过了什么。