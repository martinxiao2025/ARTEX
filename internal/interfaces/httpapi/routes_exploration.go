package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerExplorationRoutes registers the exploration routes on mux.
func (s *Server) registerExplorationRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/exploration/frontier", perm.Authenticated, s.frontier)
	s.handle(mux, "GET /api/exploration/findings", perm.Authenticated, s.findings)
	s.handle(mux, "GET /api/exploration/findings/groups", perm.Authenticated, s.findingGroups)
	s.handle(mux, "GET /api/exploration/findings/asset-tree", perm.Authenticated, s.findingAssetTree)
	s.handle(mux, "GET /api/exploration/findings/stats", perm.Authenticated, s.findingStats)
	s.handle(mux, "GET /api/exploration/findings/export", perm.Authenticated, s.findingsExport)
	s.registerFindingTraffic(mux)
	s.handle(mux, "GET /api/exploration/findings/{id}", perm.Authenticated, s.getFinding)
	s.handle(mux, "GET /api/exploration/findings/{id}/lineage", perm.Authenticated, s.findingLineage)
	s.handle(mux, "POST /api/exploration/findings/{id}/deepen", perm.Authenticated, s.deepenFinding)
	s.handle(mux, "GET /api/exploration/findings/{id}/retests", perm.Authenticated, s.listFindingRetests)
	s.handle(mux, "GET /api/exploration/findings/retests/active", perm.Authenticated, s.listActiveFindingRetests)
	s.handle(mux, "POST /api/exploration/findings/{id}/retests", perm.Authenticated, s.startFindingRetest)
	s.handle(mux, "PATCH /api/exploration/findings/{id}", perm.Authenticated, s.patchFinding)
	s.handle(mux, "POST /api/exploration/findings/bulk-status", perm.Authenticated, s.bulkPatchFindingStatus)
	s.handle(mux, "POST /api/exploration/findings/bulk-report-state", perm.Authenticated, s.bulkPatchFindingReportState)
	s.handle(mux, "DELETE /api/exploration/findings/{id}", perm.Authenticated, s.deleteFinding)
	s.handle(mux, "GET /api/exploration/intents", perm.Authenticated, s.intents)
	s.handle(mux, "GET /api/exploration/graph", perm.Authenticated, s.explorationGraph)
	s.handle(mux, "GET /api/exploration/nodes", perm.Authenticated, s.explorationNodes)
	s.handle(mux, "GET /api/exploration/activity", perm.Authenticated, s.activity)
	s.handle(mux, "GET /api/exploration/activity/history", perm.Authenticated, s.activityHistory)
	s.handle(mux, "GET /api/exploration/main-sessions", perm.Authenticated, s.mainSessions)
	s.handle(mux, "POST /api/exploration/main-session/new", perm.Authenticated, s.newMainSession)
	s.handle(mux, "GET /api/exploration/activity/stream", perm.Authenticated, s.streamActivity)
	s.handle(mux, "GET /api/exploration/activity/{seq}", perm.Authenticated, s.activityDetail)
	s.handle(mux, "GET /api/exploration/tokens", perm.Authenticated, s.tokenStats)
}
