# 安装视频脚本

受众：第一次使用 Docker 但从未见过 ARTEX 的自我托管者。
长度：75 至 90 秒。格式：16:9、1080p、终端和浏览器、字幕、可选平静
画外音。命令必须匹配 [INSTALL.md](../INSTALL.md)；如果指南发生变化，请更新此指南
同一拉取请求中的脚本。

## 录音前

- 使用干净的终端、深色主题、字体大小 16 或更大以及中性提示，例如
  `~/artex-demo`.
- 使用占位符密码 `change-me-please`。永远不会显示真正的设置令牌、API 密钥、cookie
  或目标数据。如果需要，请将帖子中的令牌替换为 `SETUP-TOKEN`。
- 预拉基础图像，以便构建不会主导视频。
- 保持光标移动谨慎。减少死区时间；不要加快观众必须阅读的文本速度。

## 拍摄清单

|时间 |视觉 |屏幕上的文字 |画外音 |
| --- | --- | --- | --- |
| 0:00 至 0:08 | ARTEX 徽标和控制台屏幕截图 |用三个命令安装 ARTEX | ARTEX 是自托管的，并随 Docker Compose 一起安装。 |
| 0:08 至 0:20 |需求卡| Docker Desktop 或 Docker Engine、Compose v2、buildx。 LLM 密钥在安装时是可选的。 |您需要带有 Compose v2 和 buildx 的 Docker。 PostgreSQL 附带了堆栈。 |
| 0:20 至 0:38 |终端：克隆，输入，复制 env | `git clone`、`cd ARTEX`、`cp .env.example .env` |克隆存储库并创建您的环境文件。 |
| 0:38 至 0:48 |编辑器在 `.env` 上打开，光标位于 `POSTGRES_PASSWORD` |设置 `POSTGRES_PASSWORD` 和 `ARTEX_RUNNER_TOKEN` |设置数据库密码和运行者令牌。在此处或稍后在 UI 中添加 LLM 键。 |
| 0:48 至 1:05 |终端：撰写构建、撰写、撰写 ps | `docker compose build artex artex-runner`、`docker compose --profile build-only build artex-worker artex-egress-proxy`、`docker compose up -d`、`docker compose ps` |构建堆栈图像 - 第二个命令构建运行程序为每个任务启动的沙箱图像。出现了三个容器：ARTEX、它的运行程序和 PostgreSQL。 |
| 1:05 至 1:20 |终端：登录 grep，然后浏览器访问 localhost:8787 | `docker compose logs artex \| grep "Setup token"` |日志打印一次性设置令牌。打开本地主机端口 8787 并粘贴它。 |
| 1:20 至 1:28 |浏览器设置屏幕、假令牌、密码表单 |一次性设置，然后选择您的控制台密码 |选择控制台密码，您就可以进入。
| 1:28 至 1:38 |三张故障排除卡 |无法打开：检查`docker compose port artex 8787`。 Docker Desktop：添加桌面覆盖。版本显示 `dev`：运行 `./update.sh`。 |如果 localhost 没有应答，请检查端口映射。在 Docker Desktop 上使用覆盖文件。 |
| 1:38 至 1:45 |端卡| INSTALL.md，不和谐 |完整的指南和故障排除位于 INSTALL.md 中。问题请前往 Discord。 |

## 记录命令

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
cp .env.example .env
# edit .env: POSTGRES_PASSWORD=change-me-please, and after ARTEX_RUNNER_TOKEN= paste what
# `openssl rand -hex 32` prints in a shell (Compose runs no command it finds in .env)
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose ps
docker compose logs artex | grep "Setup token"
# open http://localhost:8787
```

故障排除卡的 Docker Desktop 替代方案（在上述构建之后；仅覆盖
将绑定挂载交换为命名卷）：

```bash
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
```

## 字幕样式

- 等宽字体的命令，每行一个，不在标志中间换行。
- 说“localhost port 8787”，而不是逐个字符读取 URL。
- 使用“一次性设置令牌”而不是“密码”作为令牌。
- 没有模因字幕或炒作。音调是简短、准确的设置演示。

## 不应该展示什么

- 真实的设置令牌、运行者令牌、数据库密码、API 密钥或 JWT。
- 真实的目标名称或捕获的流量。
- 包含您不希望发布的用户名的终端历史记录或 shell 提示符。
