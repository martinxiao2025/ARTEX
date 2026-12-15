package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerSystemRoutes registers the system routes on mux.
func (s *Server) registerSystemRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/health", perm.Public, s.health)
	s.handle(mux, "GET /api/ready", perm.Public, s.ready)
	s.handle(mux, "GET /api/stats", perm.Authenticated, s.stats)
	s.handle(mux, "GET /api/logs", perm.Authenticated, s.getLogs)
	s.handle(mux, "GET /api/logs/history", perm.Authenticated, s.getLogsHistory)
	s.handle(mux, "GET /api/logs/stream", perm.Authenticated, s.streamLogs)
	s.handle(mux, "GET /api/audit", perm.Authenticated, s.getAudit)
	s.handle(mux, "POST /api/gc", perm.Authenticated, s.gc)
}
