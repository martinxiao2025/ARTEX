# 捕获代理重写规则

重写规则匹配通过捕获代理的请求或响应并描述
如何更改它：方法、路径和查询、标题、正文、状态代码。

**状态：捕获代理将启用的规则应用于 HTTP 流量（请求和响应阶段），
记录它做了什么，标记绑定证据快照，支持每次重放规则选择，携带
流量存档 v2 中的重写出处，公开重写计数器和重写的 filter/flag
`GET /api/traffic`，并在流量页面上显示过滤器和徽章。** 尚未在此更改中：
规则管理 Web UI。参见[抓包代理中的应用](#捕获代理中的应用)
涵盖哪些内容以及未涵盖哪些内容。

规则是为操作员提供方便，而不是安全控制：失败的规则将导致
消息未更改（打开失败）。

## 规则

|领域 |意义|
|---|---|
| `name` |必需的。 |
| `enabled` |无论请求如何，规则都会被创建为禁用。通过切换或更新启用它。 |
| `phase` | `request` 或 `response`。 |
| `priority` |规则按优先级升序运行，然后 id 升序运行：优先级最高的最后运行并获胜。每个规则都会看到前一个规则的输出。 |
| `matchers` |对象，见下文。 |
| `actions` |数组，至少一个，见下文。 |
| `note` |自由文本。 |

### 匹配器

规则的所有匹配器都必须成立。缺席的匹配器是正确的。

|匹配器|相|意义|
|---|---|---|
| `methods` |两者 |方法列表，不区分大小写。 |
| `host` |两者 |不带端口的主机名，不区分大小写：确切的名称或后缀 glob `*.example.com`（与 `example.com` 不匹配）。没有其他通配符。 |
| `url_regex` |两者 |应用于路径和查询。 |
| `headers` |两者 |请求标头中的 `{name, value_regex}` 列表。名称不区分大小写；空的 `value_regex` 测试存在。 |
| `body_regex` |两者 |应用于请求正文。 |
| `status` |回应 |代码 (`404`) 或类 (`4xx`) 列表，其中任何一个。 |
| `resp_headers` |回应 |就像`headers`，关于响应。 |
| `resp_body_regex` |回应 |应用于响应主体。 |

在响应阶段，请求匹配器会看到发送到目标的请求，即：
在请求阶段规则之后。

正则表达式使用 Go 的 `regexp` 语法 (RE2)。

### 行动

|行动|相|领域 |效果|
|---|---|---|---|
| `set_method` |请求 | `value` |替换方法。 `CONNECT` 被拒绝。 |
| `set_path_query` |请求 | `value` |替换路径和查询。必须以 `/` 开头。 |
| `replace_url` |请求 | `regex`, `value` |仅在路径和查询上进行正则表达式替换。 |
| `delete_header` |两者 | `name` |删除标头的每个值。 |
| `set_header` |两者 | `name`, `value` |将标头的每个值替换为 1。 |
| `replace_header` |两者 | `name`、`regex`、`value` |每个值的正则表达式替换。 |
| `set_body` |两者 | `value` |替换本体。 |
| `replace_body` |两者 | `regex`, `value` |主体上的正则表达式替换。 |
| `set_status` |回应 | `value` |替换状态代码：200 到 599，204 和 304 除外。

在替换中，`value` 是模板：`$1` 或 `${name}` 插入捕获组。

在规则中，操作以固定顺序运行，无论它们列出的顺序如何：方法和 URL，
`delete_header`、`set_header` 和 `replace_header`（按列出的顺序）、正文、状态。一条规则是
原子性：如果一项操作失败，则该规则的所有操作均不适用。

规则永远不能更改方案、主机或端口。这些标头目标被拒绝：`Host`，
`Content-Length`, `Transfer-Encoding`, `Connection`, `Keep-Alive`, `TE`, `Trailer`, `Expect`,
`Upgrade` 和每个 `Proxy-*` 标头。标头值不能包含换行符或 NUL 字节。

读取或重写正文的规则将被整个跳过，包括其标头、URL 和状态操作，
当该主体是二进制的、大于 1 MiB 且已压缩时（`Content-Encoding` 除 `identity` 之外），
已流式传输，或按协议不存在（响应 `HEAD`，状态 1xx、204 或 304）。

### 敏感动作

标记为 `"sensitive": true` 的操作将其 `value` 保留在每个 API 响应之外。读取返回
不带 `value` 和带 `"value_set": true` 的操作。

更新时，不带 `value` 发送的敏感操作将保留存储的值（前提是存储的值已存储）
规则只有一个敏感操作，具有相同的类型、标头名称（不区分大小写）和
`regex`，无论其位置如何：可以重新排序操作而不发送其值。当
存储的规则没有这样的动作，或者有几个（相同类型，相同名称，相同`regex`），更新是
使用 HTTP 400 拒绝，并且必须再次发送该值。显式的 `"value": ""` 是一个值。

存储的敏感值不会写入新的目标。当更新保留至少一个
存储的值，`host` 匹配器必须保持相同（比较时不区分大小写）；否则
更新被 HTTP 400 拒绝，并且必须再次发送或清除该值。 `url_regex`
匹配器不是此比较的一部分，这是可接受的限制：保留的值遵循以下规则：
`url_regex` 在同一主机上发生变化。

该标志仅涵盖操作的值。匹配器没有被屏蔽。一个动作赋予的值
URL（标记为敏感或不敏感）作为 URL 的一部分发送到目标。

## 限制

|限制|价值|
|---|---|
|规则| 100 个，其中 50 个已启用 |
|正则表达式 | 1 KiB |
|价值或替换模板| 1 MiB |

超过限制的请求将被拒绝，并返回 HTTP 400。

## API

所有路由都需要管理员令牌，就像 `/api` 的其余部分一样。

|路线 |效果|
|---|---|
| `GET /api/traffic/rewrite-rules` |按执行顺序 `{"rules": [...]}`。 |
| `POST /api/traffic/rewrite-rules` |创建规则（禁用）。 |
| `PUT /api/traffic/rewrite-rules/{id}` |替换规则。 |
| `DELETE /api/traffic/rewrite-rules/{id}` |删除一条规则。 |
| `POST /api/traffic/rewrite-rules/{id}/toggle` |身体`{"enabled": true}`。 |

验证拒绝的规则或达到限制，答案为 400；未知 ID 回答 404。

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

响应中的规则在启用但未运行时也会携带 `load_error`
快照（例如当前验证拒绝的旧版本保存的规则），以及
`last_error` (`class`, `at`, `count`) 获取最近的运行时错误。 `last_error` 保存在
内存并在重新启动时丢失。

规则永远不会作为代理工具公开。

## 存储

规则位于 PostgreSQL 表 `traffic_rewrite_rules` 中（迁移
`0005_traffic_rewrite_rules.sql`）。它们是全局配置，不是任务的一部分
存档。 `matchers` 和 `actions` 列使用实例密钥进行静态加密，
与其他存储的机密一样：没有 `keys/secret.key` （或 `ARTEX_SECRET_KEY`）的数据库备份
无法恢复它们，并且 ARTEX 拒绝在无法打开它们的密钥下启动。

服务器在启动时和每条规则之后将启用的规则编译成不可变的快照
更改，并将其交给代理而无需重新启动。

## 捕获代理中的应用

代理分两个阶段将快照应用于每个交换。请求阶段在
请求被发送到目标；响应阶段在响应返回到之前运行
客户。每个规则都会看到前一个规则的输出。仅阶段与步骤匹配的规则
运行，失败的规则将保留消息原样（失败打开）。

### 记录了什么

对于重写的交换，记录保留客户端发送的请求和响应
目标发送了它。重写的值不会作为交易所的原始数据存储。

- 运行的每个操作（应用、跳过或失败）都写入 SQLite 表中
  `exchange_rewrites`，在与交易所本身相同的交易中，具有规则ID，副本
  应用的规则、行动、结果和原因。
- 之前的值保留为 SHA-256。后值保留为值本身，内联或
  当 blob 存储很大时，其值为 SHA-256。敏感行为既不存储价值也不存储
  普通散列：不存储其后值，当密钥为时，它留下的散列是带密钥的 HMAC
  可用（否则为空）。相同的 HMAC 适用于敏感操作字段上的后续操作
  写道。
- `traffic_get` 显示 `=== REWRITTEN ===` 行，命名交换更改时的规则 id。
  该行表示显示的值是原始值。
- `traffic_search` 仅搜索原始值。它永远找不到规则写入的值。

未应用规则的原因记录在跟踪中，例如 `not rewritten: binary`，
`not rewritten: stream` 或 `not rewritten: snapshot capacity`。

### 流：SSE 和 WebSocket

- **SSE** (`text/event-stream`)：状态和标头在流开头重写
  (SSEStart)，因为它们被发送一次。稍后的事件框架保持不变。
- **WebSocket**：未重写。捕获库在升级后调用其启动钩子
  已经完成了，并且它在请求和响应挂钩运行之前短路了升级，所以
  握手状态和标头无法更改。帧通过不变。交换是
  追踪到`not rewritten: stream`。

### 反应热烈

go-mitmproxy 不会调用 5 MiB 或更多主体的响应挂钩（其 `StreamLargeBodies`
默认）。此类响应会原封不动地转发给客户端，并且不会完整记录，并且不会
响应规则在其上运行。

### 快照限制

每个具有重写跟踪的交换（至少有一个规则匹配并生成一行：已应用、跳过或失败）都会在内存中保留原始副本，直到完成。限制：

|限制|价值|
|---|---|
|持有原始请求的条目| 1024 | 1024
|这些条目所持有的字节数 | 64 MiB |
|墓碑（已发布数据的老虎机）| 4096 |
|直播流的时间段可以变成墓碑的时间（见下文）| 15 分钟 |

当没有空间时，请求不会被重写。当墓碑槽空闲时，交易被追踪到 `not rewritten: snapshot capacity`；当逻辑删除表已满时，请求将被拒绝，根本没有任何跟踪行（对拒绝进行计数和记录，最多每分钟一次）。
当连接关闭时（每秒最多一次），完成流的槽会被扫描
当有空位时，至少每分钟一次。 15 分钟的 TTL 永远不会删除直播流的时段：过去了，
如果新的预订需要该房间，则该空位可以转换为墓碑。

### 重播

`POST /api/traffic/replay` 通过记录代理发送编辑后的请求，因此交换是
在流量中捕获，但**默认情况下绕过捕获重写规则** (`apply_rules: false`)。至
针对重播运行启用的捕获规则并像捕获流量一样跟踪它们，选择加入
`"apply_rules": true`（或在“重播”面板中选中“**应用捕获重写规则**”）。

当 `apply_rules` 为 false 时，`traffic.Replay` 在一个随机数中注册一个一次性随机 32 字节十六进制随机数。
内存注册表，附加内部标头 `X-ARTEX-Replay-Nonce: <nonce>`，并删除
调用返回时的随机数。捕获代理无条件地剥离 `X-ARTEX-Replay-Nonce`
请求挂钩，以便目标永远不会看到它；只有与注册的随机数匹配的值才会绕过两者
请求和响应规则阶段，而任何伪造的标头都会被剥离和忽略。

### 统计数据

`GET /api/traffic` 包含一个 `rewrite` 对象，暴露代理的 `RewriteStats` 计数器，因为
开始：`large_responses`、`capacity_refusals`、`tombstone_drops`、`conversions` 和 `sweeps`。

### 交通清单

`GET /api/traffic` 返回的每个交换都带有 `"rewritten": true|false`，由
`EXISTS` 针对 `exchange_rewrites` 检查包含 `outcome = 'applied'` 的行（已跳过或失败
规则不会将交换标记为重写）。

`GET /api/traffic` 接受可选的 `rewritten` 查询参数：

- `all`（省略或无法识别时默认）：返回所有交换。
- `rewritten`（别名 `true`）：仅返回至少有一个已应用重写行的交换。
- `original`（别名 `false`）：仅返回未应用重写行的交换。

该滤波器与 `host`、`method`、`path`、`status`、`q`、`body`、`resp_min` 和
`resp_max` 使用 `AND`，`total` 和分页反映过滤后的集合。流量页面显示
现有过滤器旁边的过滤器，并在重写的行上呈现 `Rewritten` 徽章。

### 任务档案（v2）

任务存档使用 **格式版本 2** 将捕获的流量导出到 `traffic/traffic.json`：

- 每个 `ArchiveExchange` 携带可选的 `rewritten` (`bool`) 和 `rewrite_rule_ids` (`[]int64`)，
  匹配 `RewriteInfo`（仅应用行，升序排序，不同）。没有申请的交易所
  重写省略这两个字段。
- 输出保持确定性：交换按 `(ts, id)` 排序，`rewrite_rule_ids` 排序
  并且不同，并且 `blobs` 已排序，因此重新导出相同的数据会产生字节相同的数据
  `traffic.json`.
- `ImportArchive` 接受版本 1 和 2，拒绝任何其他版本。版本 1 条目导入
  未重写，没有规则 ID。版本 2 条目标记为 `rewritten: true` 重建最小
  `exchange_rewrites` 中应用的行（`phase = 'archived'`、`outcome = 'applied'`、
  `reason = 'archived'`、`rule_snapshot = NULL`）对于每个不同的规则 ID（或单个 `NULL`
  `rule_id` 行（当 `rewrite_rule_ids` 为空时），保留 `RewriteInfo`、`traffic_get` 的
  `=== REWRITTEN ===` 标头、证据绑定来源和流量列表过滤器，无需
  生成规则快照或 request/response 阶段。现有的热行总是在导入时获胜。
