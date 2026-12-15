package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerToolsRoutes registers the tools routes on mux.
func (s *Server) registerToolsRoutes(mux *apiMux) {
	// built-in tool catalog (description/param defaults editable, bound per agent; key and handler live in code)
	s.handle(mux, "GET /api/tools", perm.Authenticated, s.pgListTools)
	s.handle(mux, "PUT /api/tools/{key}", perm.Authenticated, s.pgUpdateTool)
	s.handle(mux, "POST /api/tools/custom", perm.Authenticated, s.pgCreateCustomTool)
	s.handle(mux, "POST /api/tools/custom/test", perm.Authenticated, s.pgTestCustomTool)
	s.handle(mux, "PUT /api/tools/custom/{key}", perm.Authenticated, s.pgUpdateCustomTool)
	s.handle(mux, "DELETE /api/tools/custom/{key}", perm.Authenticated, s.pgDeleteCustomTool)
	s.handle(mux, "POST /api/tools/{key}/reset", perm.Authenticated, s.pgResetTool)
}
