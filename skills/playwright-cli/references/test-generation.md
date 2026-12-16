# 测试生成（计划→生成→修复）

使用 `playwright-cli` 创作和维护 Playwright 测试的端到端工作流程。每个 `playwright-cli` 操作都会发出等效的 Playwright TypeScript，生成的代码是每个测试的原材料。以下部分可以独立使用：

- **生成如何工作** - 其他一切都依赖的核心机制：操作变成 TypeScript，以及如何添加断言。
- **计划** — 探索应用程序，生成描述要测试内容的规范文件。
- **生成** — 将规范转换为 Playwright 测试文件。如果规范模糊或陈旧，请更新规范。
- **治愈** — 诊断失败的测试，修复代码，使规范与现实保持一致。

计划/生成/修复依靠相同的机制：在后台运行 `npx playwright test --debug=cli`，然后运行 `playwright-cli attach tw-XXXX` 以交互方式驱动暂停的页面。有关 debug/attach 机制，请参阅 [playwright-tests.md](playwright-tests.md)。

---

## 0. 一代如何运作

您使用 `playwright-cli` 执行的每个操作都会生成相应的 Playwright TypeScript 代码。此代码出现在输出中，可以直接复制到您的测试文件中。

```bash
# Start a session
playwright-cli open https://example.com/login

# Take a snapshot to see elements
playwright-cli snapshot
# Output shows: e1 [textbox "Email"], e2 [textbox "Password"], e3 [button "Sign In"]

# Fill form fields - generates code automatically
playwright-cli fill e1 "user@example.com"
# Ran Playwright code:
# await page.getByRole('textbox', { name: 'Email' }).fill('user@example.com');

playwright-cli fill e2 "password123"
# Ran Playwright code:
# await page.getByRole('textbox', { name: 'Password' }).fill('password123');

playwright-cli click e3
# Ran Playwright code:
# await page.getByRole('button', { name: 'Sign In' }).click();
```

### 构建测试文件

将生成的代码收集到 Playwright 测试中：

```typescript
import { test, expect } from '@playwright/test';

test('login flow', async ({ page }) => {
  // Generated code from playwright-cli session:
  await page.goto('https://example.com/login');
  await page.getByRole('textbox', { name: 'Email' }).fill('user@example.com');
  await page.getByRole('textbox', { name: 'Password' }).fill('password123');
  await page.getByRole('button', { name: 'Sign In' }).click();

  // Add assertions
  await expect(page).toHaveURL(/.*dashboard/);
});
```

### 使用语义定位器

生成的代码尽可能使用基于角色的定位器，这更具弹性：

```typescript
// Generated (good - semantic)
await page.getByRole('button', { name: 'Submit' }).click();

// Avoid (fragile - CSS selectors)
await page.locator('#submit-btn').click();
```

### 录制前探索

在记录操作之前拍摄快照以了解页面结构：

```bash
playwright-cli open https://example.com
playwright-cli snapshot
# Review the element structure
playwright-cli click e5
```

### 手动添加断言

生成的代码捕获操作，但不捕获断言。使用推荐的匹配器之一在测试中添加期望：

- `toBeVisible()` — 元素已渲染且可见
- `toHaveText(text)` — 元素文本内容匹配
- `toHaveValue(value) / toBeEmpty()` — input/select 值匹配
- `toBeChecked() / toBeUnchecked()` — 复选框状态匹配
- `toMatchAriaSnapshot(snapshot)` — 页面（或定位器）与部分可访问性快照匹配

使用 `playwright-cli generate-locator <target>` 生成断言的定位器表达式，并使用 snapshot/eval 命令捕获预期值。

断言文本内容时，请确保生成的定位器不包含元素本身的文本。 `getByTestId()` 或 `getByLabel()` 通常适用于断言文本。当定位器基于文本时，更喜欢 `toBeVisible()`。

要匹配的快照不必包含所有信息 - 仅捕获断言所需的信息。对于不稳定的值，您可以使用正则表达式。

```bash
# Get a stable locator for an element ref to use in the assertion
playwright-cli --raw generate-locator e5
# getByRole('button', { name: 'Submit' })

# Capture expected text content for toHaveText
playwright-cli --raw eval "el => el.textContent" e5

# Capture expected input value for toHaveValue/toBeEmpty
playwright-cli --raw eval "el => el.value" e5

# Capture expected aria snapshot for toMatchAriaSnapshot/toBeChecked
# (whole page, or use a ref to scope to a region)
playwright-cli --raw snapshot
playwright-cli --raw snapshot e5
```

```typescript
// Generated action
await page.getByRole('button', { name: 'Submit' }).click();

// Manual assertions using the outputs above:
await expect(page.getByRole('alert', { name: 'Success' })).toBeVisible();
await expect(page.getByTestId('main-header')).toHaveText('Welcome, user');
await expect(page.getByRole('textbox', { name: 'Email' })).toHaveValue('user@example.com');
await expect(page.getByRole('checkbox', { name: 'Enable notifications' })).toBeChecked();

// toMatchAriaSnapshot on the whole page, finds a matching region
await expect(page).toMatchAriaSnapshot(`
  - heading "Welcome, user"
  - link /\\d+ new messages?/
  - button "Sign out"
`);

// toMatchAriaSnapshot scoped to a region
await expect(page.getByRole('navigation')).toMatchAriaSnapshot(`
  - link "Home"
  - link /\\d+ new messages?/
  - link "Profile"
`);
```

---

## 1. 规划

目标：生成一个规范文件（例如 `specs/<feature>.plan.md`），枚举要测试的场景。 **始终**将规范写入文件。

### 1.1 先决条件：工作空间

首先检查工作区是否已安装 Playwright：

```bash
# Either of these confirms a workspace:
test -f playwright.config.ts || test -f playwright.config.js
npx --no-install playwright --version
```

如果没有安装 Playwright，请添加 ARTEX 版本的测试运行程序（其 Chromium 已安装在映像中），然后使用 `testDir: './tests'` 编写最小的 `playwright.config.ts`：

```bash
npm init -y
npm install --save-dev --save-exact @playwright/test@1.65.1
```

### 1.2 先决条件：种子测试

**种子测试**是一个最小的测试，它将页面置于每个场景开始的状态：导航到应用程序、任何所需的登录、功能标志等。场景假设种子*之后*有一个新的开始。 `--debug=cli` 在此测试*内部*暂停，因此种子是每个规划和生成会话开始的地方。

最小存活种子：

```ts
// tests/seed.spec.ts
import { test } from '@playwright/test';

test('seed', async ({ page }) => {
  await page.goto('https://example.com/');
});
```

首选 - 将导航推送到固定装置中，以便场景测试重用它：

```ts
// tests/fixtures.ts
import { test as baseTest } from '@playwright/test';
export { expect } from '@playwright/test';

export const test = baseTest.extend({
  page: async ({ page }, use) => {
    await page.goto('https://example.com/');
    await use(page);
  },
});
```

```ts
// tests/seed.spec.ts
import { test } from './fixtures';

test('seed', async ({ page }) => {
  // Fixture already navigates. This empty body tells agents where to start.
});
```

如果不存在种子，请创建一个至少可以导航到应用程序的种子。

### 1.3 探索应用程序

通过后台种子启动应用程序并附加：

```bash
PLAYWRIGHT_HTML_OPEN=never npx playwright test tests/seed.spec.ts --debug=cli
# wait for "Debugging Instructions" and the session name tw-XXXX
playwright-cli attach tw-XXXX
```

继续运行种子，然后探测应用程序：

```bash
playwright-cli resume                   # resume so that seed test runs fully
playwright-cli snapshot                 # inventory of interactive elements
playwright-cli click e5                 # follow a flow
playwright-cli eval "location.href"     # read URL / state
playwright-cli show --annotate          # ask the user to point at something
```

绘制地图：

- 交互式界面（表单、按钮、列表、过滤器、模式）。
- 主要用户的端到端旅程。
- 边缘情况：空状态、验证错误、很长的输入、边界值。
- 持久化：重新加载、local/session存储、URL碎片。
- 导航：哪些控件更改 URL、back/forward 行为。

**重要**：不要只使用 playwright-cli 打开应用程序 URL，始终进行测试以捕获在那里完成的任何自定义设置。
**重要**：完成探索后停止后台测试。

### 1.4 写入规格文件

保存在`specs/<feature>.plan.md`下。使用这个结构：

```markdown
# <Feature> Test Plan

## Application Overview

<One paragraph describing what the feature does and why it matters.>

## Test Scenarios

### 1. <Group Name>

**Seed:** `tests/seed.spec.ts`

#### 1.1. <kebab-case-scenario-name>

**File:** `tests/<group>/<kebab-case-scenario-name>.spec.ts`

**Steps:**
  1. <Concrete user step>
    - expect: <observable outcome>
    - expect: <another observable outcome>
  2. <Next step>
    - expect: <outcome>

#### 1.2. <next-scenario>
...

### 2. <Next Group>

**Seed:** `tests/seed.spec.ts`
...
```

指南：

- 每个场景都是独立的，并且从种子的新鲜状态开始——绝不是连锁场景。
- 场景名称采用短横线命名，并与测试文件名匹配 (`should-add-single-todo` → `should-add-single-todo.spec.ts`)。
- 涵盖快乐路径、边缘情况、验证、负流、持久性。
- 在用户级别编写步骤（“在输入中键入‘购买牛奶’”），而不是 API 级别（“调用 `fill`”）。
- 将可观察的结果放入 `- expect:` 项目符号中；每个都在生成过程中成为一个断言。

---

## 2. 产生

目标：获取规范文件并生成 Playwright 测试文件。如果规范发生偏差，可以选择更新规范。

### 2.1 输入

- **规格文件**，例如`specs/basic-operations.plan.md`。
- **目标**：单个场景（例如 `1.2`）、整个组（`1`）或全部。
- **种子文件**，从场景组的 `**Seed:**` 行读取。

### 2.2 生成一种场景

对于每个目标场景，按顺序（从不并行 - 场景共享种子会话）：

```bash
PLAYWRIGHT_HTML_OPEN=never npx playwright test <seed-file> --debug=cli   # background
playwright-cli attach tw-XXXX
# resume
```

**不要**仅使用 playwright-cli 打开应用程序 URL，始终进行测试以捕获在那里完成的任何自定义设置。

使用 `playwright-cli` 一一遍历场景的 `Steps:`，将规范视为计划，将实时应用程序视为事实来源。如果某个步骤含糊不清（“单击按钮”——哪个按钮？），引用了不再存在的元素，或者与应用程序的实际行为相矛盾，请使用您的判断：更新规范以匹配应用程序的实际功能，然后继续。预计将在中期编辑规格。

每个动作都会打印等效的 Playwright TypeScript（请参阅[生成的工作原理](#0-一代如何运作)）：

```bash
playwright-cli snapshot                         # find refs
playwright-cli fill e3 "John Doe"               # -> page.getByRole('textbox', {...}).fill(...)
playwright-cli press Enter
playwright-cli click e7
```

对于每个 `- expect:` 项目符号，添加显式断言。有关详细信息，请参阅[生成的工作原理](#0-一代如何运作)。

收集生成的代码并将测试文件写入规范中给出的路径：

```ts
// spec: specs/basic-operations.plan.md
// seed: tests/seed.spec.ts
import { test, expect } from './fixtures';   // or '@playwright/test' if no fixtures file

test.describe('Signing in and out', () => {
  test('should sign in', async ({ page }) => {
    // 1. Navigate to the application
    // (handled by the seed fixture)

    // 2. Type 'John Doe' into the username field
    await page.getByRole('textbox', { name: 'username' }).fill('John Doe');

    // 3. Type password
    await page.getByRole('textbox', { name: 'password' }).fill('TestPassword');

    // 4. Press Enter to submit
    await page.getByRole('textbox', { name: 'password' }).press('Enter');

    await expect(page.getByRole('heading')).toContainText('Welcome, John Doe!');
  });
});
```

规则：

- **每个文件一个测试。** 文件路径、描述名称和测试名称逐字来自规范（减去序号）。
- 在每个编号步骤的操作之前添加 `// N. <step text>` 注释作为前缀。
- 逐字使用规范中的描述组名称（无 `1.` 序数）。
- 如果项目有，则从 `./fixtures` 导入；否则`@playwright/test`。
- **重要**：在进入下一个场景之前，关闭 CLI 会话并停止后台测试。

### 2.3 生成多个场景

一次在目标场景上循环 2.2，在每个场景之间重新启动种子，以便每个测试都从干净的页面开始。由于生成的会话名称是唯一的，因此并行化是安全的 - 只需确保每个测试运行都停止即可。

### 2.4 运行生成的测试

生成后，运行新测试一次：

```bash
PLAYWRIGHT_HTML_OPEN=never npx playwright test tests/<group>/<scenario>.spec.ts
```

任何失败都转到第 3 部分。

---

## 3. 治愈

目标：修复失败的测试，并在应用程序的预期行为发生变化时更新规范。

### 3.1 查找失败的测试

```bash
PLAYWRIGHT_HTML_OPEN=never npx playwright test
```

记录失败的 `<file>:<line>` 条目列表并一次处理一个。不要尝试并行修复 - 共享状态和单个 CLI 会话使其变得脆弱。

### 3.2 调试一处失败

在后台以调试模式运行单一失败测试，然后附加：

```bash
PLAYWRIGHT_HTML_OPEN=never npx playwright test tests/<group>/<scenario>.spec.ts:<line> --debug=cli
# wait for "Debugging Instructions" and the tw-XXXX session name
playwright-cli attach tw-XXXX
```

测试在开始时暂停。向前走或跑到失败的操作或断言之前，然后诊断：

```bash
playwright-cli snapshot                # did the element change / move / rename?
playwright-cli console                 # app-side errors?
playwright-cli requests                # failed request? wrong payload?
playwright-cli show --annotate         # ask the user to point somewhere
```

常见原因：选择器漂移、新包装元素、label/ARIA 重命名、计时（转换、异步加载）、应用程序中更新的断言文本、运行之间的测试数据泄漏。

排练与 `playwright-cli` 的更正交互 - 输出中生成的代码就是您粘贴回测试中的代码。

### 3.3 应用修复

编辑测试文件：更新定位器、断言、步骤顺序或输入以匹配更正的行为。停止后台调试运行。重新运行单个测试以确认绿色。

切勿跳过挂钩或添加睡眠作为修复。切勿使用 `networkidle`。

### 3.4 与规范一致

打开测试文件中 `// spec:` 标头引用的规范，并找到与测试匹配的场景。

- **修复纯粹是技术性的**（定位器漂移，更好的断言形状）并且规范的用户级行为仍然与应用程序匹配→保留规范。
- **修复规范描述的已更改的用户可见步骤、输入、顺序或预期结果** → 更新规范以匹配现实。保持场景id和文件路径稳定；只有步骤/预期行发生变化。
- **不清楚应用程序更改是否是有意的**（规范已过时）**还是回归**（测试正确，应用程序错误）→ **停止并询问用户**。提供：
  - 场景 ID（例如 `2.3`），
  - 不再匹配的规格行，
  - 观察到的应用程序行为（引用快照摘录或具体结果）。

仅在用户回答后，更新规范（有意更改）或 file/flag 测试以覆盖错误（回归）。

### 3.5 迭代并放弃

- 一次修复一个故障；每次之后重新运行。
- 如果经过彻底调查后，您确信测试是正确的，但应用程序是错误的*并且*用户已确认这是一个错误：使用指向用户决定或问题链接的注释标记测试 `test.fixme(...)`。永远不要默默地跳过。

---

## 交叉引用

|对于... |请参阅 |
|---|---|
| `--debug=cli` / 附加机制 | [playwright-tests.md](playwright-tests.md) |
| exploration/generation 期间的模拟请求 | [request-mocking.md](request-mocking.md) |
|管理 CLI 浏览器会话 | [session-management.md](session-management.md) |
