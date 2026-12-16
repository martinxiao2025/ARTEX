# 安装ARTEX

ARTEX 是自托管的。支持的设置是 Docker Compose，它启动 ARTEX 和 PostgreSQL
在一起。您需要 LLM API 密钥进行探索，但控制台启动时没有密钥，您可以
稍后将其添加到 UI 中。

|路径|需求|当 | 时使用它
| --- | --- | --- |
|一键脚本| Docker 与 Compose v2 或 Go 1.26 和 Node 22 |您希望脚本选择 Docker 或本地构建 |
| Docker 组合 | Docker Engine 24+ 或 Docker Desktop、Compose v2、buildx |您想要查看并控制每一步 |
|预构建的二进制文件或源代码构建 | Go 1.26，节点 22，现有的 PostgreSQL，Linux 以 root 身份启动 |您无法运行 Docker 或想要单个二进制文件 |

## 要求

- 带有 Compose v2 插件和 buildx 插件的 Docker 引擎。 Docker Desktop 包括两者。
  当 buildx 丢失时，签出构建会在 `failed to parse platform` 处停止。
- 当 Rootless Podman 的 API 套接字可作为 Unix 套接字访问时，它可用于容器引擎。
  运行程序始终在其容器内拨打 `/var/run/docker.sock`，并且 Compose 挂载主机
  从 `ARTEX_DOCKER_SOCK` 一侧； `install.sh` 和 `update.sh` 解析无根 Podman 套接字
  (`podman info`)，验证它，并将其写入`.env`。自行为任何其他设置 `ARTEX_DOCKER_SOCK`
  发动机路径。 rootless Podman 下的任务网络、cgroup 限制和端口发布均不适用
  尚未验证（#742），因此脚本仍然发出警告而不是声称完全支持。
- PostgreSQL 16 由 Compose 文件启动。本地二进制文件或独立容器需要
  现有数据库。
- 用于探索的 Anthropic 或 OpenAI 兼容 API 密钥。可以在 `.env` 或更高版本中设置
  **系统，LLM**。
- 主机上的端口 8787（控制台）和 8788（录制代理）空闲。

## 选项 1：一键脚本，推荐

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
./install.sh
```

选择 **1) 全 Docker**。该脚本创建 `.env`，启动堆栈并打印 URL。它可以
还在受支持的 Linux 发行版上安装 Docker。

打开<http://localhost:8787>。第一次访问时，`/setup` 要求打印一次性设置令牌
启动时：

```bash
docker compose logs artex | grep "Setup token"
```

## 选项 2：Docker Compose 手册

```bash
git clone https://github.com/BaaRai/ARTEX.git
cd ARTEX
cp .env.example .env            # set POSTGRES_PASSWORD, optionally an LLM key
# set ARTEX_RUNNER_TOKEN too: Compose refuses to start while it is empty
# (openssl rand -hex 32)
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose logs artex | grep "Setup token"
```

两个构建命令都是必需的： `artex-worker` 和 `artex-egress-proxy` 仅用于构建
运行程序为每个任务实例化服务，普通的 `docker compose up -d --build` 会跳过它们
（第一个任务失败并显示 `No such image: artex-egress-proxy:local`、#900）。

打开 <http://localhost:8787>，粘贴设置令牌，然后选择控制台密码。

检查堆栈：

```bash
docker compose ps
docker compose port artex 8787
curl -sS http://127.0.0.1:8787/api/health
```

`/api/health` 在没有会话的情况下回答 `{"ok":true}`。 `docker compose port` 应该显示
`127.0.0.1:8787`.

### Windows 和 macOS 上的 Docker 桌面

Docker Desktop 以一种无法通过代理隔离自检的方式提供主机绑定挂载服务，因此
`artex` 容器可以使用 `self-test failed` 循环重新启动。对命名卷文件进行分层：

```bash
# From this checkout — the build-only sandbox images need an explicit build (#900):
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
```

对后面的命令使用相同的 `-f` 对（`logs`、`up -d artex`、`down`）。 WSL2 内的 Docker 引擎
`/mnt/c` 下的存储库有同样的问题：使用覆盖层或将结帐移至
WSL2 本机文件系统。请参阅 README 部分
[Windows 和 macOS 上的 Docker 桌面](README.md#windows-和-macos-上的-docker-桌面) 用于
迁移现有的 `keys` 和 `data` 目录。

### 从另一台机器访问

控制台默认绑定`127.0.0.1`。当 ARTEX 在 WSL 中运行时，要从 Windows 访问它，请从
远程服务器或来自另一台主机，要么保留环回绑定并使用隧道：

```bash
ssh -L 8787:127.0.0.1:8787 user@server
```

然后在你的机器上打开<http://localhost:8787>，或者故意暴露它：

```bash
# .env
ARTEX_BIND_ADDR=0.0.0.0
```

```bash
docker compose up -d artex
```

仅将其暴露在防火墙或反向代理后面。设置令牌保护首次运行声明，
之后不是控制台。

## 其他安装路径

- 预构建的二进制文件和发布存档：请参阅[安装](README.md#安装) 选项 3 和 5。
- 从源代码构建二进制文件：请参阅同一部分中的选项 4。
- 预构建的 GHCR 镜像：`0.7.1` 及更高版本以匿名方式发布和拉取；看到
  [从预构建的图像中构建堆栈](README.md#从预构建的镜像中构建堆栈)。

## 故障排除

### `http://localhost:8787` 没有回答

1. `docker compose ps` 必须将 `postgres` 和 `artex` 显示为正在运行，而不是重新启动。
2. `docker compose port artex 8787` 必须显示映射。如果它什么也没打印，那么你开始就错了
   撰写文件或覆盖删除了端口。
3. Docker 主机上的 `curl -sS http://127.0.0.1:8787/api/health`。如果返回`{"ok":true}`、ARTEX
   已启动，问题出在网络或浏览器上。
4. 读取启动日志：`docker compose logs --tail=120 artex`。不要共享设置令牌。
5. 如果浏览器不在Docker主机上，请参见[从其他机器访问](#从另一台机器访问)。

### `artex`容器循环重启

在日志中查找 `self-test failed` 或 `crash`。在 Docker 桌面上，或内置 Docker 引擎
WSL2 在 `/mnt/c` 上，使用 [桌面覆盖](#windows-和-macos-上的-docker-桌面)。在本机 Linux 上，
检查 `./data`、`./keys` 和 `./skills` 是否位于强制执行 POSIX 所有权的文件系统上，而不是
Windows 或 9p 安装。

### SELinux 拒绝访问 `./data`、`./keys` 或 `./skills`

在具有 SELinux 强制功能的 Fedora、RHEL、Rocky 或 Alma 上，绑定挂载需要标签。分层选择加入
覆盖，它应用私有 `:Z` 标签，因此只有 ARTEX 容器可以读取密钥：

```bash
docker compose -f docker-compose.yml -f docker-compose.selinux.yml up -d
```

不要将 `:z` 添加到基本文件：共享标签允许主机上的其他容器读取
加密密钥。

### `docker buildx version` 失败

安装 buildx 插件：

- Debian/Ubuntu: `sudo apt-get install docker-buildx-plugin`
- 软呢帽：`sudo dnf install docker-buildx-plugin`
- 带有 Colima 的 macOS：`brew install docker-buildx`

### 本地构建以 `agent isolation self-test failed` 停止

在 Docker 外部启动的二进制文件（`./install.sh` 选项 2、`./start.sh`、`./artex`）运行代理
作为非特权执行程序（uid 10001）的进程，并且当隔离时启动失败关闭
无法检查：

- `the server is not root` 或 `the privilege drop is off`：例如，以 root 身份启动 ARTEX
  `sudo ./start.sh`.
- `the probe did not run through the Bash shim: exit status 126 ... Permission denied`：关键
  目录是 `artex` 二进制文件的目录，服务器将其设为 0700，因此执行器
  无法运行二进制文件。从此结帐默认构建到二进制文件旁边的 `keys/`。与一个
  较旧的版本，在移动任何现有的 `jwt.key` 和之后，以 `ARTEX_JWT_KEY_DIR="$PWD/keys"` 启动它
  `secret.key` 到 `keys/` （没有 `secret.key` 存储的秘密无法解密），并且
  `chmod 755` 二进制文件的目录一次。

### `fork/exec /usr/bin/bash: no such file or directory`

代理 Bash 工具在运行命令之前启动 `bash`，因此您的命令从未运行。这是一个
主机或映像问题，而不是命令错误。容器内或主机上：

```bash
ls -l /usr/bin/bash /bin/bash /bin/sh
file /usr/bin/bash
ldd /usr/bin/bash
```

如果缺少 bash，则安装它（Debian/Ubuntu 上为 `apt-get install -y bash`，Alpine 上为 `apk add bash`）。
如果仅存在 `/bin/bash`，则创建以 `ln -s /bin/bash /usr/bin/bash` 作为根的预期路径，或者
使用官方 Docker 镜像，其中包含 bash。修复后重新启动 ARTEX。

### 右上角写着`dev`

`dev` 表示构建没有版本标记，而不是不同的分支。通过构建结账
当前主邮票 `ARTEX_VERSION` 上的 `install.sh` 或 `update.sh` 来自 `git describe` 和
`ARTEX_REVISION` 来自 `git rev-parse HEAD`。要识别较旧的本地构建，请运行 `git describe
--tags --always --dirty` or `git rev-parse HEAD` 在其构建的结帐中。如果结帐是
消失后，映像 ID 和构建日期是唯一剩下的标识符。

### 端口 8787 或 8788 已分配

使用端口 (`ss -ltnp | grep 8787`) 停止进程或更改映射的主机端
`docker-compose.yml`。集装箱侧保持8787。

### 我丢失了设置令牌

该令牌在启动时打印。从当前容器日志中再次读取：

```bash
docker compose logs artex | grep -i "setup token"
```

如果首次运行设置已完成，请改用控制台密码。重新启动堆栈
不重置现有密码。

### GHCR镜像无法拉取

`ghcr.io/baarai/artex:0.7.1` 无需 GHCR 凭据即可拉取。 `denied` 错误意味着该标签是
拼写错误或早于第一次发布：将 `ARTEX_IMAGE_TAG` 设置为已发布的标签（`0.7.1` 或
`latest`)，或使用[选项 2](#选项-2docker-compose-手册) 中的签出版本。

## 更新和备份

使用 `./update.sh` 更新签出版本，或者在 `git pull` 重建映像后使用这两个版本
来自 [选项 2](#选项-2docker-compose-手册) 的 `docker compose … build` 命令（
`--profile build-only` 也重建每个任务的沙箱映像）并运行 `docker compose up -d`。
备份 PostgreSQL、`./data` 和 `./keys`：请参阅[备份](README.md#备份)。一个数据库
没有 `keys/secret.key` 的转储无法恢复加密的机密。

## 寻求帮助

提出与您的操作系统、Docker 设置、安装方法、`docker compose ps` 相关的安装问题，
确切的错误和最后 120 行日志。删除设置令牌、密码、API 密钥和目标
数据第一。问题表单要求提供这些字段。
