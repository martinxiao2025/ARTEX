package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerVisibilityRoutes registers the visibility routes on mux.
func (s *Server) registerVisibilityRoutes(mux *apiMux) {
	// MCP resource-side visibility (more specific skill routes match first)
	s.handle(mux, "GET /api/visibility/{kind}/{id}", perm.Authenticated, s.pgResourceVisibility)
	s.handle(mux, "POST /api/visibility/toggle", perm.Authenticated, s.pgToggleVisibility)
	// Skill visibility (by name, more specific, takes priority over the wildcard routes above)
	s.handle(mux, "GET /api/visibility/skill/{name}", perm.Authenticated, s.pgSkillVisibility)
	s.handle(mux, "POST /api/visibility/skill/toggle", perm.Authenticated, s.pgToggleSkillVisibility)
}
