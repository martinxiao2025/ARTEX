package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerTrafficRoutes registers the traffic routes on mux.
func (s *Server) registerTrafficRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/traffic", perm.Authenticated, s.getTraffic)
	s.handle(mux, "GET /api/traffic/hosts", perm.Authenticated, s.getTrafficHosts)
	s.handle(mux, "DELETE /api/traffic", perm.Authenticated, s.deleteTraffic)
	s.handle(mux, "DELETE /api/traffic/hosts", perm.Authenticated, s.deleteTrafficHosts)
	s.handle(mux, "DELETE /api/traffic/all", perm.Authenticated, s.deleteAllTraffic)
	s.handle(mux, "POST /api/traffic/retention/run", perm.Authenticated, s.pruneTrafficRetention)
	s.handle(mux, "GET /api/traffic/exchange", perm.Authenticated, s.getTrafficExchange)
	s.handle(mux, "GET /api/traffic/stream", perm.Authenticated, s.getTrafficStream)
	s.handle(mux, "GET /api/traffic/blob", perm.Authenticated, s.getTrafficBlob)
	s.handle(mux, "POST /api/traffic/ingest", perm.Authenticated, s.ingestTraffic)
	s.handle(mux, "POST /api/traffic/replay", perm.Authenticated, s.replayTraffic)
	s.handle(mux, "POST /api/traffic/import/har", perm.Authenticated, s.importTrafficHAR)
	s.handle(mux, "GET /api/traffic/export/har", perm.Authenticated, s.exportTrafficHAR)
	// capture-proxy rewrite rule management (stored and compiled; not applied by the proxy yet)
	s.handle(mux, "GET /api/traffic/rewrite-rules", perm.Authenticated, s.rewriteListRules)
	s.handle(mux, "POST /api/traffic/rewrite-rules", perm.Authenticated, s.rewriteCreateRule)
	s.handle(mux, "PUT /api/traffic/rewrite-rules/{id}", perm.Authenticated, s.rewriteUpdateRule)
	s.handle(mux, "DELETE /api/traffic/rewrite-rules/{id}", perm.Authenticated, s.rewriteDeleteRule)
	s.handle(mux, "POST /api/traffic/rewrite-rules/{id}/toggle", perm.Authenticated, s.rewriteToggleRule)
	// capture-proxy constrained Go tampering hooks (P4.2, operator-only, opt-in via ARTEX_TAMPER_HOOKS_ENABLED)
	s.handle(mux, "GET /api/traffic/hooks", perm.Authenticated, s.tamperListHooks)
	s.handle(mux, "POST /api/traffic/hooks", perm.Authenticated, s.tamperCreateHook)
	s.handle(mux, "PUT /api/traffic/hooks/{id}", perm.Authenticated, s.tamperUpdateHook)
	s.handle(mux, "DELETE /api/traffic/hooks/{id}", perm.Authenticated, s.tamperDeleteHook)
	s.handle(mux, "POST /api/traffic/hooks/{id}/toggle", perm.Authenticated, s.tamperToggleHook)
	s.handle(mux, "GET /api/traffic/hooks/{id}/versions", perm.Authenticated, s.tamperListHookVersions)
	s.handle(mux, "POST /api/traffic/hooks/{id}/rollback", perm.Authenticated, s.tamperRollbackHook)
	s.handle(mux, "POST /api/traffic/hooks/dry-run", perm.Authenticated, s.tamperDryRunHook)
}
