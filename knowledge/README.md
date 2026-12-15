# 知识包

内嵌在 ARTEX 二进制里的小型、带版本号的安全分类知识包。它给规划器和 worker 提供稳定的
标识符，用来做规划，以及在发现与事实里引用：

- **attack**：MITRE ATT&CK Enterprise 技术（706 条）。
- **wstg**：OWASP Web Security Testing Guide 测试项（133 条）。
- **cwe**：MITRE Common Weakness Enumeration 弱点（956 条）。

每个条目带有 id、名称、类别（战术、WSTG 分类或 CWE 抽象层级）、一段由构建脚本截断上限的
简短描述、一个在描述被截断时置位的 `truncated` 标志，以及规范的 URL。

## 来源与许可证

数据文件由官方来源生成，并保留各自的许可证。它们不在仓库的 AGPL-3.0 许可范围内。

| 来源 | 许可证 | 出处 |
|---|---|---|
| attack | MITRE ATT&CK Terms of Use | https://github.com/mitre-attack/attack-stix-data |
| wstg | CC-BY-SA-4.0 | https://github.com/OWASP/wstg |
| cwe | MITRE CWE Terms of Use | https://cwe.mitre.org/data/csv/1000.csv |

署名与许可证全文见 [NOTICE](NOTICE) 和 [licenses/](licenses/)。WSTG 的描述做了缩短；
ID、名称与引用未改动。

## 文件

- `data/attack.json`、`data/wstg.json`、`data/cwe.json`：内嵌的条目。
- `data/sources.json`：每个文件的来源 URL、许可证、抓取日期、来源 SHA-256 与
  条目数。
- `licenses/`：许可证全文。
- `../scripts/knowledge/build.py`：生成器。

## 重新生成

```sh
python3 scripts/knowledge/build.py
```

脚本下载官方来源，重写三个 JSON 文件与 `sources.json`，并刷新许可证文件。生成的数据是
提交进仓库的，所以二进制在运行时不需要网络。提交前审阅 diff：
结果就是一个新的知识包版本。

## 如何使用

只读的 `knowledge_lookup` 工具对规划器和 worker 可用。它接受一个 `source`、一个
`query`（形如 `T1190`、`WSTG-ATHN-01`、`CWE-79` 的 id，或关键词）以及可选的
`limit`（默认 5，最大 20），返回匹配的条目。它读取内嵌的知识包，绝不访问
网络。

## 它不是什么

- 不是训练语料，不是微调数据集，不是一份 RAG 倾倒。
- 不含漏洞利用代码、抓取的靶场题解或厂商专有材料。
- 不是动态源（CISA KEV、NVD、OSV）的容身之处。那些每天都会变，属于运行时获取的
  一层，而不是提交进仓库的知识包。
- 描述为了控制工具输出长度设有上限；完整文本请打开条目的 URL。
