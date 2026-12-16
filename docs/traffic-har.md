# 流量 HAR 1.2 导入和导出

ARTEX 支持使用 **HAR 1.2** JSON 格式导入和导出捕获的 HTTP 流量，因此操作员可以将浏览器 DevTools 或外部代理的捕获数据引入流量存储，并从 ARTEX 中导出过滤的子集。

与 `/api/traffic` 的其余部分一样，这两个路由都需要标准管理员 JWT (`Authorization: Bearer <token>`)，并在流量存储不可用时返回 `503`。

---

## 导入：`POST /api/traffic/import/har`

### 请求格式

直接发送原始 HAR 1.2 JSON 文档作为 HTTP 请求正文 (`Content-Type: application/json`)，上限为标准 API JSON 正文限制（**32 MiB**；超大正文返回 `413 Request Entity Too Large`）。

```bash
curl -X POST \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @capture.har \
  http://127.0.0.1:8787/api/traffic/import/har
```

流量页面还提供 **导入 HAR** 文件选择器（具有相同的 32 MiB 限制），用于读取 `.har` / `.json` 文件，将其发布到此端点，显示 loading/error 状态和计数摘要，并刷新表。

### 验证和错误处理

在以下情况下，请求会被拒绝，并指定原因 `400 Bad Request`：

- 正文为空或格式错误 JSON（包括根对象之后的尾随内容），
- `log` 对象丢失，
- `log.version` 不是 `"1.2"`，
- `log.entries` 缺失或 `null`，
- `log.entries` 超出每次导入条目上限（`2000` 条目）。

个别格式错误的条目（无效的 `startedDateTime`、非 HTTP(S) URL、无效的 HTTP 方法、包含 CR/LF/NUL 的 header/cookie 名称或值、超出范围的状态、无效的 base64 或不受支持的正文编码）不会导致整个导入失败：它们在 `failed` 中计数并在 `errors` 中报告（最多 50 个错误详细信息），同时继续导入有效条目。以 `:` 开头的 HTTP/2 伪标头（例如浏览器 DevTools 中的 `:authority` 或 `:method`）将被完全跳过。

### 回应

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

### 确定性 ID、往返保真度和幂等性

- **ARTEX 导出 (`_artexExchangeId`)**：ARTEX 导出的每个条目都携带 HAR 1.2 自定义字段 `_artexExchangeId` 设置为交易所的存储 ID。当导入时存在有效的 `_artexExchangeId`（`[A-Za-z0-9._:-]`，1–128 个字符）时，ARTEX 会保留它。这保证了在同一秒内使用相同的方法、URL、状态和主体记录的两个不同的 ARTEX 交换在导入到新存储中时**不会**折叠成一行，并且将导出重新导入到源存储中保持幂等性 (`skipped`)。
- **外部 HAR（无 `_artexExchangeId`）**：每个条目都会收到一个确定性的基于内容的 ID：

```text
har-<hex(sha256(ts_unix_seconds + NUL + METHOD + NUL + canonical_url + NUL + status + NUL + sha256(req_body) + NUL + sha256(resp_body)))>
```

  `ts_unix_seconds` 是 `startedDateTime`，解析为 RFC 3339 并截断为 UTC Unix 秒（匹配 `exchanges.ts`）。重新导入相同的外部 HAR 会跳过现有 ID（`INSERT OR IGNORE`，热行总是获胜）。共享 `(ts_unix_seconds, method, canonical_url, status, req_body, resp_body)` 的同一外部 HAR 中的相同条目将被删除重复项（导入第一个条目，重复项计入 `skipped`）。

### 存储、正文、cookie、`postData.params` 和用户信息

- **URL userinfo**：在存储、索引、列出、导出或报告错误（匹配 ARTEX 的资产存储）之前，`request.url` 中的任何 `user:pass@` 用户信息都会被删除。
- `host` 源自 `URL.Hostname()`，`url_template` 源自 `db.TemplatePath(URL.EscapedPath())`； `path` 保持为空。
- **主体和base64**：当`encoding`为空时，`response.content.text`和`request.postData.text`存储为原始UTF-8字节，当`encoding`为`"base64"`时，通过标准base64解码。当 `request.postData.text` 为空且 `request.postData.params` 已填充时，ARTEX 将表单主体重建为 `application/x-www-form-urlencoded`（保留参数顺序）。
- **Cookies 数组**：当 `request.headers` 尚未包含 `Cookie` 标头且 `request.cookies` 非空时，ARTEX 会从 `request.cookies` 合成 `Cookie` 标头。同样，当 `response.headers` 尚未包含 `Set-Cookie` 标头且 `response.cookies` 非空时，ARTEX 会从 `response.cookies` 合成 `Set-Cookie` 标头。当标头已经存在时，它们将按原样保留，不会重复。
- `req_len`和`resp_len`记录实际解码的字节长度。
- `content_type` 来自 `response.content.mimeType` （回退到响应 `Content-Type` 标头）。
- 大于 256 KiB 内联阈值的正文将溢出到具有 `blob_refs` 行的内容寻址 Blob 存储 (`_blobs/sha256/...`)，并且可搜索文本正文将添加到 `ex_fts` 全文索引中 — 与代理捕获和 `ImportArchive` 相同。

### 应用捕获重写规则 NOT

HAR import 直接写入流量存储，而不通过 MITM 捕获代理。 **捕获重写规则永远不会应用于导入的交换**，不会创建 `exchange_rewrites` 行，并且导入的行始终具有 `rewritten: false`。

### 进口限制

|限制|默认 |超过时的行为 |
|---|---|---|
|原始 HTTP 请求正文 | 32 MiB | `413 Request Entity Too Large` |
|每个 HAR 的条目 | 2,000 | `400 Bad Request` |
|解码后的请求 + 响应正文字节总数 | 32 MiB |停止导入剩余条目，设置 `"truncated": true`，对 `skipped` 中的剩余条目进行计数，并在 `errors` 中附加解释项。 |

---

## 导出：`GET /api/traffic/export/har`

### 请求和过滤器

返回按 `(ts ASC, id ASC)` 确定性排序的 `application/json` HAR 1.2 文档 (`Content-Disposition: attachment; filename="artex-traffic.har"`)。

它重用与 `GET /api/traffic` 相同的过滤器解析器和 SQL 谓词构建器，支持：

- `host`, `method`, `path`, `status`, `q`, `body`, `rewritten` (`all` | `rewritten` | `original` | `true` | `false`), `resp_min`, `resp_max`, `since`, `until`.

`since` 和 `until` 是可选的，包含 RFC 3339 格式的捕获时间范围
带有时区，例如 `2026-06-01T08:00:00Z`。数字偏移量必须采用 URL 编码
（例如，`+02:00` 为 `%2B02:00`）。界限使用存储的 Unix 秒精度；
秒的小数部分被截断。任一绑定都可以单独使用。空值是
忽略，格式错误的时间戳返回 `400 Bad Request`，以及反转的范围
不匹配任何交换。边界与其他过滤器结合并应用于
列表、其匹配总数以及 HAR 导出。

流量页面的 **捕获自** 和 **捕获至**
输入使用浏览器的本地时区，并针对 API 请求转换为 UTC。
**导出 HAR** 使用相同的应用时间范围； **清除过滤器**将其删除。

### HAR 1.2 合规性和未知占位符

- `log.version` 是 `"1.2"`，`log.creator` 是 `{"name": "ARTEX", "version": "<build-version>"}`。
- `startedDateTime` 由 `exchanges.ts` 格式化为 UTC RFC 3339，`_artexExchangeId` 携带交易所存储的 ID。
- 请求和响应标头是从存储的原始标头 (`req_head` / `resp_head`) 中解析的。 ARTEX 不会发明 `serverIPAddress` 或商店中不存在的标头。
- 必需的 HAR 1.2 字段（其值未由 ARTEX 记录）通过明确的**未知占位符**发出，而不是伪造的测量值：
  - `entry.time`: `0`
  - `entry.cache`: `{}`
  - `entry.timings`: `{"send": -1, "wait": -1, "receive": -1}` (unknown/unavailable 每 HAR 1.2)
  - `request.cookies`, `request.queryString`, `response.cookies`: `[]`
  - `request.headersSize`、`response.headersSize`：`-1`（每个 HAR 1.2 未知）
  - `response.redirectURL`: `""`
- 从内联列或溢出的 blob 中完整读取主体：有效的 NUL-free UTF-8 主体以普通 `text` 形式发出，二进制/非 UTF-8 主体以 `encoding: "base64"` 形式发出。

### 导出限制、导入兼容性不变式和截断报告

|限制|默认 | `truncatedReason` |
|---|---|---|
|导出条目 | 1,000 | `max_entries` |
|原始请求 + 响应标头和正文总计 | 20 MiB | `max_bytes` |
|编组 JSON 尺寸逆止器 | 31 MiB | 31 MiB `max_bytes` |

**上限不变**：`GET /api/traffic/export/har` 生成的每个 HAR 都符合 `POST /api/traffic/import/har` 的 **32 MiB** HTTP 主体限制（以及流量页面的 32 MiB 文件限制）。原始标头和正文的上限为 **20 MiB**，因此最坏情况的 Base64 扩展 (`4/3x ≈ 26.7 MiB`) 加上 JSON 结构可轻松保持在 32 MiB 以下，并由明确的 **31 MiB** 编组 JSON 上限支持，因此即使大量 JSON 转义的有效负载也无法在重新导入时触发 `413`。

截断从来都不是沉默的。每个导出都会在 HTTP 响应标头和 HAR 1.2 自定义（`_` 前缀）`log` 字段中报告它：

- 标题：
  - `X-ARTEX-HAR-Truncated: true|false`
  - `X-ARTEX-HAR-Truncated-Reason: max_entries|max_bytes`（截断时）
  - `X-ARTEX-HAR-Exported: <count>`
  - `X-ARTEX-HAR-Matched: <total matching rows>`
- JSON（`log`对象，未截断时省略）：
  - `_truncated: true`
  - `_truncatedReason: "max_entries" | "max_bytes"`
  - `_totalMatched: <total matching rows>`
