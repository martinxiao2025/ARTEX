// Package httpapi is the HTTP layer of the panel: the net/http mux with its
// permission-checked routes, JWT authentication, the SSE streams and the
// handler of each resource. It also still holds what was not split out of
// the former server package: the task orchestration (Manager, Engine) and
// the agent host tools. Only cmd/ assembles it; internal/layering keeps it
// that way.
package httpapi

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Autumn-27/artex/internal/agent"
	"github.com/Autumn-27/artex/internal/data/archivestore"
	"github.com/Autumn-27/artex/internal/interfaces/webui"
	"github.com/Autumn-27/artex/internal/llm/llmpool"
	"github.com/Autumn-27/artex/internal/runtime/dnslog"
	"github.com/Autumn-27/artex/internal/runtime/isolation"
	"github.com/Autumn-27/artex/internal/runtime/sharedbrowser"
	"github.com/Autumn-27/norma/llm"
)

// BuildVersion is the backend application version, injected from cmd/artex at
// startup (which in turn gets it from -ldflags "-X main.version=<tag>").
// Defaults to "dev" for local builds. Exposed to the frontend via GET /api/health.
var BuildVersion = "dev"

// Server exposes the ARTEX backend over a JSON HTTP API for the shadcn/ui
// frontend.
type Server struct {
	dreamer *dreamerService
	dnslog  dnslog.Service
	m       *Manager
	engine  *Engine
	ctx     context.Context

	proxyChecks sync.Map // ids of the proxy pool entries being checked

	skillDir string // root directory for skill subdirectories
	jwtKey   []byte // HS256 signing key loaded from / generated into keyDir/jwt.key

	scrubSecrets bool // drop ARTEX_PG_DSN and the API keys from the environment once read (binary only)

	execPriv      isolation.ExecPrivilege // identity agent processes run under; zero keeps the server's own
	isolation     isolation.IsolationStatus
	sandboxMode   string
	sandboxClient SandboxClient // result of the startup isolation self-test (isolation.go); zero when not run

	chatBridges *chatBridgeRunner // inbound chat bridges (issue #5); nil without PostgreSQL

	// browser is the shared Chromium the operator can watch and take over
	// (sharedbrowser.go); nil when turned off (-shared-browser=false).
	browser                  *sharedbrowser.Browser
	sharedBrowserOn          bool
	sharedBrowserLockTimeout time.Duration

	setupMu    sync.Mutex
	setupToken string // one-time token POST /api/auth/init requires; empty when none is active
	// pwdVersion is auth.password_version, a counter. Zero means no password
	// change is stored yet, and any valid token is accepted. pwdState is
	// pwdUnreadable when that counter could not be read; every session is
	// rejected until login reads it again.
	pwdVersion atomic.Int64
	pwdState   atomic.Int32
	// authHashKey and authVersionKey override the settings keys. Empty uses
	// the production keys. Tests set unique keys so a shared database is left alone.
	authHashKey    string
	authVersionKey string
	// sessions backs session tokens; nil uses m.pg (sessionStore). sessCache
	// limits session row reads and last_seen_at writes.
	sessions  sessionStore
	sessCache sessionCache

	// Test-only seams for the model URL guard (pgListModels, testLLM). All remain zero/nil in
	// production (strict public-only default; only exact host:port entries in
	// ARTEX_LLM_PRIVATE_ENDPOINTS may resolve to private addresses).
	allowLoopbackModels bool
	modelLookupIP       func(ctx context.Context, host string) ([]netip.Addr, error)
	modelDialContext    func(ctx context.Context, network, addr string) (net.Conn, error)
	modelRootCAs        *x509.CertPool

	loginLimit     *loginLimiter  // per-IP attempt limit on POST /api/auth/login
	pwdLimit       *loginLimiter  // attempt limit on POST /api/auth/change-password (IP + session token)
	trustedProxies []netip.Prefix // ARTEX_TRUSTED_PROXIES; see clientIP

	// concMu serializes concurrency-cap decisions (admission + reconcile) so a
	// scheduler tick and an HTTP settings change / task creation can't both count
	// free slots off the same snapshot and over-promote past the limit.
	concMu sync.Mutex

	readyPG readyCache

	cfgMu     sync.Mutex
	chatAgent *agent.ChatAgent // conversational runner for the chat page; nil w/o LLM
	// llmProv is the fully-decorated global provider (recorder + failover chain)
	// installed by applyLLM. Task routers use it after an explicit chain is cleared.
	llmProv   llm.Provider
	llmDirect llm.Provider // concrete global provider, before any failover pool
	llmCfg    agent.Config // current LLM config (key not exposed)
	// llmHealthProfileID is the llm_profiles row llmProv was built from, or 0
	// when it came from environment settings. Task selections use it to key
	// breaker health for the global fallback path.
	llmHealthProfileID int64
	llmOn              bool
	llmProf            string // active LLM profile name (for llmrec tagging)

	// chatBusy guards the per-task main-agent run: the chat handler launches the
	// agent on the server's background ctx (not the request ctx) and returns
	// immediately, so a page reload / proxy timeout can't abort a live run. This
	// map serializes turns per task — one main-agent run at a time per task, so
	// concurrent messages don't corrupt the shared exp<id>-main transcript.
	chatMu   sync.Mutex
	chatBusy map[string]bool
	// chatCancel holds the cancel func for each in-flight conversation run (keyed by
	// convBusyKey), so a manual stop can abort JUST that session's agent run. Set/
	// cleared alongside chatBusy under chatMu. Aborting a run does NOT touch the P3
	// trigger queue — the drain goroutine simply proceeds to the next queued fire.
	chatCancel map[string]context.CancelCauseFunc
	// Includes retest sandbox cleanup before shutdown.
	conversationWG sync.WaitGroup

	// triggerQ buffers P3 trigger fires PER AGENT. A per-agent "pump" launches runs up
	// to a concurrency limit derived from the agent's policy: serial → limit 1 (+ optional
	// merge); parallel → limit = trigger_max_parallel (0=∞), no merge. triggerActive
	// counts in-flight runs per agent (replaces a boolean drain flag); a run's
	// completion decrements it and re-pumps to fill the freed slot. triggerCfg caches
	// the agent's last-read policy so the pump never queries the DB while holding queueMu.
	// Distinct agents always run concurrently. Queue is in-memory (matches chatBusy); a
	// restart drops pending fires — the scheduler re-fires from watermarks next tick.
	queueMu       sync.Mutex
	triggerQ      map[string][]triggeredRun
	triggerActive map[string]int
	triggerCfg    map[string]triggerBehavior

	// profChatAgents caches a per-profile ChatAgent (chat page), keyed by profile id.
	// Built lazily on first use; invalidated when any profile is saved/activated/deleted
	// so edits take effect.
	profMu         sync.Mutex
	profChatAgents map[int64]*agent.ChatAgent // per-profile ChatAgent cache (chat page)

	// provByProfile caches ONE provider per LLM profile id so every agent bound or
	// pinned to the same profile shares a single provider instance — hence one rate
	// limiter. applyLLM also resolves the persisted global-active profile through this
	// cache, so global fallback and task chains do not accidentally double the
	// configured request rate. Cleared on profile edits, then repopulated by active reapply.
	provCacheMu   sync.Mutex
	provByProfile map[int64]*provEntry
	provCacheGen  uint64

	// llmHealth is the process-wide circuit-breaker state for LLM failover (failover pool).
	// It deliberately lives OUTSIDE the provider caches: rebuilding the chain
	// (saving an unrelated profile, flipping a setting) must not erase what we
	// learned about which backends are out of credit / rate-limited.
	// llmHealthSync flushes that state when ctx is cancelled, before the database closes.
	llmHealth     *llmpool.Registry
	llmHealthSync *healthSync

	// Explicit task chains use one task-scoped dynamic provider shared by goals,
	// planner, workers, and the main agent. Bundles are stable; their runtime reads
	// the persisted current profile at every new LLM call.
	taskAgentMu sync.Mutex
	taskAgents  map[string]*taskAgentBundle

	// Cold task archives run through one persistent FIFO worker. The buffered wake
	// channel coalesces enqueue bursts; the database remains the source of truth.
	archiveWake     chan struct{}
	archiveWG       sync.WaitGroup
	archiveStore    *archivestore.Store
	archiveStoreErr error
	side            *sideQuestionState
}

// provEntry is a cached provider + its config for one LLM profile id.
type provEntry struct {
	prov llm.Provider
	cfg  agent.Config
}

// triggeredRun is one queued P3 trigger fire awaiting its turn for an agent.
// taskID + mergeable let the drainer coalesce several event triggers (finding/goal)
// from the SAME task into one conversation before it starts (interval fires don't merge).
type triggeredRun struct {
	agentKey  string
	title     string
	message   string // event body (trigger phrase + tool/args/results etc.); no task description/goal header
	taskID    int64  // source task for finding/goal triggers; 0 for interval/none
	taskDesc  string // task description (task-level, same across one task); rendered once when merged
	taskGoal  string // task goal (task-level, same across one task); rendered once when merged
	mergeable bool   // true for finding/goal event triggers (merge by taskID)
	// sourceTaskIDs are every task that fired this run (one per item, deduped when
	// merged). The chat turn carries them as a server-owned ctx value so finding
	// tools can scope writes to the originating task(s); empty for interval fires.
	sourceTaskIDs []int64
	// targetGate: the source task had the target gate on when the event fired; a
	// merged run is gated if any of its fires is. Never carries pins.
	targetGate bool
}

func New(ctx context.Context, m *Manager, skillDir string, dataDir string, keyDir string, opts ...Option) *Server {
	key, err := loadOrCreateJWTKey(keyDir, dataDir)
	if err != nil {
		log.Fatalf("[auth] JWT key: %v", err)
	}
	s := &Server{m: m, engine: NewEngine(m), ctx: ctx, skillDir: skillDir, jwtKey: key, chatBusy: map[string]bool{},
		chatCancel: map[string]context.CancelCauseFunc{}, triggerQ: map[string][]triggeredRun{},
		triggerActive: map[string]int{}, triggerCfg: map[string]triggerBehavior{},
		profChatAgents: map[int64]*agent.ChatAgent{},
		provByProfile:  map[int64]*provEntry{},
		taskAgents:     map[string]*taskAgentBundle{}, archiveWake: make(chan struct{}, 1),
		loginLimit: newLoginLimiter(time.Now), pwdLimit: newLoginLimiter(time.Now)}
	s.llmHealth, s.llmHealthSync = newLLMHealthRegistry(ctx, m.pg)
	for _, o := range opts {
		o(s)
	}
	s.engine.SetKillSwitchConfig(dataDir, s.execPriv)
	s.engine.SetSandbox(s.sandboxClient, s.sandboxMode, dataDir)
	if s.sandboxMode != "" {
		agent.SetSandboxExecutor(&agent.SandboxExecutor{
			Mode:          s.sandboxMode,
			Runner:        s.sandboxClient,
			OnUnavailable: s.pauseTaskForSandboxFailure,
			CaptureCACert: m.ProxyCACert,
			CaptureToken:  m.ProxyCaptureToken,
		})
	}
	s.initSetupToken()
	s.loadPasswordVersion()
	s.initSideQuestions()
	// Circuit-breaker thresholds/cooldowns are hot parameters on the failure path; push the global retry policy to the Registry once at startup,
	// and again on every policy save (saveLLMRetryPolicy).
	s.applyRetryPolicy()
	// Every task uses a stable task router. An empty explicit chain is resolved by
	// that router through Agent bindings and then the global provider, so adding a
	// first chain to a running task takes effect on its very next LLM call.
	s.engine.SetAuthoritativeAgentResolver(func(t *Task) (*agent.Planner, *agent.Worker) {
		if !s.taskRuntimeAvailable(t, "planner", "worker") {
			return nil, nil
		}
		b := s.agentsForTask(t)
		return b.pl, b.wk
	})
	// Global readiness (Ready()/llm_configured): a global active LLM provider is
	// installed. Task-level runnability is separate (ReadyFor → the resolver above).
	s.engine.SetReadiness(func() bool {
		s.cfgMu.Lock()
		defer s.cfgMu.Unlock()
		return s.llmOn
	})
	// Wire DB-stored prompt templates into the agents (new design plan §3.3 / §5a). With no
	// override row, agents keep their built-in defaults — behavior is unchanged.
	if m.pg != nil {
		agent.SetPromptOverride(func(key string) (string, bool) {
			a, err := m.pg.GetAgentByKey(key)
			if err != nil || a == nil {
				return "", false
			}
			t, err := m.pg.CurrentPrompt(a.ID)
			if err != nil || t == "" {
				return "", false
			}
			return t, true
		})
		// Wire DB-stored wrap-up (settlement) prompts. Empty column → built-in default.
		agent.SetWrapupOverride(func(key string) (string, bool) {
			a, err := m.pg.GetAgentByKey(key)
			if err != nil || a == nil || a.WrapupPrompt == "" {
				return "", false
			}
			return a.WrapupPrompt, true
		})
		// Wire DB-stored wrap-up turn budgets. 0 / missing → built-in per-agent default.
		agent.SetWrapupMaxTurnsOverride(func(key string) (int, bool) {
			a, err := m.pg.GetAgentByKey(key)
			if err != nil || a == nil || a.WrapupMaxTurns <= 0 {
				return 0, false
			}
			return a.WrapupMaxTurns, true
		})
		// Wire DB-stored TASK-TIMEOUT wrap-up prompt/turns (worker/planner). Empty/0 → default.
		agent.SetWrapupTaskTimeoutOverride(func(key string) (string, bool) {
			a, err := m.pg.GetAgentByKey(key)
			if err != nil || a == nil || a.TaskTimeoutWrapupPrompt == "" {
				return "", false
			}
			return a.TaskTimeoutWrapupPrompt, true
		})
		agent.SetWrapupTaskTimeoutTurnsOverride(func(key string) (int, bool) {
			a, err := m.pg.GetAgentByKey(key)
			if err != nil || a == nil || a.TaskTimeoutWrapupMaxTurns <= 0 {
				return 0, false
			}
			return a.TaskTimeoutWrapupMaxTurns, true
		})
		if s.sharedBrowserOn {
			s.browser = sharedbrowser.New(ctx, sharedbrowser.Config{
				ProfileDir:          filepath.Join(m.dir, sharedbrowser.ProfileDirName),
				Priv:                s.execPriv,
				OperatorLockTimeout: s.sharedBrowserLockTimeout,
			})
		}
		wireAgentAugment(m.pg, s.skillDir, s.hostTools, s.execPriv, s.browser) // wire visible skills/MCP + traffic/orchestration host tools into the agent toolset
		domainReg := s.buildDomainReg()
		wireTools(m.pg, domainReg)   // built-in tools table: filter per agent + override description/schema + inject defaults
		seedPrompts(m.pg)            // seed built-in agent default prompt bodies into agent_prompts (only when empty)
		warnBrokenSkills(s.skillDir) // surface skills whose frontmatter silently failed to parse
		if err := s.seedDNSLog(); err != nil {
			log.Printf("[tools] seed DNSLog failed: %v", err)
		}
		s.seedOrchestrationTools() // seed P2 cross-task orchestration tools into the tools table (bindable per agent)
		if err := s.seedFindingRetester(); err != nil {
			log.Printf("[retester] seed: %v", err)
		}
		go s.evidenceStore().RunGC(s.ctx)
		go s.runTrafficRetention(s.ctx)
		s.seedPythonInterpreter()     // custom script tool: detect the python interpreter at boot and store it (only when empty)
		go newScheduler(s).Run(s.ctx) // P3 trigger scheduling (scheduled/finding/goal events), custom agents only
		// Vulnerability IM push delivery engine. Sits beside the Scheduler but independent: push latency demands (3s)
		// differ from the triggers' business cadence, and neither's failures drag the other down — a stuck push must not affect agent triggers.
		go newNotifier(s).Run(s.ctx)
		// Inbound chat bridges: an operator drives ARTEX from a chat app. Off until a bridge is enabled,
		// and only allowlisted chats are served; long polling only, so no inbound port is opened.
		s.chatBridges = newChatBridgeRunner(m.pg)
		s.chatBridges.handlers = s.chatBridgeHandlers
		go s.chatBridges.Run(s.ctx)
		if m.interceptor != nil {
			go s.runChatBridgeApprovals(s.ctx) // approval requests pushed with Allow/Block buttons
		}
		logSink.SetDB(ctx, m.pg) // restore last 100 log rows and enable async persistence
	}
	// precedence: persisted DB config > env.
	if cfg, ok := s.loadLLMConfig(); ok {
		if err := s.applyLLM(cfg); err != nil {
			log.Printf("[engine] saved LLM config init failed — engine idle: %v", err)
		} else {
			log.Printf("[engine] LLM configured from DB: %s / %s", cfg.Provider(), cfg.Model)
		}
	} else if cfg, ok := agent.FromEnv(); ok {
		if err := s.applyLLM(cfg); err != nil {
			log.Printf("[engine] env provider init failed — engine idle: %v", err)
		} else {
			log.Printf("[engine] LLM configured from env: %s / %s", cfg.Provider(), cfg.Model)
		}
	} else {
		log.Printf("[engine] no LLM provider configured — engine idle until set via /api/llm or env")
	}
	s.initTaskArchiveStore()
	// Startup env readers have now run (NewManager for the DSN, the LLM provider
	// and archive store for their credentials). Drop the secrets before anything
	// below can spawn a child process:
	// restoring runtimes resumes workers that run shells, and MCP discovery starts
	// stdio servers.
	if s.scrubSecrets {
		isolation.ScrubSecretEnv()
	}
	// Fill the tool cache for any enabled MCP that has none yet (notably the
	// seeded browser MCP on first run). Async so it never blocks startup.
	go s.discoverEmptyMCPsOnStartup()
	m.SetTerminalHook(s.releaseFinishedTaskSandbox)
	s.restoreTaskRuntimes()
	s.startStaleSandboxReap()
	go s.reconcileConcurrency()
	s.startTaskArchiveWorker()
	s.startDreamer()
	s.wireInterceptReviewer() // LLM fallback approval: commands that hit no interception rule go to the model for judgment
	return s
}

// Restored deadline and worker loops must inherit the same context as new tasks,
// including the side-question checkpoint publisher installed during startup.
func (s *Server) restoreTaskRuntimes() {
	m := s.m
	// reload tasks persisted on disk so the task list survives a restart, and
	// restore persisted paused state (so a task paused before restart stays paused).
	for _, t := range m.LoadExisting() {
		lifecycle := t.lifecycleSnapshot()
		// clear stale 'running' intents from a prior crash/restart (no live worker
		// owns them) so they re-claim instead of spinning forever in the UI.
		if n, err := t.Store.ResetRunningIntents(); err != nil {
			log.Printf("[engine] task %s reset leftover running intents: %v", t.ID, err)
		} else if n > 0 {
			log.Printf("[engine] task %s reset %d leftover running intents to open", t.ID, n)
		}
		if n, err := t.Store.FlushActivityOutbox(); err != nil {
			log.Printf("[activity] task %s outbox: %v", t.ID, err)
		} else if n > 0 {
			log.Printf("[activity] task %s stored %d activities recovered from the outbox", t.ID, n)
		}
		if lifecycle.Paused {
			s.engine.Pause(t.ID, agent.AbortPausedOnReload)
		}
		// Task-level timeout: start a deadline coordinator for every non-terminal task with a timeout, independent of the planner/worker
		// loop — inactive tasks also get wrapped up on time after a restart (an already-passed deadline runs the wrap-up sequence immediately).
		if !isTerminalStatus(lifecycle.Status) {
			s.engine.startDeadlineCoordinator(s.ctx, t)
		}
	}
	// Restore every task that had already been admitted before shutdown. Starting
	// only the active UI task left other non-queued tasks counted as concurrency
	// occupants without live loops, which could permanently block the persistent
	// FIFO. Paused loops remain idle; queued tasks are admitted below as slots allow.
	for _, t := range m.List() {
		lifecycle := t.lifecycleSnapshot()
		if !lifecycle.Queued && !isTerminalStatus(lifecycle.Status) {
			s.engine.Run(s.ctx, t)
		}
	}
}

// Wait blocks until task and conversation runs (including sandbox cleanup),
// and the archive worker, have finished, or until ctx ends.
func (s *Server) Wait(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if s.engine != nil {
		if err := s.engine.Wait(ctx); err != nil {
			return err
		}
	}
	done := make(chan struct{})
	go func() {
		s.conversationWG.Wait()
		s.archiveWG.Wait()
		if s.dreamer != nil {
			s.dreamer.wg.Wait()
		}
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// apiRoutes builds the /api/ mux with every API route and its permission.
func (s *Server) apiRoutes() *apiMux {
	mux := newAPIMux()
	s.registerSideRoutes(mux)
	s.registerSharedBrowserRoutes(mux)
	s.registerAuthRoutes(mux)
	s.registerSystemRoutes(mux)
	s.registerTasksRoutes(mux)
	s.registerSkillsRoutes(mux)
	s.registerWorkspaceRoutes(mux)
	s.registerLlmRoutes(mux)
	s.registerAssetsRoutes(mux)
	s.registerCompaniesRoutes(mux)
	s.registerExplorationRoutes(mux)
	s.registerTokensRoutes(mux)
	s.registerTrafficRoutes(mux)
	s.registerCommandsRoutes(mux)
	s.registerSettingsRoutes(mux)
	s.registerNotifyRoutes(mux)
	s.registerChatRoutes(mux)
	s.registerReportRoutes(mux)
	s.registerConversationsRoutes(mux)
	s.registerAgentsRoutes(mux)
	s.registerTriggersRoutes(mux)
	s.registerToolsRoutes(mux)
	s.registerMcpRoutes(mux)
	s.registerSyncRoutes(mux)
	s.registerVisibilityRoutes(mux)
	s.registerInterceptRoutes(mux)
	s.registerProxyRoutes(mux)
	s.registerTargetRoutes(mux)
	return mux
}

func (s *Server) Handler() http.Handler {
	return s.handlerFor(s.apiRoutes())
}

// handlerFor builds the production handler around an API mux. Handler uses
// it with the real route table; tests use it with their own routes, so they
// exercise the same chain.
func (s *Server) handlerFor(mux *apiMux) http.Handler {
	// /api/* goes through CORS, JWT and the route permission check (routes.go);
	// everything else is served by the embedded frontend (public — auth is
	// enforced client-side and on the API). With the
	// no-embed build the webui handler just 404s (run `next dev` separately).
	securedAPI := cors(s.requireAuth(s.requirePerm(mux)))
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Posture is a live security snapshot. Set no-store before auth so counts
		// and 401/503 responses cannot be reused from a browser or proxy cache.
		if r.URL.Path == "/api/target-gate/posture" {
			w.Header().Set("Cache-Control", "no-store")
		}
		securedAPI.ServeHTTP(w, r)
	})
	root := http.NewServeMux()
	root.Handle("/api/", api)
	frontend := webui.Handler()
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Document-only headers; the shared ones come from securityHeaders.
		consoleHeaders(w.Header())
		frontend.ServeHTTP(w, r)
	})
	return s.securityHeaders(limitRequestBody(root))
}

// cors answers browser preflight only for the console's own origin, plus the
// loopback console that `next dev` serves on another port. The API previously
// sent Access-Control-Allow-Origin: * on every response; with no
// Allow-Credentials and a Content-Type-only allow-list that could not grant a
// cross-origin session, but it was still the wrong default for an authenticated
// API. The loopback exception only reflects a loopback Origin against a
// loopback target, so a remote page cannot read the API through it.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := origin != "" && (originMatchesRequest(r) || loopbackOrigin(r))
		if origin != "" {
			w.Header().Add("Vary", "Origin")
		}
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Last-Event-ID")
			if r.Method == http.MethodOptions {
				w.WriteHeader(204)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func atoiDefault(s string, d int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return d
}
