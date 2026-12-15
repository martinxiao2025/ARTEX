// Package notify implements the IM / email push channel adapters for vulnerability
// findings.
//
// Layering: this package knows neither the database nor the HTTP layer. Channel
// configuration is passed in as map[string]any (corresponding to the
// notification_channels.config JSONB column), and the content to push is passed in
// as a Message. The benefit of this split is that the truly error-prone parts —
// signature computation, UTF-8 truncation — can be unit-tested without
// PostgreSQL, while the host only does orchestration on the server side. It
// depends on the standard library, on internal/runtime/managementnet for the address
// checks of its HTTP client, and on internal/contract/notification for the persisted
// contract (Snapshot, Filter, the channel and event kinds), which it re-exports;
// see contract.go.
//
// Concurrency contract: Channel implementations must be **stateless**. The same
// Channel instance is shared concurrently by multiple channel configurations (even
// multiple bot instances of the same channel); all credentials are passed in via
// the cfg parameter, and caching things like a webhook URL into fields of the
// implementation itself is not allowed.
package notify

// InitKind is the fallback value for an empty kind in config.
const InitKind = KindDingTalk

// SeverityLabel returns the severity name with an emoji, used in message titles
// and card coloring. Unknown severities are echoed as-is, never invented.
func SeverityLabel(severity string) string {
	switch severity {
	case "critical":
		return "🔴 Critical"
	case "high":
		return "🟠 High"
	case "medium":
		return "🟡 Medium"
	case "low":
		return "🔵 Low"
	default:
		return severity
	}
}

// StatusLabel maps a handling status to a human-readable label, used in
// status-change messages.
func StatusLabel(status string) string {
	switch status {
	case "pending":
		return "Pending"
	case "in_progress":
		return "In progress"
	case "confirmed":
		return "Confirmed"
	case "resolved":
		return "Resolved"
	case "fixed":
		return "Fixed"
	case "false_positive":
		return "False positive"
	case "ignored":
		return "Ignored"
	case "duplicate":
		return "Duplicate"
	case "risk_accepted":
		return "Risk accepted"
	default:
		return status
	}
}
