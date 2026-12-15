package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerInterceptRoutes registers the intercept routes on mux.
func (s *Server) registerInterceptRoutes(mux *apiMux) {
	// interception rule management
	s.handle(mux, "GET /api/intercept/rules", perm.Authenticated, s.interceptListRules)
	s.handle(mux, "POST /api/intercept/rules", perm.Authenticated, s.interceptCreateRule)
	s.handle(mux, "PUT /api/intercept/rules/{id}", perm.Authenticated, s.interceptUpdateRule)
	s.handle(mux, "DELETE /api/intercept/rules/{id}", perm.Authenticated, s.interceptDeleteRule)
	s.handle(mux, "POST /api/intercept/rules/{id}/toggle", perm.Authenticated, s.interceptToggleRule)
	s.handle(mux, "GET /api/intercept/pending", perm.Authenticated, s.interceptListPending)
	s.handle(mux, "GET /api/intercept/pending/{id}", perm.Authenticated, s.interceptGetOne)
	s.handle(mux, "POST /api/intercept/pending/{id}/decide", perm.Authenticated, s.interceptDecide)
	s.handle(mux, "POST /api/intercept/pending/batch-decide", perm.Authenticated, s.interceptBatchDecide)
	s.handle(mux, "POST /api/intercept/pending/{id}/always-allow", perm.Authenticated, s.interceptAlwaysAllow) // creates an argv allow rule; the request stays pending
	s.handle(mux, "GET /api/intercept/history", perm.Authenticated, s.interceptHistory)
	s.handle(mux, "GET /api/intercept/history/{id}", perm.Authenticated, s.interceptDetail)
	s.handle(mux, "GET /api/intercept/history/{id}/execution", perm.Authenticated, s.interceptExecution)
	s.handle(mux, "GET /api/intercept/task/{taskID}", perm.Authenticated, s.interceptListTaskItems)
	s.handle(mux, "GET /api/intercept/task/{taskID}/pending-summary", perm.Authenticated, s.interceptTaskPendingSummary)
	s.handle(mux, "GET /api/intercept/tool-config", perm.Authenticated, s.interceptGetToolConfig)
	s.handle(mux, "PUT /api/intercept/tool-config", perm.Authenticated, s.interceptSetToolConfig)
	s.handle(mux, "GET /api/intercept/judge", perm.Authenticated, s.interceptGetJudgeConfig)
	s.handle(mux, "PUT /api/intercept/judge", perm.Authenticated, s.interceptSetJudgeConfig)
	s.handle(mux, "GET /api/intercept/judge/usage", perm.Authenticated, s.interceptJudgeUsage) // cumulative token usage of fallback approval
}
