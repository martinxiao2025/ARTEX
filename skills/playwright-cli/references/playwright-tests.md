# 运行剧作家测试

要运行 Playwright 测试，请使用 `npx playwright test` 命令或包管理器脚本。要避免打开交互式 html 报告，请使用 `PLAYWRIGHT_HTML_OPEN=never` 环境变量。

```bash
# Run all tests
PLAYWRIGHT_HTML_OPEN=never npx playwright test

# Run all tests through a custom npm script
PLAYWRIGHT_HTML_OPEN=never npm run special-test-command
```

# 调试剧作家测试

要调试失败的 Playwright 测试，请使用 `--debug=cli` 选项运行它。该命令将在开始时暂停测试并打印调试指令。

**IMPORTANT**：在后台运行命令并检查输出，直到打印“调试指令”。确保完成后停止该命令。

打印包含会话名称的说明后，使用 `playwright-cli` 附加会话并浏览页面。

```bash
# Run the test
PLAYWRIGHT_HTML_OPEN=never npx playwright test --debug=cli
# ...
# ... debugging instructions for "tw-abcdef" session ...
# ...

# Attach to the test
playwright-cli attach tw-abcdef
```

当您探索并寻找修复方案时，请保持测试在后台运行。
测试在开始时暂停，因此您应该跨过或在特定位置暂停
最有可能出现问题的地方。

您使用 `playwright-cli` 执行的每个操作都会生成相应的 Playwright TypeScript 代码。
此代码出现在输出中，可以直接复制到测试中。大多数时候，应该更新特定的定位器或期望，但这也可能是应用程序中的错误。运用你的判断力。

修复测试后，停止后台测试运行。重新运行以检查测试是否通过。
