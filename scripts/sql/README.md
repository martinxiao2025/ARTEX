# 在线的任务查询索引

`20261115-task-query-indexes.sql` 为已有的查询新增两个 PostgreSQL 索引：

- `activity(tool_use_id) INCLUDE (is_error) WHERE kind = 'tool_result'` 支持 `internal/data/db/commands.go` 里的工具结果关联（`LEFT JOIN activity r ON r.tool_use_id = u.tool_use_id AND r.kind = 'tool_result'`）。该关联不约束结果行的探索 ID，所以已有的 `idx_act_tool_call (exploration_id, tool_use_id, id)` 的前导键不适合它。
- `llm_usage((COALESCE(task_id, '')), model) INCLUDE (task_id, input_tokens, output_tokens, cache_read, cache_write)` 覆盖 `internal/data/db/llm_usage.go` 里按任务的模型聚合（`TokenByModel`）。该查询按 `COALESCE(task_id,'') = $1` 过滤并按 `model` 分组。表达式与该谓词一致；已有的 `idx_llm_usage_model (task_id, model)` 无法服务于它。

## 应用

```sh
psql -X -v ON_ERROR_STOP=1 -d <database> -f scripts/sql/20261115-task-query-indexes.sql
```

在事务之外运行：`CREATE INDEX CONCURRENTLY` 不能在事务内执行，所以不要把文件包进 `BEGIN`/`COMMIT`，也不要用 `psql -1`。使用部署日常使用的 PostgreSQL 身份认证。

两个索引都是并发创建的，所以正常的读写可以继续。脚本设置了 5 秒的锁超时、10 分钟的语句超时与有界的维护资源。它最后的 `VACUUM (ANALYZE)` 是一次普通的 vacuum，不是 `VACUUM FULL`；它更新可见性与统计信息，使覆盖索引能够用于仅索引扫描。

这是一次显式的、一次性的维护步骤，不是编号迁移。`internal/data/db/migrate.go` 在事务内运行每个迁移文件，而 `CONCURRENTLY` 在事务内不被允许。启动时普通的 `CREATE INDEX` 会在整个构建期间锁住 `activity` 的写入。不需要重启应用或数据库。

## 中断之后

脚本在同名索引已存在时会故意失败。一次部分运行可能在第二个索引失败之前已经创建了第一个。被中断的并发构建也可能留下一个无效索引。重试之前，先检查两个索引的状态：

```sql
SELECT c.relname, i.indisvalid, i.indisready
FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
WHERE c.relname IN ('idx_activity_tool_result_lookup', 'idx_llm_usage_task_model_tokens');
```

两个索引都必须显示 `indisvalid = true` 与 `indisready = true`。对无效或未就绪的索引，用 `DROP INDEX CONCURRENTLY` 删除，或运行下面的回滚，然后重新运行脚本。

## 回滚

```sh
psql -X -v ON_ERROR_STOP=1 -d <database> -f scripts/sql/20261115-task-query-indexes.rollback.sql
```

回滚只删除这两个索引，并发地，并且只在它们存在时删除。表数据保留。应用之前请审阅当前的索引定义。不需要重启应用。
