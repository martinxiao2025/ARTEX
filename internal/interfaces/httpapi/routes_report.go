package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerReportRoutes registers the report routes on mux.
func (s *Server) registerReportRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/report", perm.Authenticated, s.getReport)
}
