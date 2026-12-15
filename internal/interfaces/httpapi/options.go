package httpapi

import (
	"time"

	"github.com/Autumn-27/artex/internal/runtime/isolation"
)

// Option configures New. Options keep the test call sites unchanged: only the
// binary opts into scrubbing, because tests create several servers in one
// process and still need ARTEX_PG_DSN on later calls.
type Option func(*Server)

// WithSecretScrub makes New drop the startup secrets after reading them, before
// the MCP discovery goroutine and the task resume loop can spawn children.
func WithSecretScrub() Option { return func(s *Server) { s.scrubSecrets = true } }

// WithIsolationStatus records the result of isolation.EnforceIsolation for
// GET /api/health.
func WithIsolationStatus(st isolation.IsolationStatus) Option {
	return func(s *Server) { s.isolation = st }
}

// WithExecPrivilege sets the identity agent processes run under. The binary passes the
// result of isolation.ResolveExecPrivilege; tests and other callers keep the zero value.
func WithExecPrivilege(p isolation.ExecPrivilege) Option {
	return func(s *Server) { s.execPriv = p }
}

// WithSharedBrowser turns the shared browser on or off. Off keeps the previous
// behavior: each agent run's browser MCP launches its own private headless
// browser.
func WithSharedBrowser(on bool) Option {
	return func(s *Server) { s.sharedBrowserOn = on }
}

// WithSharedBrowserLockTimeout configures how long an idle operator take-over
// lock or ask_operator browser hold keeps the shared browser before expiring.
func WithSharedBrowserLockTimeout(d time.Duration) Option {
	return func(s *Server) {
		if d > 0 {
			s.sharedBrowserLockTimeout = d
		}
	}
}
