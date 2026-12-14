# 浏览本地 VEDAS 目录

可选的操作者 CLI 会列出签名来源、校验文件摘要并读取选定的 Nuclei 元数据。它把重复的模板 ID
保留为独立条目并标记冲突。该目录以一次性命令运行，不会启动 ARTEX 服务器。

请把经审查的 VEDAS Git 修订版暂存到 ARTEX 数据目录、任务工作区和官方模板路径之外。
从可信的本地 VEDAS 检出出发，使用新的暂存目录和经审查的完整提交 SHA。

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

暂存树应归操作者所有，并对浏览它的进程只读。对容器场景，在独立的一次性调用中以只读方式挂载它，
不要放进长期运行的面板与 worker 挂载中。选择新修订前，请先在新目录中暂存。回滚时选择上一个修订。
每个快照都要保留 VEDAS 的 MIT LICENSE 与 NOTICE。ARTEX 不包含任何上游签名。

清单列出小写 SHA-256 值与相对路径，二者以两个空格分隔，并按路径排序。它把暂存内容与操作者准备
的摘要做核对。来源可信度取决于本地检出与暂存流程。清单格式错误、缺少来源或修订不兼容都会使命令失败。
个别不可读或格式错误的文件会带校验状态报告。分页时请把返回的 `next_offset` 与同一查询、同一快照一起使用。
Suricata 记录是文件级元数据。目录状态记录摘要校验与元数据解析情况。VEDAS 提醒生成内容需要逻辑测试和人工审查。

隔离的 worker 只拿到自己的任务工作区。ARTEX 没有由 worker 强制执行的按模板审批记录，
因此该目录没有导入或启用操作。不加目录参数正常运行 ARTEX，即可继续使用内置官方模板。

## 接入独立的 MCP 服务

ARTEX 还通过现有 System MCP 配置支持独立部署的 MCP 服务器。选择 HTTP 传输并提供该服务的私有
Streamable HTTP 端点；通过现有的密钥处理配置所需的 bearer 鉴权头。请确保面板能在其私有网络上
访问该服务，并且该服务允许面板的 Host 头。请遵循该服务运营者的鉴权与 TLS 指引。

现有的回环例外 `ARTEX_MCP_ALLOW_LOCAL=1` 会影响面板的所有 MCP 连接，应仅在有意为之的情况下启用。
ARTEX 正常的工具审批、任务范围和 worker 隔离仍然生效。目录检查与 MCP 连接彼此独立；
两者都不导入、也不启用签名。