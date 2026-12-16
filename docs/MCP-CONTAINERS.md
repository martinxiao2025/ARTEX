# 任务范围的 stdio MCP (Docker)

对于 `ARTEX_SANDBOX=required`，stdio MCP 在每个任务的专用容器中运行
和 MCP 名称。运行器的管理员配置选择图像，
命令、参数、环境和内存限制。 task/LLM 无法提交
通过 MCP API 的图像、命令、挂载或 Docker 选项。 HTTP/SSE MCP
继续使用现有的远程传输。 Kubernetes 不支持
这个可选的运行时；它返回一个明确的错误，没有面板回退。

## 可选 REA 示例

在运行器使用的 Docker 引擎上构建：

```sh
docker build -f Dockerfile.mcp-rea --target rea -t artex-mcp-rea:local .
```

这将安装带有生命周期脚本的锁定文件固定的 REA 6.8.0 依赖关系树
禁用，节点，完整的 JDK 21 和校验和验证的 JADX MCP
JAR 在构建时。它包括静态 APK/JADX 分析和固定的 adb
客户端 shim 与运行程序配置的 ADB 服务器端点一起使用（请参阅 Android ADB
访问 [SANDBOX.md](SANDBOX.md#android-adb-端点工作线程和-rea-mcp))；
Android 模拟器和设备本身、Ghidra 和其他可选 REA
此示例未提供提供程序。没有软件包安装或
需要注册表访问权限才能启动它。

创建一个运行者管理员文件，例如`mcp-profiles.json`:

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

使用不可变的图像摘要进行生产。在所有任务之外安装文件
工作区，只能由 administrator/runner. 读取 对于 Compose，添加
override（以下是绝对主机路径的示例）：

```yaml
services:
  artex-runner:
    environment:
      ARTEX_MCP_PROFILES_FILE: /etc/artex/mcp-profiles.json
    volumes:
      - /srv/artex/mcp-profiles.json:/etc/artex/mcp-profiles.json:ro
```

重新创建运行器以重新加载配置文件。 Missing/invalid 文件运行程序启动失败；
未设置表示此功能已禁用。镜像必须已存在于其 Docker 上
引擎;运行器不会按需拉取任意图像。

在MCP管理页面注册一个名为**rea**的stdio服务器，输入
`/usr/local/bin/rea-task` 作为其命令，`mcp` 作为其参数（
现有表单需要命令），然后使用将其绑定到所需的代理
现有的 MCP 可见性设置。数据库的
command/args/env **不用于**沙箱执行：同名运行程序
个人资料具有权威性。当沙箱运行时，这些字段保留其含义
已关闭。全局刷新无法发现没有任务的任务本地工具；工具
在第一次任务运行时发现。没有任务上下文的独立聊天
不启动容器。代理工具无法 create/update 这些运行时
简介；操作员通过管理页面注册服务器。

## 其他 MCP 图像和文件

`Dockerfile.mcp-rea` 的 `runtime` 目标提供桥接器、执行包装器、
节点和Python。从中派生管理员构建的映像并安装
选择stdio服务器。图像必须包含 `/usr/local/bin/artex-mcp-bridge` 和
`/usr/local/bin/artex-exec-wrap`，支持uid/gid 10001和只读rootfs，
并且不得声明额外的 `VOLUME`s。可执行文件应该存在于映像中，
不是可写的任务目录。配置文件环境是明确的（没有面板环境
继承）并遵循运行者现有的禁止名称验证。

Bash 和 MCP 都在 `/workspace` 处看到相同的任务目录。使用相对
路径或 `/workspace/input.apk`，如任务提示所示。 MCP 参数
均未改变地通过。其他任务、面板按键和
Docker 套接字未安装。划痕 `/tmp` 和 `/home/exec` 有界
tmpfs 与 `noexec`； REA 示例在其任务工作区中保留更大的缓存。

桥接参数包含 base64 编码的配置文件配置和调用输入。
Base64 是传输编码，而不是加密：在同一个 MCP 容器中进行处理
并且受信任的 host/Docker 管理员可以读取它们。这是在信任范围内
边界：配置的 MCP 服务器已经接收到这些值，并且其他
任务和 Bash 使用单独的 PID 命名空间。当前配置文件环境拒绝凭据样式名称（`*_KEY`，
`*_TOKEN`、`*_PASSWORD`、`*_SECRET`）以及 panel/runner 凭据。
不要使用此配置文件机制来提供服务器机密。

MCP 容器仅加入任务的内部网络并继承其范围
出口代理。网络客户端必须遵守 HTTP(S)/SOCKS 代理环境；
直接出口仍然被封锁。容器使用Docker的init来收割子进程，
无需能力或权限升级。
每个配置文件都有独立的内存限制和固定的 2-CPU/256-PID 上限；
交换已被禁用。这不是主机范围的资源预留：操作员
必须预算活动 tasks/profiles 的总和并留出 JVM 本机内存空间。
MCP 容器使用其每个配置文件 `memory_mib` 独立于
[Docker Worker 内存限制](SANDBOX.md#工作者内存限制)。

## 会话、失败和验证

对 1 个 task/name 的调用被序列化并重复使用一个 stdio 会话。运行器
重启后恢复容器所有权；更改的配置文件取代了
下次使用时进行会话。 Pause/delete 删除任务的所有 MCP 容器，
包括孤僻的孩子。 transport/deadline/oversized 响应失败
仅重置 MCP 容器，保留 Bash 和任务文件；开放分析
然后必须再次建立国家。呼叫永远不会自动重播。

资源隔离不会修复无限制的文件搜索或递归数据
扩展，也不能证明通用出口 137 是 OOM。全局调度和
cgroup OOM 遥测仍然是单独的工作（请参阅问题 #945）。

现场夹具测试使用临时工作区和唯一的容器名称：

```sh
docker build -f Dockerfile.mcp-rea --target runtime -t artex-mcp-runtime:test .
docker build -f Dockerfile.egress-proxy -t artex-egress-proxy:local .
ARTEX_MCP_TEST_IMAGE=artex-mcp-runtime:test go test -race ./sandbox -run TestDockerMCPIsolation -count=1 -v
```

它检查状态 reuse/recovery、任务分离、工作区可见性、并发
调用、大输入、代理拒绝、资源限制和 timeout/crash/OOM/pause/delete
清理。它不对业务目标提出任何请求。验证可选的 REA
图像，运行`ARTEX_REA_TEST_IMAGE=artex-mcp-rea:local go test ./sandbox -run TestDockerREAImage -count=1 -v`；
这使用捆绑的 JDK/JADX. 检查仅合成资源的 APK 两次
