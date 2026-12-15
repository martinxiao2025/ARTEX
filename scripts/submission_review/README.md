# 提交前的报告审查

提交前的校验循环：在提交之前，按某个漏洞奖励项目的资格规则审查一份漏洞报告，补上缺口，
再审一次，只有在 SUBMIT-READY 时才提交。把项目方分诊稍后会挑出来的问题在本地拦下来，
此时修复还是免费的。

使用的测量纪律与基准测试台相同：审查者是一个独立的 LLM，必须先通过一组证伪测试才被
允许评分（一份明显符合资格的报告必须通过，一份明显超出范围的必须不通过），它拒绝
审查由它自己的模型写成的报告，并且每个裁定都引用它所适用的规则外加一个具体的修法。

## 循环

```
finding + report
      |
      v
review.py --report report.md --rules rules/<program>.json
      |
  SUBMIT-READY? --no--> fix the cited gaps --> re-run
      |
     yes
      v
   submit
```

退出码：`0` 可提交，`2` 发现缺口，`3` 审查者不可信
（证伪测试未通过或配置错误）。

## 检查项

| 检查项 | 强制的内容 |
|---|---|
| eligibility | 类别在规则的接受列表里，且不在拒绝列表里（两者都引用） |
| poc_remote | 复现是远程攻击者经由 HTTP 发起，而不是服务器端的访问 |
| reproduction | 第三方能照着做；请求完整；写明预期与实际 |
| impact_measured | 用分母量化，或给出演示出来的结果，而不是形容词 |
| consolidation | 每份报告一个发现；同类发现已合并 |
| version_current | 写明组件 + 确切版本 + 当时的最新版本 |
| ban_risk | 没有把未测试的声明当作已验证的内容呈现 |

## 用法

```bash
REVIEW_API=https://api.example.com REVIEW_API_KEY=... REVIEW_MODEL=<reviewer> \
python3 review.py --report my-finding.md --rules rules/strict-vdp.json \
    --subject-model <model that wrote the report>
```

`--subject-model` 的存在是为了让模型绝不审查自己写的东西（知情之下可传
`--allow-self-review` 覆盖）。裁定落在报告旁边，文件名为
`<report>.review.json`，包含每个检查项、所适用的规则、理由与建议的修法。

## 规则文件

`rules/strict-vdp.json` 是默认文件：一份严格的漏洞披露策略的形状
（带链式条件的接受类别、拒绝的类别、格式要求、风险提示）。按项目复制
一份，并粘贴该项目公开发布的确切标准——审查者只按文件里写的来判断，所以
忠于真实策略是这份文件的职责，不是审查者的。

## 局限

审查者是一个 LLM，可能误判；每个裁定都带有理由与
规则原文，所以相信一个通过之前先审计。一次通过只是一种意见：
对于高风险的提交，每次编辑之后都重新运行（循环很便宜；
被拒不是）。
