# api-recon — 参考手册

Grep 配方、`config.json` 模板和故障排除。所有 grep 都针对 `js/` 目录运行。对于单行包，首先运行 `js-beautify` 或 `sed 's/}/}\n/g'`；带有上下文窗口的原始 grep 通常就足够了。

## 脚本注释

`scripts/` 中的每个文件都是**参考模板**，在运行之前必须适应目标站点。典型变化：

|脚本 |常见调整|
|---|---|
| `harvest_static.py` |端点正则表达式，webpack/Vite 清单解析，微前端 publicPath，retries/concurrency |
| `runtime_harvest.js` |中和字段名称和成功值、存根匹配规则和正文结构、路由源、WS 记录、`waitUntil`/`routeTimeout`/`proxy` |
| `preload.js` | `loginPathRe`、L1 存根、`neutralize.fields`、`apiPattern`、是否启用 L3、`recordDetail`、`observe.*`、`neutralizeVueRouter` |
| `spider_mpa.py` | `--exclude` 破坏性链接、cookie、depth/max、同域过滤 |
| `extract_route_map.py` | `routeMap` / `routeLink` 正则表达式、KEY 命名模式 |
| `build_perm_tree.py` | `userRouteAuth` 解析、`ROOTS`/`PREFIX_PARENT` 层次结构启发式、存根外部字段名称 |
| `config.json` |上述所有特定于站点的参数的单一入口点 |

将调整后的文件放入任务工作目录中（例如 `recon/`），并记下相对于报告中参考脚本的具体更改。

---

## A. 对三个门进行逆向工程

### A1。渲染门——“应用程序如何确定您已登录？”

```bash
grep -rhoaE '.{0,40}(isLogin|isAuthenticated|loggedIn|hasLogin|requireAuth)\b.{0,80}' js | head
grep -rhoaE 'function (getUser|getToken|getAuth)[0-9]?\([^)]*\)\{.{0,200}' js | head
grep -rhoaE '(localStorage|sessionStorage)\.getItem\("[^"]+"\)' js | sort -u
grep -rhoaE '(Cookies?|cookie)\.(get|load)\("[^"]+"\)' js | sort -u
grep -rhoaE '\batob\(|JSON\.parse\(|jwt|decode' js | head
```

找到链 `isLogin = f(getUser())` → `getUser = decode(storage.read(KEY))`，然后确定 **存储密钥**、**容器**（Cookie 与 localStorage）和 **编码**：

|编码 |如何在配置中伪造它 |
|---|---|
|明文字符串 / `"1"` / 令牌 | `"value": "anything-truthy"` |
| `JSON.parse(x)` | `"value": "json:{\"id\":1,\"username\":\"admin\"}"` |
| `JSON.parse(atob(x))` | `"value": "b64json:{\"id\":1,\"username\":\"admin\"}"` |
| JWT | 未签名/`alg:none` 的 JWT，或使用包中找到的密钥签名的 JWT |
|加密 (SM2/AES/RSA) |找到硬编码的密钥；当渲染门只需要可解码的 blob 时可伪造；否则回到静态 |

→ 写入`cookies` / `localStorage`。

### A2。拦截器门——“什么触发了重定向到/login？”

```bash
grep -rhoaE '.{0,60}(interceptors\.response|axios|request\.use).{0,120}' js | head
grep -rhoaE '.{0,40}(response_code|errcode|errno|\bcode\b|\bret\b|\bstatus\b)\s*[=!]==?\s*[\-0-9]{1,4}.{0,60}' js | head -20
grep -rhoaE '.{0,40}(not logged in|please log in again|login has expired|unauthorized|login expired|authorized|token.{0,10}invalid).{0,40}' js | head
grep -rhoaE '.{0,30}(location\.href|router\.(push|replace)|navigate)\([^)]*login[^)]*\)' js | head
```

确定**字段名称**、**成功值**（通常为 `0` 或 `200`）以及**触发重定向的失败值**。使用垃圾会话进行验证：

```bash
curl -sk -X POST -H 'Cookie: <fakekey>=junk' https://target/api/<protected> -d '{}' -H 'Content-Type: application/json'
```

→写入`neutralize.fields` + `neutralize.success`。

### A3。内容门——“menus/permissions 从哪里来？”

```bash
grep -rhoaE '"/api[^"]*(permission|perm|role|menu|acl|resource|nav)[^"]*"' js | sort -u
grep -rhoaE '.{0,30}(menus|permissions|menuList|routeList|authList|role_permissions)\b.{0,120}' js | head
grep -rhoaE 'userRouteAuth|getResultTree|routeMap|routeLink|hasPermission|checkAuth' js | head
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head
```

**两层数据**（典型的企业后端）：

| API |典型有效载荷|消费者 |
|---|---|---|
| `.../role_permissions` | `{ permissions: string[], role_type }` |路线守卫，按钮级 ACL |
| `.../permissions/all` | `tree[{ code, position, children }]` |侧边栏菜单渲染 |
|捆绑包中的 `userRouteAuth` | `{ CODE: { url, name? } }` |代码 → 前端路径 |
|捆绑包中的 `routeMap` | `{ KEY: { name, link } }` |别名解析(webpack `o.DASHBOARD`) |

阅读消费者代码以确认 `getResultTree(tree, permissions)` 如何过滤以及 `v-if` / `hasAuth(code)` 检查哪个字段。

**手动伪造**（小型站点）：构建许可有效负载 → `stubs`。

**完全权限树恢复**（sidebar/submodules 保持空白的大型站点）：请参阅**第 I 节**。

---

## B、config.json 模板

```json
{
  "baseUrl": "https://target/",
  "runtimeMode": "both",
  "chromium": "/usr/bin/chromium",

  "cookies": [
    { "name": "auth", "value": "b64json:{\"id\":1,\"username\":\"admin\",\"role\":\"admin\",\"func\":{},\"permissions\":[\"*\"]}" }
  ],
  "localStorage": { "token": "faketoken", "isLogin": "1" },

  "neutralize": {
    "fields": ["response_code", "code", "errno", "ret", "status"],
    "success": 0,
    "flags": { "success": true, "message": "ok" }
  },
  "forward": true,
  "loginUrlPattern": "/login",
  "apiPattern": "/api/|/rest/|/graphql",

  "mockTier": "L1+L2",
  "recordDetail": true,
  "observe": {
    "storageReads": false,
    "cookieReads": false,
    "xhrHeaders": true
  },
  "neutralizeVueRouter": true,
  "stubs": [
    {
      "match": "permissions/all|/menu|role_permissions",
      "body": {
        "response_code": 0, "code": 0,
        "data": {
          "permissions": ["*"],
          "menus": [
            { "name": "dashboard", "path": "/dashboard", "show": true, "children": [] },
            { "name": "alert", "path": "/alert", "show": true, "children": [] }
          ]
        }
      }
    }
  ],

  "explore": {
    "clickTabs": true,
    "clickTables": true,
    "pushStateFallback": true,
    "maxMenuItems": 50
  },

  "routes": ["/dashboard", "/alert", "/asset", "/device", "/report", "/config", "/system"],
  "waitMs": 1500, "perRouteMs": 900, "headless": true,
  "waitUntil": "domcontentloaded",
  "routeTimeout": 12000,
  "proxy": "",

  "captureResponses": true, "recordWs": true, "respMax": 600
}
```

现场笔记：
- `runtimeMode`：`depth`（Puppeteer）、`coverage`（浏览器MCP）、`both`
- `cookies[].value` 前缀：`b64json:` → base64(JSON)； `json:` → 原始 JSON；无前缀 → 文字
- `forward: true`转发真实请求并重写code字段； `false` 表示完全离线存根
- `mockTier`：在覆盖模式下对预加载进行分层，例如`L1+L2`, `L1+L2+L3`
- `routes` 来自 `routes.txt`；锻造菜单后，线束会自动附加 `<a href>`
- `captureResponses` / `recordWs` 仅在深度模式下生效
- `waitUntil`：对大型 SPA 使用 `domcontentloaded` 以避免挂在 `networkidle2` 上
- `routeTimeout`：每个路由 `page.goto` 超时（毫秒）
- `proxy`：傀儡师`--proxy-server`；您还可以设置 `HTTP_PROXY` / `HTTPS_PROXY`

### B1。双存根模板（role_permissions + permissions/all）

```json
"stubs": [
  {
    "match": "role_permissions",
    "body": {
      "response_code": 0,
      "data": {
        "permissions": ["MONITOR", "MONITOR_ALERT", "THREAT", "ASSETS_RISK"],
        "role_type": "SUPER_ADMIN"
      }
    }
  },
  {
    "match": "permissions/all",
    "body": {
      "response_code": 0,
      "data": [
        {
          "code": "MONITOR",
          "position": 1,
          "children": [
            { "code": "MONITOR_ALERT", "position": 1, "children": [] }
          ]
        }
      ]
    }
  }
]
```

外部字段名称（`response_code` / `code` / `data`）必须与A2拦截器门匹配； `permissions` 必须覆盖树中的每个叶代码。

---

## C.覆盖方式：预加载配置

编辑`scripts/preload.js`顶部的`CONFIG`对象，或者在CDP注入之前替换它：

```javascript
const CONFIG = {
  loginPathRe: /\/(login|signin)(\/|$|\?)/i,
  mockTier: 'L1+L2',
  forward: true,
  recordDetail: true,
  extractUrlsFromResponse: true,
  neutralizeVueRouter: true,
  observe: { storageReads: false, cookieReads: false, xhrHeaders: true },
  neutralize: { fields: ['response_code', 'code'], success: 0 },
  stubs: [ /* same as the config.json stubs */ ],
  apiPattern: /\/(api|apis|v\d+|dev|internal|graphql)\//i,
};
```

验证：`window.__API_RECON_PRELOAD__ === true` 且路径名稳定。

导出记录结果：

```javascript
JSON.stringify({
  apis: [...window.__API_RECON_LOG__],
  detail: window.__API_RECON_DETAIL__,
  routes: [...(window.__API_RECON_ROUTES__ || [])],
  observe: window.__API_RECON_OBSERVE__,
}, null, 2)
```

---

## D. 预加载/运行时钩子功能

浏览器钩子功能内置于 preload（覆盖范围）和runtime_harvest（深度）中，以及它们的覆盖范围：

|挂钩能力| API 发现的价值 |覆盖范围|
|---|---|---|
|钩取 / XHR.open |记录请求 URL/method | ✅ `recordDetail` + `__API_RECON_LOG__` |
|钩子 XHR.setRequestHeader |发现诸如 Authorization | 之类的标头✅ `observe.xhrHeaders` |
|钩子 localStorage/cookie 读取 |确认会话密钥名称 | ⚠️ 可选 `observe.storageReads/cookieReads` |
| Vue 路由捕获 |填写前端路由| ✅ `__API_RECON_ROUTES__`（已加载的路线）|
| Vue 路由防护中和/登录重定向阻止 |撬开模块以触发 API | ✅ `neutralizeVueRouter` + 本机重定向中和 |
| React 路由捕获 |填写路线 | ⚠️静态+点击；没有专用挂钩|
|导航阻塞（登录路径）|留在页面进行分析 | ⚠️仅屏蔽登录路径，业务导航不受影响 |
|挂钩加密库（CryptoJS/SM 等）|加密参数→明文API主体| ❌ 需要手动挂接加密函数的输入；将结论写入配置 |
|反调试绕过|否则运行时不会记录任何 API | ❌必须人工处理；静态仍然有效|

---

## E. 端点提取正则表达式（当静态产量太少时）

松开`harvest_static.py`中的`extract_endpoints`，或者手动操作：

```bash
grep -rhoaE '"/[a-z][A-Za-z0-9_/\-]{3,}"' js | sort -u
grep -rhoaE '/api/[a-zA-Z0-9_./-]+' js | sort -u
```

---

## F. 故障排除

|症状|原因 → 修复 |
|---|---|
|静态 API 很少 |端点方言不匹配 → 放松正则表达式（D 部分）|
|块计数≪清单|仅 CSS 或未部署的块； 404 已重试 |
|运行时仍显示登录页面 |渲染门错误 → 重新检查 A1：键名、容器、编码、域 |
|外壳内部但模块空白 |内容门→伪造菜单（A3）； `routes` 路径可能错误 |
|每条路线仅 bootstrap/locale |权限代码不完整→第一节权限树恢复；检查 `role_permissions` + `permissions/all` 双存根 |
|侧边栏有项目但子页面空白 |树错过了中间节点，或者代码与 `userRouteAuth` | 不一致
|每个 API 都重定向到登录 |拦截门→确认`neutralize`；嵌套字段需要扩展的遍历逻辑 |
|零 WS 帧 |仅在用户交互后订阅；延长 `perRouteMs` |
|空响应机构 |真实响应仅存在于 `forward: true` |
|铬缺失 |安装 chromium 或设置 `config.chromium` / `CHROMIUM` |
|很多模拟但仍然弹跳登录 |挂钩太晚或缺少 `location.href` setter → 文档启动 + 预加载 |
|列出所有空 | L3空数组是正常的；继续点击 tabs/settings/details |
|将 Redux 操作误认为是路由 |过滤包含 get/set/change/clear/toggle/upload | 的内部路径
| Vue 仍然重定向到登录 |预压不是文件启动→改变喷油正时；或当 `neutralizeVueRouter: false` | 时手动清除防护装置
|响应中但不在日志中的 URL |启用`extractUrlsFromResponse`；或从 `__API_RECON_DETAIL__` | 手动提取
|未知的授权标头名称 |启用 `observe.xhrHeaders` 或在 DevTools 中检查请求标头 |
|运行时间极慢/超时|切换到`waitUntil: domcontentloaded`；降低`routeTimeout`；不要使用 `networkidle2` |
|代理连接失败 |检查 `proxy` / 环境变量； Puppeteer 和curl 必须使用相同的代理端口 |

---

## G. 强化目标

当服务器逐步验证会话时（无法伪造的签名 cookie、无法存根的服务器渲染菜单），运行时会卡在 shell 上。预期行为：

- **静态对于端点枚举来说就足够了** - 模块路径在代码中
- 如果授权允许，请使用**真实会话**运行相同的工具：`forward: true`，无需中和，捕获真实的 methods/params/responses

---

## H. 单任务清单

1. 确认授权范围
2. **读取** `scripts/harvest_static.py` → 调整目标 → 运行 → 查看 `api_static.txt`、`routes.txt`
3. **阶段1b**：路径锚点窗口扩展+绑定层→`param_candidates.json`（J节）
4. 逆向工程 A1/A2/A3 → 编写特定于站点的 `config.json`
5. **执行前读取并调整** `runtime_harvest.js` / `preload.js`
6. `runtimeMode=depth`：`npm ci --ignore-scripts`（安装`package-lock.json`中的版本）→运行调整后的收获脚本
7. `runtimeMode=coverage/both`：在文档开始处注入调整后的预加载 → 浏览器 MCP 动态枚举 + **参数触发矩阵**
8. 模块不渲染 → **第 I 节权限树恢复** → 补丁存根 → 重新运行
9. 多样本参数 diff + 误差驱动推理 → `params_merged.json`
10. 合并 → `site_map.json` + `api_merged.txt`，诚实地记录覆盖范围、差距和脚本更改

---

## I. 权限树恢复（第 4 阶段深入研究）

当锻造简单的 `menus: [{ path, show: true }]` 不起作用并且子模块仍然无法安装时使用。

### I1.找到auth模块

```bash
grep -l 'userRouteAuth' js/*.js
grep -l 'routeMap\|routeLink' js/*.js
grep -rhoaE 'getResultTree|role_permissions|permissions/all' js | head
```

记录：**权限API路径**、**响应字段名称**、**消费块文件名称**。

### I2。提取路线图

```bash
python3 scripts/extract_route_map.py recon/js recon/
# produces recon/route_map.json
```

如果 `[!] no routeMap pattern found`：松开 `extract_route_map.py` 中的正则表达式，或手动 grep：

```bash
grep -rhoaE '([A-Z_][A-Z0-9_]*):\{name:"[^"]*",link:"/[^"]+"\}' js | head -20
```

### I3.构建权限树+存根

```bash
python3 scripts/build_perm_tree.py recon/js recon/ --config recon/config.json
```

脚本逻辑：
1. 解析 `userRouteAuth={MONITOR:{url:...},...}`（包括 `He=o.DASHBOARD` 等 webpack 别名）
2. 使用 `route_map.json` 解析别名 → 真实路径
3. 从代码前缀推断父级 (`MONITOR_ALERT` → `MONITOR`)
4. 输出 `permissions_tree.json`、`permissions_all_stub.json`、`role_permissions_stub.json`
5. 使用`--config`，自动写入`config.json` `stubs`并扩展`routes`

**调整目标**（在脚本顶部）：
- `DEFAULT_ROOTS`：顶级模块代码列表
- `DEFAULT_PREFIX_PARENT`: `PREFIX_` → 父映射
- `DEFAULT_EXTRA_PARENT`：没有前缀关系的孤立节点

### I4。验证存根一致性

```bash
# the number of permissions should be ≈ the number of userRouteAuth entries
wc -l recon/perm_codes_all.txt
# routes should cover every link in route_map
python3 -c "import json; m=json.load(open('recon/route_map.json')); r=set(json.load(open('recon/config.json'))['routes']); print('missing', [v['link'] for v in m.values() if v['link'] not in r])"
```

### I5。重新运行运行时并进行比较

```bash
node recon/runtime_harvest.js recon/config.json
# compare runtime_api.json entry counts before/after forging; check whether module APIs such as /attack and /asset appear
```

|锻造前|锻造后（成功）|
|---|---|
|每条路线有 3-5 个相同的引导程序调用 |不同的路由触发不同的模块API |
|只有`/api/locale/language` | `/api/web/...` 模块端点出现 |
| `routes.txt` 中的个位数路线 | `routes` 80–110+ 来自路线图 |

### I6。如果还是失败

- **覆盖模式**：点击侧边栏+标签；权限门控只能在交互后请求
- **存根字段**：将真实的 API（curl + 真实会话）与存根的嵌套进行比较
- **额外的保护**：grep 按钮级检查，例如 `hasPermission|checkRole|func.` 和扩展 `role_permissions.permissions`
- **静态回退**：模块API路径仍在`api_static.txt`中，运行时仅添加METHOD/body；参数保留在 `param_candidates.json` + 记录的样本中

---

## J.参数逆向工程（阶段1b/5b/5c）

**一种方法，而不是通用脚本。** 路径的正则表达式；锚点窗口扩展 + UI 绑定链 + 多样本差异 + 参数的错误驱动推理。

### J1。锚点窗口扩展 — 从路径中查找有效负载组件对象

```bash
# anchor on a path known from Phase 1
grep -n '"/api/user/list"' js/*.js
grep -rhoaE '.{0,120}("/api[^"]+").{0,200}' js | head
grep -rhoaE '(params|data|body|payload)\s*:\s*\{' js | head
grep -rhoaE '(get|post|put|delete|patch)\([^,]+,\s*\{' js | head
```

### J2。包装层和传输形状

```bash
# axios / unified request
grep -rhoaE '(axios|request)\.(get|post|put|delete|patch)\(' js | head
grep -rhoaE 'interceptors\.(request|response)' js | head

# GraphQL
grep -rhoaE '(query|mutation)\s+\w+|gql`|graphql\(' js | head
grep -rhoaE '\$[a-zA-Z_]+\s*:\s*(Int|String|Boolean|\[)' js | head

# FormData / multipart
grep -rhoaE 'FormData|\.append\(' js | head

# path parameters
grep -rhoaE 'path:\s*"/[^"]*:[^"]+"' js | head
grep -rhoaE 'useParams|route\.params|\$route\.params' js | head
```

### J3。验证门 — 必需/格式/枚举

```bash
grep -rhoaE '(required|message|pattern|enum|validator)\s*:' js | head
grep -rhoaE 'yup\.|zod\.|async-validator|Form\.Item|a-form-item|el-form-item' js | head
grep -rhoaE 'rules\s*:\s*\[|name:\s*["\'][a-zA-Z_]+["\']' js | head
grep -rhoaE 'label.*value|options\s*:\s*\[' js | head
```

### J4。结合层 — 形式 → API

```bash
grep -rhoaE 'onFinish|handleSubmit|getFieldsValue|validateFields' js | head
grep -rhoaE '(pick|omit|transform|dayjs|moment)\(' js | head
```

在运行时填补空白：DevTools → Network → request → **Initiator**（调用堆栈），从 `fetch`/`send` 向上走到有效负载组装函数。

### J5。加密参数

```bash
grep -rhoaE 'encrypt|decrypt|sign|CryptoJS|sm2|sm3|sm4|RSA|AES' js | head
```

**不要从密文中猜测字段** — 挂钩加密函数的**输入**并在加密前记录明文有效负载；将结论写入 `config.json` / `param_candidates.json`。

### J6。参数触发矩阵（第3阶段强制）

每个模块的每个操作记录一次并比较请求 body/query：

|运营|关注|
|---|---|
|列出第一屏 |分页默认 |
|搜索 |关键字、过滤器 |
|高级过滤|可选字段 |
| Create/edit |完整的实体|
| Bulk/export | `ids[]`, `exportType` |
| Sort/paginate | `sortField`, `order` |

产生 `param_samples.json`: `[{ "path", "method", "action": "search", "body", "query", "headers" }]`

### J7。置信规则

|信心|状况 |
|---|---|
| **高** |静态调用点 + ≥2 个一致的运行时样本 |
| **中** |仅静态，或仅 1 个运行时示例 |
| **低** |从 responses/errors 推断，无需第二次验证 |
| **等待触发** |字段静态已知，但 UI/permission 路径从未被执行过 |

### J8。每个场景的快速食谱

|场景 |序列|
|---|---|
| REST 列表页 | J1 有效负载对象 → J6 四个差异 → J3 规则 |
| Create/edit 形式 | J3表单名称→J4提交链→运行时提交+故意将字段留空以查看400|
| GraphQL | J2变量声明→记录运行时每个操作的变量|
|加密体| J5 挂钩输入 → 预加密字段是真正的参数 |

### J9。映射到 api-recon 阶段

| api 侦察 |参数侦察 |
|---|---|
|第一阶段静态 | J1锚窗扩展|
|第二阶段A2拦截弹|全局注入字段（tenantId、sign）|
|第三阶段运行时 | J6触发矩阵+`param_samples.json` |
|第 4 阶段权限树 |不同的模块有不同的形式→全字段只有足够的权限才会触发|
|第五阶段合并| `params_merged.json` + 置信度；永远不要从单个样本中解决 required/optional |

### J10。故障排除

|症状|修复 |
|---|---|
|静态发现的字段名称永远不会在运行时出现 |标记“等待触发”；完成权限树/单击高级过滤器/尝试链接选择的每个选项|
|相同的路径不同的体型|正常 — 每个 `action` 记录一个条目，不强制合并模式 |
|存根响应是假的，但您想要参数 | **查看出站请求** body/headers;不要从存根响应中推断 |
| 400 报告嵌套字段 |注意外包装 `data`/`bizData`/`variables` |
| GraphQL 仅显示操作名称 |展开`variables` JSON；静态查找 `$var: Type` |

---
