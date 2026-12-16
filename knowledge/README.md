# 知识包

嵌入 ARTEX 二进制文件中的小型版本化安全分类包。它给出了
规划者和工作人员有稳定的标识符来规划和引用
调查结果和事实：

- **攻击**：MITRE ATT&CK Enterprise 技术（706 条）。
- **wstg**：OWASP Web 安全测试指南测试（133 条）。
- **cwe**：MITRE 常见弱点枚举弱点（956 个条目）。

每个条目都带有一个 id、一个名称、一个类别（战术、WSTG 类别或 CWE
抽象），由构建脚本限制的简短描述，`truncated` 标志
当描述被删除时，以及规范的 URL。

## 来源和许可

数据文件由官方来源生成并保留自己的
许可证。存储库的 AGPL-3.0 许可证不涵盖它们。

|来源 |许可证|来源 |
|---|---|---|
|攻击| MITRE ATT&CK 使用条款 | https://github.com/mitre-attack/attack-stix-data |
| wstg | CC-BY-SA-4.0 | https://github.com/OWASP/wstg |
|西韦 | MITRE CWE 使用条款 | https://cwe.mitre.org/data/csv/1000.csv |

请参阅 [NOTICE](NOTICE) 和 [licenses/](licenses/) 了解归属和
许可文本。 WSTG 描述被缩短； ID、姓名和参考资料
没有变化。

## 文件

- `data/attack.json`、`data/wstg.json`、`data/cwe.json`：嵌入条目。
- `data/sources.json`：来源 URL、许可证、检索日期、来源 SHA-256 和
  每个文件的条目计数。
- `licenses/`：许可证文本。
- `../scripts/knowledge/build.py`：生成器。

## 重建

```sh
python3 scripts/knowledge/build.py
```

该脚本下载官方源码，重写三个JSON文件并
`sources.json`，并刷新许可证文件。生成的数据已提交
因此二进制文件在运行时不需要网络。在提交之前检查差异：
结果是一个新的包版本。

## 如何使用

只读 `knowledge_lookup` 工具可供规划者和
工作者。它接受 `source`、`query`（诸如 `T1190` 之类的 id，
`WSTG-ATHN-01`、`CWE-79` 或关键字）和可选的 `limit`（默认 5，最大
20)，并返回匹配的条目。它读取嵌入式包，而不是
网络。

## 它不是什么

- 不是训练语料库，不是微调数据集，不是 RAG 转储。
- 没有漏洞利用代码，没有抄袭的实验室文章，没有特定于供应商的材料。
- 不是动态提要的地方（CISA KEV、NVD、OSV）。这些每天都在变化，并且
  属于运行时获取层，而不属于提交的包。
- 工具输出的描述有上限；打开条目 URL 获取全文。
