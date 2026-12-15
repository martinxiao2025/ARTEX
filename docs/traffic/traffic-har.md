# 流量 HAR 1.2 导入与导出

ARTEX 支持用 **HAR 1.2** JSON 格式导入与导出已捕获的 HTTP 流量，使操作者可以把浏览器 DevTools 或外部代理的
捕获带入流量库，也可以把筛选后的子集导出 ARTEX。

两个路由都像 `/api/traffic` 的其他接口一样需要标准管理员 JWT（`Authorization: Bearer <token>`），
且在流量库不可用时返回 `503`。

---

## 导入：`POST /api/traffic/import/har`

### 请求格式

把原始 HAR 1.2 JSON 文档直接作为 HTTP 请求体发送（`Content-Type: application/json`），上限为
标准 API JSON 请求体限制（**32 MiB**；超大请求体返回 `413 Request Entity Too Large`）。

```bash
curl -X POST \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @capture.har \
  http://127.0.0.1:8787/api/traffic/import/har
```

流量页面也提供 **Import HAR** 文件选择器（同样的 32 MiB 上限），它读取 `.har` / `.json` 文件、
提交到该端点、显示加载/错误状态与计数摘要，并刷新表格。

### 校验与错误处理

以下情况请求会以 `400 Bad Request` 拒绝并说明原因：

- 请求体为空或 JSON 格式错误（包括根对象之后的多余内容），
- 缺少 `log` 对象，
- `log.version` 不是 `"1.2"`，
- `log.entries` 缺失或为 `null`，
- `log.entries` 超过单次导入条目上限（`2000` 条）。

个别格式错误的条目（无效的 `startedDateTime`、非 HTTP(S) URL、无效的 HTTP 方法、请求头/cookie 名称或值
含 CR/LF/NUL、状态码超出范围、无效的 base64 或不支持的正文编码）**不会**使整个导入失败：
它们计入 `failed` 并在 `errors` 中报告（最多 50 条错误详情），而有效条目继续导入。
浏览器 DevTools 中以 `:` 开头的 HTTP/2 伪请求头（如 `:authority` 或 `:method`）会被干净地跳过。

### 响应

```json
{
  "imported": 12,
  "skipped": 3,
  "failed": 1,
  "truncated": false,
  "errors": [
    { "index": 4, "url": "notaurl", "reason": "invalid request url \"notaurl\"" }
  ]
}
```

### 确定性 ID、往返保真与幂等

- **ARTEX 导出的数据（`_artexExchangeId`）**：ARTEX 导出的每个条目都带有 HAR 1.2 自定义字段 `_artexExchangeId`，其值为该交换存储的 ID。导入时若存在有效的 `_artexExchangeId`（`[A-Za-z0-9._:-]`，1–128 字符），ARTEX 会保留它。这保证了两段在同一秒内录制、方法/URL/状态/正文完全相同但彼此不同的 ARTEX 交换，在导入到全新的库时**不会**合并成一行，也保证把导出重新导入源库时保持幂等（`skipped`）。
- **外部 HAR（无 `_artexExchangeId`）**：每个条目获得基于内容的确定性 ID：

```text
har-<hex(sha256(ts_unix_seconds + NUL + METHOD + NUL + canonical_url + NUL + status + NUL + sha256(req_body) + NUL + sha256(resp_body)))>
```

  `ts_unix_seconds` 是 `startedDateTime` 按 RFC 3339 解析并截断到 UTC Unix 秒（与 `exchanges.ts` 一致）。重复导入同一外部 HAR 会跳过已存在的 ID（`INSERT OR IGNORE`，已存在的行总是优先）。同一外部 HAR 中共享 `(ts_unix_seconds, method, canonical_url, status, req_body, resp_body)` 的相同条目会被去重（第一个被导入，重复项计入 `skipped`）。

### 存储、正文、cookie、`postData.params` 与 userinfo

- **URL userinfo**：`request.url` 中的任何 `user:pass@` userinfo 在存储、索引、列表、导出或报错之前都会被剥离（与 ARTEX 的资产库一致）。
- `host` 取自 `URL.Hostname()`，`url_template` 取自 `db.TemplatePath(URL.EscapedPath())`；`path` 保持为空。
- **正文与 base64**：`encoding` 为空时，`response.content.text` 与 `request.postData.text` 按原始 UTF-8 字节存储；`encoding` 为 `"base64"` 时按标准 base64 解码。当 `request.postData.text` 为空而 `request.postData.params` 有内容时，ARTEX 以 `application/x-www-form-urlencoded` 重建表单正文（保留参数顺序）。
- **cookie 数组**：当 `request.headers` 尚未包含 `Cookie` 请求头且 `request.cookies` 非空时，ARTEX 从 `request.cookies` 合成一个 `Cookie` 请求头。同理，当 `response.headers` 尚未包含 `Set-Cookie` 请求头且 `response.cookies` 非空时，ARTEX 从 `response.cookies` 合成 `Set-Cookie` 请求头。若请求头已存在，则原样保留，不重复添加。
- `req_len` 与 `resp_len` 记录实际解码后的字节长度。
- `content_type` 取自 `response.content.mimeType`（回退到响应 `Content-Type` 请求头）。
- 超过 256 KiB 内联阈值的正文外溢到内容寻址的 blob 存储（`_blobs/sha256/...`）并写入 `blob_refs` 行，可搜索的文本正文加入 `ex_fts` 全文索引——与代理捕获和 `ImportArchive` 完全一致。

### 不应用捕获改写规则

HAR 导入直接写入流量库，不经过 MITM 捕获代理。**捕获改写规则绝不应用于导入的交换**，
不创建 `exchange_rewrites` 行，导入的行始终为 `rewritten: false`。

### 导入限制

| 限制 | 默认值 | 超出时的行为 |
|---|---|---|
| 原始 HTTP 请求体 | 32 MiB | `413 Request Entity Too Large` |
| 每个 HAR 的条目数 | 2,000 | `400 Bad Request` |
| 解码后的请求 + 响应正文总字节 | 32 MiB | 停止导入剩余条目，置 `"truncated": true`，把剩余条目计入 `skipped`，并在 `errors` 中追加一条说明。 |

---

## 导出：`GET /api/traffic/export/har`

### 请求与筛选

返回 `application/json` 的 HAR 1.2 文档（`Content-Disposition: attachment; filename="artex-traffic.har"`），
按 `(ts ASC, id ASC)` 确定性排序。

它复用与 `GET /api/traffic` 相同的筛选解析器与 SQL 谓词构造器，支持：

- `host`、`method`、`path`、`status`、`q`、`body`、`rewritten`（`all` | `rewritten` | `original` | `true` | `false`）、`resp_min`、`resp_max`、`since`、`until`。

`since` 与 `until` 是可选的、含端点的捕获时间上下界，RFC 3339 格式
并带时区，例如 `2026-06-01T08:00:00Z`。数字偏移必须 URL 编码
（例如 `+02:00` 写成 `%2B02:00`）。边界使用库的 Unix 秒精度；
小数秒会被截断。两个边界都可以单独使用。空值被忽略，格式错误的时间戳返回 `400 Bad Request`，
颠倒的区间不匹配任何交换。这些边界与其他筛选条件组合，并应用于列表、其匹配总数以及 HAR 导出。

流量页面的 **Captured from** 与 **Captured until**
输入使用浏览器本地时区，并在请求 API 时转换为 UTC。
**Export HAR** 使用同样的已应用时间边界；**Clear filters** 会移除它们。

### HAR 1.2 合规与未知占位符

- `log.version` 为 `"1.2"`，`log.creator` 为 `{"name": "ARTEX", "version": "<build-version>"}`。
- `startedDateTime` 由 `exchanges.ts` 格式化为 UTC RFC 3339，`_artexExchangeId` 携带该交换存储的 ID。
- 请求与响应头从存储的原始头部（`req_head` / `resp_head`）解析。ARTEX 不会虚构 `serverIPAddress` 或库中不存在的请求头。
- HAR 1.2 要求但 ARTEX 未记录其值的字段，会以明确的**未知占位符**输出，而不是编造的测量值：
  - `entry.time`：`0`
  - `entry.cache`：`{}`
  - `entry.timings`：`{"send": -1, "wait": -1, "receive": -1}`（按 HAR 1.2 表示未知/不可用）
  - `request.cookies`、`request.queryString`、`response.cookies`：`[]`
  - `request.headersSize`、`response.headersSize`：`-1`（按 HAR 1.2 表示未知）
  - `response.redirectURL`：`""`
- 正文从内联列或外溢 blob 完整读取：不含 NUL 的有效 UTF-8 正文以纯 `text` 输出，二进制 / 非 UTF-8 正文以 `encoding: "base64"` 输出。

### 导出限制、导入兼容不变式与截断报告

| 限制 | 默认值 | `truncatedReason` |
|---|---|---|
| 导出的条目数 | 1,000 | `max_entries` |
| 原始请求 + 响应头与正文总量 | 20 MiB | `max_bytes` |
| 序列化 JSON 大小兜底 | 31 MiB | `max_bytes` |

**上限不变式**：`GET /api/traffic/export/har` 产出的每个 HAR 都落在 `POST /api/traffic/import/har` 的
**32 MiB** HTTP 请求体限制（以及流量页的 32 MiB 文件限制）之内。原始请求头与正文上限为 **20 MiB**，
使最坏的 base64 膨胀（`4/3x ≈ 26.7 MiB`）加上 JSON 结构仍舒适地低于 32 MiB，并以显式的 **31 MiB**
序列化 JSON 上限兜底，确保即使是大量 JSON 转义的载荷也不会在重新导入时触发 `413`。

截断绝不静默发生。每次导出都在 HTTP 响应头与 HAR 1.2 自定义（`_` 前缀）的 `log` 字段中报告：

- 响应头：
  - `X-ARTEX-HAR-Truncated: true|false`
  - `X-ARTEX-HAR-Truncated-Reason: max_entries|max_bytes`（截断时）
  - `X-ARTEX-HAR-Exported: <count>`
  - `X-ARTEX-HAR-Matched: <total matching rows>`
- JSON（`log` 对象，未截断时省略）：
  - `_truncated: true`
  - `_truncatedReason: "max_entries" | "max_bytes"`
  - `_totalMatched: <total matching rows>`