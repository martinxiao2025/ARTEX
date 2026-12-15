package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerAuthRoutes registers the auth routes on mux.
func (s *Server) registerAuthRoutes(mux *apiMux) {
	// Auth routes — exempt from JWT check (handled in requireAuth)
	s.handle(mux, "GET /api/auth/status", perm.Public, s.authStatus)
	s.handle(mux, "POST /api/auth/init", perm.Public, s.authInit)
	s.handle(mux, "POST /api/auth/login", perm.Public, s.authLogin)
	s.handle(mux, "POST /api/auth/change-password", perm.Public, s.authChangePassword)
	s.handle(mux, "POST /api/auth/logout", perm.Public, s.authLogout)
	s.handle(mux, "GET /api/me", perm.Authenticated, s.me)
}
