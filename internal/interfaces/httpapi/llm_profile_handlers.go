package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/internal/agent"
	"github.com/Autumn-27/artex/internal/data/db"
	"github.com/Autumn-27/norma/llm"
)

// ---------- llm profiles ----------

func (s *Server) pgListProfiles(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	ps, err := pg.ListProfiles()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"profiles": llmProfileDTOs(ps)})
}

func (s *Server) pgSaveProfile(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	// APIKey has json:"-" on db.LLMProfile so it is never leaked to the UI on
	// read; accept it here via a sibling field for create/update. Streaming is a
	// *bool shadowing the embedded json:"streaming": an absent field must default
	// to streaming (true), which a plain bool zero value (false = non-streaming)
	// would get wrong — legacy/partial clients that never send it stay streaming.
	var body struct {
		db.LLMProfile
		SessionHeaderKey    *string `json:"session_header_key"`
		SessionHeaderMode   *string `json:"session_header_mode"`
		SessionRecoveryMode *string `json:"session_recovery_mode"`
		PromptCacheKeyMode  *string `json:"prompt_cache_key_mode"`
		APIKey              string  `json:"api_key"`
		CustomHeaders       string  `json:"custom_headers"`
		ClearCustomHeaders  bool    `json:"clear_custom_headers"`
		Streaming           *bool   `json:"streaming"`
		// Prices shadow the embedded fields so an omitted one keeps the stored
		// value instead of resetting it to 0 (every save rewrites all four).
		PriceInputPerM      *float64 `json:"price_input_per_m"`
		PriceOutputPerM     *float64 `json:"price_output_per_m"`
		PriceCacheReadPerM  *float64 `json:"price_cache_read_per_m"`
		PriceCacheWritePerM *float64 `json:"price_cache_write_per_m"`
	}
	if err := decode(w, r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p := body.LLMProfile
	p.APIKey = body.APIKey
	var stored *db.LLMProfile
	if p.ID != 0 {
		var err error
		stored, err = pg.ProfileByID(p.ID)
		if err != nil {
			writeErr(w, 500, "load provider settings failed: "+err.Error())
			return
		}
		if stored == nil {
			writeErr(w, 404, "LLM profile not found")
			return
		}
	}
	key, opts, affinityErr := resolveAffinityInput(affinityInput{body.SessionHeaderKey, body.SessionHeaderMode, body.SessionRecoveryMode, body.PromptCacheKeyMode}, stored)
	if affinityErr != nil {
		writeErr(w, 400, affinityErr.Error())
		return
	}
	p.SessionHeaderKey, p.Options = key, opts
	if p.PromptCacheKeyMode == "session" && p.Format != "openai" && p.Format != "openai-responses" && p.Format != "ollama" {
		writeErr(w, 400, "prompt_cache_key requires Chat Completions or Responses")
		return
	}
	p.CustomHeaders = body.CustomHeaders
	p.ClearCustomHeaders = body.ClearCustomHeaders
	// The list returns the proxy masked: resolve it before comparing the
	// credential route so an unchanged masked proxy keeps stored secrets while
	// a newly supplied proxy triggers re-entry.
	if isMaskedSecret(p.Proxy) {
		stored, err := pg.ProfileByID(p.ID)
		if p.ID == 0 || err != nil || stored == nil {
			writeErr(w, 400, "proxy is a masked placeholder but no stored proxy to keep; enter the proxy or clear it")
			return
		}
		p.Proxy = stored.Proxy
	}
	// A blank api_key keeps the stored key (db.SaveProfile). That key may only
	// stay with the provider, endpoint and proxy it was saved for, whatever the
	// format: a changed route needs the key entered again.
	if p.ID != 0 {
		stored, err := pg.ProfileByID(p.ID)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if stored != nil && !sameLLMRoute(p.Format, p.BaseURL, p.Proxy, stored.Format, stored.BaseURL, stored.Proxy) {
			if strings.TrimSpace(p.APIKey) == "" {
				if p.Format == "bedrock-gateway" {
					writeErr(w, 400, "enter the bearer token when changing the Bedrock gateway endpoint or proxy")
					return
				}
				if stored.APIKey != "" {
					writeErr(w, 400, "enter the API key when changing the provider, base URL or proxy; the saved key is only sent over the route it was saved for")
					return
				}
			}
			if p.Format == "bedrock-gateway" && p.CustomHeaders == "" {
				p.ClearCustomHeaders = true
			}
		}
	}
	if p.Format == "bedrock-gateway" {
		if _, err := agent.ParseBedrockGatewayHeaders(p.CustomHeaders); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	} else if p.CustomHeaders != "" {
		writeErr(w, 400, "custom headers require the Bedrock gateway format")
		return
	} else {
		p.ClearCustomHeaders = true
	}
	p.Streaming = body.Streaming == nil || *body.Streaming
	// Output cap: negative values are meaningless, clamp to zero (= do not send the
	// field). The field-name switch only matters for Chat Completions — anthropic and
	// openai-responses hard-code their field names; storing it would only mislead later readers, so it is cleared for any non-openai format. Unknown values are cleared too, to avoid throwing DB CHECK errors at the user.
	if p.MaxTokens < 0 {
		p.MaxTokens = 0
	}
	// The profile loaded above also preserves omitted prices.
	var old db.LLMProfile
	if stored != nil {
		old = *stored
	}
	price := func(in, out *float64, kept float64) {
		switch {
		case in != nil:
			*out = max(*in, 0)
		case stored != nil:
			*out = kept
		default:
			*out = 0
		}
	}
	price(body.PriceInputPerM, &p.PriceInputPerM, old.PriceInputPerM)
	price(body.PriceOutputPerM, &p.PriceOutputPerM, old.PriceOutputPerM)
	price(body.PriceCacheReadPerM, &p.PriceCacheReadPerM, old.PriceCacheReadPerM)
	price(body.PriceCacheWritePerM, &p.PriceCacheWritePerM, old.PriceCacheWritePerM)
	if p.Format != "openai" || p.MaxTokensField != llm.MaxTokensFieldCompletion {
		p.MaxTokensField = ""
	}
	// Custom User-Agent: trim and reject control characters / over-long values so a
	// bad value can never inject a header or bloat every request. "" = no override.
	ua, err := agent.ValidateUserAgent(p.UserAgent)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p.UserAgent = ua
	// The endpoint and proxy pass the connection test's guard; the run-time
	// client enforces it again on every request (guardModelConfig).
	if err := s.checkModelRoute(r.Context(), agent.ConfigFrom(p.Format, p.Model, p.BaseURL, "", p.Proxy)); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if p.Format == "bedrock-gateway" {
		validate := agent.ConfigFrom(p.Format, p.Model, p.BaseURL, p.APIKey, p.Proxy)
		validate.CustomHeaders = p.CustomHeaders
		if p.ID != 0 {
			stored, _ := pg.ProfileByID(p.ID)
			if stored != nil && sameLLMRoute(p.Format, p.BaseURL, p.Proxy, stored.Format, stored.BaseURL, stored.Proxy) {
				if validate.APIKey == "" {
					validate.APIKey = stored.APIKey
				}
				if validate.CustomHeaders == "" && !p.ClearCustomHeaders {
					validate.CustomHeaders = stored.CustomHeaders
				}
			}
		}
		if _, err := validate.NewProvider(); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	id, err := pg.SaveProfile(&p)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// Editing a profile rebuilds any task pinned to it on its next round. Reapply
	// the active profile too: the global fallback and explicit task chains must
	// repopulate the same provider-cache entry and therefore share one limiter.
	s.invalidateProfileAgents()
	// Hot-apply. Not just when the ACTIVE profile changed: with failover on, any
	// profile's key/model/priority/pool_exclude edit reshapes the chain, so the
	// engine's provider has to be rebuilt either way.
	s.reapplyActiveProfile()
	writeJSON(w, 200, map[string]any{"id": id})
}

// pgGetLLMRetryPolicy returns the global retry policy (per-layer counts +
// intervals). Never configured → all zeros, which the frontend shows as "default".
func (s *Server) pgGetLLMRetryPolicy(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	writeJSON(w, 200, pg.LLMRetryPolicy())
}

// pgSaveLLMRetryPolicy saves the global retry policy. The three per-endpoint layers
// (connect / empty response / same-provider safety window) are provider build or
// call parameters, so changing them requires rebuilding the cached providers; circuit-breaker parameters are pushed straight to the process-level Registry.
func (s *Server) pgSaveLLMRetryPolicy(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var pol db.LLMRetryPolicy
	if err := decode(w, r, &pol); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := pg.SetLLMRetryPolicy(pol); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.applyRetryPolicy()
	s.invalidateProfileAgents()
	s.reapplyActiveProfile()
	writeJSON(w, 200, pg.LLMRetryPolicy())
}

func (s *Server) pgDeleteProfile(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, _ := pathInt(r, "id")
	if err := pg.DeleteProfileContext(r.Context(), id); err != nil {
		switch {
		case errors.Is(err, db.ErrActiveLLMProfileDelete):
			writeErr(w, 409, "the currently active LLM profile cannot be deleted; activate another profile first")
		case errors.Is(err, db.ErrLLMProfileReferencesChanged):
			writeErr(w, 409, "the LLM profile is being modified by a task or session; retry")
		case errors.Is(err, context.DeadlineExceeded):
			writeErr(w, 409, "timed out waiting for LLM profile references to be released; retry")
		case errors.Is(err, db.ErrLLMProfileNotFound):
			writeErr(w, 404, err.Error())
		default:
			writeErr(w, 500, err.Error())
		}
		return
	}
	s.invalidateProfileAgents() // drop cached agents for the removed profile
	s.llmHealth.Reset(id)       // its breaker state is meaningless now (row is FK-cascaded away)
	s.restoreTasksAfterProfileDelete(pg)
	// Cache invalidation also removed the active profile's shared provider entry.
	// Reapply after task-state sync so the wake-up observes the post-delete chain.
	s.reapplyActiveProfile()
	writeJSON(w, 200, map[string]any{"deleted": id})
}

func (s *Server) restoreTasksAfterProfileDelete(pg *db.DB) {
	for _, task := range s.m.List() {
		if taskID, err := strconv.ParseInt(task.ID, 10, 64); err == nil {
			if pt, err := pg.GetTask(taskID); err == nil && pt != nil {
				s.syncTaskLLMState(pt)
				// Deleting the active entry may advance the task to a ready successor,
				// or clear the explicit chain and restore its Agent/global fallback.
				// Resume only intents that were blocked by the exhausted chain; a
				// paused task remains paused and terminal tasks remain immutable.
				if !isTerminalStatus(task.lifecycleSnapshot().Status) && s.taskRuntimeAvailable(task, "planner", "worker") {
					if _, reopenErr := task.Store.ReopenIntentsByBlockedReason(db.IntentBlockedLLMQuota); reopenErr != nil {
						slog.Warn("[llm-profile] reopen quota-blocked intents failed after profile delete", "task_id", task.ID, "err", reopenErr)
					}
				}
				task.Notify()
			}
		}
	}
}

func (s *Server) pgActivateProfile(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		ID int64 `json:"id"`
	}
	if err := decode(w, r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := pg.SetActiveProfile(body.ID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.invalidateProfileAgents() // active change may affect pinned-task fallbacks
	s.reapplyActiveProfile()    // switch the running engine to the newly activated profile
	writeJSON(w, 200, map[string]any{"ok": true})
}

// pgLLMPoolStatus reports the failover ("round-robin") switches, the resolved chain order
// and every profile's circuit-breaker state — what the LLM page renders as the
// the "round-robin order" strip and the per-card health badges.
func (s *Server) pgLLMPoolStatus(w http.ResponseWriter, r *http.Request) {
	if s.pg(w) == nil {
		return
	}
	writeJSON(w, 200, s.llmPoolStatus())
}

// pgLLMPoolReset clears a tripped profile's circuit breaker so the next call
// tries it again immediately ("recover now"). id=0 clears every profile.
func (s *Server) pgLLMPoolReset(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		ID int64 `json:"id"` // 0 / omitted = all
	}
	if err := decode(w, r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if body.ID > 0 {
		s.llmHealth.Reset(body.ID)
	} else {
		for id := range s.llmHealth.Snapshot() {
			s.llmHealth.Reset(id)
		}
	}
	writeJSON(w, 200, s.llmPoolStatus())
}
