# 捕获代理重写规则

重写规则匹配经过捕获代理的请求或响应，并描述如何修改它：方法、路径与查询串、头部、正文、状态码。

**状态：捕获代理已对 HTTP 流量（请求与响应阶段）应用启用的规则，记录其执行情况，标记绑定的证据快照，
支持逐次重放规则可选开启，在流量归档 v2 中携带重写来源信息，暴露重写计数器以及 `GET /api/traffic` 上的
重写过滤器/标记，并在流量页展示该过滤器与徽章。** 本次变更尚未包含：规则管理的 Web 界面。
覆盖与未覆盖范围见[捕获代理中的应用](#application-in-the-capture-proxy)。

规则是为运维人员提供便利，不是安全控制：失败的规则会原样放行消息（fail open）。

## 规则

| 字段 | 含义 |
|---|---|
| `name` | 必填。 |
| `enabled` | 无论请求如何声明，规则创建时都是禁用状态。用开关或更新来启用。 |
| `phase` | `request` 或 `response`。 |
| `priority` | 规则按优先级升序、然后按 id 升序执行：优先级最高者最后运行并胜出。每条规则看到前一条的输出。 |
| `matchers` | 对象，见下。 |
| `actions` | 数组，至少一项，见下。 |
| `note` | 自由文本。 |

### 匹配器

规则的所有匹配器都必须成立。缺失的匹配器视为真。

| 匹配器 | 阶段 | 含义 |
|---|---|---|
| `methods` | 两者 | 方法列表，不区分大小写。 |
| `host` | 两者 | 不带端口的主机名，不区分大小写：精确名称，或后缀通配 `*.example.com`（不匹配 `example.com`）。不支持其他通配。 |
| `url_regex` | 两者 | 应用于路径与查询串。 |
| `headers` | 两者 | 请求头上的 `{name, value_regex}` 列表。名称不区分大小写；`value_regex` 为空表示检测是否存在。 |
| `body_regex` | 两者 | 应用于请求正文。 |
| `status` | 响应 | 状态码列表（`404`）或类别（`4xx`），任一命中。 |
| `resp_headers` | 响应 | 类似 `headers`，作用于响应。 |
| `resp_body_regex` | 响应 | 应用于响应正文。 |

在响应阶段，请求匹配器看到的是发送给目标时的请求，即经过请求阶段规则之后的请求。

正则表达式使用 Go 的 `regexp` 语法（RE2）。

### 动作

| 动作 | 阶段 | 字段 | 效果 |
|---|---|---|---|
| `set_method` | 请求 | `value` | 替换方法。拒绝 `CONNECT`。 |
| `set_path_query` | 请求 | `value` | 替换路径与查询串。必须以 `/` 开头。 |
| `replace_url` | 请求 | `regex`、`value` | 仅对路径与查询串做正则替换。 |
| `delete_header` | 两者 | `name` | 移除该头部的所有值。 |
| `set_header` | 两者 | `name`、`value` | 用一个值替换该头部的所有值。 |
| `replace_header` | 两者 | `name`、`regex`、`value` | 对每个值做正则替换。 |
| `set_body` | 两者 | `value` | 替换正文。 |
| `replace_body` | 两者 | `regex`、`value` | 对正文做正则替换。 |
| `set_status` | 响应 | `value` | 替换状态码：200 至 599，排除 204 与 304。 |

替换中 `value` 是模板：`$1` 或 `${name}` 插入捕获组。

在一条规则内，无论列出顺序如何，动作按固定顺序执行：方法与 URL、`delete_header`、`set_header` 与 `replace_header`
（按列出顺序）、正文、状态码。规则是原子的：某个动作失败时，该规则的所有动作都不生效。

规则永远不能改变协议、主机或端口。以下头部目标被拒绝：`Host`、`Content-Length`、`Transfer-Encoding`、`Connection`、
`Keep-Alive`、`TE`、`Trailer`、`Expect`、`Upgrade` 以及所有 `Proxy-*` 头部。头部值不能包含换行或 NUL 字节。

当正文为二进制、大于 1 MiB、被压缩（`Content-Encoding` 不是 `identity`）、流式，或按协议不存在
（对 `HEAD` 的响应、状态 1xx、204 或 304）时，读取或重写正文的规则会被整条跳过，包括其头部、URL 与状态动作。

### 敏感动作

标记 `"sensitive": true` 的动作不会在任何 API 响应中返回其 `value`。读取时返回不带 `value`、但带 `"value_set": true` 的动作。

更新时，不带 `value` 提交的敏感动作会保留已存储的值，前提是已存储规则中恰好有一个敏感动作具有相同类型、
相同头部名（不区分大小写）与相同 `regex`，无论其位置如何：这样可以在不发送值的情况下重排动作。当已存储规则
没有这样的动作，或有多个（同类型、同名、同 `regex`），更新会以 HTTP 400 拒绝，且必须重新发送该值。显式 `"value": ""` 也是一个值。

已存储的敏感值不会被写入新的目标。当更新保留至少一个已存储值时，`host` 匹配器必须保持不变（按不区分大小写比较）；
否则更新以 HTTP 400 拒绝，必须重新发送或清空该值。`url_regex` 匹配器不参与该比较，这是已知接受的限制：
保留的值会跟随同一主机上 `url_regex` 已改变的规则。

该标记只覆盖动作的值。匹配器不被遮蔽。动作放入 URL 的值，无论是否标记敏感，都会作为 URL 的一部分发送给目标。

## 限制

| 限制 | 值 |
|---|---|
| 规则数 | 100 条，其中 50 条启用 |
| 正则表达式 | 1 KiB |
| 值或替换模板 | 1 MiB |

超过限制的请求以 HTTP 400 拒绝。

## API

所有路由都需要管理员令牌，与 `/api` 其余部分一致。

| 路由 | 效果 |
|---|---|
| `GET /api/traffic/rewrite-rules` | 按执行顺序返回 `{"rules": [...]}`。 |
| `POST /api/traffic/rewrite-rules` | 创建规则（禁用）。 |
| `PUT /api/traffic/rewrite-rules/{id}` | 替换规则。 |
| `DELETE /api/traffic/rewrite-rules/{id}` | 删除规则。 |
| `POST /api/traffic/rewrite-rules/{id}/toggle` | 请求体 `{"enabled": true}`。 |

校验拒绝的规则或达到限制返回 400；未知 id 返回 404。

```json
{
  "name": "staging token",
  "phase": "request",
  "priority": 10,
  "matchers": {"host": "*.staging.example.com", "methods": ["GET", "POST"]},
  "actions": [
    {"type": "set_header", "name": "Authorization", "value": "Bearer ...", "sensitive": true},
    {"type": "replace_url", "regex": "^/v1/", "value": "/v2/"}
  ],
  "note": ""
}
```

响应中的规则在已启用但未进入运行快照时（例如由旧版本保存、当前校验会拒绝的规则）还会携带 `load_error`，
并携带其最近一次运行错误的 `last_error`（`class`、`at`、`count`）。`last_error` 保存在内存中，重启即丢失。

规则从不作为智能体工具暴露。

## 存储

规则存放在 PostgreSQL 表 `traffic_rewrite_rules`（迁移 `0005_traffic_rewrite_rules.sql`）中。它们是全局配置，
不属于任务归档。`matchers` 与 `actions` 列使用实例密钥静态加密，与其他已存储密钥一致：没有 `keys/secret.key`
（或 `ARTEX_SECRET_KEY`）的数据库备份无法恢复它们，且 ARTEX 在无法用该密钥打开时会拒绝启动。

服务端在启动时以及每次规则变更后把启用的规则编译为不可变快照，无需重启即可交给代理。

<a id="application-in-the-capture-proxy"></a>

## 捕获代理中的应用

代理分两个阶段对每次交换应用快照。请求阶段在请求发送给目标之前运行；响应阶段在响应返回给客户端之前运行。
每条规则看到前一条的输出。只运行阶段与当前步骤匹配的规则，失败的规则原样保留消息（fail open）。

### 记录内容

对于被重写的交换，记录保留客户端发出的请求与目标返回的响应。重写后的值不会作为该交换的原始数据存储。

- 每个执行过的动作（已应用、已跳过或失败）都写入 SQLite 表 `exchange_rewrites`，与交换本身在同一事务中，
  包含规则 id、应用时的规则副本、动作、结果与原因。
- 变更前的值以其 SHA-256 保存。变更后的值以值本身保存（较小时内联，较大时放入 blob 存储），并附其 SHA-256。
  敏感动作既不存值也不存明文哈希：其后值不存储，留下的哈希在有密钥时是键控 HMAC（否则为空）。
  该 HMAC 同样适用于后续对敏感动作所写字段的动作。
- 交换被改动时，`traffic_get` 会显示一行 `=== REWRITTEN ===` 并列出规则 id。该行说明显示的值是原始值。
- `traffic_search` 只搜索原始值。它永远找不到规则写入的值。

规则未被应用的原因会记入追踪，例如 `not rewritten: binary`、`not rewritten: stream` 或 `not rewritten: snapshot capacity`。

### 流：SSE 与 WebSocket

- **SSE**（`text/event-stream`）：状态与头部在流开始时（SSEStart）被重写，因为它们只发送一次。后续事件帧原样通过。
- **WebSocket**：不重写。捕获库在升级已完成之后才调用其 start 钩子，且在请求与响应钩子运行之前就短路了升级，
  因此握手状态与头部无法修改。帧原样通过。该交换被追踪为 `not rewritten: stream`。

### 大响应

go-mitmproxy 对 5 MiB 及以上的正文不会调用响应钩子（其 `StreamLargeBodies` 默认值）。这类响应原样转发给客户端，
不会被完整记录，也不会对其运行任何响应规则。

### 快照限制

每个带重写追踪的交换（至少有一条规则匹配并产生了一行：已应用、已跳过或失败）会在内存中保留原始副本直到结束。限制：

| 限制 | 值 |
|---|---|
| 持有原始请求的条目 | 1024 |
| 这些条目占用的字节 | 64 MiB |
| 墓碑（数据已释放的槽位） | 4096 |
| 活跃流槽位可被转为墓碑的时间（见下） | 15 分钟 |

没有空间时，请求不会被重写。若有空闲墓碑槽位，交换被追踪为 `not rewritten: snapshot capacity`；
当墓碑表已满时，请求被拒绝且完全没有追踪行（该拒绝会被计数并记录日志，每分钟最多一次）。
已结束流的槽位在其连接关闭时清扫（每秒最多一次），在有槽位存在时至少每分钟一次。15 分钟 TTL 绝不删除活跃流的槽位：
超过之后，若新预订需要空间，该槽位可被转换为墓碑。

<a id="replay"></a>

### 重放

`POST /api/traffic/replay` 通过录制代理发送编辑后的请求，使该交换被捕获到流量中，但**默认绕过捕获重写规则**
（`apply_rules: false`）。要对重放运行已启用的捕获规则并像捕获流量那样追踪它们，请用 `"apply_rules": true` 选择性开启
（或在重放面板中勾选 **Apply capture rewrite rules**）。

当 `apply_rules` 为 false 时，`traffic.Replay` 会在内存注册表中注册一个一次性随机 32 字节十六进制 nonce，
附加内部头部 `X-ARTEX-Replay-Nonce: <nonce>`，并在调用返回时移除该 nonce。捕获代理在请求钩子中无条件剥离
`X-ARTEX-Replay-Nonce`，因此目标永远看不到它；只有与已注册 nonce 匹配的值才会同时绕过请求与响应规则阶段，
任何伪造的头部都会被剥离并忽略。

### 统计

`GET /api/traffic` 包含一个 `rewrite` 对象，暴露代理自启动以来的 `RewriteStats` 计数器：
`large_responses`、`capacity_refusals`、`tombstone_drops`、`conversions` 与 `sweeps`。

### 流量列表

`GET /api/traffic` 返回的每个交换都携带 `"rewritten": true|false`，通过对 `exchange_rewrites` 中
`outcome = 'applied'` 的行做 `EXISTS` 检查计算（被跳过或失败的规则不会把交换标记为重写）。

`GET /api/traffic` 接受可选的 `rewritten` 查询参数：

- `all`（省略或无法识别时的默认值）：返回所有交换。
- `rewritten`（别名 `true`）：只返回至少有一行已应用重写的交换。
- `original`（别名 `false`）：只返回没有已应用重写行的交换。

该过滤器与 `host`、`method`、`path`、`status`、`q`、`body`、`resp_min` 与 `resp_max` 以 `AND` 组合，
`total` 与分页反映过滤后的集合。流量页在既有过滤器旁展示该过滤器，并在被重写的行上渲染 `Rewritten` 徽章。

### 任务归档（v2）

任务归档把捕获的流量导出到 `traffic/traffic.json`，使用**格式版本 2**：

- 每个 `ArchiveExchange` 携带可选的 `rewritten`（`bool`）与 `rewrite_rule_ids`（`[]int64`），与 `RewriteInfo` 一致
  （仅已应用行，升序排序、去重）。没有已应用重写的交换省略这两个字段。
- 输出保持确定性：交换按 `(ts, id)` 排序，`rewrite_rule_ids` 排序且去重，`blobs` 也排序，使同一数据的重复导出产生
  逐字节相同的 `traffic.json`。
- `ImportArchive` 接受版本 1 与 2，拒绝其他版本。版本 1 条目以未重写、无规则 ID 的方式导入。
  标记 `rewritten: true` 的版本 2 条目会为每个不同的规则 ID 在 `exchange_rewrites` 中重建最小的已应用行
  （`phase = 'archived'`、`outcome = 'applied'`、`reason = 'archived'`、`rule_snapshot = NULL`），
  （当 `rewrite_rule_ids` 为空时则重建一行 `rule_id` 为 `NULL` 的记录），从而在不伪造规则快照或请求/响应阶段的前提下，
  保留 `RewriteInfo`、`traffic_get` 的 `=== REWRITTEN ===` 头部、证据绑定来源信息与流量列表过滤器。
  导入时已存在的热数据行始终优先。