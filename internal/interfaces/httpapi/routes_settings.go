package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerSettingsRoutes registers the settings routes on mux.
func (s *Server) registerSettingsRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/settings/dnslog", perm.Authenticated, s.getDNSLog)
	s.handle(mux, "PUT /api/settings/dnslog", perm.Authenticated, s.putDNSLog)
	s.handle(mux, "POST /api/settings/dnslog/test", perm.Authenticated, s.testDNSLog)
	s.handle(mux, "GET /api/settings/ssrf-verification", perm.Authenticated, s.getSSRFVerification)
	s.handle(mux, "PUT /api/settings/ssrf-verification", perm.Authenticated, s.putSSRFVerification)
	s.handle(mux, "GET /api/settings", perm.Authenticated, s.getSettings)
	s.handle(mux, "PUT /api/settings", perm.Authenticated, s.putSettings)
	s.handle(mux, "GET /api/settings/noise", perm.Authenticated, s.noiseStatus) // current noise profile + per-host counters (no reset)
	s.handle(mux, "POST /api/settings/web-search/test", perm.Authenticated, s.testWebSearch)
	s.handle(mux, "POST /api/settings/global-proxy/test", perm.Authenticated, s.testGlobalProxy)
	s.handle(mux, "POST /api/settings/python/detect", perm.Authenticated, s.pgDetectPython)
}
