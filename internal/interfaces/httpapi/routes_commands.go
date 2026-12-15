package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerCommandsRoutes registers the commands routes on mux.
func (s *Server) registerCommandsRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/commands", perm.Authenticated, s.pgListCommands)
	s.handle(mux, "GET /api/commands/stats", perm.Authenticated, s.pgToolStats) // aggregate call counts per tool
}
