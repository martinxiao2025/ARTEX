package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerMcpRoutes registers the mcp routes on mux.
func (s *Server) registerMcpRoutes(mux *apiMux) {
	// MCP CRUD
	s.handle(mux, "GET /api/mcp", perm.Authenticated, s.pgListMCP)
	s.handle(mux, "POST /api/mcp", perm.Authenticated, s.pgSaveMCP)
	s.handle(mux, "DELETE /api/mcp/{id}", perm.Authenticated, s.pgDeleteMCP)
	s.handle(mux, "GET /api/mcp/{id}/tools", perm.Authenticated, s.pgMCPTools)
	s.handle(mux, "POST /api/mcp/{id}/refresh", perm.Authenticated, s.pgRefreshMCP)
}
