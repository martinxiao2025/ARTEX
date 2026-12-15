package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerTriggersRoutes registers the triggers routes on mux.
func (s *Server) registerTriggersRoutes(mux *apiMux) {
	s.handle(mux, "PATCH /api/triggers/{id}", perm.Authenticated, s.pgUpdateTrigger)
	s.handle(mux, "DELETE /api/triggers/{id}", perm.Authenticated, s.pgDeleteTrigger)
}
