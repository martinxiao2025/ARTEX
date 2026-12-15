package notify

import "github.com/Autumn-27/artex/internal/contract/notification"

// The notification contract — Snapshot, Filter, the channel and event kinds —
// and the filter matching live in internal/notification, so that the db package
// records events without importing this delivery package. The names are
// re-exported here because the callers of this package use notify.X.
type (
	Filter   = notification.Filter
	Snapshot = notification.Snapshot
)

const (
	KindDingTalk = notification.KindDingTalk
	KindFeishu   = notification.KindFeishu
	KindWeCom    = notification.KindWeCom
	KindWebhook  = notification.KindWebhook
	KindTelegram = notification.KindTelegram
	KindEmail    = notification.KindEmail
	KindSlack    = notification.KindSlack
	KindTeams    = notification.KindTeams

	EventFindingCreated       = notification.EventFindingCreated
	EventFindingStatusChanged = notification.EventFindingStatusChanged
)

// ParseFilter parses a channel's filter configuration; see notification.ParseFilter.
func ParseFilter(raw []byte) Filter { return notification.ParseFilter(raw) }

// ValidMinSeverity reports whether s is a valid severity threshold.
func ValidMinSeverity(s string) bool { return notification.ValidMinSeverity(s) }

// Match decides whether an event should be delivered to a channel carrying this
// filter; see notification.Match.
func Match(f Filter, s Snapshot) bool { return notification.Match(f, s) }

// SeverityRank returns the ordinal of a severity; unknown severities return 0.
func SeverityRank(severity string) int { return notification.SeverityRank(severity) }

// AtLeast reports whether severity reaches the min threshold.
func AtLeast(severity, min string) bool { return notification.AtLeast(severity, min) }
