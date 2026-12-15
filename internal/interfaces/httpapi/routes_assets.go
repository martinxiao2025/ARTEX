package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerAssetsRoutes registers the assets routes on mux.
func (s *Server) registerAssetsRoutes(mux *apiMux) {
	// asset system
	s.handle(mux, "GET /api/assets", perm.Authenticated, s.listAssets)
	s.handle(mux, "GET /api/assets/counts", perm.Authenticated, s.assetCounts)
	s.handle(mux, "POST /api/assets", perm.Authenticated, s.insertAssets)
	s.handle(mux, "DELETE /api/assets", perm.Authenticated, s.deleteAssets)
	// asset interception rule management (global blocklist: domains/IPs/URLs/CIDRs)
	s.handle(mux, "GET /api/asset-intercept/rules", perm.Authenticated, s.assetInterceptListRules)
	s.handle(mux, "POST /api/asset-intercept/rules", perm.Authenticated, s.assetInterceptCreateRule)
	s.handle(mux, "PUT /api/asset-intercept/rules/{id}", perm.Authenticated, s.assetInterceptUpdateRule)
	s.handle(mux, "DELETE /api/asset-intercept/rules/{id}", perm.Authenticated, s.assetInterceptDeleteRule)
	s.handle(mux, "POST /api/asset-intercept/rules/{id}/toggle", perm.Authenticated, s.assetInterceptToggleRule)
}
