# 项目（被测系统及其资源）

一个**项目**对应一个被测系统——站点、应用或服务——并维护它的资源：源码在哪里、部署在哪里、生产环境在
哪里。之后为同一个系统建任务时，不必每次重新收集这些信息。

项目归属于一个**企业**（可选）；不属于任何企业的项目是独立项目。侧边栏的企业切换器会像筛选任务、发现和
资产一样筛选项目。

> **项目是上下文，不是授权。** 项目里记录的任何地址都只是记录：它们不会进入任何任务的范围
> （`task_scope`）、出口策略或目标 pin。代码仓库的主机同样只是代码源的出口规则，不是目标。

---

## 入口

侧边栏 **项目**（`/function/projects`）。页面提供搜索（名称、企业、描述、仓库、地址、包名与负责人）、
新建与编辑对话框、删除确认。列表随侧边栏所选企业过滤。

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

## 数据

迁移 `0043_projects.sql` 新增 `projects` 表：`name` 与归一化后的 `nkey`（唯一索引）、可空的
`company_id`（删除企业时置空，项目保留）、`description`、`resources`、`created_by` 与时间戳。项目里
不存放密钥：`repo_credential_id` 只是引用「Git SSH 密钥」里的记录。
