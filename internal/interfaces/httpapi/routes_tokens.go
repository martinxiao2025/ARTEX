package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerTokensRoutes registers the tokens routes on mux.
func (s *Server) registerTokensRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/tokens/daily", perm.Authenticated, s.tokenDailyStats)
	s.handle(mux, "GET /api/tokens/conversations", perm.Authenticated, s.conversationTokens)
	s.handle(mux, "GET /api/tokens/usage", perm.Authenticated, s.pgUsageStats) // global llm_usage aggregation (new dashboard view)
}
