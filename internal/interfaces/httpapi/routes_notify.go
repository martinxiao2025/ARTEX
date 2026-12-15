package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerNotifyRoutes registers the notify routes on mux.
func (s *Server) registerNotifyRoutes(mux *apiMux) {
	// Vulnerability IM push. Channels are "multi-instance + per-instance filter rules" resources, so they get their own group of
	// REST endpoints instead of being stuffed into the flat /api/settings key-value store.
	s.handle(mux, "GET /api/notify/meta", perm.Authenticated, s.notifyMeta)
	s.handle(mux, "GET /api/notify/channels", perm.Authenticated, s.notifyListChannels)
	s.handle(mux, "POST /api/notify/channels", perm.Authenticated, s.notifyCreateChannel)
	s.handle(mux, "PATCH /api/notify/channels/{id}", perm.Authenticated, s.notifyUpdateChannel)
	s.handle(mux, "DELETE /api/notify/channels/{id}", perm.Authenticated, s.notifyDeleteChannel)
	s.handle(mux, "POST /api/notify/channels/{id}/test", perm.Authenticated, s.notifyTestChannel)
	s.handle(mux, "GET /api/notify/deliveries", perm.Authenticated, s.notifyListDeliveries)
	s.handle(mux, "POST /api/notify/deliveries/{id}/retry", perm.Authenticated, s.notifyRetryDelivery)
}
