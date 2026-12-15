package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerProxyRoutes registers the proxy routes on mux.
func (s *Server) registerProxyRoutes(mux *apiMux) {
	// Proxy pool (#545): stored candidates for the global proxy; activating one
	// sets it, checking one probes it (stored entries only).
	s.handle(mux, "GET /api/proxy-pool", perm.Authenticated, s.proxyPoolList)
	s.handle(mux, "POST /api/proxy-pool", perm.Authenticated, s.proxyPoolCreate)
	s.handle(mux, "PATCH /api/proxy-pool/{id}", perm.Authenticated, s.proxyPoolUpdate)
	s.handle(mux, "DELETE /api/proxy-pool/{id}", perm.Authenticated, s.proxyPoolDelete)
	s.handle(mux, "POST /api/proxy-pool/{id}/activate", perm.Authenticated, s.proxyPoolActivate)
	s.handle(mux, "POST /api/proxy-pool/{id}/check", perm.Authenticated, s.proxyPoolCheck)
}
