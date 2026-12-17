package server

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sandbox"
	"golang.org/x/crypto/ssh"
)

// newCodeSourceServer is a server on a live context with a stub sandbox in
// required mode: a code source is only ever fetched in a task sandbox.
func newCodeSourceServer(t *testing.T) (*Server, *stubSandboxClient, func(string, string, string) *httptest.ResponseRecorder) {
	t.Helper()
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	td := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, td, td, td)
	stub := &stubSandboxClient{health: sandbox.HealthResponse{OK: true, Docker: true}}
	s.sandboxMode, s.sandboxClient = sandbox.ModeRequired, stub
	s.engine.SetSandbox(stub, sandbox.ModeRequired, m.dir)
	prev := agent.CurrentSandboxExecutor()
	agent.SetSandboxExecutor(&agent.SandboxExecutor{Mode: sandbox.ModeRequired, Runner: stub})
	t.Cleanup(func() {
		stopTestServer(t, s, cancel)
		agent.SetSandboxExecutor(prev)
	})
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	return s, stub, request
}

// testDeployKey is an OpenSSH private key as ssh-keygen writes it.
func testDeployKey(t *testing.T) string {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "test")
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

func jsonString(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func jsonBody(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func flagValue(argv []string, name string) string {
	for i := range argv {
		if argv[i] == name && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}

func codeSpec(t *testing.T, in db.CodeSourceInput) db.CodeSourceSpec {
	t.Helper()
	spec, err := in.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func taskActivitySummaries(t *testing.T, task *Task) []string {
	t.Helper()
	acts, _, err := task.Store.ActivityList(nil, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(acts))
	for _, a := range acts {
		out = append(out, a.Summary)
	}
	return out
}

func summariesContain(summaries []string, part string) bool {
	for _, s := range summaries {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

// TestGitCredentialsAPI: a deploy key is written once, read back as its
// public half only, renamed without resending it, and not deleted under a
// task that uses it. Host keys are pinned, listed and removed.
func TestGitCredentialsAPI(t *testing.T) {
	s, _, request := newCodeSourceServer(t)
	key := testDeployKey(t)

	resp := request("POST", "/api/git-credentials", jsonBody(map[string]any{"name": "gitlab deploy", "host": "gitlab.example.com", "private_key": key, "note": "read-only"}))
	if resp.Code != http.StatusCreated {
		t.Fatalf("create: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created["public_key"].(string), "ssh-ed25519 ") || !strings.HasPrefix(created["fingerprint"].(string), "SHA256:") || created["username"] != "git" {
		t.Errorf("created = %v", created)
	}
	if strings.Contains(resp.Body.String(), "PRIVATE KEY") {
		t.Errorf("the API returns the private key: %s", resp.Body.String())
	}
	credID := int64(created["id"].(float64))
	id := strconv.FormatInt(credID, 10)
	t.Cleanup(func() { _ = s.m.PG().DeleteGitCredential(context.Background(), credID) })

	for name, req := range map[string]struct{ method, path, body string }{
		"duplicate name": {"POST", "/api/git-credentials", jsonBody(map[string]any{"name": "GitLab Deploy", "host": "gitlab.example.com", "private_key": key})},
		"not a key":      {"POST", "/api/git-credentials", jsonBody(map[string]any{"name": "x", "host": "git.example.com", "private_key": "hello"})},
		"no key":         {"POST", "/api/git-credentials", jsonBody(map[string]any{"name": "x", "host": "git.example.com"})},
		"no host":        {"POST", "/api/git-credentials", jsonBody(map[string]any{"name": "x", "private_key": key})},
		"bad json":       {"POST", "/api/git-credentials", "{"},
	} {
		if resp := request(req.method, req.path, req.body); resp.Code != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, want 400: %s", name, resp.Code, resp.Body.String())
		}
	}

	resp = request("GET", "/api/git-credentials", "")
	var list []map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &list); err != nil || resp.Code != http.StatusOK {
		t.Fatalf("list: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	found := false
	for _, c := range list {
		if c["name"] == "gitlab deploy" {
			found = true
			if _, leak := c["private_key"]; leak {
				t.Errorf("the list carries a private key: %v", c)
			}
		}
	}
	if !found {
		t.Fatalf("the created key is not listed: %s", resp.Body.String())
	}
	if resp := request("GET", "/api/git-credentials?host=github.com", ""); strings.Contains(resp.Body.String(), "gitlab deploy") {
		t.Errorf("?host= does not narrow the list: %s", resp.Body.String())
	}

	// A rename resends no key; the fingerprint stays.
	resp = request("PUT", "/api/git-credentials/"+id, jsonBody(map[string]any{"name": "gitlab deploy (renamed)", "host": "gitlab.example.com"}))
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"name":"gitlab deploy (renamed)"`) || !strings.Contains(resp.Body.String(), created["fingerprint"].(string)) {
		t.Fatalf("rename: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	if resp := request("PUT", "/api/git-credentials/"+id, jsonBody(map[string]any{"name": "x", "host": "gitlab.example.com", "private_key": "not a key"})); resp.Code != http.StatusBadRequest {
		t.Errorf("an invalid new key: HTTP %d, want 400", resp.Code)
	}
	if resp := request("PUT", "/api/git-credentials/999999999", jsonBody(map[string]any{"name": "x", "host": "gitlab.example.com"})); resp.Code != http.StatusNotFound {
		t.Errorf("updating an unknown key: HTTP %d, want 404", resp.Code)
	}

	// A key a task uses is not deleted; once the task is gone it is.
	task, err := s.m.pg.CreateTask("code source credential guard", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.PG().InsertCodeSources(t.Context(), task.ID, []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "git@gitlab.example.com:group/shop.git", CredentialID: credID}),
	}); err != nil {
		t.Fatal(err)
	}
	if resp := request("DELETE", "/api/git-credentials/"+id, ""); resp.Code != http.StatusConflict {
		t.Errorf("deleting a key in use: HTTP %d, want 409: %s", resp.Code, resp.Body.String())
	}
	if resp := request("GET", "/api/git-credentials", ""); !strings.Contains(resp.Body.String(), `"in_use":1`) {
		t.Errorf("the list does not count the task that uses the key: %s", resp.Body.String())
	}
	if err := s.m.PG().DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	if resp := request("DELETE", "/api/git-credentials/"+id, ""); resp.Code != http.StatusOK {
		t.Errorf("deleting the key after its task: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	if resp := request("DELETE", "/api/git-credentials/"+id, ""); resp.Code != http.StatusNotFound {
		t.Errorf("deleting twice: HTTP %d, want 404", resp.Code)
	}

	// Host keys.
	line := "gitlab.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample\n"
	resp = request("PUT", "/api/git-host-keys", jsonBody(map[string]any{"host": "gitlab.example.com", "keys": line}))
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"port":22`) {
		t.Fatalf("pin: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	t.Cleanup(func() { _ = s.m.PG().DeleteGitHostKey(context.Background(), "gitlab.example.com", 22) })
	resp = request("GET", "/api/git-host-keys", "")
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "gitlab.example.com") {
		t.Fatalf("list host keys: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	for name, b := range map[string]string{
		"not a key line": jsonBody(map[string]any{"host": "git.example.com", "keys": "hello"}),
		"no host":        jsonBody(map[string]any{"keys": line}),
		"bad port":       jsonBody(map[string]any{"host": "git.example.com", "port": 70000, "keys": line}),
	} {
		if resp := request("PUT", "/api/git-host-keys", b); resp.Code != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, want 400", name, resp.Code)
		}
	}
	if resp := request("DELETE", "/api/git-host-keys?host=gitlab.example.com", ""); resp.Code != http.StatusOK {
		t.Errorf("delete host key: HTTP %d", resp.Code)
	}
	if resp := request("GET", "/api/git-host-keys", ""); strings.Contains(resp.Body.String(), "gitlab.example.com") {
		t.Errorf("the host key survived its deletion: %s", resp.Body.String())
	}
}

// TestTaskCodeSourcesDeclaredAndListed: sources declared with a task are
// stored with it and listed with the key each one uses; a bad one fails the
// request, as a bad credential does.
func TestTaskCodeSourcesDeclaredAndListed(t *testing.T) {
	s, _, request := newCodeSourceServer(t)
	resp := request("POST", "/api/git-credentials", jsonBody(map[string]any{"name": "web deploy", "host": "gitlab.example.com", "private_key": testDeployKey(t)}))
	if resp.Code != http.StatusCreated {
		t.Fatalf("create credential: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var cred map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &cred); err != nil {
		t.Fatal(err)
	}
	credID := int64(cred["id"].(float64))
	t.Cleanup(func() { _ = s.m.PG().DeleteGitCredential(context.Background(), credID) })
	credJSON := strconv.Itoa(int(credID))

	const goal = "Audit the code source of the application at https://app.example.com for injection flaws and record one verified finding as evidence."
	for name, sources := range map[string]string{
		"local path":       `[{"url":"/srv/git/repo.git"}]`,
		"credential other": `[{"url":"git@github.com:a/b.git","credential_id":` + credJSON + `}]`,
		"unknown key":      `[{"url":"git@gitlab.example.com:a/b.git","credential_id":999999}]`,
		"bad name":         `[{"url":"https://github.com/a/b.git","name":"../x"}]`,
		"same directory":   `[{"url":"https://github.com/a/b.git"},{"url":"https://gitlab.com/o/b.git"}]`,
	} {
		resp := request("POST", "/api/tasks", `{"description":"code source refused","goal":"`+goal+`","sources":`+sources+`}`)
		if resp.Code != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, want 400: %s", name, resp.Code, resp.Body.String())
		}
	}
	// A refused declaration creates no task.
	var refused int
	if err := s.m.PG().QueryRow(`SELECT count(*) FROM tasks WHERE description = 'code source refused'`).Scan(&refused); err != nil || refused != 0 {
		t.Errorf("%d refused task(s) were created (%v)", refused, err)
	}

	body := `{"description":"code source declared","goal":"` + goal + `","sources":[
		{"url":"git@gitlab.example.com:group/shop.git","credential_id":` + credJSON + `,"ref":"main","full_history":true},
		{"url":"https://github.com/org/shop-web.git","name":"web"}]}`
	resp = request("POST", "/api/tasks", body)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create with code sources: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if task, ok := s.m.Task(created.ID); ok {
			s.engine.BeginDelete(task.ID)
		}
		_ = s.m.PG().DeleteTask(idOf(created.ID))
	})

	resp = request("GET", "/api/tasks/"+created.ID+"/code-sources", "")
	if resp.Code != http.StatusOK {
		t.Fatalf("list: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var sources []codeSourceDTO
	if err := json.Unmarshal(resp.Body.Bytes(), &sources); err != nil {
		t.Fatalf("list: %v: %s", err, resp.Body.String())
	}
	if len(sources) != 2 || sources[0].Name != "shop" || sources[0].Auth != "ssh" || sources[0].CredentialName != "web deploy" || sources[0].Ref != "main" || !sources[0].FullHistory ||
		sources[1].Name != "web" || sources[1].Auth != "none" || sources[1].Host != "github.com" {
		t.Fatalf("sources = %+v", sources)
	}
	if strings.Contains(resp.Body.String(), "PRIVATE KEY") {
		t.Fatal("the code source list carries a private key")
	}
	if resp := request("GET", "/api/tasks/999999999/code-sources", ""); resp.Code != http.StatusNotFound {
		t.Errorf("listing the sources of an unknown task: HTTP %d, want 404", resp.Code)
	}
}

func idOf(id string) int64 {
	n, _ := strconv.ParseInt(id, 10, 64)
	return n
}

// fetchScript is the worker's fetch helper as a test writes it: it answers
// from the repository and the previous commit the helper was given.
type fetchScript func(req sandbox.ExecRequest, refetch int) sandbox.ExecResponse

const (
	commit1 = "0123456789abcdef0123456789abcdef01234567"
	commit2 = "89abcdef0123456789abcdef0123456789abcdef"
)

const testHostKey = "gitlab.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample\n"

// fetchRecorder keeps what reached the worker, its standard input as it was
// at the call: the panel clears its own copy once the fetch has returned.
type fetchRecorder struct {
	mu    sync.Mutex
	execs []sandbox.ExecRequest
}

func (r *fetchRecorder) snapshot() []sandbox.ExecRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sandbox.ExecRequest(nil), r.execs...)
}

// installFetchScript makes the stub sandbox answer every exec through
// script; refetch counts the fetches of a source that already has one. It
// returns the record of every exec.
func installFetchScript(stub *stubSandboxClient, script fetchScript) *fetchRecorder {
	rec := &fetchRecorder{}
	refetch := 0
	stub.execFn = func(_ context.Context, _ string, req sandbox.ExecRequest) (sandbox.ExecResponse, error) {
		req.Stdin = bytes.Clone(req.Stdin)
		rec.mu.Lock()
		rec.execs = append(rec.execs, req)
		rec.mu.Unlock()
		if flagValue(req.Argv, "--prev-commit") != "" {
			refetch++
			return script(req, refetch), nil
		}
		return script(req, 0), nil
	}
	return rec
}

func fetchOK(res codesource.Result) sandbox.ExecResponse {
	return sandbox.ExecResponse{ExitCode: 0, Stdout: res.ResultLine() + "\n", DurationMS: 7}
}

// TestCodeSourceFetchRecordsRevisions: the fetch runs the worker's helper
// with the deploy key on standard input alone, records a revision, pins the
// host key it met first, and tells a new revision from an unchanged one and
// from a failure.
func TestCodeSourceFetchRecordsRevisions(t *testing.T) {
	s, stub, _ := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := t.Context()
	cred, err := pg.CreateGitCredential(ctx, db.GitCredentialInput{Name: "deploy", Host: "gitlab.example.com", PrivateKey: testDeployKey(t), CreatedBy: "test"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.m.CreateTask("code source fetch", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = pg.DeleteTask(idOf(task.ID))
		// t.Context() is canceled before cleanups run; a leftover credential would
		// make the next run against the same database fail on its name.
		cleanup := context.Background()
		_ = pg.DeleteGitCredential(cleanup, cred.ID)
		_ = pg.DeleteGitHostKey(cleanup, "gitlab.example.com", 22)
	})
	if _, err := pg.InsertCodeSources(ctx, idOf(task.ID), []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "git@gitlab.example.com:group/shop.git", CredentialID: cred.ID}),
		codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/shop-web.git", Name: "web"}),
	}); err != nil {
		t.Fatal(err)
	}

	rec := installFetchScript(stub, func(req sandbox.ExecRequest, refetch int) sandbox.ExecResponse {
		res := codesource.Result{Commit: commit1, Ref: "main", FileCount: 3, SizeBytes: 120, ChangedFiles: -1}
		switch {
		case strings.HasPrefix(flagValue(req.Argv, "--url"), "https://"):
		case refetch == 0:
			res.HostKey = testHostKey // first use: the host presented its key
		case refetch == 1:
			res.Unchanged, res.ChangedFiles = true, 0
		case refetch == 2:
			res.Commit, res.ChangedFiles, res.ChangedPaths = commit2, 2, []string{"a.txt", "b/c.txt"}
		default:
			return sandbox.ExecResponse{ExitCode: 1, Stdout: codesource.Result{Error: "git clone failed: Permission denied (publickey)", Code: "auth"}.ResultLine() + "\n"}
		}
		return fetchOK(res)
	})

	s.fetchPendingCodeSources(ctx, task)
	sources, err := pg.ListCodeSources(ctx, idOf(task.ID))
	if err != nil || len(sources) != 2 {
		t.Fatalf("ListCodeSources = %v, %v", sources, err)
	}
	shop, web := sources[0], sources[1]
	if shop.Status != db.CodeSourceReady || shop.Latest() == nil || shop.Latest().Revision != 1 || shop.Latest().Commit != commit1 || shop.Latest().ChangedFiles != -1 {
		t.Fatalf("after the first fetch: %+v", shop)
	}
	if web.Status != db.CodeSourceReady || web.Latest() == nil || web.Latest().Commit != commit1 {
		t.Fatalf("the public source after the first fetch: %+v", web)
	}

	// What reached the worker: the helper and its arguments, the key on
	// standard input alone, the Git hosts in the egress grant.
	execs := rec.snapshot()
	if len(execs) != 2 {
		t.Fatalf("the worker ran %d fetch(es)", len(execs))
	}
	first := execs[0]
	if first.Argv[0] != codesource.FetchBin || first.Argv[1] != "run" || first.Workdir != "/workspace" || len(first.Env) != 0 ||
		flagValue(first.Argv, "--dest") != "/workspace/sources/shop" || flagValue(first.Argv, "--url") != "git@gitlab.example.com:group/shop" ||
		flagValue(first.Argv, "--auth") != "ssh" || flagValue(first.Argv, "--ssh-user") != "git" || flagValue(first.Argv, "--history") != "shallow" || flagValue(first.Argv, "--prev-rev") != "0" {
		t.Errorf("exec = %+v", first)
	}
	for _, a := range first.Argv {
		if strings.Contains(a, "PRIVATE KEY") {
			t.Errorf("the deploy key is in argv: %q", a)
		}
	}
	opened, err := pg.OpenGitCredential(ctx, cred.ID, "gitlab.example.com")
	if err != nil {
		t.Fatal(err)
	}
	sec, err := codesource.Unframe(first.Stdin)
	if err != nil || sec.PrivateKey != opened.PrivateKey || sec.Passphrase != "" || sec.KnownHosts != "" {
		t.Errorf("stdin = %+v, %v", sec, err)
	}
	if !scopeHas(first.ScopeDomains, "gitlab.example.com") {
		t.Errorf("the Git host is not in the egress grant: %v", first.ScopeDomains)
	}
	if len(execs[1].Stdin) != len(codesource.Secrets{}.Frame()) {
		t.Errorf("a public source sent %q on stdin", execs[1].Stdin)
	}

	// First use pinned the key the host presented, and the key's use is recorded.
	if keys, err := pg.GitHostKey(ctx, "gitlab.example.com", 22); err != nil || keys != testHostKey {
		t.Errorf("pinned host key = %q, %v", keys, err)
	}
	if c, _ := pg.GitCredential(ctx, cred.ID); c.LastUsedAt == nil {
		t.Error("the use of the deploy key was not recorded")
	}
	acts := taskActivitySummaries(t, task)
	if !summariesContain(acts, "code source shop ready") || !summariesContain(acts, "code source web ready") {
		t.Errorf("the activity does not report the fetches: %v", acts)
	}

	// A re-fetch that finds the same commit: revision 2 records that nothing
	// changed; stdin now carries the pinned host key.
	s.fetchCodeSourceAndReport(ctx, task, shop)
	shop, _ = pg.CodeSource(ctx, idOf(task.ID), shop.ID)
	if shop.Latest().Revision != 2 || shop.Latest().Commit != commit1 || shop.Latest().ChangedFiles != 0 || len(shop.Revisions) != 2 {
		t.Fatalf("after an unchanged re-fetch: %+v", shop)
	}
	execs = rec.snapshot()
	last := execs[len(execs)-1]
	if sec, _ = codesource.Unframe(last.Stdin); sec.KnownHosts != testHostKey || flagValue(last.Argv, "--prev-commit") != commit1 || flagValue(last.Argv, "--prev-rev") != "1" {
		t.Errorf("re-fetch exec: stdin host keys %q, argv %v", sec.KnownHosts, last.Argv)
	}
	acts = taskActivitySummaries(t, task)
	if !summariesContain(acts, "code source shop is already at "+commit1[:8]) {
		t.Errorf("the activity does not report the unchanged fetch: %v", acts)
	}

	// A re-fetch that finds a new commit: revision 3 says what changed.
	s.fetchCodeSourceAndReport(ctx, task, shop)
	shop, _ = pg.CodeSource(ctx, idOf(task.ID), shop.ID)
	if shop.Latest().Revision != 3 || shop.Latest().Commit != commit2 || shop.Latest().ChangedFiles != 2 || shop.Latest().PreviousCommit != commit1 ||
		strings.Join(shop.Latest().ChangedPaths, ",") != "a.txt,b/c.txt" || shop.Error != "" {
		t.Fatalf("after a re-fetch: %+v", shop)
	}
	acts = taskActivitySummaries(t, task)
	if !summariesContain(acts, "code source shop updated") || !summariesContain(acts, "kept as shop.rev2") {
		t.Errorf("the activity does not report the update: %v", acts)
	}

	// A re-fetch that fails keeps the checkout and records why.
	s.fetchCodeSourceAndReport(ctx, task, shop)
	shop, _ = pg.CodeSource(ctx, idOf(task.ID), shop.ID)
	if shop.Status != db.CodeSourceReady || shop.ErrorCode != "auth" || !strings.Contains(shop.Error, "Permission denied") || len(shop.Revisions) != 3 {
		t.Fatalf("after a failed re-fetch: %+v", shop)
	}
	if acts = taskActivitySummaries(t, task); !summariesContain(acts, "code source shop could not be put in place") {
		t.Errorf("the activity does not report the failure: %v", acts)
	}
}

// TestCodeSourceFirstFetchFailure: a source whose first fetch fails has no
// revision, is marked failed with the reason, and is tried again at the next
// task start.
func TestCodeSourceFirstFetchFailure(t *testing.T) {
	s, stub, _ := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := t.Context()
	task, err := s.m.CreateTask("code source first failure", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	if _, err := pg.InsertCodeSources(ctx, idOf(task.ID), []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/none.git"}),
	}); err != nil {
		t.Fatal(err)
	}
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return sandbox.ExecResponse{ExitCode: 128, Stdout: "", Stderr: "fatal: repository org/none not found\n"}
	})
	s.fetchPendingCodeSources(ctx, task)
	src, _ := pg.CodeSource(ctx, idOf(task.ID), 0)
	list, _ := pg.ListCodeSources(ctx, idOf(task.ID))
	src = list[0]
	if src.Status != db.CodeSourceFailed || src.ErrorCode != "not_found" || src.Error == "" || src.Latest() != nil {
		t.Fatalf("after a failed first fetch: %+v", src)
	}
	// The reason is the helper's output, classified.
	if acts := taskActivitySummaries(t, task); !summariesContain(acts, "code source none could not be put in place") {
		t.Errorf("the activity does not report the failure: %v", acts)
	}
	// Tried again: the next task start fetches a failed source.
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Commit: commit1, FileCount: 1, ChangedFiles: -1})
	})
	s.fetchPendingCodeSources(ctx, task)
	list, _ = pg.ListCodeSources(ctx, idOf(task.ID))
	if list[0].Status != db.CodeSourceReady || list[0].Latest() == nil || list[0].Latest().Revision != 1 || list[0].Error != "" {
		t.Fatalf("after the retry: %+v", list[0])
	}
}

// TestCodeSourceFetchNeedsTheSandbox: without the task sandbox the fetch
// does not run anywhere and says so.
func TestCodeSourceFetchNeedsTheSandbox(t *testing.T) {
	s, stub, _ := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := t.Context()
	task, err := s.m.CreateTask("code source no sandbox", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	inserted, err := pg.InsertCodeSources(ctx, idOf(task.ID), []db.CodeSourceSpec{codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/none.git"})})
	if err != nil {
		t.Fatal(err)
	}
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		t.Error("the worker ran a fetch without the sandbox")
		return sandbox.ExecResponse{}
	})
	prev := agent.CurrentSandboxExecutor()
	agent.SetSandboxExecutor(nil)
	defer agent.SetSandboxExecutor(prev)
	rev, errMsg, code := s.runCodeSourceFetch(ctx, idOf(task.ID), inserted[0])
	if rev != nil || code != "sandbox" || !strings.Contains(errMsg, "sandbox") {
		t.Errorf("without the sandbox: rev %v, %q, %q", rev, errMsg, code)
	}
}

// TestCodeSourceRefetchEndpoint: POST .../fetch answers at once, refuses a
// second fetch of a source while one runs, and a finished task is fetched
// without being revived.
func TestCodeSourceRefetchEndpoint(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source refetch endpoint", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	inserted, err := pg.InsertCodeSources(t.Context(), idOf(task.ID), []db.CodeSourceSpec{codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/none.git", Name: "repo"})})
	if err != nil {
		t.Fatal(err)
	}
	src := inserted[0]
	path := "/api/tasks/" + task.ID + "/code-sources/" + strconv.FormatInt(src.ID, 10) + "/fetch"

	if resp := request("POST", "/api/tasks/999999999/code-sources/1/fetch", ""); resp.Code != http.StatusNotFound {
		t.Errorf("an unknown task: HTTP %d, want 404", resp.Code)
	}
	if resp := request("POST", "/api/tasks/"+task.ID+"/code-sources/999999999/fetch", ""); resp.Code != http.StatusNotFound {
		t.Errorf("an unknown source: HTTP %d, want 404", resp.Code)
	}
	if resp := request("POST", "/api/tasks/"+task.ID+"/code-sources/x/fetch", ""); resp.Code != http.StatusBadRequest {
		t.Errorf("a malformed source id: HTTP %d, want 400", resp.Code)
	}

	// A finished task: fetched, not resumed.
	task.updateLifecycle(func(st *taskLifecycleState) { st.Status = "done" })
	if _, err := pg.Exec(`UPDATE tasks SET status='done' WHERE id=$1`, task.ID); err != nil {
		t.Fatal(err)
	}
	installFetchScript(stub, func(_ sandbox.ExecRequest, refetch int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Commit: commit1, FileCount: 1, ChangedFiles: -1, Ref: "main"})
	})
	resp := request("POST", path, "")
	if resp.Code != http.StatusAccepted || !strings.Contains(resp.Body.String(), `"resumes_task":false`) {
		t.Fatalf("fetch: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	waitUntil(t, "the source to be fetched", func() bool {
		got, _ := pg.CodeSource(context.Background(), idOf(task.ID), src.ID)
		return got.Status == db.CodeSourceReady
	})
	// While a fetch is running a second one is refused.
	if _, err := pg.Exec(`UPDATE task_code_sources SET status='fetching', updated_at=now() WHERE id=$1`, src.ID); err != nil {
		t.Fatal(err)
	}
	if resp := request("POST", path, ""); resp.Code != http.StatusConflict {
		t.Errorf("a fetch while one runs: HTTP %d, want 409: %s", resp.Code, resp.Body.String())
	}
	if task.lifecycleSnapshot().Paused {
		t.Error("a finished task was paused for the fetch")
	}
}

// TestCodeSourceRefetchPausesARunningTask: a running task is paused for a
// re-fetch, which kills its agent processes in the worker, and resumed once
// the fetch is over.
func TestCodeSourceRefetchPausesARunningTask(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source refetch running", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if lifecycle := task.lifecycleSnapshot(); lifecycle.Paused || isTerminalStatus(lifecycle.Status) {
		t.Fatalf("the fixture task is not running: %+v", lifecycle)
	}
	inserted, err := pg.InsertCodeSources(t.Context(), idOf(task.ID), []db.CodeSourceSpec{codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/none.git", Name: "repo"})})
	if err != nil {
		t.Fatal(err)
	}
	src := inserted[0]
	// The fetch waits until the test has seen the pause.
	release := make(chan struct{})
	script := installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		<-release
		return fetchOK(codesource.Result{Commit: commit1, FileCount: 1, ChangedFiles: -1, Ref: "main"})
	})

	path := "/api/tasks/" + task.ID + "/code-sources/" + strconv.FormatInt(src.ID, 10) + "/fetch"
	resp := request("POST", path, "")
	if resp.Code != http.StatusAccepted || !strings.Contains(resp.Body.String(), `"resumes_task":true`) {
		t.Fatalf("fetch: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	waitUntil(t, "the task to be paused for the fetch", func() bool { return task.lifecycleSnapshot().Paused })
	stub.mu.Lock()
	killed := len(stub.kills)
	stub.mu.Unlock()
	if killed == 0 {
		t.Error("the task was paused without killing its agent processes in the worker")
	}
	close(release)
	waitUntil(t, "the source to be fetched", func() bool {
		got, _ := pg.CodeSource(context.Background(), idOf(task.ID), src.ID)
		return got.Status == db.CodeSourceReady
	})
	waitUntil(t, "the task to be resumed", func() bool { return !task.lifecycleSnapshot().Paused })
	if n := len(script.snapshot()); n != 1 {
		t.Errorf("the worker ran %d fetches", n)
	}
	if acts := taskActivitySummaries(t, task); !summariesContain(acts, "code source repo ready") {
		t.Errorf("the activity does not report the fetch: %v", acts)
	}
}

// TestCodeSourceRefetchesResumeAfterTheLastOne: two sources of a running
// task fetched again one after the other share one pause. The task stays
// paused until both checkouts are in place and is resumed then, once; a
// source is not fetched again while its fetch runs.
func TestCodeSourceRefetchesResumeAfterTheLastOne(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source refetches overlap", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	inserted, err := pg.InsertCodeSources(t.Context(), idOf(task.ID), []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/a.git", Name: "a"}),
		codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/b.git", Name: "b"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	a, b := inserted[0], inserted[1]
	// Each fetch waits for the test to let it finish.
	gates := map[string]chan struct{}{"a": make(chan struct{}), "b": make(chan struct{})}
	var mu sync.Mutex
	running := map[string]bool{}
	rec := installFetchScript(stub, func(req sandbox.ExecRequest, _ int) sandbox.ExecResponse {
		name := strings.TrimPrefix(flagValue(req.Argv, "--dest"), "/workspace/sources/")
		mu.Lock()
		running[name] = true
		mu.Unlock()
		<-gates[name]
		return fetchOK(codesource.Result{Commit: commit1, FileCount: 1, ChangedFiles: -1, Ref: "main"})
	})
	started := func(name string) func() bool {
		return func() bool {
			mu.Lock()
			defer mu.Unlock()
			return running[name]
		}
	}
	ready := func(id int64) func() bool {
		return func() bool {
			got, _ := pg.CodeSource(context.Background(), idOf(task.ID), id)
			return got.Status == db.CodeSourceReady
		}
	}
	paused := func() bool { return task.lifecycleSnapshot().Paused }
	fetch := func(src db.CodeSource) *httptest.ResponseRecorder {
		return request("POST", "/api/tasks/"+task.ID+"/code-sources/"+strconv.FormatInt(src.ID, 10)+"/fetch", "")
	}

	if resp := fetch(a); resp.Code != http.StatusAccepted || !strings.Contains(resp.Body.String(), `"resumes_task":true`) {
		t.Fatalf("the first fetch: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	waitUntil(t, "the first fetch to start", started("a"))
	waitUntil(t, "the task to be paused for it", paused)

	// The second fetch joins the pause: the task is paused, and will be
	// resumed when the fetches are over.
	if resp := fetch(b); resp.Code != http.StatusAccepted || !strings.Contains(resp.Body.String(), `"resumes_task":true`) {
		t.Fatalf("the second fetch: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	waitUntil(t, "the second fetch to start", started("b"))
	if resp := fetch(b); resp.Code != http.StatusConflict {
		t.Errorf("a second fetch of a source while its fetch runs: HTTP %d, want 409: %s", resp.Code, resp.Body.String())
	}

	// The first fetch is over: the task stays paused for the second.
	close(gates["a"])
	waitUntil(t, "source a to be in place", ready(a.ID))
	waitUntil(t, "source a to be reported", func() bool {
		return summariesContain(taskActivitySummaries(t, task), "code source a ready")
	})
	time.Sleep(300 * time.Millisecond)
	if !paused() {
		t.Fatal("the task resumed while the second fetch was still replacing a checkout")
	}

	close(gates["b"])
	waitUntil(t, "source b to be in place", ready(b.ID))
	waitUntil(t, "the task to be resumed once both are in place", func() bool { return !paused() })
	if n := len(rec.snapshot()); n != 2 {
		t.Errorf("the worker ran %d fetches", n)
	}
}

// TestCodeSourceFetchCutShortIsRecorded: a fetch that is cut short, because
// the task it belongs to is paused or deleted meanwhile, still records how it
// ended. A source left fetching would refuse its next fetch until its claim
// is given up for stale, hours later.
func TestCodeSourceFetchCutShortIsRecorded(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source fetch cut short", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	inserted, err := pg.InsertCodeSources(t.Context(), idOf(task.ID), []db.CodeSourceSpec{codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/none.git", Name: "repo"})})
	if err != nil {
		t.Fatal(err)
	}
	src := inserted[0]
	// The worker's fetch ends with the context it was given, as an exec does
	// when the runner goes away or the task is paused.
	started := make(chan struct{})
	stub.execFn = func(ctx context.Context, _ string, _ sandbox.ExecRequest) (sandbox.ExecResponse, error) {
		close(started)
		<-ctx.Done()
		return sandbox.ExecResponse{}, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.fetchPendingCodeSources(ctx, task)
	}()
	<-started
	cancel()
	<-done

	source := func() db.CodeSource {
		got, err := pg.CodeSource(context.Background(), idOf(task.ID), src.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := source(); got.Status != db.CodeSourceFailed || !strings.Contains(got.Error, "context canceled") || got.ErrorCode == "" {
		t.Fatalf("a fetch that was cut short = %+v, want failed with the reason", got)
	}
	// No claim is left behind: the source can be fetched again at once.
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Commit: commit1, FileCount: 1, ChangedFiles: -1, Ref: "main"})
	})
	if resp := request("POST", "/api/tasks/"+task.ID+"/code-sources/"+strconv.FormatInt(src.ID, 10)+"/fetch", ""); resp.Code != http.StatusAccepted {
		t.Fatalf("fetch again: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	waitUntil(t, "the source to be fetched again", func() bool { return source().Status == db.CodeSourceReady })
}

// TestHumanSize: the activity names a checkout's size in the unit it is in.
func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB",
		9834556: "9.4 MiB", 1 << 30: "1.0 GiB", 5 << 40: "5.0 TiB", 3 << 60: "3.0 EiB", 1<<63 - 1: "8.0 EiB",
	} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}
