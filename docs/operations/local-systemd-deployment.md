# 本地 systemd 部署 ARTEX

本指南介绍如何使用 `docs/examples/artex.service` 中的示例 unit，在 `systemd` 下本地部署 ARTEX。

## 占位符与默认值

示例 unit 使用以下默认值；若你的宿主机使用不同路径或名称，请替换：

- 安装目录（`<install-dir>`）：`/opt/artex`（可执行文件位于 `/opt/artex/artex`）。
- 系统用户与组（`<artex-user>`）：`artex`（非 root）。
- PostgreSQL 服务 unit（`<pg-unit>`）：因发行版而异——例如 RHEL/Fedora/Arch 上的 `postgresql.service`，或 Debian/Ubuntu 上的 `postgresql@<pg-version>-<pg-cluster>.service`（其中 `<pg-version>/<pg-cluster>` 来自 `pg_lsclusters`，如 `18/main`）。
- 配置：`<install-dir>/config.json`，被 Git 忽略，仅所有者可访问，权限 `0600`。
- Web 界面：`http://127.0.0.1:8787`；录制代理：`127.0.0.1:8788`。
- 示例 unit 文件：`docs/examples/artex.service`；安装到 `/etc/systemd/system/artex.service`。
- 自定义 Python 工具需要 Python 3.11 或更高版本：它们以 `-P` 运行，3.10 及更早版本会拒绝该参数。随附的 Docker 镜像已使用 3.11 与 3.12。

## 系统用户与目录权限

安装二进制之前，先创建一个专用的不可登录系统用户与组：

```bash
sudo useradd --system --user-group --home-dir /opt/artex --shell /usr/sbin/nologin artex
```

以明确的所有者与权限创建安装目录、运行时数据目录与密钥目录：

```bash
sudo install -d -o root -g artex -m 0755 /opt/artex
sudo install -d -o artex -g artex -m 0770 /opt/artex/data
sudo install -d -o artex -g artex -m 0700 /opt/artex/keys
```

目录所有者与权限：

- `<install-dir>`（`/opt/artex`）：`root:<artex-user>`，权限 `0755`（可执行文件 `/opt/artex/artex` 权限 `0755`）。
- `<install-dir>/data`（`/opt/artex/data`）：`<artex-user>:<artex-user>`，权限 `0770`，使服务用户（以及在以 root 运行、使用执行器组的部署中，该组）可以写入任务运行目录，同时阻断其他访问。
- `<install-dir>/keys`（`/opt/artex/keys`）：`<artex-user>:<artex-user>`，权限 `0700`。在可浏览的 `data/` 目录之外存放 `jwt.key` 与 `secret.key`（权限 `0600`）。`docs/examples/artex.service` 设置了 `Environment=ARTEX_JWT_KEY_DIR=/opt/artex/keys`，使非 root 服务把密钥文件写到这里，而不是写入 root 拥有的 `/opt/artex`（若未设置 `ARTEX_JWT_KEY_DIR`，ARTEX 会回退到 `<install-dir>`，而当 `<install-dir>` 为 `root:<artex-user>` `0755` 时无法创建 `jwt.key` 与 `secret.key`）。
- `<install-dir>/config.json`（`/opt/artex/config.json`）：`<artex-user>:<artex-user>`，权限 `0600`。

## 数据库与凭据

在宿主机上安装 PostgreSQL（或使用可访问的现有 PostgreSQL 实例），创建一个专用的非超级用户登录角色与名为 `artex` 的数据库，
不授予角色创建或数据库创建权限。

在 Debian/Ubuntu 上，用 `pg_lsclusters` 确认集群名（`<pg-version>/<pg-cluster>`），启动 `<pg-unit>`，若不存在则创建角色与数据库：

```bash
sudo systemctl start <pg-unit>
sudo -u postgres createuser --pwprompt artex
sudo -u postgres createdb --owner=artex artex
```

在提示处输入一个唯一密码。在 `<install-dir>/config.json` 中，把 `database.host` 设为 `127.0.0.1`、`port` 设为 `5432`、
`user` 与 `dbname` 设为 `artex`、`password` 设为该密码、`sslmode` 设为 `disable`
（仅在回环流量下适合禁用 TLS）。保留其他设置并限制访问：

```bash
sudo chown artex:artex /opt/artex/config.json
sudo chmod 0600 /opt/artex/config.json
```

若在 systemd drop-in 覆盖中设置 `ARTEX_PG_DSN`，它优先于 `config.json`。绝不要提交配置、凭据、加密/签名密钥或启动日志。

## 构建与安装

使用 `-tags embedui` 构建时，二进制内嵌界面。要从源码检出重建界面，请在 `web/` 中运行 `npm ci` 与
`npm run build:static`，用 `mkdir -p internal/interfaces/webui` 创建父目录，并用 `web/out` 替换 `internal/interfaces/webui/dist`。
用以下命令构建二进制：

```bash
CGO_ENABLED=0 go build -tags embedui -trimpath -o artex ./cmd/artex
```

把二进制安装到 `<install-dir>`：

```bash
sudo install -o root -g artex -m 0755 artex /opt/artex/artex
```

对于运行中的部署，请构建到独立的暂存路径，并在替换 `/opt/artex/artex` 或生成的资源之前停止服务。
不要在未审阅提示的情况下重跑 `install.sh`：它会重新生成 `config.json` 并启动一个独立进程。

在把 `docs/examples/artex.service` 安装到宿主机之前，请先审阅其中的 `User`、`Group`、`WorkingDirectory`、
`Environment=ARTEX_JWT_KEY_DIR=...` 与 `ExecStart`：

```bash
systemd-analyze verify docs/examples/artex.service
sudo install -o root -g root -m 0644 docs/examples/artex.service /etc/systemd/system/artex.service
sudo systemctl daemon-reload
```

### 数据库依赖与环境覆盖

`docs/examples/artex.service` 有意只声明 `After=network.target`，不硬编码发行版特有的 PostgreSQL unit
（例如 Debian 的 `postgresql@<pg-version>-<pg-cluster>.service`），因此它可在各 Linux 发行版以及与远程 PostgreSQL 服务器一起使用。

当 PostgreSQL 运行在同一台宿主机上时，请添加一个 systemd drop-in（`sudo systemctl edit artex.service`），
使 ARTEX 在本机 PostgreSQL unit 之后启动并依赖它：

```ini
[Unit]
Requires=<pg-unit>
After=<pg-unit>
```

例如在 RHEL/Fedora/Arch 上把 `<pg-unit>` 设为 `postgresql.service`，或在 Debian/Ubuntu 上设为
`postgresql@<pg-version>-<pg-cluster>.service`（并确认 `/etc/postgresql/<pg-version>/<pg-cluster>/start.conf` 为 `auto`，
而不是 `disabled`）。`ARTEX_JWT_KEY_DIR=/opt/artex/keys` 已在 `docs/examples/artex.service` 中设置；
只有在你把 ARTEX 安装到不同的 `<install-dir>` 时才需要在 drop-in 中覆盖它。编辑 drop-in 后请运行
`sudo systemctl daemon-reload`。

### 启用并启动

如果 ARTEX 正在 `systemd` 之外运行，请识别其 PID/可执行文件，并向该已验证的进程发送 `SIGTERM`。
在启用服务之前，等待其关闭并释放 `8787` 与 `8788` 端口：

```bash
ss -ltnp '( sport = :8787 or sport = :8788 )'
sudo systemctl enable --now artex.service
systemctl status artex.service --no-pager
curl --fail --silent --show-error http://127.0.0.1:8787/api/health
```

该 unit 直接运行 `/opt/artex/artex`，不需要额外的监管脚本。它在 `network.target` 之后启动、失败后五秒重启、
允许 30 秒优雅关闭、日志写入 journal，并使用 `UMask=0002`（而不是 `0077`，后者会阻断以 root 运行部署中的组写入，
那里执行器权限降级会为执行器组设置 umask `002`；`config.json`、`keys/jwt.key`、`keys/secret.key` 等敏感文件
已用 `0600`/`0700` 权限显式保护）。60 秒内五次启动会触发启动上限。

### 智能体隔离

因为 `docs/examples/artex.service` 以非 root 的 `<artex-user>`（`User=artex`）运行服务端，
`-exec-uid`/`-exec-gid` 权限降级无法应用：服务端不是 root 时 `ResolveExecPrivilege` 会禁用降级
（若显式传入这些参数则报错）。示例 unit 有意省略 `-exec-uid`/`-exec-gid`，因此智能体与生成的工具以
`<artex-user>` 服务身份运行，而不是独立的执行器账号。root 拥有的运行目录布局与执行器组隔离，
只在服务端以 root 运行并显式指定 `-exec-uid`/`-exec-gid` 时存在；若你需要非特权执行器隔离，
请使用 Docker 部署，那是该隔离模型受支持的路径。

每次启动时，服务端在打开其存储之前都会运行智能体隔离自检。在该 unit 下，自检会报告权限降级已关闭，
服务端以**降级**隔离模式启动；无需任何参数，也不需要改动 unit。降级启动会：

- 记录一段以 `[isolation] !!!` 开头、包含 `AGENT ISOLATION IS DEGRADED` 以及自检失败的横幅（见 `journalctl -u artex.service`）；
- 在 Web 界面的每一页显示红色横幅（来自 `GET /api/health` 的 `isolation` 字段，仅返回给已登录用户）。

在降级模式下，智能体 shell、自定义工具、MCP stdio 服务器与文件工具都以 `<artex-user>` 运行，
而该用户拥有 `config.json`、`keys/` 与 `data/`：它们可以读取 JWT 签名密钥、密钥密钥与数据库密码。
不要在存放真实目标或凭据的服务器上使用这种部署。

以 root 运行并启用权限降级的 Linux 服务器（Docker 镜像）则受自检约束：那里若隔离被破坏，服务端拒绝启动。
`-dev-insecure-no-isolation` 可以让它仍以降级模式启动，仅供开发使用。同一条规则使 Windows、macOS 与
`dev.sh`（以你自己的用户运行）处于降级模式，并显示相同的横幅。

## Web 设置

在全新数据库上，访问 `http://127.0.0.1:8787/setup`，从私有启动日志或 journal（`journalctl -u artex.service`）
获取一次性 setup token，并设置至少 12 个字符的唯一密码。用户名是 `ARTEX`。
请把密码存入密码管理器，而不是磁盘上的明文文件。

## 重启持久性验证（示例）

重启前检查可确认 ARTEX 已设为启用、PostgreSQL 与 ARTEX 服务活跃、健康检查返回 HTTP 200、认证已初始化，
但这些检查本身并不证明能跨重启存活。

要在宿主机上验证重启持久性，请在重启之前把当前 boot ID 与时间戳记录到一个被忽略的运行时文件中，
例如 `<install-dir>/data/reboot-verification-baseline.json`，并在测试完成前不要覆盖该基线：

```bash
sudo -u artex python3 -c 'import json, time; from pathlib import Path; Path("/opt/artex/data/reboot-verification-baseline.json").write_text(json.dumps({"boot_id": Path("/proc/sys/kernel/random/boot_id").read_text().strip(), "ts": time.time()}))'
```

重启前请保存其他工作；这会断开本地与远程会话：

```bash
sudo systemctl reboot
```

重新连接后，在检查自动启动之前不要手动启动 ARTEX。把当前 boot ID 与已保存的基线比较，并检查服务：

```bash
cd /opt/artex
python3 -c 'import json; from pathlib import Path; old=json.loads(Path("data/reboot-verification-baseline.json").read_text())["boot_id"]; new=Path("/proc/sys/kernel/random/boot_id").read_text().strip(); print("PASS: a reboot occurred" if old != new else "FAIL: no reboot occurred"); raise SystemExit(0 if old != new else 1)'
systemctl is-enabled artex.service
systemctl is-active <pg-unit> artex.service
curl --fail --silent --show-error http://127.0.0.1:8787/api/health
python3 -c 'import json, urllib.request; r=json.load(urllib.request.urlopen("http://127.0.0.1:8787/api/auth/status", timeout=5)); print("Authentication initialized:", r.get("initialized")); raise SystemExit(0 if r.get("initialized") else 1)'
systemctl show artex.service --no-pager -p ActiveState -p SubState -p MainPID -p ActiveEnterTimestamp
```

成功要求 boot ID 已变化、ARTEX 已启用、两个服务在未手动启动的情况下活跃、HTTP 200，且认证仍已初始化。
仅有新 PID 不是重启的证明。若系统刚刚启动，请留出启动时间并重复健康检查。在运行未来的独立重启测试之前，
请刷新基线。

### 重启验证记录示例

一次完成的重启后验证示例（记录自 2026-11-17 的原始 Debian/PostgreSQL 18 参考部署，未手动启动或重启任一服务）：

- 当前 boot ID 与保存的重启前基线不同，确认发生了真实重启。
- `artex.service` 仍为启用状态，并在其非 root 服务用户下以 `NRestarts=0` 处于 `active (running)`。
- 本地 PostgreSQL 集群服务为 `active`。
- `/api/health` 返回 HTTP 200。
- `/api/auth/status` 确认已初始化的认证得到保留。

观察到的时间戳、PID 与重启计数是宿主机特定的示例，不是固定配置值。

## 运维与故障排查

```bash
sudo systemctl restart artex.service
sudo systemctl stop artex.service
sudo systemctl start artex.service
journalctl -b -u artex.service --no-pager
journalctl -u artex.service -f
```

请把 journal 输出视为可能敏感；绝不分享未脱敏的 setup token 或凭据。若启动失败，请检查 PostgreSQL 状态、
数据库设置以及 `<install-dir>/config.json`、`<install-dir>/data`、`<install-dir>/keys` 的权限、
被占用的端口（`8787`/`8788`）与 journal。PostgreSQL 依赖失败后，请在数据库恢复健康后显式重启 ARTEX。
要从启动上限恢复：

```bash
sudo systemctl reset-failed artex.service
sudo systemctl start artex.service
```

升级前请安全备份 PostgreSQL、`<install-dir>/config.json`、`<install-dir>/data` 以及 `<install-dir>/keys`
（`jwt.key` 与 `secret.key`）。应用保持仅回环访问；远程访问需要单独审查过的隧道或反向代理。