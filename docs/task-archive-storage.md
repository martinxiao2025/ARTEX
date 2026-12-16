# 任务存档存储

任务存档默认使用本地磁盘。可选的 S3 兼容后端移动
冷任务打包到对象存储，同时保留Archive、Restore和Delete。
活动工作区和 PostgreSQL 仍位于本地。这是任务冷库，而不是
完整安装备份；恢复计划必须保留数据库、数据
目录、存储桶对象以及读取它们所需的凭据或角色。

## 配置

为每个 ARTEX 安装使用专用存储桶和单独的前缀。配置
存储桶的默认加密以匹配下面选择的模式，并强制执行
具有存储桶策略的 mode/key。 ARTEX 不配置或检查存储桶
加密设置。

设置以下服务器环境并重新启动ARTEX：

```dotenv
ARTEX_ARCHIVE_STORAGE=s3
ARTEX_ARCHIVE_S3_ENDPOINT=https://s3.us-east-1.amazonaws.com
ARTEX_ARCHIVE_S3_REGION=us-east-1
ARTEX_ARCHIVE_S3_BUCKET=your-artex-archives
ARTEX_ARCHIVE_S3_PREFIX=artex/tasks
ARTEX_ARCHIVE_S3_SSE=AES256
```

使用 EC2 实例角色、ECS 任务角色或其他 SDK 支持的凭证源，
不需要特定于存档的访问密钥。

|变量|意义|
| --- | --- |
| `ARTEX_ARCHIVE_STORAGE` | `local`（默认）或 `s3`。 |
| `ARTEX_ARCHIVE_S3_ENDPOINT` |需要 HTTPS 原点，没有 bucket/path/query. 本地测试允许环回 HTTP。 |
| `ARTEX_ARCHIVE_S3_REGION` |签约区域；默认为 `us-east-1`。 |
| `ARTEX_ARCHIVE_S3_BUCKET` |必需的存储桶名称。 |
| `ARTEX_ARCHIVE_S3_PREFIX` |对象前缀；默认为 `artex/tasks`。 |
| `ARTEX_ARCHIVE_S3_SSE` | `AES256`（默认值，SSE-S3）或 `aws:kms`（SSE-KMS）。没有未加密模式。 |
| `ARTEX_ARCHIVE_S3_KMS_KEY_ID` |可选的完整 KMS 密钥 ARN（不是别名或裸密钥 ID）；仅对 `aws:kms` 有效。省略使用提供商的托管 KMS 密钥。 |
| `ARTEX_ARCHIVE_S3_ACCESS_KEY_ID` |可选的专用凭证覆盖；必须提供密钥。 |
| `ARTEX_ARCHIVE_S3_SECRET_ACCESS_KEY` |专用覆盖的秘密。 |
| `ARTEX_ARCHIVE_S3_SESSION_TOKEN` |用于专用临时凭证的可选会话令牌。 |
| `ARTEX_ARCHIVE_S3_PATH_STYLE` | `true` 用于路径式服务器；否则使用虚拟托管寻址。 |

无效模式或部分凭据覆盖会导致配置失败，而不是
默默地回退到本地存储或环境凭据。保存
存储桶、端点、前缀和 read/delete 访问，同时保留远程存档。
较旧的本地档案仍然可用；它们不会自动上传。

## 加密和权限

每个单对象上传和分段启动都明确请求
配置服务器端加密。上传验证还需要HEAD
报告所请求的模式和 SSE-KMS 的非空 KMS 密钥标识符。当一个
配置了密钥 ARN，HEAD 必须在 ARTEX 接受之前返回确切的 ARN
物体。大小和完整的 SHA-256 回读仍然是强制性的；加密元数据
不取代内容验证。

对于SSE-KMS，将桶的默认加密和ARTEX都设置为`aws:kms`；
使用客户管理的密钥时，将 `ARTEX_ARCHIVE_S3_KMS_KEY_ID` 设置为预期密钥
关键。显式 `AES256` 请求优先于存储桶的 KMS 默认值，
因此，当存储桶打算使用 KMS 时，请勿将 ARTEX 留在 SSE-S3 上。

主体需要对象上传、读取（HEAD 和范围 GET）、删除和
多部分 upload/abort 权限。对于版本化存储桶，授予
`s3:DeleteObjectVersion` 以及：验证失败会删除刚刚的版本
上传，而不是创建删除标记。 KMS uploads/readback 还需要适用的
`kms:GenerateDataKey` 和 `kms:Decrypt` 的密钥策略和 IAM 权限。
保留旧的 KMS 密钥并在更改密钥或模式时解密权限；恢复
不需要较旧的对象即可使用当前的上传策略。

兼容的提供程序必须支持请求的 SSE 模式及其 HEAD 元数据，
加上条件范围读取。忽略加密请求的提供商
或无法确认是否被拒绝；原来的任务被保留。本地来源和
临时文件保留其现有的本地磁盘保护和限制模式。

参见官方[PutObject加密及权限合约](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html)
和[HEAD加密响应规则](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html)。

## 凭证来源

如果没有特定于存档的覆盖，ARTEX 将使用 AWS SDK 默认凭据
链，包括标准 AWS 环境变量、共享配置文件、Web
身份、ECS 任务凭证和通过 IMDS 的 EC2 实例凭证。角色
凭据保留 SDK 的自动刷新行为。已命名的共享配置文件
可以用 `AWS_PROFILE` 选择。

对于外部 S3 兼容提供商，可以通过以下方式提供专用密钥
存档特定的变量。两个关键字段都是必需的；会话令牌
支持临时凭证。此显式覆盖优先
通过环境 AWS 凭据。运营商提供的临时凭证必须是
由操作员旋转；他们不是 IAM 角色提供者。

服务器启动时，存档客户端会先捕获其凭证配置
ARTEX 删除存档特定的密钥和支持的环境 AWS 凭证变量
从工艺环境来看。因此，代理 shell、工具和 MCP stdio 服务器
不继承这些价值观。角色提供者保留所需的配置
刷新。此环境清理不会限制对共享凭据的访问
文件、令牌文件或实例元数据；这些需要自己的访问控制。

两种凭证模式都会加载共享的 AWS 配置，包括 `AWS_CA_BUNDLE`
对于私人证书颁发机构。所有存档的 HTTP 重定向均被拒绝
请求，包括307/308；直接配置最终端点。

将机密保存在存储库外部的受保护服务环境文件中，并且
前端。 systemd `EnvironmentFile=` 可以指向 root 拥有的 mode-0600 文件。
请参阅 [AWS SDK 凭证链文档](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/configure-gosdk.html)。

## 生命周期

1. 暂停或完成任务并使用其**存档**操作。
2. ARTEX 暂存源文件并构建本地 `.tar.zst` 包。大号
   包使用分段上传，最初是 8 MiB 部分，有两个上传工作人员；
   SDK 增加了特别大的可查找文件的部分大小。
3. ARTEX 确认加密元数据并读回完整的对象，
   检查大小和 SHA-256。仅 ETag 和上传的校验和元数据
   不足的。
4. **只有在验证并成功 PostgreSQL 提交之后** ARTEX 才会执行
   删除本地包和暂存源文件。承诺的档案
   位置是 `s3://` URI；没有架构或存档格式迁移。
5. **恢复**在安装文件和数据库行之前下载并验证。
   仅在恢复提交后才会使用远程包。
6. **删除**提交删除存档存根，然后清理对象。
   持久的日志会保留失败的清理工作。

归档列表仅标识一次**对象存储**或**本地存储**
存储位置存在； queued/uploading 存档不默认为本地
标签。 Upload/download 验证阶段仍然可见。读取使用有界
固定到对象的 ETag 的 8 MiB 范围。每个范围最多有五个 HTTP
尝试总数，包括短暂的服务错误和中断的机构；
SDK 重试在该循环内被禁用。每次尝试有两分钟的限制
取消会中断请求和重试延迟。

## 中断恢复

源暂存和恢复日志与任务档案一起存在。远程清理
期刊位于 `data/archives/tasks/.remote` 下；它们包含位置，而不是
证书。将此目录与 PostgreSQL 和安装数据一起保留。

|中断 |恢复|
| --- | --- |
|在 staging/compression 期间，上传日志存在之前 |回滚暂存的源文件。仅在回滚成功后才删除所有临时包，包括部分写入的 `.partial` 文件。如果清理失败，请保留暂存日志，以便恢复可以重试。该任务保留在 PostgreSQL 中。 |
|上传日志后，验证成功前 |回滚源文件并清理任何未提交的 object/package. 失败的清理保留其日志以供重试。 |
|验证后，数据库提交前|将对象视为未提交：保留原始任务并清理孤立对象。仅验证永远不会授权本地删除。 |
|数据库提交之后，package/staging 清理之前 |保留提交的对象并完成本地清理。即使“恢复”或“删除”已排队，持久位置和校验和也会建立提交。 |
|安装恢复文件之前的 Download/extraction |删除临时提取数据；保留远程对象和存档存根以供再次尝试。 |
|在数据库恢复提交之前已安装恢复的文件 |使用恢复日志回滚已安装的文件。保留远程包。 |
|远程清理之前已提交数据库恢复 |识别已恢复的任务并完成清理，而无需重播数据库行。 |
|在删除恢复的归档存根之前消耗对象 |跳过download/replay；重复幂等对象删除并删除存根。 |
|在数据库删除提交之前删除写入的日志 |当对象的存档存根存在时保留该对象。排队的删除操作可以重试。 |
|在对象删除成功之前已提交数据库删除 |持久发件箱保留 URI 并重试对象删除。 |
|旧的失败上传在使用本地存储重试后仍然存在 |删除废弃的远程对象，但保留已提交的存档行引用的本地包。 |

暂存恢复规则也适用于本地存档。专用测试涵盖
两种存储模式：就绪、恢复队列、删除队列和未提交
州。其他 PostgreSQL/HTTP-S3 测试重建中断的操作
14 持久化边界并重复恢复以检查幂等性。

处理分段上传失败，包括取消，触发中止
一个单独的 30 秒清理上下文。 encryption/content 验证失败
同样删除新上传的对象（其确切版本（如果可用））
同时保留来源。清理失败与
原来的错误。进程突然终止可能仍会留下未完成的分段上传
或对象版本；为不完整的上传配置存储桶生命周期到期时间
和版本保留策略。基于URI的恢复日志不保留
版本 ID，因此在崩溃或失败后生命周期策略仍然是必要的
版本清理。

## 磁盘和传输要求

存档创建仍然需要临时本地空间来存储压缩文件
包裹。恢复需要空间用于下载和提取的文件。满
上传回读和恢复会产生存储读取和适用的传输费用。
失败的远程清理不会阻止不相关的本地存档作业
失败的清理请求返回后进行处理。

## 可选连接检查

使用存档环境运行 `go run ./cmd/artex-archive-check` 进行上传，
验证、下载和删除一个小的独特对象。它执行真正的桶
操作但不触及任务数据，并报告清理失败。

自动化测试使用 HTTP 固定装置作为 S3 和元数据凭证，以及隔离的
PostgreSQL。它们不与实时云存储桶建立兼容性。
