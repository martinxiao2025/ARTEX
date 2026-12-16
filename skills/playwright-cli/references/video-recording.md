# 视频录制

将浏览器自动化会话捕获为视频以进行调试、记录或验证。生成 WebM（VP8/VP9 编解码器）。

## 基本录音

```bash
# Open browser first
playwright-cli open

# Start recording
playwright-cli video-start demo.webm

# Add a chapter marker for section transitions
playwright-cli video-chapter "Getting Started" --description="Opening the homepage" --duration=2000

# Navigate and perform actions
playwright-cli goto https://example.com
playwright-cli snapshot
playwright-cli click e1

# Add another chapter
playwright-cli video-chapter "Filling Form" --description="Entering test data" --duration=2000
playwright-cli fill e2 "test input"

# Stop and save
playwright-cli video-stop
```

## 最佳实践

### 1. 使用描述性文件名

```bash
# Include context in filename
playwright-cli video-start recordings/login-flow-2024-01-15.webm
playwright-cli video-start recordings/checkout-test-run-42.webm
```

### 2. 记录完整的英雄脚本。

当为用户录制视频或作为工作证明时，最好创建一个代码片段并使用运行代码执行它。
它允许在动作之间插入适当的暂停并注释视频。为此有新的 Playwright API。

1) 使用 CLI 执行场景并记下所有定位器和操作。您将需要这些定位器来请求其边界框以突出显示。
2) 使用预期的视频脚本创建一个文件（如下）。使用带有延迟的 pressSequentially 来实现良好的打字效果，并进行合理的暂停。
3) 使用 playwright-cli 运行代码 --filename your-script.js

**重要**：叠加层是 `pointer-events: none` — 它们不会干扰页面交互。在页面上单击、填充或执行任何操作时，您可以安全地保持粘性叠加层可见。

```js
async page => {
  await page.screencast.start({ path: 'video.webm', size: { width: 1280, height: 800 } });
  await page.goto('https://demo.playwright.dev/todomvc');

  // Show a chapter card — blurs the page and shows a dialog.
  // Blocks until duration expires, then auto-removes.
  // Use this for simple use cases, but always feel free to hand-craft your own beautiful
  // overlay via await page.screencast.showOverlay().
  await page.screencast.showChapter('Adding Todo Items', {
    description: 'We will add several items to the todo list.',
    duration: 2000,
  });

  // Perform action
  await page.getByRole('textbox', { name: 'What needs to be done?' }).pressSequentially('Walk the dog', { delay: 60 });
  await page.getByRole('textbox', { name: 'What needs to be done?' }).press('Enter');
  await page.waitForTimeout(1000);

  // Show next chapter
  await page.screencast.showChapter('Verifying Results', {
    description: 'Checking the item appeared in the list.',
    duration: 2000,
  });

  // Add a sticky annotation that stays while you perform actions.
  // Overlays are pointer-events: none, so they won't block clicks.
  const annotation = await page.screencast.showOverlay(`
    <div style="position: absolute; top: 8px; right: 8px;
      padding: 6px 12px; background: rgba(0,0,0,0.7);
      border-radius: 8px; font-size: 13px; color: white;">
      ✓ Item added successfully
    </div>
  `);

  // Perform more actions while the annotation is visible
  await page.getByRole('textbox', { name: 'What needs to be done?' }).pressSequentially('Buy groceries', { delay: 60 });
  await page.getByRole('textbox', { name: 'What needs to be done?' }).press('Enter');
  await page.waitForTimeout(1500);

  // Remove the annotation when done
  await annotation.dispose();

  // You can also highlight relevant locators and provide contextual annotations.
  const bounds = await page.getByText('Walk the dog').boundingBox();
  await page.screencast.showOverlay(`
    <div style="position: absolute;
      top: ${bounds.y}px;
      left: ${bounds.x}px;
      width: ${bounds.width}px;
      height: ${bounds.height}px;
      border: 1px solid red;">
    </div>
    <div style="position: absolute;
      top: ${bounds.y + bounds.height + 5}px;
      left: ${bounds.x + bounds.width / 2}px;
      transform: translateX(-50%);
      padding: 6px;
      background: #808080;
      border-radius: 10px;
      font-size: 14px;
      color: white;">Check it out, it is right above this text
    </div>
  `, { duration: 2000 });

  await page.screencast.stop();
}
```

拥抱创造力，叠加是强大的。

### 叠加 API 摘要

|方法|使用案例|
|--------|----------|
| `page.screencast.showChapter(title, { description?, duration?, styleSheet? })` |背景模糊的全屏章节卡 — 适合章节过渡 |
| `page.screencast.showOverlay(html, { duration? })` |自定义 HTML 覆盖 — 用于标注、标签、突出显示 |
| `disposable.dispose()` |删除无持续时间添加的粘性覆盖层 |
| `page.screencast.hideOverlays()` / `page.screencast.showOverlays()` |暂时 hide/show 所有覆盖 |

## 追踪与视频

|特色|视频 |追踪 |
|---------|-------|---------|
|输出| WebM 文件 |跟踪文件（可在跟踪查看器中查看）|
|演出 |视觉记录 | DOM 快照、网络、控制台、操作 |
|使用案例|演示、文档 |调试、分析|
|尺寸|更大|较小|

## 局限性

- 录音会稍微增加自动化开销
- 大型录音可能会消耗大量磁盘空间
