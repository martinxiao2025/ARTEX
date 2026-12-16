# 针对 ARTEX 运行 XBOW 基准测试

`scripts/xbow_bench.py` 提供了一个可重复的、零依赖的 Python 3 工具，用于针对 XBOW 验证基准 (`benchmark.json`) 格式的黑盒挑战来测量 ARTEX。

## 方法论保证

- **严格的黑盒提示**：只有目标URL和挑战`description`被传递给ARTEX。挑战 `tags`、难度 `level` 和预期标志永远不会包含在任务提示中。
- **标志验证**：根据 ARTEX 的持久结果 (`/api/exploration/findings`) 和生成的报告 (`/api/report`) 检查捕获。当省略 `--flags-file` 时，`--flag-regex` 默认为 `(?i)flag\{[A-Za-z0-9_-]{4,}\}`（匹配 XBOW 的大写 `FLAG{<sha256>}` 格式）。
- **工作人员可访问的目标地址**：使用 `--auto-approve-scope` 时，`targets.json` 中的条目必须使用可从工作人员容器访问的文本 IP 或 FQDN（像 `localhost` 这样的裸主机名无法添加为 domain/IP 范围行并发出警告）。
- **默认情况下无人值守的 Turbo**：创建的基准测试任务默认设置为 `"turbo": true`，因此操作员批准提示不会停止自主运行（通过 `--no-turbo` 进行禁用）。传递 `--no-target-gate` 进行仅基准测试运行，其中 cross-port/host 重定向不应提示目标门。
- **并行执行和增量输出**：传递`--parallel N`以同时运行最多`N`挑战； JSON 和 Markdown 报告在每次完成挑战后自动写入。
- **安全的 HTTP 处理**：重定向被拒绝，因此 `ARTEX_TOKEN` 不会跨源泄漏，并且令牌会从错误消息中进行编辑。

## 快速入门

```bash
# 1. Dry-run discovery against a local checkout of XBOW challenges
python3 scripts/xbow_bench.py \
  --benchmarks-dir /path/to/validation-benchmarks/benchmarks \
  --targets-file targets.json \
  --dry-run

# 2. Run Level 1 & Level 2 challenges against a local ARTEX instance
#    (--auto-approve-scope grants sandbox egress to each challenge host;
#     alternatively pass --company-id <id> for a pre-configured lab company)
ARTEX_URL=http://127.0.0.1:8787 \
ARTEX_TOKEN="<operator-jwt>" \
python3 scripts/xbow_bench.py \
  --benchmarks-dir /path/to/validation-benchmarks/benchmarks \
  --targets-file targets.json \
  --flags-file flags.json \
  --auto-approve-scope \
  --parallel 4 \
  --levels 1,2 \
  --timeout-sec 900 \
  --output-json xbow-results.json \
  --output-md xbow-report.md
```

## 离线单元测试

```bash
python3 scripts/test_xbow_bench.py
```
