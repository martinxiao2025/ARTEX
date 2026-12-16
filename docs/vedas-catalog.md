# 浏览本地 VEDAS 目录

可选运算符 CLI 列出签名来源、检查文件摘要并读取选定的 Nuclei 元数据。它将重复的模板 ID 保留为单独的条目并标记冲突。该目录作为一次性命令运行，并且不会启动 ARTEX 服务器。

在 ARTEX 的数据目录、任务工作区和官方模板路径之外暂存经过审查的 VEDAS Git 修订版。从受信任的本地 VEDAS 签出，使用新的暂存目录和经过全面审查的提交 SHA。

```sh
revision=3a39c1dc807a3330fb3f2748fe734d0527304bc1
snapshot="$CATALOG_ROOT/$revision"
mkdir "$snapshot"
git -C "$VEDAS_CHECKOUT" archive "$revision" LICENSE NOTICE nuclei suricata |
  tar -x -C "$snapshot"
(
  cd "$snapshot"
  printf '%s\n' "$revision" > .revision
  find nuclei suricata -type f \( -name '*.yaml' -o -name '*.yml' -o -name '*.rules' \) -print |
    LC_ALL=C sort | xargs -r -d '\n' sha256sum > SHA256SUMS
)
artex -vedas-catalog-root "$CATALOG_ROOT" -vedas-revision "$revision" \
  -vedas-query CVE-2026 -vedas-limit 20
```

使暂存树保持为操作员所有且对浏览它的进程只读。对于容器，在单独的一次性调用中将其绑定为只读。使其远离长期运行的面板和工作人员安装座。在选择新版本之前，将其暂存在新目录中。选择之前的版本进行回滚。使用每个快照保留 VEDAS 的 MIT LICENSE 和 NOTICE。 ARTEX 中不包含上游签名。

该清单列出了小写的 SHA-256 值和由两个空格分隔并按路径排序的相对路径。它根据操作员准备的摘要验证暂存字节。出处取决于受信任的本地结帐和暂存过程。清单格式错误、缺少源或不兼容的修订版会导致命令失败。报告单个不可读或格式错误的文件以及验证状态。将返回的 `next_offset` 与相同的查询和快照一起使用。 Suricata 记录是文件级元数据。目录状态记录摘要检查和元数据解析。 VEDAS 警告生成的内容需要逻辑测试和人工审核。

隔离的工作人员仅接收其任务工作空间。 ARTEX 没有工作人员强制执行的每个模板批准记录，因此该目录没有导入或激活操作。在没有目录标志的情况下正常运行 ARTEX 以继续使用捆绑的官方模板。

## 连接独立的MCP服务

ARTEX 还通过其现有的系统 MCP 配置支持独立部署的 MCP 服务器。选择 HTTP 传输并提供服务的私有 Streamable HTTP 端点；通过现有的秘密处理配置任何承载授权标头。确保面板可以访问其专用网络上的服务，并且该服务允许面板的主机标头。遵循服务运营商的身份验证和 TLS 指导。

现有的环回异常 `ARTEX_MCP_ALLOW_LOCAL=1` 会影响面板的所有 MCP 连接，并且只能故意启用。正常的 ARTEX 工具批准、任务范围和工作人员隔离继续适用。目录检查和MCP连接是独立的；既不导入也不激活签名。
