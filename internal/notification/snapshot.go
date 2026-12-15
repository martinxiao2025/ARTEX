// Package notification is the contract of the notification domain: the
// vocabulary and the shapes that are persisted (notification_events.snapshot,
// notification_channels.kind and .filter) and the filter matching that the
// finding-write transaction runs against them.
//
// It is a leaf on purpose. The db package serializes a Snapshot and matches the
// channel filters inside the transaction that records a finding, so it must not
// depend on a delivery package. The delivery engine and the channel adapters
// live in internal/notify, which imports this package and re-exports its
// names; nothing here imports notify.
package notification

// Snapshot is the contract for the notification_events.snapshot JSONB column.
// The writer is the vulnerability persistence transaction in the db layer; the
// readers are the delivery engine and filter matching. The definition lives in
// this package because it is the payload of the "notification domain": db only
// serializes it and does not understand the fields.
//
// Why store vulnerability fields redundantly instead of looking them up at render
// time: a vulnerability can be renamed, re-severitied, or re-statused after the
// fact, while a pushed message must reflect the conclusion **at the moment of the
// event** — a lookup would produce the dangerously misleading "later downgraded to
// low" content. As a bonus, fan-out and rendering do not need to JOIN the
// findings/tasks/assets tables.
type Snapshot struct {
	// Event kind: finding_created / finding_status_changed
	Kind      string  `json:"kind"`
	FindingID int64   `json:"finding_id"`
	TaskID    int64   `json:"task_id"`
	VulnClass string  `json:"vulnclass"`
	Name      string  `json:"name"`
	Severity  string  `json:"severity"`
	Summary   string  `json:"summary"`
	AssetIDs  []int64 `json:"asset_ids"`
	// Non-empty only when kind=finding_status_changed.
	FromStatus string `json:"from_status,omitempty"`
	ToStatus   string `json:"to_status,omitempty"`
}
