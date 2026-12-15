package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerSyncRoutes registers the sync routes on mux.
func (s *Server) registerSyncRoutes(mux *apiMux) {
	// asset sync — ScopeSentry data source
	s.handle(mux, "GET /api/sync/scopesentry/status", perm.Authenticated, s.syncSSStatus)
	s.handle(mux, "POST /api/sync/scopesentry/datasource", perm.Authenticated, s.syncSSDatasource)
	s.handle(mux, "GET /api/sync/scopesentry/projects", perm.Authenticated, s.syncSSProjects)
	s.handle(mux, "GET /api/sync/scopesentry/tasks", perm.Authenticated, s.syncSSTasks)
	s.handle(mux, "POST /api/sync/scopesentry/sync", perm.Authenticated, s.syncSSRun)
}
