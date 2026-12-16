# 在线任务查询索引

`20261115-task-query-indexes.sql` 为现有查询添加两个 PostgreSQL 索引：

- `activity(tool_use_id) INCLUDE (is_error) WHERE kind = 'tool_result'` 支持 `db/commands.go` (`LEFT JOIN activity r ON r.tool_use_id = u.tool_use_id AND r.kind = 'tool_result'`) 中的工具结果连接。该连接不限制结果行的探索 ID，因此现有的 `idx_act_tool_call (exploration_id, tool_use_id, id)` 具有错误的前导键。
- `llm_usage((COALESCE(task_id, '')), model) INCLUDE (task_id, input_tokens, output_tokens, cache_read, cache_write)` 涵盖了 `db/llm_usage.go` (`TokenByModel`) 中的每个任务模型聚合。该查询对 `COALESCE(task_id,'') = $1` 进行过滤并按 `model` 进行分组。表达式与谓词匹配；现有的`idx_llm_usage_model (task_id, model)`无法为其提供服务。

## 申请

```sh
psql -X -v ON_ERROR_STOP=1 -d <database> -f scripts/sql/20261115-task-query-indexes.sql
```

在事务外部运行它：`CREATE INDEX CONCURRENTLY` 无法在事务内部运行，因此不要将文件包装在 `BEGIN`/`COMMIT` 中或使用 `psql -1`。使用部署的正常 PostgreSQL 身份验证。

两个索引是同时创建的，因此正常的读取和写入将继续。该脚本设置了 5 秒的锁定超时、10 分钟的语句超时和有限的维护资源。它最终的`VACUUM (ANALYZE)`是一个普通的真空，而不是`VACUUM FULL`；它更新可见性和统计信息，以便覆盖索引可以提供仅索引扫描。

这是一个明确的一次性维护步骤，而不是编号的迁移。 `db/migrate.go` 在事务内运行每个迁移文件，其中不允许使用 `CONCURRENTLY`。启动时的普通 `CREATE INDEX` 会锁定 `activity` 以防止整个构建的写入。无需重新启动应用程序或数据库。

## 中断后

如果已存在同名索引，则该脚本会故意失败。部分运行可能在第二个索引失败之前创建了第一个索引。中断的并发构建也会留下无效的索引。在重试之前，检查两个索引的状态：

```sql
SELECT c.relname, i.indisvalid, i.indisready
FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
WHERE c.relname IN ('idx_activity_tool_result_lookup', 'idx_llm_usage_task_model_tokens');
```

两者都必须显示 `indisvalid = true` 和 `indisready = true`。使用 `DROP INDEX CONCURRENTLY` 删除无效或未就绪的索引，或运行下面的回滚，然后重新运行脚本。

## 回滚

```sh
psql -X -v ON_ERROR_STOP=1 -d <database> -f scripts/sql/20261115-task-query-indexes.rollback.sql
```

回滚仅同时删除这两个索引，并且仅当它们存在时才删除。表数据被保留。在应用当前索引定义之前检查它。无需重新启动应用程序。
