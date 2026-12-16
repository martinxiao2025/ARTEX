# 强化——运营商对第三方代码的批准

选择加入拦截规则，暂停代理并在其之前询问操作员
**获取**第三方代码 - 从 code/exploit 主机、`git clone`、
软件包安装，以及直接通过管道传输到 shell 中的远程内容 — 加上
`third-party-code-review` 告诉代理进行哈希、阻止列表检查的技能，
在运行代码之前阅读并总结代码。

这些规则**不是**由应用程序播种；一切都不会改变，直到你
应用它们。代理自己编写的代码没有门控——只有在
不可信代码进入。

Apply（幂等；重新启动 `artex` 服务，以便拦截器重新加载其
规则缓存）：

    ./hardening/apply-intercept-rules.sh

请求显示在控制台中的“拦截”→“待处理”下。在没有决定的情况下
30 分钟请求被拒绝（代理收到拒绝并采取另一次
路径）。在控制台或 `intercept-rules.sql` 中更改超时或操作。

## 这是什么和不是什么

- **优先级。**规则优先级为70-72，**低于**内置破坏性
  否认（80/90/100）。 `intercept.Match` 返回优先级中的第一条规则-DESC
  命令，因此也是具有破坏性的命令（例如`pip install x && curl -X
  DELETE ...`) 仍然首先命中内置的 DELETE 拒绝而不是
  降级为核准。
- **Tripwire，不是边界。** 正则表达式与原始 `tool_input` JSON 匹配
  尽最大努力。他们有绕过和误报——列出在
  `skills/third-party-code-review/SKILL.md`。真正的控制者是人
  决定他们捕获什么；技能是使代理在以下情况下表现出来的行为：
  不要。
- **一项强制规则。** 读取 `/app/keys/*`、`/proc/<pid>/environ` 或 DSN
  是 `deny` （不是批准）。 SHA-256 黑名单，其余为代理
  纪律。
- **仅目标模式。** 如果运行使用仅目标工具模式，则仅
  会参考内置规则，但不会参考这些规则；该技能仍然对代理具有约束力。

## 测试

`hardening/rulecheck_test.go` 直接解析 `[hardening]` 规则
`intercept-rules.sql`，通过 `intercept.Match` 运行它们（Go RE2），并且
断言正匹配，关闭旁路，记录打开 bypasses/false
积极的，并且优先级低于内置的破坏性否认：

    去测试 -v ./hardening
