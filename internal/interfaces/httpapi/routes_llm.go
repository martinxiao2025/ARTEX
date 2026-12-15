package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerLlmRoutes registers the llm routes on mux.
func (s *Server) registerLlmRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/llm", perm.Authenticated, s.getLLM)
	s.handle(mux, "POST /api/llm", perm.Authenticated, s.setLLM)
	s.handle(mux, "POST /api/llm/test", perm.Authenticated, s.testLLM)
	s.handle(mux, "POST /api/llm/policy", perm.Authenticated, s.previewLLMPolicy)
	s.handle(mux, "GET /api/llm/records", perm.Authenticated, s.pgListLLMRecords)
	s.handle(mux, "GET /api/llm/context/summary", perm.Authenticated, s.pgLLMContextSummary)
	s.handle(mux, "DELETE /api/llm/records", perm.Authenticated, s.pgDeleteLLMRecords)
	s.handle(mux, "GET /api/llm/records/tasks", perm.Authenticated, s.pgLLMTasks)
	s.handle(mux, "GET /api/llm/records/by-model", perm.Authenticated, s.pgTokenByModel) // aggregate this task's token usage by model
	s.handle(mux, "GET /api/llm/records/{id}", perm.Authenticated, s.pgGetLLMRecord)
	// LLM multi-profile
	s.handle(mux, "GET /api/llm/profiles", perm.Authenticated, s.pgListProfiles)
	s.handle(mux, "POST /api/llm/profiles", perm.Authenticated, s.pgSaveProfile)
	s.handle(mux, "DELETE /api/llm/profiles/{id}", perm.Authenticated, s.pgDeleteProfile)
	s.handle(mux, "POST /api/llm/profiles/active", perm.Authenticated, s.pgActivateProfile)
	s.handle(mux, "GET /api/llm/retry-policy", perm.Authenticated, s.pgGetLLMRetryPolicy)
	s.handle(mux, "POST /api/llm/retry-policy", perm.Authenticated, s.pgSaveLLMRetryPolicy)
	s.handle(mux, "GET /api/llm/pool", perm.Authenticated, s.pgLLMPoolStatus)
	s.handle(mux, "POST /api/llm/pool/reset", perm.Authenticated, s.pgLLMPoolReset)
	s.handle(mux, "POST /api/llm/models", perm.Authenticated, s.pgListModels)
}
