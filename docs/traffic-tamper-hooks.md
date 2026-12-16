# 受约束的 Go 篡改挂钩（P4.2 — PR1 后端、API 和跟踪）

ARTEX 支持选择加入、**仅限操作员** HTTP 篡改钩子，这些钩子是用 Go 的受约束、确定性子集编写的，**没有 Python 运行时**并且**没有外部解释器依赖**。在每个阶段（`request` 或 `response`）中的声明性重写规则之后，挂钩在捕获代理内运行，出现任何错误时都会失败，并将字段级差异记录到 SQLite `exchange_rewrites` 中。

## 终止开关和权限

- **终止开关（`ARTEX_TAMPER_HOOKS_ENABLED=1`，默认情况下关闭）**：当未设置或为 false 时，**零挂钩将**加载到捕获代理上，并且代理遵循未更改的基线路径。
- **仅限操作员**：挂钩是仅通过 `/api/traffic/hooks*` 管理的全局管理配置，并且**永远不会作为代理工具公开**。
- **创建禁用**：每个钩子都是使用 `enabled: false` 创建的，并且必须通过切换或更新显式启用。
- **静态密封**：`traffic_tamper_hooks` 和 `traffic_tamper_hook_versions`（迁移 `0011_traffic_tamper_hooks.sql`）上的 `source` 和 `matchers` 均使用 `db/secrets.go` (AES-256-GCM) 进行静态加密，因为挂钩可能包含硬编码的签名密钥或令牌。

## 执行顺序、故障模式和限制

- **顺序**：每个阶段 (`priority ASC, id ASC`)，**声明性重写规则首先运行**，然后 **篡改挂钩** 查看规则后消息。
- **匹配器预过滤器**：挂钩重用精确的 `traffic/rewrite` 匹配器（`methods`、`host`、`url_regex`、`headers`、`body_regex`、`status`、`resp_headers`、`resp_body_regex`）。不匹配的交换永远不会调用VM。
- **仅限失败打开 (0.7)**：任何返回的错误、恐慌、超时、步长限制、内存限制或禁止的 HTTP 突变 **以原子方式回滚该钩子的所有突变**，传递预钩子消息不变，在 `exchange_rewrites` 中记录 `outcome='error'` 跟踪行，并注明原因（`panic`、`timeout`、`step_limit`、 `memory_limit`、`forbidden_mutation`、`forbidden_method`、`invalid_url`、`invalid_status`、`forbidden_header`、`invalid_header`、`body_too_large`、`hook_error`），并更新内存中的 `last_error`（`class`、`at`、 `count`）。
- **跳过的消息**：
  - **二进制体在 0.7** (`not rewritten: binary`) 中不会被修改。
  - 大于 **1 MiB** (`not rewritten: body too large`) 的正文、压缩正文（除 `identity` 之外的 `Content-Encoding`）、WebSocket 升级、SSE 响应正文以及 ≥ 5 MiB (`StreamLargeBodies`) 的响应将被跳过。
- **受污染的字段保持屏蔽**：如果 `sensitive: true` 重写规则在此阶段的早期写入字段，则该字段的任何后续挂钩跟踪行仅发出键控的 HMAC 指纹，并且从不存储明文 `after_inline`/`after_blob`.

### 资源和存储限制

|限制|默认 |
|---|---|
|每个挂钩挂钟超时 | `25 ms` |
|每阶段累计挂钩超时 | `100 ms` |
|每次调用的 CPU 步骤预算 | `100,000` 步骤 |
|每次调用的内存分配预算| `4 MiB` |
|通话深度| `32` |
|正则表达式模式大小 | `1 KiB` (RE2) |
|来源尺寸| `64 KiB` |
|机身尺寸| `1 MiB` |
|存储/启用的钩子 | `50` 总计 / `20` 已启用 |
|保留版本历史| `20` 每个钩子的最新版本 |

## Go 子集规范

Hooks 使用 Go 的标准 `go/parser` 进行解析，并且必须声明 `package hook`。它们**不是**完全惯用的 Go；仅支持下面的确切语法、字段和虚拟 stdlib 函数。

### 入口点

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
  在 `OnResponse` 中，`req` 保存发送到目标的请求的独立副本：字段分配（`req.Method`、`req.Path`、`req.RawQuery`、`req.Body`、`req.Headers`）和变异器方法（`req.SetHeader`、`req.AddHeader`、`req.DelHeader`）会因 `forbidden_mutation` 而失败，而直接map/slice 元素写入（例如 `req.Headers[k] = ...`、`delete(req.Headers, k)` 或 `req.Body[0] = ...`）仅改变 VM 副本并被丢弃，而不影响线路交换或跟踪。

### 允许的语法

- 包级 `import`、`const`（基本文字 / bool / 一元 `-`）和帮助程序 `func` 定义（无接收器、无 `init()`、无包级 `var`、无 `type` 声明）。
- 语句：`:=`、`=`、`+=`、`-=`、`++`、`--`、本地 `var`、`if` / `else if` / `else`、`for`（C 风格、仅限条件、无限 `for {}` 和`for k, v := range ...` 具有**按字典顺序排序的映射键**)、`break`、`continue`、`return`。
- 表达式：文字 (`int`、`float`、`string`、`rune`、`bool`、`nil`)、一元 (`!`、`-`、`+`)、二进制 (`+`、`-`、`*`) `/`, `%`, `==`, `!=`, `<`, `<=`, `>`, `>=`, `&&`, `||`), 索引 (`x[i]`, `m[k]`, 逗号-ok `v, ok := m[k]`)、切片 (`x[lo:hi]`)、复合文字 (`[]byte{...}`、`[]any{...}`、`map[string]any{...}`)、类型转换 (`[]byte(s)`、`string(b)`、`int(x)`、`int64(x)`、`float64(x)`、`byte(x)`)、类型断言（`v, ok := x.(T)` 表示 `string`、`bool`、`int`/`int64`、`float64`、`[]byte`、`[]any`、`map[string]any`）。
- 集合：`[]byte`、`[]any`、`map[string]any`（加上 `map[string][]string` 用于 `Headers` 和 `url.ParseQuery`）。
- 允许的内置函数：`len`、`cap`、`append`、`make`、`delete`、`string`、`int`、`int64`、`float64`、`byte`、`panic`。

### 禁止的构造（在验证时被拒绝，并显示 HTTP 400）

- 禁止进口：`os`、`io`、`io/fs`、`net`、`net/http`、`os/exec`、`syscall`、`unsafe`、`reflect`、`time`、`math/rand`、`crypto/rand`、`fmt`、 `sort`，或下面封闭允许列表之外的任何软件包；点 (`.`) 和空白 (`_`) 导入。
- 禁止语法：`go`（goroutines）、`chan` / `select`、`defer`、`goto`、`switch`、`func(...)` 匿名文字、`&`（地址）、`init()`、包级 `var`、自定义 `type` / 方法。
- 禁止的内置函数：`recover`、`print`、`println`、`close`、`complex`、`real`、`imag`、`new`。

### `Request` 和 `Response` API

|类型 |领域/方法|访问 |笔记|
|---|---|---|---|
| `*Request` | `Scheme`、`Host`、`Port` (`string`) | **只读** |尝试自动分配失败 (`forbidden_mutation`) |
| `*Request` | `Method`、`Path`、`RawQuery` (`string`) | R/W (`OnRequest`), R/O (`OnResponse`) | `CONNECT` 被拒绝； `Path` 必须以 `/` 开头 |
| `*Request` | `Headers` (`map[string][]string`) | R/W (`OnRequest`)、R/O (`OnResponse`) |禁止的标头（`Host`、`Content-Length`、`Transfer-Encoding`、`Connection`、`Keep-Alive`、`TE`、`Trailer`、`Expect`、`Upgrade`、`Proxy-*`、`X-ARTEX-Replay-Nonce`）和 CRLF/NUL 值被自动拒绝 |
| `*Request` | `Body` (`[]byte`) | R/W (`OnRequest`), R/O (`OnResponse`) |上限为 1 MiB；突变条 `Content-Length`、`ETag`、`Content-MD5`、`Content-Encoding` |
| `*Request` / `*Response` | `GetHeader(name) string`、`SetHeader(name, val)`、`AddHeader(name, val)`、`DelHeader(name)` |方法 |规范化标头键 |
| `*Response` | `Status` (`int`) | R/W (`OnResponse`) |必须是 `200..599`，不包括 `204` 和 `304` |
| `*Response` | `Headers` (`map[string][]string`), `Body` (`[]byte`) | R/W (`OnResponse`) |相同的标头和 1 MiB 主体不变量 |

### 允许的虚拟标准库包和函数

- `strings`: `Contains`, `HasPrefix`, `HasSuffix`, `Index`, `TrimPrefix`, `TrimSuffix`, `ToLower`, `ToUpper`, `TrimSpace`, `ReplaceAll`, `Split` (返回字符串 `[]any`), `Join`、`Repeat`。
- `bytes`: `Contains`, `HasPrefix`, `HasSuffix`, `Equal`, `Index`, `TrimSpace`, `ToLower`, `ToUpper`, `ReplaceAll`, `Repeat`.
- `encoding/json`：`Decode(b []byte) (any, error)`，`Marshal(v any) ([]byte, error)`（确定性地对对象键进行排序）。
- `encoding/base64`: `EncodeToString`, `DecodeString`, `URLEncodeToString`, `URLDecodeString`.
- `encoding/hex`: `EncodeToString`, `DecodeString`.
- `net/url`: `QueryEscape`, `QueryUnescape`, `ParseQuery`, `EncodeQuery`.
- `regexp`：`MatchString`、`FindString`、`ReplaceAllString`（RE2，模式 ≤ 1 KiB）。
- `crypto/sha256`: `Sum256`, `Sum256Hex`.
- `crypto/hmac`: `SHA256(key, data)`, `SHA256Hex(key, data)`.
- `strconv`: `Atoi`, `Itoa`, `ParseBool`, `FormatBool`.
- `errors`: `New`.

## 管理 API 和 SQLite 跟踪

所有路由都需要管理员令牌：

|路线 |行为 |
|---|---|
| `GET /api/traffic/hooks` |按执行顺序 (`priority ASC, id ASC`) 列出 `version`、`load_error`、`last_error` 和 `enabled_by_env` 的挂钩。 |
| `POST /api/traffic/hooks` |验证 AST + 匹配器（错误为 400）并创建禁用的挂钩 (`version: 1`)。 |
| `PUT /api/traffic/hooks/{id}` |验证并更新挂钩，递增 `version` 并追加到 `traffic_tamper_hook_versions`。 |
| `DELETE /api/traffic/hooks/{id}` |删除钩子并级联其版本历史记录。 |
| `POST /api/traffic/hooks/{id}/toggle` |身体`{"enabled": true|false}`。 |
| `GET /api/traffic/hooks/{id}/versions` |按最新顺序列出存储的修订版本。 |
| `POST /api/traffic/hooks/{id}/rollback` |身体`{"version": N}`；将修订版 `N` 恢复为新的单调版本。 |
| `POST /api/traffic/hooks/dry-run` |针对合成 `request`/`response` 执行存储的 (`hook_id`) 或内联 (`phase`、`matchers`、`source`) 挂钩，而不影响实时流量。 |

在 SQLite 中，`exchange_rewrites` 添加 `source_kind` (`'rule'` | `'hook'`)、`hook_id` 和 `hook_version`。挂钩跟踪行将紧凑元数据 JSON (`{"kind":"hook","id":...,"name":...,"version":...,"sha256":...}`) 存储在 `rule_snapshot` 中（每次交换从不完整源），并在 `exchanges`/`exchange_bodies`. 中保留原始 client/target 数据
