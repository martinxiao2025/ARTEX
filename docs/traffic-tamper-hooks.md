# 受限的 Go 篡改钩子（P4.2 — PR1 后端、API 与追踪）

ARTEX 支持可选的、**仅限运维人员**使用的 HTTP 篡改钩子，用受限的、确定性的 Go 子集编写——**不依赖 Python 运行时**、
**不依赖外部解释器**。钩子在捕获代理中运行，位于每个阶段（`request` 或 `response`）的声明式重写规则之后，
任何错误都 fail-open，并把字段级差异记录到 SQLite 的 `exchange_rewrites` 中。

## 总开关与权限

- **总开关（`ARTEX_TAMPER_HOOKS_ENABLED=1`，默认关闭）**：未设置或为假时，**不加载任何钩子**到捕获代理，代理走未改变的基线路径。
- **仅限运维人员**：钩子是全局管理员配置，只通过 `/api/traffic/hooks*` 管理，**从不作为智能体工具暴露**。
- **创建即禁用**：每个钩子创建时都是 `enabled: false`，必须通过开关或更新显式启用。
- **静态加密存储**：`traffic_tamper_hooks` 与 `traffic_tamper_hook_versions`（迁移 `0011_traffic_tamper_hooks.sql`）上的
  `source` 与 `matchers` 使用 `internal/data/db/secrets.go`（AES-256-GCM）静态加密，因为钩子可能包含硬编码的签名密钥或令牌。

## 执行顺序、失败模式与限制

- **顺序**：按阶段（`priority ASC, id ASC`），**声明式重写规则先执行**，随后**篡改钩子**看到的是规则处理后的消息。
- **匹配器预过滤**：钩子复用完全相同的 `internal/traffic/rewrite` 匹配器（`methods`、`host`、`url_regex`、`headers`、`body_regex`、`status`、`resp_headers`、`resp_body_regex`）。不匹配的交换永不调用 VM。
- **仅 fail-open（0.7）**：任何返回的错误、panic、超时、步数上限、内存上限或禁止的 HTTP 变更，都会**原子性地回滚该钩子的全部变更**，
  原样放行钩子前的消息，在 `exchange_rewrites` 中记录一行 `outcome='error'` 的追踪记录并带上原因（`panic`、`timeout`、`step_limit`、
  `memory_limit`、`forbidden_mutation`、`forbidden_method`、`invalid_url`、`invalid_status`、`forbidden_header`、`invalid_header`、
  `body_too_large`、`hook_error`），并更新内存中的 `last_error`（`class`、`at`、`count`）。
- **跳过的消息**：
  - **0.7 中不修改二进制正文**（`not rewritten: binary`）。
  - 大于 **1 MiB** 的正文（`not rewritten: body too large`）、压缩正文（`Content-Encoding` 不是 `identity`）、
    WebSocket 升级、SSE 响应正文，以及 ≥ 5 MiB 的响应（`StreamLargeBodies`）都会被跳过。
- **被标记的字段保持遮蔽**：若某条 `sensitive: true` 重写规则在本阶段较早写入了某字段，该字段后续任何钩子追踪行只输出
  键控 HMAC 指纹，绝不存储明文 `after_inline`/`after_blob`。

### 资源与存储上限

| 限制 | 默认值 |
|---|---|
| 单钩子墙钟超时 | `25 ms` |
| 单阶段累计钩子超时 | `100 ms` |
| 单次调用 CPU 步数预算 | `100,000` 步 |
| 单次调用内存分配预算 | `4 MiB` |
| 调用深度 | `32` |
| 正则模式大小 | `1 KiB`（RE2） |
| 源码大小 | `64 KiB` |
| 正文大小 | `1 MiB` |
| 存储 / 启用的钩子 | 共 `50` 个 / 启用 `20` 个 |
| 保留版本历史 | 每个钩子最新 `20` 个版本 |

## Go 子集规范

钩子用 Go 标准 `go/parser` 解析，必须声明 `package hook`。它们**不是**完整的惯用 Go；只支持下文列出的确切语法、
字段与虚拟标准库函数。

### 入口

- 请求阶段（`phase: "request"`）：
  ```go
  package hook
  func OnRequest(req *Request) error
  ```
- 响应阶段（`phase: "response"`）：
  ```go
  package hook
  func OnResponse(req *Request, resp *Response) error
  ```
  在 `OnResponse` 中，`req` 持有发送给目标时的请求的隔离副本：字段赋值（`req.Method`、`req.Path`、`req.RawQuery`、`req.Body`、`req.Headers`）
  与变更方法（`req.SetHeader`、`req.AddHeader`、`req.DelHeader`）会以 `forbidden_mutation` 失败，而直接写 map/slice 元素
  （如 `req.Headers[k] = ...`、`delete(req.Headers, k)` 或 `req.Body[0] = ...`）只修改 VM 副本，会被丢弃，不影响线上交换或追踪。

### 允许的语法

- 包级 `import`、`const`（基本字面量 / bool / 一元 `-`），以及辅助 `func` 定义（无接收者、无 `init()`、无包级 `var`、无 `type` 声明）。
- 语句：`:=`、`=`、`+=`、`-=`、`++`、`--`、局部 `var`、`if` / `else if` / `else`、`for`（C 风格、仅条件、无限 `for {}`，
  以及 `for k, v := range ...`，**map 键按字典序排序**）、`break`、`continue`、`return`。
- 表达式：字面量（`int`、`float`、`string`、`rune`、`bool`、`nil`）、一元（`!`、`-`、`+`）、二元（`+`、`-`、`*`、`/`、`%`、`==`、`!=`、`<`、`<=`、`>`、`>=`、`&&`、`||`）、
  索引（`x[i]`、`m[k]`、comma-ok `v, ok := m[k]`）、切片（`x[lo:hi]`）、复合字面量（`[]byte{...}`、`[]any{...}`、`map[string]any{...}`）、
  类型转换（`[]byte(s)`、`string(b)`、`int(x)`、`int64(x)`、`float64(x)`、`byte(x)`）、类型断言（`v, ok := x.(T)`，
  支持 `string`、`bool`、`int`/`int64`、`float64`、`[]byte`、`[]any`、`map[string]any`）。
- 集合：`[]byte`、`[]any`、`map[string]any`（`Headers` 与 `url.ParseQuery` 另支持 `map[string][]string`）。
- 允许的内建函数：`len`、`cap`、`append`、`make`、`delete`、`string`、`int`、`int64`、`float64`、`byte`、`panic`。

### 禁止的构造（校验时以 HTTP 400 拒绝）

- 禁止的导入：`os`、`io`、`io/fs`、`net`、`net/http`、`os/exec`、`syscall`、`unsafe`、`reflect`、`time`、`math/rand`、`crypto/rand`、`fmt`、`sort`，
  或下文封闭白名单之外的任何包；点（`.`）与空白（`_`）导入。
- 禁止的语法：`go`（goroutine）、`chan` / `select`、`defer`、`goto`、`switch`、`func(...)` 匿名函数字面量、`&`（取地址）、`init()`、包级 `var`、自定义 `type` / 方法。
- 禁止的内建函数：`recover`、`print`、`println`、`close`、`complex`、`real`、`imag`、`new`。

### `Request` 与 `Response` API

| 类型 | 字段 / 方法 | 访问 | 说明 |
|---|---|---|---|
| `*Request` | `Scheme`、`Host`、`Port`（`string`） | **只读** | 尝试赋值会原子性失败（`forbidden_mutation`） |
| `*Request` | `Method`、`Path`、`RawQuery`（`string`） | 读写（`OnRequest`），只读（`OnResponse`） | 拒绝 `CONNECT`；`Path` 必须以 `/` 开头 |
| `*Request` | `Headers`（`map[string][]string`） | 读写（`OnRequest`），只读（`OnResponse`） | 禁止的头（`Host`、`Content-Length`、`Transfer-Encoding`、`Connection`、`Keep-Alive`、`TE`、`Trailer`、`Expect`、`Upgrade`、`Proxy-*`、`X-ARTEX-Replay-Nonce`）以及含 CRLF/NUL 的值会原子性拒绝 |
| `*Request` | `Body`（`[]byte`） | 读写（`OnRequest`），只读（`OnResponse`） | 上限 1 MiB；变更会剥离 `Content-Length`、`ETag`、`Content-MD5`、`Content-Encoding` |
| `*Request` / `*Response` | `GetHeader(name) string`、`SetHeader(name, val)`、`AddHeader(name, val)`、`DelHeader(name)` | 方法 | 规范化头键名 |
| `*Response` | `Status`（`int`） | 读写（`OnResponse`） | 必须为 `200..599`，排除 `204` 与 `304` |
| `*Response` | `Headers`（`map[string][]string`）、`Body`（`[]byte`） | 读写（`OnResponse`） | 相同的头部与 1 MiB 正文不变式 |

### 允许的虚拟标准库包与函数

- `strings`：`Contains`、`HasPrefix`、`HasSuffix`、`Index`、`TrimPrefix`、`TrimSuffix`、`ToLower`、`ToUpper`、`TrimSpace`、`ReplaceAll`、`Split`（返回字符串的 `[]any`）、`Join`、`Repeat`。
- `bytes`：`Contains`、`HasPrefix`、`HasSuffix`、`Equal`、`Index`、`TrimSpace`、`ToLower`、`ToUpper`、`ReplaceAll`、`Repeat`。
- `encoding/json`：`Decode(b []byte) (any, error)`、`Marshal(v any) ([]byte, error)`（确定性排序对象键）。
- `encoding/base64`：`EncodeToString`、`DecodeString`、`URLEncodeToString`、`URLDecodeString`。
- `encoding/hex`：`EncodeToString`、`DecodeString`。
- `net/url`：`QueryEscape`、`QueryUnescape`、`ParseQuery`、`EncodeQuery`。
- `regexp`：`MatchString`、`FindString`、`ReplaceAllString`（RE2，模式 ≤ 1 KiB）。
- `crypto/sha256`：`Sum256`、`Sum256Hex`。
- `crypto/hmac`：`SHA256(key, data)`、`SHA256Hex(key, data)`。
- `strconv`：`Atoi`、`Itoa`、`ParseBool`、`FormatBool`。
- `errors`：`New`。

## 管理 API 与 SQLite 追踪

所有路由都需要管理员令牌：

| 路由 | 行为 |
|---|---|
| `GET /api/traffic/hooks` | 按执行顺序（`priority ASC, id ASC`）列出钩子，含 `version`、`load_error`、`last_error` 与 `enabled_by_env`。 |
| `POST /api/traffic/hooks` | 校验 AST 与匹配器（出错返回 400），创建一个禁用的钩子（`version: 1`）。 |
| `PUT /api/traffic/hooks/{id}` | 校验并更新钩子，递增 `version` 并追加到 `traffic_tamper_hook_versions`。 |
| `DELETE /api/traffic/hooks/{id}` | 删除钩子并级联删除其版本历史。 |
| `POST /api/traffic/hooks/{id}/toggle` | 请求体 `{"enabled": true|false}`。 |
| `GET /api/traffic/hooks/{id}/versions` | 按最新优先列出已存储的修订版本。 |
| `POST /api/traffic/hooks/{id}/rollback` | 请求体 `{"version": N}`；把修订版本 `N` 作为新的单调递增版本恢复。 |
| `POST /api/traffic/hooks/dry-run` | 对合成的 `request`/`response` 执行已存储（`hook_id`）或内联（`phase`、`matchers`、`source`）的钩子，不触碰真实流量。 |

在 SQLite 中，`exchange_rewrites` 新增 `source_kind`（`'rule'` | `'hook'`）、`hook_id` 与 `hook_version`。钩子追踪行的
`rule_snapshot` 中存储紧凑的元数据 JSON（`{"kind":"hook","id":...,"name":...,"version":...,"sha256":...}`，绝不为每次交换存完整源码），
并在 `exchanges`/`exchange_bodies` 中保留原始客户端/目标数据。