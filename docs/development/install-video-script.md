# 安装视频脚本

受众：已经装好 Docker、但从未见过 ARTEX 的首次自托管用户。
时长：75 到 90 秒。格式：16:9、1080p、终端与浏览器画面、字幕，可选平静的
配音。命令必须与 [INSTALL.md](../../INSTALL.md) 一致；若指南变更，请在同一个 pull request 中更新本脚本。

## 录制前

- 使用干净的终端、深色主题、字号 16 或更大，以及中性的提示符，例如
  `~/artex-demo`。
- 使用占位密码 `change-me-please`。绝不展示真实的 setup token、API key、cookie
  或目标数据。必要时在后期把 token 替换为 `SETUP-TOKEN`。
- 预先拉取基础镜像，以免构建过程占据视频主体。
- 光标移动要有目的。剪掉空白等待；不要加速观众必须阅读的文字。

## 分镜表

| 时间 | 画面 | 屏幕文字 | 配音 |
| --- | --- | --- | --- |
| 0:00 至 0:08 | ARTEX logo 与控制台截图 | 三条命令安装 ARTEX | ARTEX 是自托管的，用 Docker Compose 安装。 |
| 0:08 至 0:20 | 环境要求卡片 | Docker Desktop 或 Docker Engine、Compose v2、buildx。安装时 LLM key 可选。 | 你需要带 Compose v2 和 buildx 的 Docker。PostgreSQL 随整套服务一起提供。 |
| 0:20 至 0:38 | 终端：clone、进入目录、复制 env | `git clone`、`cd ARTEX`、`cp .env.example .env` | 克隆仓库并创建你的环境文件。 |
| 0:38 至 0:48 | 编辑器打开 `.env`，光标停在 `POSTGRES_PASSWORD` | 设置 `POSTGRES_PASSWORD` 与 `ARTEX_RUNNER_TOKEN` | 设置数据库密码和 runner token。可以在这里或稍后在界面中添加 LLM key。 |
| 0:48 至 1:05 | 终端：compose build、compose up、compose ps | `docker compose build artex artex-runner`、`docker compose --profile build-only build artex-worker artex-egress-proxy`、`docker compose up -d`、`docker compose ps` | 构建镜像——第二条命令构建 runner 按任务启动的沙箱镜像。会起来三个容器：ARTEX、它的 runner 和 PostgreSQL。 |
| 1:05 至 1:20 | 终端：日志 grep，然后浏览器打开 localhost:8787 | `docker compose logs artex \| grep "Setup token"` | 日志会打印一次性 setup token。打开 localhost 的 8787 端口并粘贴它。 |
| 1:20 至 1:28 | 浏览器设置页、假 token、密码表单 | 一次性设置，然后设置控制台密码 | 设置控制台密码，就进去了。 |
| 1:28 至 1:38 | 三张排障卡片 | 打不开：检查 `docker compose port artex 8787`。Docker Desktop：叠加 desktop overlay。版本显示 `dev`：运行 `./update.sh`。 | 如果 localhost 无响应，检查端口映射。在 Docker Desktop 上使用 overlay 文件。 |
| 1:38 至 1:45 | 结束卡片 | INSTALL.md、Discord | 完整指南与排障在 INSTALL.md 中。有问题请到 Discord。 |

## 需要录制的命令

```bash
git clone https://github.com/martinxiao2025/ARTEX.git
cd ARTEX
cp .env.example .env
# 编辑 .env：POSTGRES_PASSWORD=change-me-please，ARTEX_RUNNER_TOKEN=$(openssl rand -hex 32)
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose ps
docker compose logs artex | grep "Setup token"
# 打开 http://localhost:8787
```

排障卡片用的 Docker Desktop 替代命令（在上面构建之后；overlay 只是把绑定挂载换成命名卷）：

```bash
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
```

## 字幕风格

- 命令用等宽字体，一行一条，不在参数中间换行。
- 说“localhost 的 8787 端口”，而不是逐字符读 URL。
- 对 token 使用“一次性 setup token”，不要用“密码”。
- 不用梗图字幕或夸张炒作。语气是一段简短、准确的安装演示。

## 不要展示的内容

- 真实的 setup token、数据库密码、API key 或 JWT。
- 真实的目标名称或捕获的流量。
- 包含你不愿公开的用户名的终端历史或 shell 提示符。