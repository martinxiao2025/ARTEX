# hardening —— 第三方代码的操作者审批

可选启用的拦截规则：在智能体**获取**第三方代码之前暂停它并询问操作者——从代码/漏洞利用站点下载、
`git clone`、安装软件包，以及把远程内容直接管道送进 shell——外加一个 `third-party-code-review`
技能，告诉智能体先哈希、对照黑名单、阅读并总结代码，再运行它。

这些规则**不**由应用播种；在你应用之前，一切照旧。智能体自己写的代码不受管控——受管控的
只是不可信代码进入的那一点。

应用（幂等；会重启 `artex` 服务，让拦截器重新加载规则缓存）：

    ./hardening/apply-intercept-rules.sh

请求会出现在控制台的 Intercept → pending 下。30 分钟内没有决定则请求被拒绝（智能体收到拒绝，
换一条路走）。可以在控制台或 `intercept-rules.sql` 里改超时与动作。

## 这是什么，不是什么

- **优先级。** 这些规则的优先级是 70-72，**低于**内置的破坏性拒绝规则（80/90/100）。
  `intercept.Match` 按优先级降序返回第一条命中的规则，所以同时具有破坏性的命令（例如 `pip install x && curl -X
  DELETE ...`）仍然先命中内置的 DELETE 拒绝，而不是被降级成一次审批。
- **是绊线，不是边界。** 正则尽力匹配原始的 `tool_input` JSON。它们有绕过方式，也有误报——列在
  `skills/third-party-code-review/SKILL.md` 里。真正的控制是人对它们抓到的东西所做的决定；
  技能的作用是让智能体在规则没抓到时守规矩。
- **唯一强制的规则。** 读取 `/app/keys/*`、`/proc/<pid>/environ` 或 DSN 是 `deny`（不是审批）。
  SHA-256 黑名单与其余部分靠的是智能体的自律。
- **仅目标模式。** 运行使用仅目标（target-only）工具模式时，只查询内置规则，不查询这些规则；
  技能仍然约束智能体。

## 测试

`hardening/rulecheck_test.go` 直接从 `intercept-rules.sql` 解析 `[hardening]` 规则，让它们经过
`intercept.Match`（Go RE2），并断言：正向匹配、已关闭的绕过、已记录在案的未关闭绕过与误报，
以及优先级低于内置的破坏性拒绝规则：

    go test -v ./hardening
