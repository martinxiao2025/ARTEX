package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/codesource"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sandbox"
	"github.com/Autumn-27/norma/llm"
)

// TestRetestAfterRefetch: a retest asked to fetch the code again first
// fetches every source of the finding's task, then starts, and its context
// carries the checkout and the revision the fetch brought.
func TestRetestAfterRefetch(t *testing.T) {
	s, fid, stub := newSandboxRetestServer(t)
	s.engine = NewEngine(s.m)
	s.engine.SetSandbox(stub, sandbox.ModeRequired, s.m.dir)
	task, err := s.m.CreateTask("retest after refetch", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.m.pg.Exec(`UPDATE findings SET task_id=$1 WHERE id=$2`, idOf(task.ID), fid); err != nil {
		t.Fatal(err)
	}
	// The audit is over, as it is when a fix is retested: nothing of the task
	// is running, so the fetches need no pause and the task is not resumed.
	task.updateLifecycle(func(st *taskLifecycleState) { st.Status = "done" })
	if _, err := s.m.pg.Exec(`UPDATE tasks SET status='done' WHERE id=$1`, idOf(task.ID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.m.pg.DeleteTask(idOf(task.ID))
		_, _ = s.m.pg.Exec(`DELETE FROM conversations WHERE id IN (SELECT conversation_id FROM finding_retests WHERE finding_id=$1)`, fid)
		_, _ = s.m.pg.Exec(`DELETE FROM finding_retests WHERE finding_id=$1`, fid)
	})
	inserted, err := s.m.pg.InsertCodeSources(t.Context(), idOf(task.ID), []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "git@gitlab.example.com:group/shop.git", Name: "shop"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	script := installFetchScript(stub, func(_ sandbox.ExecRequest, refetch int) sandbox.ExecResponse {
		res := codesource.Result{Commit: commit1, Ref: "main", FileCount: 3, ChangedFiles: -1}
		if refetch > 0 {
			res.Commit, res.ChangedFiles, res.ChangedPaths = commit2, 2, []string{"fix.java"}
		}
		return fetchOK(res)
	})
	// The audit fetched revision 1; the retest asks for it to be fetched again.
	s.fetchPendingCodeSources(t.Context(), task)

	var calls atomic.Int32
	var sawContext atomic.Bool
	setRetestProvider(s, retestProvider{complete: func(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
		switch calls.Add(1) {
		case 1:
			return retestToolReply("get_finding_retest_context", `{}`)
		case 2:
			raw, _ := json.Marshal(req.Messages)
			text := string(raw)
			if !strings.Contains(text, "/workspace/sources/shop") || !strings.Contains(text, commit1) || !strings.Contains(text, "changed_files") || !strings.Contains(text, "fix.java") || !strings.Contains(text, "verify the fix against the current checkout") {
				t.Logf("retest context as the model saw it: %.3000s", text)
				return llm.Message{}, "", llm.Usage{}, errRetestContextMissing
			}
			sawContext.Store(true)
			return retestToolReply("record_finding_retest_result", `{"verdict":"fixed","summary":"the fix is in the new revision","evidence":"read the checkout"}`)
		}
		return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock("done")}}, "end_turn", llm.Usage{}, nil
	}})

	w := retestRequest(s.startFindingRetest, "POST", fid, `{"refetch_code_sources":true}`)
	if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"queued":true`) {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	rows := waitRetests(t, s, fid, 1)
	if rows[0].Verdict != "fixed" {
		t.Errorf("verdict = %+v", rows[0])
	}
	// The source was fetched twice before the retest ran: revision 1, then the
	// re-fetch that brought the fix.
	if n := len(script.snapshot()); n != 2 {
		t.Errorf("the worker ran %d fetches, want 2", n)
	}
	src, _ := s.m.pg.CodeSource(t.Context(), idOf(task.ID), inserted[0].ID)
	if src.Status != db.CodeSourceReady || src.Latest() == nil || src.Latest().Revision != 2 || src.Latest().ChangedFiles != 2 {
		t.Errorf("source after the retest = %+v", src)
	}
	if !sawContext.Load() {
		t.Error("the retest did not read its context")
	}
	// Without the option the retest starts at once and fetches nothing.
	calls.Store(0)
	setRetestProvider(s, retestProvider{complete: func(context.Context, llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
		if calls.Add(1) == 1 {
			return retestToolReply("record_finding_retest_result", `{"verdict":"fixed","summary":"again","evidence":"read the checkout"}`)
		}
		return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock("done")}}, "end_turn", llm.Usage{}, nil
	}})
	w = retestRequest(s.startFindingRetest, "POST", fid, `{}`)
	if w.Code != http.StatusAccepted || strings.Contains(w.Body.String(), "queued") {
		t.Fatalf("plain start: %d %s", w.Code, w.Body)
	}
	waitRetests(t, s, fid, 2)
	if n := len(script.snapshot()); n != 2 {
		t.Errorf("a plain retest ran %d fetches", n-2)
	}
}

// waitRetests waits until a finding has n completed retests.
func waitRetests(t *testing.T, s *Server, fid int64, n int) []*db.FindingRetest {
	t.Helper()
	var rows []*db.FindingRetest
	waitUntil(t, "completed retests", func() bool {
		rows, _ = s.m.pg.ListFindingRetests(fid)
		if len(rows) < n {
			return false
		}
		for _, r := range rows[:n] {
			if r.Status != "completed" {
				return false
			}
		}
		return true
	})
	waitRetestIdle(t, s)
	return rows
}

var errRetestContextMissing = errors.New("the retest context does not carry the code source")

// TestRetestSandboxGetsTheTaskCode: a retest runs in a sandbox of its own, so
// the checkouts of the finding's task are copied into its workspace when it
// starts, with the revision a re-fetch kept beside the current one; a source
// without a checkout is not. The task's own checkout is left as it was.
func TestRetestSandboxGetsTheTaskCode(t *testing.T) {
	s, fid, _ := newSandboxRetestServer(t)
	pg := s.m.PG()
	ctx := t.Context()
	task, err := s.m.CreateTask("retest code", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = pg.DeleteTask(idOf(task.ID))
		_, _ = pg.Exec(`DELETE FROM conversations WHERE id IN (SELECT conversation_id FROM finding_retests WHERE finding_id=$1)`, fid)
		_, _ = pg.Exec(`DELETE FROM finding_retests WHERE finding_id=$1`, fid)
	})
	if _, err := pg.Exec(`UPDATE findings SET task_id=$1 WHERE id=$2`, idOf(task.ID), fid); err != nil {
		t.Fatal(err)
	}
	placed, err := pg.InsertCodeSources(ctx, idOf(task.ID), []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "git@gitlab.example.com:group/shop.git", Name: "shop"}),
		codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/web.git", Name: "web"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rev := range []int{1, 2} {
		if claimed, err := pg.ClaimCodeSourceFetch(ctx, idOf(task.ID), placed[0].ID); err != nil {
			t.Fatal(err)
		} else if err := pg.FinishCodeSourceFetch(ctx, claimed.ID, &db.CodeSourceRevision{Revision: rev, Commit: commit1, FileCount: 2}, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	// The task's sandbox holds revision 2 of shop and, beside it, revision 1.
	sources := filepath.Join(s.m.dir, "tasks", task.ID, "sources")
	for rel, body := range map[string]string{
		"shop/README.md":         "v2\n",
		"shop/src/App.java":      "fixed\n",
		"shop/.git/HEAD":         "ref: refs/heads/main\n",
		"shop.rev1/README.md":    "v1\n",
		"shop.rev1/src/App.java": "vulnerable\n",
	} {
		p := filepath.Join(sources, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	r, _, _, err := pg.CreateFindingRetest(ctx, fid, "")
	if err != nil {
		t.Fatal(err)
	}
	sandboxCtx, cleanup, err := s.retestSandboxContext(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	info, ok := agent.SandboxRunInfoFromContext(sandboxCtx)
	if !ok {
		t.Fatal("the retest got no sandbox")
	}
	copied := filepath.Join(info.TaskDir, "sources")
	if info.TaskDir != filepath.Join(s.m.dir, "tasks", "retest-"+strconv.FormatInt(*r.ConversationID, 10)) {
		t.Errorf("the retest's workspace = %q", info.TaskDir)
	}
	for rel, want := range map[string]string{
		"shop/README.md":         "v2\n",
		"shop/src/App.java":      "fixed\n",
		"shop.rev1/README.md":    "v1\n",
		"shop.rev1/src/App.java": "vulnerable\n",
	} {
		if got, err := os.ReadFile(filepath.Join(copied, filepath.FromSlash(rel))); err != nil || string(got) != want {
			t.Errorf("the retest's %s = %q, %v, want %q", rel, got, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(copied, "shop", ".git")); !os.IsNotExist(err) {
		t.Errorf("Git metadata was copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(copied, "web")); !os.IsNotExist(err) {
		t.Errorf("a source without a checkout was copied: %v", err)
	}
	// The task's checkout is the original: nothing moved out of it.
	if got, err := os.ReadFile(filepath.Join(sources, "shop", "README.md")); err != nil || string(got) != "v2\n" {
		t.Errorf("the task's checkout = %q, %v", got, err)
	}
	// A retest writes to its own copy; the task's checkout keeps what it held.
	if err := os.WriteFile(filepath.Join(copied, "shop", "README.md"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(sources, "shop", "README.md")); err != nil || string(got) != "v2\n" {
		t.Errorf("a write in the retest's copy reached the task: %q, %v", got, err)
	}
}
