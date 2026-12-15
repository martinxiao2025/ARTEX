# 参与贡献

给编码智能体的事实速查（目录地图、常用命令、编码约定与红线）在 [AGENTS.md](AGENTS.md)；
全部文档的分类索引在 [docs/README.md](docs/README.md)。

## 第一次贡献

- **提供反馈。** 先在[已有 issue](https://github.com/martinxiao2025/ARTEX/issues) 中查找相同问题或提案，并在其中补充新细节。对于新想法，请说明你想做什么，以及什么能让它更容易实现。
- **报告问题。** 附上简短的复现步骤和相关环境。界面问题可以附脱敏截图和浏览器版本。发布前请删除凭据、私有 URL 和敏感任务数据。
- **报告安全问题。** 请不要为漏洞开公开 issue；按 [SECURITY.md](SECURITY.md) 私下报告。
- **提交小改动。** 文档纠错或聚焦的界面改进是很好的起点。先查看[已有 pull request](https://github.com/martinxiao2025/ARTEX/pulls) 是否有重叠工作，并在 PR 中引用相关 issue，方便读者找到讨论。

## Pull Request

- **每位贡献者最多 7 个未关闭的 pull request。** 仓库通过 GitHub 的 PR 创建上限强制执行，草稿也计入：达到上限时，请先关闭或合并一个再开新的。审查是人工的、一次一个改动，大批量会让队列难以管理，也会拖慢所有人，包括你自己。若还有更多改动排队，请开一个 issue 列出它们，等当前这些审完。
- **每个 PR 只做一处聚焦的改动。** 若改动包含彼此独立的部分，请拆成少量几个 PR，并在每个描述中说明其他部分依赖什么。
- **让每个 PR 可审查。** 拆分彼此独立的部分，并在每个描述中说明其他部分依赖什么。目标是每个 PR 一处连贯的改动，而不是某个随意设定的行数。大型机械性改动（本地化文件、文档、生成代码、测试夹具）若有键位一致性检查、schema 检查或测试来验证，是可以的；请说明你如何验证。若 PR 大到无法可靠审查或审计，会被打上 `feature` 标签搁置，并请你按子系统拆分。审查的单位是 PR，而不是特性的单位。
- **安全、并发和数据库改动保持精简。** 它们会被逐行审查，合并前还有一轮自动审计；请尽早拆分，把高风险部分隔离开。
- **每个 PR 都会得到首次答复。** 被搁置的 PR 会保持开启；请处理拆分要求后再次请求审查。重复或被取代的 PR 会关闭，并注明原因和取代它的 PR 编号。
- **重叠工作先到先得。** 当两个或更多 PR 针对同一 issue 或同一修复时，最早的那个先获得机会。请在该 PR 上给出审查结论，并给作者时间处理。只有当较早的 PR 被放弃或无法修复时，才合并后到的重复 PR，或由维护者一侧提交替代实现。替代时请在关闭评论中说明，并致谢原作者。
- **描述改动。** 说明问题、行为变化以及你测试了什么。没有描述的 pull request 等同于变更请求。
- **供应商支持保持通用。** 任何 OpenAI 或 Anthropic 兼容端点都可以通过模型配置档接入；供应商便利性应以中立预设（名称和 base URL）或文档配方形式加入，不带厂商 logo、推广码、内置厂商端点或厂商专用环境变量。新增线格式（wire format）需要 schema 迁移、配置档保存/加载测试和真实连接测试。

## 搭建开发环境

需要 `go.mod` 指定的 Go 版本、Node 22（`web/` 的依赖与 `Dockerfile` 以它为准）、Python 3，以及 bash——
Windows 上用 Git Bash 运行仓库里的脚本。后端需要 PostgreSQL；在非 Linux-root 的主机上还需要显式的
`ARTEX_ALLOW_UNISOLATED=1`（智能体进程隔离需要 Linux 与 root，见 `internal/runtime/isolation/isolation.go`）。三种运行方式：

| 方式 | 命令 | 适用 |
| --- | --- | --- |
| Docker 开发栈（推荐） | `docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build artex web-dev`，打开 http://localhost:5173 | 任何宿主机系统；后端改动自动重建，带真实的进程隔离与按任务沙箱 |
| 宿主机 | `./dev.sh`，打开 http://localhost:5173 | 迭代后端最快；脚本启动前检查缺失的前提并给出修法 |
| VS Code 开发容器 | 用 VS Code 打开并「在容器中重新打开」（`.devcontainer/`） | 在容器内编辑与调试，工具链固定 |

调试后端：Docker 开发栈里设置 `ARTEX_DEV_DEBUG=1`（`.env` 或环境变量）并重建 `artex` 容器，delve 会监听
`127.0.0.1:2345`，IDE 以远程附加方式连接，宿主机工作区对应容器内的 `/src`。宿主机方式下用 IDE 的 Go
调试器直接启动 `./cmd/artex`，环境变量同上（数据库与 `ARTEX_ALLOW_UNISOLATED=1`）。可安装的工具：

```bash
go install github.com/go-delve/delve/cmd/dlv@v1.27.2   # 与 Dockerfile 的 devtools 阶段一致
go install golang.org/x/tools/cmd/gopls@latest
go install golang.org/x/vuln/cmd/govulncheck@latest     # scripts/verify.sh --security
```

### 已有检出的行尾刷新

`.gitattributes` 把所有文本文件固定为 LF，与本机 `core.autocrlf` 的设置无关。在此之前克隆的 Windows 检出里，
工作区文件仍是 CRLF，`gofmt` 会把每个 `.go` 文件都报成需要格式化。拉取该变更后，在干净的工作区
（`git status` 无改动）执行一次：

```bash
git ls-files -z | xargs -0 rm -f && git checkout -- .
```

它只删除并重写受跟踪的文件；未跟踪与被忽略的文件（`data/`、`.env`、`web/node_modules` 等）不受影响。重新克隆也可以。

## 跑测试

没有数据库时，依赖 PostgreSQL 的测试会自行跳过——`db` 包的约八成、`httpapi` 包的四成多。让它们真正运行，
把 `ARTEX_PG_*` 分量变量指向一个 PostgreSQL；每个测试包会使用自己的数据库（`db.SuffixTestDatabase`）：

```bash
# 在 Linux 里对着 compose 的数据库跑整个套件，任何宿主机系统都可以；参数追加在服务名之后：
docker compose -f docker-compose.yml -f docker-compose.dev.yml --profile test run --rm go-test
docker compose -f docker-compose.yml -f docker-compose.dev.yml --profile test run --rm go-test ./internal/interfaces/httpapi -run TestName -v

# 在宿主机上跑：开发栈的 postgres 同时监听 127.0.0.1:5432
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres
ARTEX_PG_HOST=127.0.0.1 ARTEX_PG_PORT=5432 ARTEX_PG_USER=artex ARTEX_PG_PASSWORD=… ARTEX_PG_DBNAME=artex go test ./...
```

Windows 宿主机上有约二十二个测试会失败：它们断言只在 Linux 上成立的行为（POSIX 路径、权限位、符号链接），
不是代码回归。另有少数对计时敏感的测试偶尔失败，重跑即可。需要干净的通过结果时用上面的 `go-test`。`scripts/verify.sh` 在 Windows 上跳过
`docker socket tests`（需要 AF_UNIX 套接字），没有 `zip` 时跳过 `build packaging tests`，并各给一行提示。

## 检查 Web 应用

使用 Node 22，在仓库根目录运行 `bash scripts/verify.sh --web-only --keep-going`。
它会检查 TypeScript，并运行 `web/package.json` 中的每个 `test:*` 脚本。失败摘要会给出重跑
每个失败检查的命令。去掉 `--keep-going` 会在第一个失败处停止。

加上 `--full` 可包含 Biome 与静态构建；静态构建需使用 POSIX shell。
要复现干净的依赖安装，先运行 `(cd web && npm ci)`。除非 lockfile 更新，验证脚本会复用已有的
`web/node_modules`。

每新增一个 `test:*` 脚本，验证脚本都会自动运行它。运行 `bash scripts/ci/test-verify.sh` 可在不安装依赖的情况下
检查验证脚本自身：步骤是否齐全、失败是否逐项上报、gofmt 报错是否被如实报告。

## 检查 Go 依赖

构建与验证使用 `go.mod` 中的 Go 版本。构建前，`scripts/verify.sh --go-only`
会运行 `go mod tidy -diff` 报告过期的模块文件，并运行 `go mod verify` 检查已下载的模块缓存是否被改动。
若第一项检查显示有差异，请用项目的 Go 版本运行 `go mod tidy`，
并一起审阅 `go.mod` 与 `go.sum` 的改动。

## 更新 Docker 镜像固定版本

Dockerfile 和 `docker-compose.yml` 中的 PostgreSQL 服务使用「可读标签 + 摘要」的形式。
请定期审阅这些固定版本以获取上游安全更新。刷新时运行
`docker buildx imagetools inspect <image>:<tag>` 并使用顶层索引摘要。提出更新前请确认该索引
包含 `linux/amd64` 与 `linux/arm64`。请在 PR 中记录新旧摘要，便于审查者核验。

## Issue

- 一个 issue 只针对一个问题。请附上版本或提交号、你执行了什么以及预期结果。

## 安全

- 请不要为 ARTEX 自身的漏洞开公开 issue。请遵循[私下报告说明](SECURITY.md#reporting-a-vulnerability)。