# 安装 ARTEX

ARTEX 是自托管的。受支持的部署方式是 Docker Compose，它会同时启动 ARTEX 和 PostgreSQL。
探索功能需要 LLM API key，但控制台可以在没有 key 的情况下启动，之后再在界面中添加。

| 方式 | 需要 | 适用场景 |
| --- | --- | --- |
| 一键脚本 | 带 Compose v2 的 Docker，或 Go 1.26 与 Node 22 | 希望由脚本选择 Docker 或本地构建 |
| Docker Compose | Docker Engine 24+ 或 Docker Desktop、Compose v2、buildx | 希望自己看清并控制每一步 |
| 预构建二进制或源码构建 | Go 1.26、Node 22、已有的 PostgreSQL | 无法运行 Docker，或希望使用单二进制 |

## 环境要求

- 带 Compose v2 插件和 buildx 插件的 Docker Engine。Docker Desktop 两者都自带。
  缺少 buildx 时，从检出构建会停在 `failed to parse platform`。
- 只要 API 套接字能以 Unix socket 访问，无 root 的 Podman 也可作为容器引擎。
  runner 始终在其容器内连接 `/var/run/docker.sock`，Compose 从 `ARTEX_DOCKER_SOCK` 挂载宿主机一侧；
  `install.sh` 与 `update.sh` 会解析无 root 的 Podman 套接字（`podman info`）、校验它，并写入 `.env`。
  其他引擎路径请自行设置 `ARTEX_DOCKER_SOCK`。无 root Podman 下的任务网络、cgroup 限制与端口发布
  尚未验证（#742），因此脚本仍会给出警告，而不会宣称完全支持。
- Compose 文件会启动 PostgreSQL 16。本地二进制或独立容器需要已有的数据库。
- 用于探索的 Anthropic 或 OpenAI 兼容 API key。可以在 `.env` 中设置，也可以稍后在
  **System, LLM** 中配置。
- 宿主机上 8787（控制台）和 8788（录制代理）端口空闲。

## 方式一：一键脚本（推荐）

```bash
git clone https://github.com/martinxiao2025/ARTEX.git
cd ARTEX
./install.sh
```

选择 **1) all-Docker**。脚本会创建 `.env`、启动整套服务并打印访问地址。
在受支持的 Linux 发行版上，它也可以安装 Docker。

打开 <http://localhost:8787>。首次访问时，`/setup` 会要求输入启动时打印的一次性 setup token：

```bash
docker compose logs artex | grep "Setup token"
```

<a id="option-2-docker-compose-manual"></a>

## 方式二：手动 Docker Compose

```bash
git clone https://github.com/martinxiao2025/ARTEX.git
cd ARTEX
cp .env.example .env            # 设置 POSTGRES_PASSWORD，可选设置 LLM key
# 同时设置 ARTEX_RUNNER_TOKEN：为空时 Compose 会拒绝启动
# （openssl rand -hex 32）
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose up -d
docker compose logs artex | grep "Setup token"
```

两条构建命令都需要：`artex-worker` 与 `artex-egress-proxy` 是仅供构建的服务，由 runner 按任务
实例化，而单纯的 `docker compose up -d --build` 会跳过它们
（随后第一个任务会因 `No such image: artex-egress-proxy:local` 失败，#900）。

打开 <http://localhost:8787>，粘贴 setup token，然后设置控制台密码。

检查服务状态：

```bash
docker compose ps
docker compose port artex 8787
curl -sS http://127.0.0.1:8787/api/health
```

`/api/health` 在无会话时返回 `{"ok":true}`。`docker compose port` 应显示
`127.0.0.1:8787`。

<a id="docker-desktop-on-windows-and-macos"></a>

### Windows 与 macOS 上的 Docker Desktop

Docker Desktop 提供宿主机绑定挂载的方式会导致智能体隔离自检失败，`artex` 容器可能以
`self-test failed` 反复重启。请叠加命名卷文件：

```bash
# 从本检出构建 —— 仅供构建的沙箱镜像需要显式构建（#900）：
docker compose build artex artex-runner
docker compose --profile build-only build artex-worker artex-egress-proxy
docker compose -f docker-compose.yml -f docker-compose.desktop.yml up -d
```

之后的命令（`logs`、`up -d artex`、`down`）都要带同样的 `-f` 组合。WSL2 内的 Docker Engine
且仓库位于 `/mnt/c` 时也有同样问题：请使用 overlay，或把检出移到 WSL2 原生文件系统。迁移已有的
`keys` 与 `data` 目录见 README 的
[Windows 与 macOS 上的 Docker Desktop](README.md#docker-desktop-on-windows-and-macos) 一节。

<a id="access-from-another-machine"></a>

### 从其他机器访问

控制台默认绑定 `127.0.0.1`。若要从 Windows 访问运行在 WSL 中的 ARTEX、从远程服务器或另一台主机访问，
要么保持回环绑定并用隧道：

```bash
ssh -L 8787:127.0.0.1:8787 user@server
```

然后在自己的机器上打开 <http://localhost:8787>，要么有意对外暴露：

```bash
# .env
ARTEX_BIND_ADDR=0.0.0.0
```

```bash
docker compose up -d artex
```

对外暴露时务必放在防火墙或反向代理之后。setup token 保护的是首轮认领，
而不是之后的控制台访问。

## 其他安装方式

- 预构建二进制与发布压缩包：见[安装](README.md#installation)的方式三和方式五。
- 从源码构建二进制：见同一节的方式四。
- 预构建 GHCR 镜像：`0.7.1` 及之后已发布并可匿名拉取；见
  [从预构建镜像运行 Compose 栈](README.md#compose-stack-from-the-prebuilt-image)。

## 故障排查

### `http://localhost:8787` 无响应

1. `docker compose ps` 中 `postgres` 和 `artex` 必须处于运行状态，而不是 restarting。
2. `docker compose port artex 8787` 必须显示端口映射。若无输出，说明用错了 Compose 文件，
   或被某个 override 去掉了端口。
3. 在 Docker 宿主机上执行 `curl -sS http://127.0.0.1:8787/api/health`。若返回 `{"ok":true}`，说明 ARTEX
   已启动，问题在网络或浏览器。
4. 查看启动日志：`docker compose logs --tail=120 artex`。不要外泄 setup token。
5. 若浏览器不在 Docker 宿主机上，见[从其他机器访问](#access-from-another-machine)。

### `artex` 容器反复重启

在日志中查找 `self-test failed` 或 `crash`。在 Docker Desktop 上，或 WSL2 内 Docker Engine
运行于 `/mnt/c` 时，请使用 [Desktop overlay](#docker-desktop-on-windows-and-macos)。在原生 Linux 上，
请确认 `./data`、`./keys` 和 `./skills` 位于能强制 POSIX 所有权语义的文件系统上，而不是 Windows 或 9p 挂载。

### SELinux 拒绝访问 `./data`、`./keys` 或 `./skills`

在启用 SELinux 的 Fedora、RHEL、Rocky 或 Alma 上，绑定挂载需要标签。请叠加这个需主动开启的
overlay，它施加私有的 `:Z` 标签，使只有 ARTEX 容器能读取密钥：

```bash
docker compose -f docker-compose.yml -f docker-compose.selinux.yml up -d
```

不要在基础文件中加 `:z`：共享标签会让宿主机上的其他容器也能读取加密密钥。

### `docker buildx version` 失败

安装 buildx 插件：

- Debian/Ubuntu：`sudo apt-get install docker-buildx-plugin`
- Fedora：`sudo dnf install docker-buildx-plugin`
- 使用 Colima 的 macOS：`brew install docker-buildx`

### `fork/exec /usr/bin/bash: no such file or directory`

智能体的 Bash 工具会先启动 `bash` 再执行你的命令，因此你的命令根本没有运行。这是宿主机或镜像的
问题，不是命令写错。在容器内或宿主机上：

```bash
ls -l /usr/bin/bash /bin/bash /bin/sh
file /usr/bin/bash
ldd /usr/bin/bash
```

若缺少 bash 请安装（Debian/Ubuntu 上 `apt-get install -y bash`，Alpine 上 `apk add bash`）。
若只有 `/bin/bash`，以 root 用 `ln -s /bin/bash /usr/bin/bash` 建立预期路径，或改用自带 bash 的
官方 Docker 镜像。修复后重启 ARTEX。

### 右上角显示 `dev`

`dev` 表示构建没有带版本戳，而不是另一个分支。在当前 main 上通过
`install.sh` 或 `update.sh` 构建的检出，会用 `git describe` 写入 `ARTEX_VERSION`，
用 `git rev-parse HEAD` 写入 `ARTEX_REVISION`。要识别更早的本地构建，请在构建它的检出中执行
`git describe --tags --always --dirty` 或 `git rev-parse HEAD`。若检出已不存在，
镜像 ID 和构建日期是仅剩的标识。

### 8787 或 8788 端口已被占用

停掉占用端口的进程（`ss -ltnp | grep 8787`），或修改 `docker-compose.yml` 中映射的宿主机一侧。
容器内一侧保持 8787。

### 我丢了 setup token

该 token 在启动时打印。可从当前容器日志再次读取：

```bash
docker compose logs artex | grep -i "setup token"
```

如果首轮设置已完成，请改用控制台密码。重启服务不会重置已有密码。

### GHCR 镜像拉取失败

`ghcr.io/baarai/artex:0.7.1` 无需 GHCR 凭据即可拉取。出现 `denied` 错误说明标签拼错，
或该标签早于首次发布：把 `ARTEX_IMAGE_TAG` 设为已发布的标签（`0.7.1` 或
`latest`），或使用[方式二](#option-2-docker-compose-manual)的检出构建。

## 更新与备份

用 `./update.sh` 更新检出构建；或在 `git pull` 之后用[方式二](#option-2-docker-compose-manual)中的两条
`docker compose … build` 命令重建镜像（带 `--profile build-only` 的那条同时重建按任务的沙箱镜像），
再执行 `docker compose up -d`。
备份 PostgreSQL、`./data` 和 `./keys`：见[备份](README.md#backups)。没有 `keys/secret.key` 的数据库
导出无法恢复加密密钥。

## 获取帮助

提交安装 issue 时请附上操作系统、Docker 环境、安装方式、`docker compose ps`、
完整错误信息和最后 120 行日志。请先删除 setup token、密码、API key 和目标数据。
issue 表单会要求填写这些字段。