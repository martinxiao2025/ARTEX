# 追踪

捕获详细的执行跟踪以进行调试和分析。跟踪包括 DOM 快照、屏幕截图、网络活动和控制台日志。

## 基本用法

```bash
# Start trace recording
playwright-cli tracing-start

# Perform actions
playwright-cli open https://example.com
playwright-cli click e1
playwright-cli fill e2 "test"

# Stop trace recording
playwright-cli tracing-stop
```

## 跟踪输出文件

当您开始跟踪时，Playwright 将创建一个包含多个文件的 `traces/` 目录：

### `trace-{timestamp}.trace`

**操作日志** - 主要跟踪文件包含：
- 执行的每个操作（点击、填充、导航）
- DOM 每个操作之前和之后的快照
- 每一步的截图
- 计时信息
- 控制台消息
- 来源地点

### `trace-{timestamp}.network`

**网络日志** - 完整的网络活动：
- 所有 HTTP 请求和响应
- 请求标头和正文
- 响应标头和正文
- 计时（DNS、连接、TLS、TTFB、下载）
- 资源规模
- 失败的请求和错误

### `resources/`

**资源目录** - 缓存资源：
- 图像、字体、样式表、脚本
- 用于重放的响应主体
- 重建页面状态所需的资源

## 捕获什么痕迹

|类别 |详情 |
|----------|---------|
| **行动** |单击、填充、悬停、键盘输入、导航 |
| **DOM** |完整 DOM 快照 before/after 每个操作 |
| **截图** |每一步的视觉状态 |
| **网络** |所有请求、响应、标头、正文、时间 |
| **控制台** |所有console.log、警告、错误消息|
| **时间** |每次操作的精确计时 |

## 使用案例

### 调试失败的操作

```bash
playwright-cli tracing-start
playwright-cli open https://app.example.com

# This click fails - why?
playwright-cli click e5

playwright-cli tracing-stop
# Open trace to see DOM state when click was attempted
```

### 分析绩效

```bash
playwright-cli tracing-start
playwright-cli open https://slow-site.com
playwright-cli tracing-stop

# View network waterfall to identify slow resources
```

### 获取证据

```bash
# Record a complete user flow for documentation
playwright-cli tracing-start

playwright-cli open https://app.example.com/checkout
playwright-cli fill e1 "4111111111111111"
playwright-cli fill e2 "12/25"
playwright-cli fill e3 "123"
playwright-cli click e4

playwright-cli tracing-stop
# Trace shows exact sequence of events
```

## 跟踪、视频、屏幕截图

|特色|追踪|视频 |截图|
|---------|-------|-------|------------|
| **格式** | .trace 文件 | .webm 视频 | .png/.jpeg 图像 |
| **DOM 检查** |是的 |没有 |没有 |
| **网络详细信息** |是的 |没有 |没有 |
| **逐步重播** |是的 |连续 |单帧|
| **文件大小** |中等|大|小|
| **最适合** |调试|演示 |快速捕捉 |

## 最佳实践

### 1. 在问题发生之前开始追踪

```bash
# Trace the entire flow, not just the failing step
playwright-cli tracing-start
playwright-cli open https://example.com
# ... all steps leading to the issue ...
playwright-cli tracing-stop
```

### 2. 清理旧痕迹

跟踪可能会消耗大量磁盘空间：

```bash
# Remove traces older than 7 days
find .playwright-cli/traces -mtime +7 -delete
```

## 局限性

- 跟踪增加了自动化的开销
- 大痕迹可能会消耗大量磁盘空间
- 某些动态内容可能无法完美重播
