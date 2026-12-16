# 本地 ARTEX systemd 部署

本指南介绍如何使用 `docs/examples/artex.service` 上的示例单元在 `systemd` 下本地部署 ARTEX。

## 占位符和默认值

示例单元使用这些默认值；如果您的主机使用不同的路径或名称，请替换它们：

- 安装目录（`<install-dir>`）：`/opt/artex`（可在`/opt/artex/artex`处执行）。
- 系统用户和组 (`<artex-user>`)：`artex`（非 root）。
- PostgreSQL 服务单元 (`<pg-unit>`)：特定于发行版 — 例如 RHEL/Fedora/Arch 上的 `postgresql.service` 或 Debian/Ubuntu 上的 `postgresql@<pg-version>-<pg-cluster>.service`（其中 `<pg-version>/<pg-cluster>` 来自 `pg_lsclusters`，例如 `18/main`）。
- 配置：`<install-dir>/config.json`，被 Git 忽略，仅所有者模式 `0600`。
- 网页用户界面：`http://127.0.0.1:8787`；录制代理：`127.0.0.1:8788`。
- 示例单元文件：`docs/examples/artex.service`；安装在 `/etc/systemd/system/artex.service`。
- Python 3.11 或更高版本用于自定义 Python 工具：它们与 `-P` 一起运行，而 3.10 及更早版本会拒绝该参数。附带的 Docker 映像已使用 3.11 和 3.12。

## 系统用户和目录权限

在安装二进制文件之前创建专用的非登录系统用户和组：

```bash
sudo useradd --system --user-group --home-dir /opt/artex --shell /usr/sbin/nologin artex
```

创建具有显式所有权和模式的安装、运行时数据和关键目录：

```bash
sudo install -d -o root -g artex -m 0755 /opt/artex
sudo install -d -o artex -g artex -m 0770 /opt/artex/data
sudo install -d -o artex -g artex -m 0700 /opt/artex/keys
```

目录所有权和模式：

- `<install-dir>` (`/opt/artex`)：`root:<artex-user>`，模式 `0755`（可执行文件 `/opt/artex/artex` 模式 `0755`）。
- `<install-dir>/data` (`/opt/artex/data`)：`<artex-user>:<artex-user>`，模式 `0770`，以便服务用户（以及在使用执行程序组的根运行部署中，该组）可以写入任务运行目录，同时阻止全局访问。
- `<install-dir>/keys` (`/opt/artex/keys`)：`<artex-user>:<artex-user>`，模式 `0700`。在可浏览的 `data/` 目录之外保存 `jwt.key` 和 `secret.key`（模式 `0600`）。 `docs/examples/artex.service` 设置 `Environment=ARTEX_JWT_KEY_DIR=/opt/artex/keys`，因此非 root 服务将密钥文件写入此处，而不是写入 `root` 拥有的 `/opt/artex`（如果 `ARTEX_JWT_KEY_DIR` 未设置，ARTEX 将回退到 `<install-dir>/keys`，或者当密钥文件已存在时回退到 `<install-dir>` 本身，并且当 `<install-dir>` 为`root:<artex-user>` `0755`)。
- `<install-dir>/config.json` (`/opt/artex/config.json`)：`<artex-user>:<artex-user>`，模式 `0600`。

## 数据库和凭证

在主机上安装 PostgreSQL（或使用现有的可访问 PostgreSQL 实例），并创建一个名为 `artex` 的专用非超级用户登录角色和数据库，没有角色创建或数据库创建权限。

在 Debian/Ubuntu 上，使用 `pg_lsclusters` 确认集群名称 (`<pg-version>/<pg-cluster>`)，启动 `<pg-unit>`，并创建角色和数据库（如果不存在）：

```bash
sudo systemctl start <pg-unit>
sudo -u postgres createuser --pwprompt artex
sudo -u postgres createdb --owner=artex artex
```

根据提示输入唯一的密码。在 `<install-dir>/config.json` 中，将 `database.host` 设置为 `127.0.0.1`，将 `port` 设置为 `5432`，将 `user` 和 `dbname` 设置为 `artex`，将 `password` 设置为该密钥，并将 `sslmode` 设置为 `disable`（禁用 TLS 仅适用于环回流量）。保留其他设置并限制访问：

```bash
sudo chown artex:artex /opt/artex/config.json
sudo chmod 0600 /opt/artex/config.json
```

`ARTEX_PG_DSN`，如果在 systemd 直接覆盖中设置，则优先于 `config.json`。切勿提交配置、凭据、encryption/signing 密钥或启动日志。

## 构建并安装

使用 `-tags embedui` 构建时，二进制文件会嵌入 UI。要从源签出重建 UI，请在 `web/` 中运行 `npm ci` 和 `npm run build:static`，使用 `mkdir -p server/webui` 创建父目录，并将 `server/webui/dist` 替换为 `web/out`。使用以下命令构建二进制文件：

```bash
CGO_ENABLED=0 go build -tags embedui -trimpath -o artex ./cmd/artex
```

将二进制文件安装到 `<install-dir>` 中：

```bash
sudo install -o root -g artex -m 0755 artex /opt/artex/artex
```

对于正在运行的部署，请构建单独的暂存路径并在替换 `/opt/artex/artex` 或生成的资产之前停止服务。避免在未查看提示的情况下重新运行 `install.sh`：它会重新生成 `config.json` 并启动单独的进程。

在将 `docs/examples/artex.service` 安装到主机之前，请检查 `User`、`Group`、`WorkingDirectory`、`Environment=ARTEX_JWT_KEY_DIR=...` 和 `ExecStart`：

```bash
systemd-analyze verify docs/examples/artex.service
sudo install -o root -g root -m 0644 docs/examples/artex.service /etc/systemd/system/artex.service
sudo systemctl daemon-reload
```

### 数据库依赖和环境覆盖

`docs/examples/artex.service` 有意仅声明 `After=network.target` 并且不硬编码特定于发行版的 PostgreSQL 单元（例如 Debian 的 `postgresql@<pg-version>-<pg-cluster>.service`），因此它可以跨 Linux 发行版并与远程 PostgreSQL 服务器一起使用。

当 PostgreSQL 在同一主机上本地运行时，添加一个 systemd drop-in (`sudo systemctl edit artex.service`)，以便 ARTEX 之后启动并取决于您的本地 PostgreSQL 单元：

```ini
[Unit]
Requires=<pg-unit>
After=<pg-unit>
```

例如，在 RHEL/Fedora/Arch 上将 `<pg-unit>` 设置为 `postgresql.service`，在 Debian/Ubuntu 上设置为 `postgresql@<pg-version>-<pg-cluster>.service`（并验证 `/etc/postgresql/<pg-version>/<pg-cluster>/start.conf` 是 `auto`，而不是 `disabled`）。 `ARTEX_JWT_KEY_DIR=/opt/artex/keys` 已在 `docs/examples/artex.service` 中设置；仅当您在不同的 `<install-dir>` 下安装 ARTEX 时，才在 drop-in 中覆盖它。编辑插件后运行 `sudo systemctl daemon-reload`。

### 启用并启动

如果 ARTEX 在 `systemd` 外部运行，则识别其 PID/executable 并发送经过验证的进程 `SIGTERM`。等待端口 `8787` 和 `8788` 关闭并释放后再启用服务：

```bash
ss -ltnp '( sport = :8787 or sport = :8788 )'
sudo systemctl enable --now artex.service
systemctl status artex.service --no-pager
curl --fail --silent --show-error http://127.0.0.1:8787/api/health
```

该单元直接运行 `/opt/artex/artex`，无需额外的主管脚本。它在 `network.target` 之后启动，五秒后失败时重新启动，允许 30 秒正常关闭，记录到日志，并使用 `UMask=0002`（而不是 `0077`，这会阻止 root 运行部署中的组写入，其中执行程序权限下降为执行程序组设置 umask `002`；敏感文件，例如 `config.json`、`keys/jwt.key` 和`keys/secret.key` 受到 `0600`/`0700` 权限的显式保护）。 60 秒内启动五次会触发启动限制。

### 代理隔离

由于 `docs/examples/artex.service` 作为非 root `<artex-user>` (`User=artex`) 运行服务器，因此无法应用 `-exec-uid`/`-exec-gid` 权限删除：当服务器不是 root 时，`ResolveExecPrivilege` 会禁用删除（如果显式传递这些标志，则会出现错误）。该示例单元故意省略了 `-exec-uid`/`-exec-gid`，因此代理和生成的工具在 `<artex-user>` 服务标识下运行，而不是在单独的执行程序帐户下运行。仅当服务器以 root 身份运行且显式 `-exec-uid`/`-exec-gid` 时，root 拥有的运行目录布局和执行程序组包含才存在；如果您需要非特权执行程序遏制，请使用 Docker 部署，这是该隔离模型支持的路径。

每次启动时，服务器都会在打开其存储之前运行代理隔离自检。在此单元下，自检报告权限下降已关闭，并且服务器以**降级**隔离模式启动；不需要标志，单位也不需要改变。降级的开始：

- 记录以 `[isolation] !!!` 开头并包含 `AGENT ISOLATION IS DEGRADED` 以及自检失败的横幅（请参阅 `journalctl -u artex.service`）；
- 在 Web UI 的每个页面上显示红色横幅（来自 `GET /api/health` 的 `isolation` 字段，仅返回给登录用户）。

在降级模式代理 shell 中，自定义工具、MCP stdio 服务器和文件工具作为 `<artex-user>` 运行，它拥有 `config.json`、`keys/` 和 `data/`：它们可以读取 JWT 签名密钥、秘密密钥和数据库密码。不要在拥有真实目标或凭据的服务器上使用此部署。

相反，以 root 权限运行（Docker 映像）的 Linux 服务器会进行自检：当隔离被破坏时，服务器将拒绝启动。 `-dev-insecure-no-isolation` 无论如何都会让它开始降级，仅用于开发。同样的规则使 Windows、macOS 和 `dev.sh`（以您自己的用户身份运行）处于降级模式，并具有相同的横幅。

## 网页设置

在新数据库上，访问 `http://127.0.0.1:8787/setup`，提供来自私有启动日志或日志 (`journalctl -u artex.service`) 的一次性设置令牌，并选择至少包含 12 个字符的唯一密码。用户名是`ARTEX`。将密码存储在密码管理器中，而不是存储在磁盘上的纯文本文件中。

## 重启持久性验证（示例）

重新启动前检查确认持久的 ARTEX 启用、活动 PostgreSQL 和 ARTEX 服务、HTTP 200 运行状况以及初始化身份验证，但其本身并不能证明重新启动后仍存在。

要验证主机上的重新启动持久性，请在重新启动之前将当前启动 ID 和时间戳记录在忽略的运行时文件（例如 `<install-dir>/data/reboot-verification-baseline.json`）中，并且在测试完成之前不要覆盖该基线：

```bash
sudo -u artex python3 -c 'import json, time; from pathlib import Path; Path("/opt/artex/data/reboot-verification-baseline.json").write_text(json.dumps({"boot_id": Path("/proc/sys/kernel/random/boot_id").read_text().strip(), "ts": time.time()}))'
```

重启前保存其他工作；这会断开本地和远程会话的连接：

```bash
sudo systemctl reboot
```

重新连接后，在勾选自动启动之前，不要手动启动ARTEX。将当前启动 ID 与保存的基线进行比较并检查服务：

```bash
cd /opt/artex
python3 -c 'import json; from pathlib import Path; old=json.loads(Path("data/reboot-verification-baseline.json").read_text())["boot_id"]; new=Path("/proc/sys/kernel/random/boot_id").read_text().strip(); print("PASS: a reboot occurred" if old != new else "FAIL: no reboot occurred"); raise SystemExit(0 if old != new else 1)'
systemctl is-enabled artex.service
systemctl is-active <pg-unit> artex.service
curl --fail --silent --show-error http://127.0.0.1:8787/api/health
python3 -c 'import json, urllib.request; r=json.load(urllib.request.urlopen("http://127.0.0.1:8787/api/auth/status", timeout=5)); print("Authentication initialized:", r.get("initialized")); raise SystemExit(0 if r.get("initialized") else 1)'
systemctl show artex.service --no-pager -p ActiveState -p SubState -p MainPID -p ActiveEnterTimestamp
```

成功需要更改启动 ID、启用 ARTEX、两个服务均处于活动状态而无需手动启动、HTTP 200，并且身份验证仍处于初始化状态。单独的新 PID 并不能证明重新启动。如果系统刚刚启动，请留出启动时间并重复运行状况检查。在运行未来的独立重新启动测试之前刷新基线。

### 重启验证记录示例

已完成的重启后验证示例（记录于 2026 年 11 月 17 日的原始 Debian/PostgreSQL 18 参考部署，无需手动启动或重新启动任一服务）：

- 当前启动 ID 与保存的重新启动前基线不同，确认实际重新启动。
- `artex.service` 保持启用状态，并且在其非 root 服务用户下为 `active (running)`，具有 `NRestarts=0`。
- 本地 PostgreSQL 集群服务为 `active`。
- `/api/health` 返回 HTTP 200。
- `/api/auth/status` 确认已保留初始化身份验证。

观察到的时间戳、PID 和重新启动计数是特定于主机的示例，而不是固定的配置值。

## 操作及故障排除

```bash
sudo systemctl restart artex.service
sudo systemctl stop artex.service
sudo systemctl start artex.service
journalctl -b -u artex.service --no-pager
journalctl -u artex.service -f
```

将日志输出视为潜在敏感信息；切勿共享未编辑的设置令牌或凭据。如果启动失败，请检查PostgreSQL状态、`<install-dir>/config.json`、`<install-dir>/data`、`<install-dir>/keys`的数据库设置和权限、占用端口（`8787`/`8788`）以及日志。 PostgreSQL 依赖项失败后，在数据库正常运行后显式重新启动 ARTEX。要从开始限制恢复：

```bash
sudo systemctl reset-failed artex.service
sudo systemctl start artex.service
```

在升级之前安全备份 PostgreSQL、`<install-dir>/config.json`、`<install-dir>/data` 和 `<install-dir>/keys`（`jwt.key` 和 `secret.key`）。应用程序保持仅环回；远程访问需要单独审查的隧道或反向代理。
