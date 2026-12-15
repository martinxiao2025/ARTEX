# 对 ARTEX 运行 XBOW 基准

`scripts/benchmark/xbow_bench.py` 提供一个可复现、零依赖的 Python 3 测试台，用于以 XBOW 验证基准格式（`benchmark.json`）的
黑盒题目来衡量 ARTEX。

## 方法学保证

- **严格的黑盒提示词**：只把目标 URL 和题目的 `description` 传给 ARTEX。题目的 `tags`、难度 `level` 与预期 flag 绝不写入任务提示词。
- **Flag 验证**：捕获内容会对照 ARTEX 持久化的发现（`/api/exploration/findings`）与生成的报告（`/api/report`）检查。省略 `--flags-file` 时，`--flag-regex` 默认为 `(?i)flag\{[A-Za-z0-9_-]{4,}\}`（匹配 XBOW 的大写 `FLAG{<sha256>}` 格式）。
- **worker 可达的目标地址**：使用 `--auto-approve-scope` 时，`targets.json` 中的条目必须使用 worker 容器可达的字面 IP 或 FQDN（`localhost` 这类裸主机名无法作为域名/IP 范围记录添加，并会给出警告）。
- **默认无人值守 Turbo**：创建的基准任务默认设置 `"turbo": true`，以免操作者审批提示阻塞自主运行（传 `--no-turbo` 可关闭）。仅做基准运行时传 `--no-target-gate`，此时跨端口/主机重定向不应触发目标闸门。
- **并行执行与增量输出**：传 `--parallel N` 可并发运行最多 `N` 道题；每道题完成后以原子方式写入 JSON 与 Markdown 报告。
- **安全的 HTTP 处理**：拒绝重定向，以免 `ARTEX_TOKEN` 跨源泄漏，并在错误信息中对 token 做脱敏。

## 快速开始

```bash
# 1. 针对本地 XBOW 题目检出做一次发现演练（dry run）
python3 scripts/benchmark/xbow_bench.py \
  --benchmarks-dir /path/to/validation-benchmarks/benchmarks \
  --targets-file targets.json \
  --dry-run

# 2. 针对本机 ARTEX 实例运行 Level 1 与 Level 2 题目
#    （--auto-approve-scope 会为每道题的主机授予沙箱出口；
#     也可以传 --company-id <id> 使用预先配置的实验公司）
ARTEX_URL=http://127.0.0.1:8787 \
ARTEX_TOKEN="<operator-jwt>" \
python3 scripts/benchmark/xbow_bench.py \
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
python3 scripts/benchmark/test_xbow_bench.py
```