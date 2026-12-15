package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerTargetRoutes registers the target routes on mux.
func (s *Server) registerTargetRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/target-gate/exemptions", perm.Authenticated, s.targetGateGetExemptions)
	s.handle(mux, "PUT /api/target-gate/exemptions", perm.Authenticated, s.targetGateSetExemptions)
	s.handle(mux, "GET /api/target-gate/exemptions/history", perm.Authenticated, s.targetGateExemptionHistory)
	s.handle(mux, "GET /api/target-gate/posture", perm.Authenticated, s.targetGatePosture)
}
