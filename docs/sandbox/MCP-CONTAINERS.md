# 按任务隔离的 stdio MCP（Docker）

在 `ARTEX_SANDBOX=required` 下，stdio MCP 为每个任务和每个 MCP 名称运行在专用容器中。
runner 的管理员配置决定镜像、命令、参数、环境与内存上限。任务/LLM 无法通过 MCP API 提交镜像、
命令、挂载或 Docker 选项。HTTP/SSE MCP 继续使用现有的远程传输。本可选运行时不支持 Kubernetes；
它会返回明确错误，且不回退到面板执行。

## 可选的 REA 示例

在 runner 使用的 Docker 引擎上构建：

```sh
docker build -f Dockerfile.mcp-rea --target rea -t artex-mcp-rea:local .
```

它会在构建时安装锁文件固定的 REA 6.8.0 依赖树（禁用生命周期脚本）、Node、完整 JDK 21 以及经校验和
验证的 JADX MCP JAR。它包含静态 APK/JADX 分析；本示例不提供 Android 模拟器、
ADB 设备、Ghidra 与其他可选 REA 提供方。启动时无需安装包，也无需访问镜像仓库。

创建一份 runner 管理员文件，例如 `mcp-profiles.json`：

```json
{
  "rea": {
    "image": "artex-mcp-rea:local",
    "command": "/usr/local/bin/rea-task",
    "args": ["mcp"],
    "env": {
      "REA_JADX_HEAP_MIB": "2048"
    },
    "memory_mib": 4096
  }
}
```

生产环境请使用不可变的镜像摘要。把该文件放在所有任务工作区之外，且仅管理员/runner 可读。
使用 Compose 时添加一个 override（下例中的宿主机绝对路径仅为示例）：

```yaml
services:
  artex-runner:
    environment:
      ARTEX_MCP_PROFILES_FILE: /etc/artex/mcp-profiles.json
    volumes:
      - /srv/artex/mcp-profiles.json:/etc/artex/mcp-profiles.json:ro
```

重建 runner 以重新加载配置。文件缺失/无效会使 runner 启动失败；
未设置则表示该能力禁用。镜像必须已存在于其 Docker 引擎中；runner 不会按需拉取任意镜像。

在 MCP 管理页面注册一个名为 **rea** 的 stdio 服务器，命令填
`/usr/local/bin/rea-task`，参数填 `mcp`（现有表单要求提供命令），然后通过
现有 MCP 可见性设置把它绑定到目标智能体。数据库中的
命令/参数/环境变量**不用于**沙箱执行：同名的 runner 配置档才是权威来源。沙箱关闭时这些字段仍按原义生效。
在未指定任务时，全局刷新无法发现任务本地工具；工具会在任务首次运行时被发现。没有任务上下文的独立对话
不会启动容器。智能体工具无法创建/更新这些运行时配置档；需由操作者通过管理页面注册服务器。

## 其他 MCP 镜像与文件

`Dockerfile.mcp-rea` 的 `runtime` 目标提供桥接程序、exec 包装器、
Node 与 Python。请据此派生一个管理员构建的镜像并安装所选的 stdio 服务器。镜像必须包含
`/usr/local/bin/artex-mcp-bridge` 与 `/usr/local/bin/artex-exec-wrap`，支持 uid/gid 10001 与只读 rootfs，
且不得声明额外的 `VOLUME`。可执行文件应位于镜像中，而不是可写的任务目录。配置档的环境变量是显式的
（不继承面板环境），并遵循 runner 现有的禁用名称校验。

Bash 与 MCP 在 `/workspace` 看到同一个任务目录。请使用相对路径或
`/workspace/input.apk`，与任务提示词所声明的一致。MCP 参数原样传递。其他任务、面板密钥与
Docker 套接字不会被挂载。临时 `/tmp` 与 `/home/exec` 是带 `noexec` 的有界 tmpfs；REA 示例把较大的缓存
放在其任务工作区中。

桥接参数包含 base64 编码的配置档配置与调用输入。base64 是传输编码，不是加密：
同一 MCP 容器内的进程以及受信任的宿主机/Docker 管理员都能读取它。这属于信任边界之内：
所配置的 MCP 服务器本来就会收到这些值，且其他任务与 Bash 使用独立的 PID 命名空间。
当前配置档环境会拒绝凭据类名称（`*_KEY`、`*_TOKEN`、`*_PASSWORD`、`*_SECRET`）以及面板/runner 凭据。
请勿使用该配置档机制提供服务器密钥。

MCP 容器只加入任务的内部网络，并继承其受限的出口代理。网络客户端必须遵守 HTTP(S)/SOCKS 代理环境变量；
直接出口仍被阻断。容器使用 Docker 的 init 回收子进程，不具备能力提升或特权升级。
每个配置档有独立的内存上限以及固定的 2 CPU/256 PID 上限；其 swap 被禁用。
这不是主机级的资源预留：操作者必须为所有活跃任务/配置档的总和做预算，并为 JVM 原生内存留出余量。

## 会话、故障与验证

对同一任务/名称的调用会被串行化并复用一个 stdio 会话。runner 在重启后恢复容器所有权；
配置档发生变化会在下次使用时替换该会话。暂停/删除会移除该任务的所有 MCP 容器，
包括分离的子进程。传输失败/超时/响应过大只会重置该 MCP 容器，保留 Bash 与任务文件；
但之后必须重新建立分析状态。调用绝不自动重放。

资源隔离并不能修复无界文件搜索或递归数据膨胀，也不能证明一次通用的退出码 137 就是 OOM。
全局调度与 cgroup OOM 遥测仍属其他工作（见 issue #945）。

实况夹具测试使用临时工作区与唯一容器名：

```sh
docker build -f Dockerfile.mcp-rea --target runtime -t artex-mcp-runtime:test .
docker build --target egress-proxy -t artex-egress-proxy:local .
ARTEX_MCP_TEST_IMAGE=artex-mcp-runtime:test go test -race ./internal/runtime/sandbox -run TestDockerMCPIsolation -count=1 -v
```

它检查状态复用/恢复、任务隔离、工作区可见性、并发调用、大输入、代理拒绝、资源限制以及超时/崩溃/OOM/暂停/删除
的清理。它不向任何业务目标发起请求。要验证可选的 REA 镜像，请运行
`ARTEX_REA_TEST_IMAGE=artex-mcp-rea:local go test ./internal/runtime/sandbox -run TestDockerREAImage -count=1 -v`；
它会使用捆绑的 JDK/JADX 两次检查一个合成的纯资源 APK。