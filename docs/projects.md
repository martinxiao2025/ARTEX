# 项目（被测系统及其资源）

一个**项目**对应一个被测系统——站点、应用或服务——并维护它的资源：源码在哪里、部署在哪里、生产环境在
哪里。之后为同一个系统建任务时，不必每次重新收集这些信息。

项目归属于一个**企业**（可选）；不属于任何企业的项目是独立项目。侧边栏的企业切换器会像筛选任务、发现和
资产一样筛选项目。

> **项目是上下文，不是授权。** 项目里记录的任何地址都只是记录：它们不会自行进入任何任务的范围
> （`task_scope`）、出口策略或目标 pin。只有在建任务时由操作者勾选的地址，才作为**已审批**的范围
> 随任务创建写入（见下文「任务」）。代码仓库的主机同样只是代码源的出口规则，不是目标。

---

## 入口

侧边栏 **项目**（`/function/projects`）。页面提供搜索（名称、企业、描述、仓库、地址、包名与负责人）、
新建与编辑对话框、删除确认。列表随侧边栏所选企业过滤。

每一行的「任务」列显示该项目当前的任务数，点开是按该项目筛选的任务列表；「发现」列显示该项目累计的
发现数（悬停按严重级分解），点开是发现页按该项目筛选的结果。行尾的「为该项目新建任务」
（`/function/tasks?project=<id>&new=1`）打开建任务抽屉并选中该项目。

## 资源目录

资源是一个固定字段的对象，服务端逐项校验并归一化后存入 `projects.resources`（JSONB）。

| 字段 | JSON 键 | 规则 | 归一化 |
| --- | --- | --- | --- |
| 源码仓库 | `repo_url` | `git@host:group/repo.git`、`ssh://git@host[:port]/…`、`https://…`、`http://…`（与代码源相同的规则，见 [code-sources.md](code-sources.md)）；最长 2048 字节；不接受 `file://`、`git://`、`ext::`、带用户名或密码的 HTTP(S) 地址 | 去掉 `.git` 后缀，主机小写 |
| 分支或标签 | `repo_ref` | 分支或标签名；提交 ID 被拒绝；最长 200 字节 | 去首尾空白；留空表示远端默认分支 |
| 部署密钥 | `repo_credential_id` | 「管理 → Git SSH 密钥」里的部署密钥；必须是**仓库所在主机**上注册的密钥 | 只能配合 `repo_url` 使用 |
| 部署地址 | `deploy_urls` | 每行一个：`http`/`https` URL，或 `host[:port][/path]` | scheme 与主机小写，去掉片段；去重 |
| 生产地址 | `prod_urls` | 同上 | 同上 |
| 包名 | `package_name` | Android 包名（如 `com.example.app`）：小写、点分隔、至少两段、每段以字母或下划线开头 | 小写 |
| 负责人 | `owner` | 最长 200 个字符 | 去首尾空白 |
| 联系方式 | `contact` | 最长 200 个字符 | 去首尾空白 |

其他限制：名称最长 120 个字符，描述最长 4000 个字符；每个地址列表最多 32 个地址，单个地址最长 2048
字节；地址里不允许空白、控制字符或反斜杠，也不允许带用户名或密码。

### 名称的唯一性

项目名称在**大小写与空白归一**之后必须唯一：`Billing Portal` 与 `billing  portal` 是同一个名称，第二个会
被拒绝（409）。重命名会释放旧名称。

### 部署密钥

- 对话框里只提供与**仓库所在主机**匹配的密钥；服务端会再次校验，仓库换到别的主机而密钥没换的请求
  会被拒绝。
- 仓库地址改到另一个主机时，之前选的密钥会被清掉，不会被发出去。
- 被项目引用的密钥计入「使用方」，不能删除，也不能改到别的主机——与代码源引用密钥时的规则相同。

## 任务

建任务表单的顺序是**项目 → 任务分类 → 其余配置**：

1. **项目**（可选）。选择器列出全部项目，与侧边栏所选企业无关。选中后显示项目资源卡：企业、仓库与
   分支、包名、负责人、联系方式，以及**建议的范围**——项目的部署地址与包名预勾选，生产地址默认不勾选
   并标明「生产地址」。每个地址只按它自己提议：`https://host.example/path` 提议的是主机
   `host.example`，不是它的父域名，也不带路径；IP 地址按 `ip` 提议，其他主机按 `subdomain`，包名按
   `app`。同时列为部署地址与生产地址的只提议一次，且不预勾选。
2. **任务分类**。选择分类即套用它的初始化信息（侧边栏「测试项目 → 任务分类」）。分类在
   `resource_fields` 里标记为**必填**的资源，所选项目没有携带时，建任务按钮保持禁用，并给出到项目页面
   的入口；服务端同样拒绝这样的创建（`400`）。
3. **其余配置**与原来相同。

项目只做预填，每一项都可以改：仓库预填为一条代码源（带分支与部署密钥），企业预填进企业选择器。换
项目时，上一个项目带入而未被修改的代码源会移出，操作者自己添加的保留。**勾选的地址在任务创建时才写入
范围**：经现有的操作者路径写成 `task_scope` 行（`source='manual'`、`approved_by_operator=true`），有
范围的任务目标门禁默认开启；没有勾选的地址、以及生产地址，始终只是项目里的记录。

任务保存创建那一刻的关联：`tasks.project_id` 指向项目，任务 DTO 带 `project_name`。之后项目改名，
任务的 `project_name` 随之更新；删除项目时任务保留，只解除关联。归档恢复保留项目关联，项目已删除时
恢复为无项目并记一条 warning。任务的「测试范围」页可以像以往一样增删范围行。

任务页提供项目筛选（与状态、分类筛选一起保存在本地），每一行在任务名下显示项目名，搜索也匹配项目
名；任务详情头的项目名链接到按该项目筛选的任务列表。带范围声明的链接
`/function/tasks?project=<id>`（可加 `&new=1`）设置筛选并按需打开建任务抽屉，地址栏里的参数随即去掉，
所以不会盖过之后改动的筛选。

只有操作者的建任务路径（`POST /api/tasks`）接受 `project_id` 与 `scope`；agent 的 `spawn_task` 不传，
因此派生任务既不继承项目也不继承范围。

## API

所有端点都要求登录（`perm.Authenticated`）。请求体上限 256 KiB。

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/projects` | 列表；`?company_id=N` 只列出该企业的项目 |
| `POST /api/projects` | 新建。请求体带 `name`、`company_id`（可空）、`description`、`resources` |
| `GET /api/projects/{id}` | 单个项目；不存在时 404 |
| `PATCH /api/projects/{id}` | 只写入请求里出现的键：`company_id: null` 清除企业，`resources` 整体替换（`{}` 即清空） |
| `DELETE /api/projects/{id}` | 删除项目及其记录的资源；不存在时 404 |

错误码：`400` 校验失败（消息指明是哪个字段）、`404` 项目不存在、`409` 名称已被占用。

任务侧的端点是 `POST /api/tasks`，它多带两个字段（都不带时与以前完全一样）：

| 字段 | 说明 |
| --- | --- |
| `project_id` | 项目的 ID；必须是存在的项目，否则 `400`（`project not found or invalid`） |
| `scope` | `[{kind, value}]`，`kind` 限 `root_domain`、`subdomain`、`ip`、`cidr`、`app`；最多 64 条，单条最长 512 字节，去重后写入；任何一条不合法都返回 `400`（`invalid scope: …`），不留半成品任务 |

所选任务分类声明的必填项目资源，项目没有携带时返回 `400`。任务的 DTO 带 `project_id` 与
`project_name`。

响应示例：

```json
{
  "id": 7,
  "name": "Billing Portal",
  "company_id": 3,
  "company_name": "Acme",
  "description": "the billing system",
  "resources": {
    "repo_url": "git@gitlab.example.com:acme/billing",
    "repo_ref": "main",
    "repo_credential_id": 12,
    "deploy_urls": ["https://billing.example.com/", "203.0.113.10:8080"],
    "prod_urls": ["billing.example.invalid"],
    "package_name": "com.acme.billing",
    "owner": "Alice",
    "contact": "alice@example.com"
  },
  "created_by": "ARTEX",
  "created_at": "2026-12-17T08:00:00Z",
  "updated_at": "2026-12-17T08:00:00Z"
}
```

## 发现

发现带它记录时所属任务的项目：`RecordFinding` 与独立发现表的两条写入路径都会从任务带出
`project_id`。任务被删除后，发现保留（包括其项目关联，出现在「未关联任务」桶里）；项目被删除后，
发现保留但回到「未关联项目」。

发现页的列表、按任务分组与按资产三个视图共用一个项目筛选（`?project=<id>`，`__none__` 表示未关联
项目），列表的任务列与详情页显示项目并可跳转到对应筛选；CSV 导出增加「Project」列，Markdown 导出
与任务报告头部带项目行。`GET /api/exploration/findings`、`/groups`、`/asset-tree`、`/stats` 与
`/export` 都接受同一个 `project` 参数。

## 数据

迁移 `0043_projects.sql` 新增 `projects` 表：`name` 与归一化后的 `nkey`（唯一索引）、可空的
`company_id`（删除企业时置空，项目保留）、`description`、`resources`、`created_by` 与时间戳。项目里
不存放密钥：`repo_credential_id` 只是引用「Git SSH 密钥」里的记录。

迁移 `0046_tasks_project.sql` 给 `tasks` 加上可空的 `project_id`（删除项目时置空，任务保留）与按项目
列出任务的索引。`projects` 表与这一列也写在 `schema.sql` 里，全新安装与升级后的结构相同。

迁移 `0047_findings_project.sql` 给 `findings` 加上可空的 `project_id`（删除项目时置空，发现保留）
与 `(project_id, created_at DESC)` 部分索引，并把已有发现按其任务回填项目。这一列同样写在
`schema.sql` 里。项目的发现计数按严重级分桶，随 `GET /api/projects` 与 `GET /api/projects/{id}`
返回（无发现时缺省）。
