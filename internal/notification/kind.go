package notification

// Channel kind identifiers. The values are also the valid set of
// notification_channels.kind, whitelisted on the server side (same approach as
// findings.status — no DB CHECK constraint, so adding channels later is easy).
const (
	KindDingTalk = "dingtalk" // DingTalk custom bot
	KindFeishu   = "feishu"   // Feishu (incl. Lark) custom bot
	KindWeCom    = "wecom"    // WeCom group bot
	KindWebhook  = "webhook"  // Generic webhook: custom method/headers/JSON template
	KindTelegram = "telegram" // Telegram Bot API
	KindEmail    = "email"    // SMTP email
	KindSlack    = "slack"    // Slack Incoming Webhook
	KindTeams    = "teams"    // Microsoft Teams Workflows webhook
)

// Event kinds, corresponding to notification_events.kind.
const (
	EventFindingCreated       = "finding_created"
	EventFindingStatusChanged = "finding_status_changed"
)
