package server

// Code sources: the code a task audits, as Git repositories declared with
// the task or as archives uploaded for it. Both are put into the task
// sandbox before the first agent round (/workspace/sources/<name>), and a
// repository is fetched again after a fix, so the same task re-checks the
// new revision against what it found in the old one. An upload has no
// upstream: the operator uploads the fixed code under the same name, which
// becomes the next revision of that source.
//
// The deploy key never travels as an argument or an environment entry: the
// panel puts it on the fetch command's standard input (sandbox.ExecRequest.
// Stdin), and the worker-side helper stages it in a private directory that
// goes away with the fetch.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sandbox"
)

// fetchGrace bounds a re-fetch the operator started: the helper's own
// timeout, which a task may raise up to codesource.MaxFetchTimeout, plus the
// time the result takes to be recorded.
const fetchGrace = codesource.MaxFetchTimeout + time.Minute

// codeSourceDTO is a code source as the API returns it. It carries no secret.
type codeSourceDTO struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	URL            string `json:"url,omitempty"`
	Host           string `json:"host,omitempty"`
	Auth           string `json:"auth"`
	Ref            string `json:"ref,omitempty"`
	CredentialID   *int64 `json:"credential_id,omitempty"`
	CredentialName string `json:"credential_name,omitempty"`
	FullHistory    bool   `json:"full_history"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
	ErrorCode      string `json:"error_code,omitempty"`
	// Revision is the checkout in place, nil when no fetch has succeeded.
	Revision  *db.CodeSourceRevision  `json:"revision,omitempty"`
	Revisions []db.CodeSourceRevision `json:"revisions"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

// codeSourceDTOs is the API view of a task's sources, each naming the key
// it uses.
func codeSourceDTOs(sources []db.CodeSource, credentialNames map[int64]string) []codeSourceDTO {
	out := make([]codeSourceDTO, 0, len(sources))
	for _, s := range sources {
		d := codeSourceDTO{
			ID: s.ID, Name: s.Name, Kind: s.Kind, URL: s.URL, Host: s.Host, Auth: s.Auth, Ref: s.Ref,
			CredentialID: s.CredentialID, FullHistory: s.FullHistory, Status: s.Status, Error: s.Error, ErrorCode: s.ErrorCode,
			Revisions: s.Revisions, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
		}
		if s.CredentialID != nil {
			d.CredentialName = credentialNames[*s.CredentialID]
		}
		d.Revision = s.Latest()
		if d.Revisions == nil {
			d.Revisions = []db.CodeSourceRevision{}
		}
		out = append(out, d)
	}
	return out
}

// listTaskCodeSources serves GET /api/tasks/{id}/code-sources.
func (s *Server) listTaskCodeSources(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskCredentialTaskID(w, r)
	if !ok {
		return
	}
	pg := s.m.PG()
	sources, err := pg.ListCodeSources(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	names := map[int64]string{}
	for _, src := range sources {
		if src.CredentialID == nil {
			continue
		}
		if _, seen := names[*src.CredentialID]; seen {
			continue
		}
		if c, err := pg.GitCredential(r.Context(), *src.CredentialID); err == nil {
			names[c.ID] = c.Name
		}
	}
	writeJSON(w, 200, codeSourceDTOs(sources, names))
}

// fetchTaskCodeSource serves POST /api/tasks/{id}/code-sources/{sid}/fetch:
// fetch the source again and replace its checkout. A running task is paused
// for the fetch and resumed once it is over; the fetch itself runs in the
// background because a large repository takes minutes. The source is claimed
// before the answer: of two requests only the first fetches, the other is
// refused.
func (s *Server) fetchTaskCodeSource(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskCredentialTaskID(w, r)
	if !ok {
		return
	}
	t, _ := s.m.Task(r.PathValue("id"))
	sid, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	if err != nil || sid <= 0 {
		writeErr(w, 400, "invalid code source id")
		return
	}
	if !s.engine.beginTaskOperation(t.ID) {
		writeErr(w, 409, "task is being deleted")
		return
	}
	defer s.engine.decInflight(t.ID)
	src, err := s.m.PG().CodeSource(r.Context(), id, sid)
	if errors.Is(err, db.ErrCodeSourceNotFound) {
		writeErr(w, 404, "code source not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if src.Status == db.CodeSourceFetching {
		writeErr(w, 409, "a fetch of this code source is already running")
		return
	}
	// An upload has no upstream. One whose archive could not be unpacked yet
	// is tried again (the archive is still in the task directory); one that
	// is in place is replaced by uploading the new code.
	if src.Kind == "upload" && len(src.Revisions) > 0 {
		writeErr(w, http.StatusConflict, "an uploaded archive has no upstream to fetch again; upload the new archive under the same name to replace the checkout")
		return
	}
	// A task that is running has agent processes reading its checkouts: pause
	// it, which cancels their runs and kills them in the worker. A paused,
	// queued or finished task has none.
	held, resumes, err := s.holdTaskForFetch(t)
	if err != nil {
		writeErr(w, http.StatusConflict, "cannot pause the task for the fetch: "+err.Error())
		return
	}
	// The claim is taken here and not in the background, so that a second
	// request for this source is refused instead of being answered for a
	// fetch that would never run.
	claimed, err := s.m.PG().ClaimCodeSourceFetch(r.Context(), id, src.ID)
	if err != nil {
		s.releaseTaskAfterFetch(t, held)
		if errors.Is(err, db.ErrCodeSourceAlreadyBusy) {
			writeErr(w, 409, "a fetch of this code source is already running")
			return
		}
		if errors.Is(err, db.ErrCodeSourceNotFound) {
			writeErr(w, 404, "code source not found")
			return
		}
		writeErr(w, 500, err.Error())
		return
	}
	go s.refetchCodeSource(t, claimed, held)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": src.ID, "status": db.CodeSourceFetching, "resumes_task": resumes})
}

// fetchHolds counts, per task, the fetches that hold the task while they put
// a source in place. Fetches of one task that overlap hold it together: the
// first pauses a running task and the last to finish resumes it, so a task
// never resumes over a fetch that is still replacing a checkout. An entry is
// small and lives as long as the panel: there is one per task whose sources
// were ever put in place again.
type fetchHolds struct {
	mu     sync.Mutex
	byTask map[string]*fetchHold
}

type fetchHold struct {
	mu     sync.Mutex
	active int
	paused bool // these holds paused the task, so the last of them resumes it
}

// task returns the hold of a task, made on first use.
func (h *fetchHolds) task(id string) *fetchHold {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byTask == nil {
		h.byTask = map[string]*fetchHold{}
	}
	hold := h.byTask[id]
	if hold == nil {
		hold = &fetchHold{}
		h.byTask[id] = hold
	}
	return hold
}

// holdTaskForFetch makes a task safe to fetch into: a running task is paused,
// which cancels its agents' runs and kills their processes in the worker. A
// paused, queued or finished task has no agent reading a checkout and is left
// as it is. Held says the caller holds the task and must release it
// (releaseTaskAfterFetch) once its fetch is over; resumes says the task is
// paused for these fetches and will be resumed when the last of them is over.
func (s *Server) holdTaskForFetch(t *Task) (held, resumes bool, err error) {
	hold := s.fetchHolds.task(t.ID)
	hold.mu.Lock()
	defer hold.mu.Unlock()
	lifecycle := t.lifecycleSnapshot()
	if !lifecycle.Paused && !lifecycle.Queued && !isTerminalStatus(lifecycle.Status) {
		if _, err := s.applyTaskControlWithCause(t, "pause", agent.AbortCodeSourceRefetch); err != nil {
			return false, false, err
		}
		hold.paused = true
	}
	hold.active++
	return true, hold.paused, nil
}

// releaseTaskAfterFetch gives up a hold of a task. A task the holds paused is
// resumed by the last of them, unless it is being deleted meanwhile or was
// resumed by hand in the meantime.
func (s *Server) releaseTaskAfterFetch(t *Task, held bool) {
	if !held {
		return
	}
	hold := s.fetchHolds.task(t.ID)
	hold.mu.Lock()
	defer hold.mu.Unlock()
	if hold.active > 0 {
		hold.active--
	}
	if hold.active > 0 || !hold.paused {
		return
	}
	hold.paused = false
	if s.engine.IsDeleting(t.ID) || !t.lifecycleSnapshot().Paused {
		return
	}
	if _, err := s.applyTaskControl(t, "resume"); err != nil {
		log.Printf("[code-source] task %s: a fetch is over but the task did not resume: %v", t.ID, err)
	}
}

// refetchCodeSource is the background half of a fetch asked for through the
// API, of a source already claimed: the fetch, its entry in the task's
// activity, and the release of the task.
func (s *Server) refetchCodeSource(t *Task, claimed db.CodeSource, held bool) {
	ctx, cancel := context.WithTimeout(s.ctx, fetchGrace)
	defer cancel()
	if !s.engine.beginTaskOperation(t.ID) {
		s.releaseTaskAfterFetch(t, held) // the task is being deleted: nothing will be fetched
		return
	}
	defer s.engine.decInflight(t.ID)
	s.fetchClaimedAndReport(ctx, t, claimed)
	s.releaseTaskAfterFetch(t, held)
}

// refetchThenRetest is the retest of a finding after the code was fetched
// again: every source of the finding's task, then the retest session, then
// the resume of a task paused for the fetches. A source that cannot be
// fetched does not stop the retest: its state is in the retest's context.
func (s *Server) refetchThenRetest(t *Task, sources []db.CodeSource, findingID int64, notes string) {
	ctx, cancel := context.WithTimeout(s.ctx, fetchGrace*time.Duration(len(sources)+1))
	defer cancel()
	if !s.engine.beginTaskOperation(t.ID) {
		return
	}
	defer s.engine.decInflight(t.ID)
	held, _, err := s.holdTaskForFetch(t)
	if err != nil {
		log.Printf("[code-source] task %s: the retest of finding %d did not start, the task could not be paused: %v", t.ID, findingID, err)
		return
	}
	for _, src := range sources {
		if ctx.Err() != nil || s.engine.IsDeleting(t.ID) {
			break
		}
		s.fetchCodeSourceAndReport(ctx, t, src)
	}
	if s.ctx.Err() == nil && !s.engine.IsDeleting(t.ID) {
		if _, _, err := s.launchFindingRetest(s.ctx, findingID, notes); err != nil {
			log.Printf("[code-source] task %s: start the retest of finding %d after the fetches: %v", t.ID, findingID, err)
		}
	}
	s.releaseTaskAfterFetch(t, held)
}

// fetchPendingCodeSources fetches what a task has not fetched yet, or what
// failed last time, and reports each in the task's activity. It runs before
// the first agent round, when nothing of the task is reading a checkout.
// A source that cannot be fetched does not stop the task: the agents are told
// the code is missing (codeSourcesOverview) and the operator can fetch it
// again once the cause is fixed.
func (s *Server) fetchPendingCodeSources(ctx context.Context, t *Task) {
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil || taskID <= 0 {
		return
	}
	sources, err := s.m.PG().ListCodeSources(ctx, taskID)
	if err != nil {
		log.Printf("[code-source] task %s: read code sources: %v", t.ID, err)
		return
	}
	for _, src := range sources {
		if src.Status != db.CodeSourcePending && src.Status != db.CodeSourceFailed {
			continue
		}
		if ctx.Err() != nil || s.engine.IsDeleting(t.ID) {
			return
		}
		s.fetchCodeSourceAndReport(ctx, t, src)
	}
}

// fetchCodeSourceAndReport claims one source of a task and puts its code in
// place (fetchClaimedAndReport). A source whose fetch is already running is
// left to it. It returns the source as it stands now.
func (s *Server) fetchCodeSourceAndReport(ctx context.Context, t *Task, src db.CodeSource) db.CodeSource {
	taskID, _ := strconv.ParseInt(t.ID, 10, 64)
	claimed, err := s.m.PG().ClaimCodeSourceFetch(ctx, taskID, src.ID)
	if err != nil {
		if !errors.Is(err, db.ErrCodeSourceAlreadyBusy) {
			s.reportCodeSourceFailure(t, src, err)
		}
		return src
	}
	return s.fetchClaimedAndReport(ctx, t, claimed)
}

// fetchClaimedAndReport runs the fetch of a source whose claim is held: the
// fetch, how it went in the task's activity, and the record of its revision
// or of its failure. It returns the source as it stands now.
func (s *Server) fetchClaimedAndReport(ctx context.Context, t *Task, claimed db.CodeSource) db.CodeSource {
	doing := fmt.Sprintf("fetching code source %s (%s)", claimed.Name, claimed.URL)
	if claimed.Kind == "upload" {
		doing = fmt.Sprintf("unpacking code source %s (the upload %s)", claimed.Name, claimed.URL)
	}
	s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "text", Summary: doing})
	updated, err := s.fetchClaimedCodeSource(ctx, t, claimed)
	if err != nil {
		s.reportCodeSourceFailure(t, claimed, err)
		return claimed
	}
	s.emitCodeSourceActivity(t, updated)
	return updated
}

// fetchRecordTimeout bounds the writing of how a fetch went.
const fetchRecordTimeout = 30 * time.Second

// fetchClaimedCodeSource runs the fetch of a claimed source and records how
// it went: a new revision when the checkout is in place, the reason when it
// is not. One fetch of a source runs at a time (the claim).
func (s *Server) fetchClaimedCodeSource(ctx context.Context, t *Task, claimed db.CodeSource) (db.CodeSource, error) {
	taskID, _ := strconv.ParseInt(t.ID, 10, 64)
	pg := s.m.PG()
	rev, errMsg, errCode := s.runCodeSourceFetch(ctx, taskID, claimed)
	// How it went is recorded even when the fetch was cut short (the task
	// paused or deleted, the runner restarted): with the fetch's own context
	// that write would fail too, and a source left fetching refuses its next
	// fetch until its claim is given up for stale, hours later.
	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchRecordTimeout)
	defer cancel()
	if err := pg.FinishCodeSourceFetch(record, claimed.ID, rev, errMsg, errCode); err != nil {
		return claimed, err
	}
	if rev != nil && claimed.Kind == "upload" {
		s.removeCodeSourceArchive(taskID, claimed)
	}
	return pg.CodeSource(record, taskID, claimed.ID)
}

// reportCodeSourceFailure tells the task's activity, and the log, that a
// source could not be put in place.
func (s *Server) reportCodeSourceFailure(t *Task, src db.CodeSource, err error) {
	log.Printf("[code-source] task %s: fetch of %s: %v", t.ID, src.Name, err)
	s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "result", IsError: true,
		Summary: fmt.Sprintf("code source %s could not be put in place: %v", src.Name, err)})
}

// runCodeSourceFetch runs the worker's helper for a claimed source: the
// fetch of a Git repository or the unpacking of an uploaded archive. On
// success it returns the revision to store; on failure the reason, with the
// code the UI turns into a hint (codesource.Classify).
func (s *Server) runCodeSourceFetch(ctx context.Context, taskID int64, src db.CodeSource) (rev *db.CodeSourceRevision, errMsg, errCode string) {
	if !agent.SandboxRequired() {
		return nil, "code sources are put in place in the task sandbox, which is off for this panel (ARTEX_SANDBOX=off)", "sandbox"
	}
	pg := s.m.PG()
	// The revision in place is what the new checkout is compared with.
	revs, err := pg.ListCodeSourceRevisions(ctx, taskID, src.ID)
	if err != nil {
		return nil, "cannot read the source's revisions: " + err.Error(), "fetch"
	}
	args := codesource.Args{Dest: codesource.CheckoutDir(src.Name)}
	if n := len(revs[src.ID]); n > 0 {
		args.PrevRev, args.PrevCommit = revs[src.ID][n-1].Revision, revs[src.ID][n-1].Commit
	}
	var argv []string
	var stdin []byte
	if src.Kind == "upload" {
		// The archive was uploaded into the task directory, where the worker
		// sees it, and is unpacked there. Nothing of it is secret.
		archive := codesource.UploadArchivePath(src.Name, src.URL)
		if archive == "" {
			return nil, "the uploaded archive is not a .zip, a .tar or a .tar.gz", "upload"
		}
		argv = args.ExtractArgv(archive)
	} else {
		cmd, err := s.gitFetchCommand(ctx, src, args)
		var fe *codesource.FetchError
		if errors.As(err, &fe) {
			return nil, fe.Message, fe.Code
		}
		if err != nil {
			return nil, "the fetch could not be prepared: " + err.Error(), "fetch"
		}
		argv, stdin = cmd.argv, cmd.stdin
		defer clear(stdin)
	}
	resp, err := agent.ExecInSandboxWithStdin(s.engine.withTaskSandbox(ctx, strconv.FormatInt(taskID, 10)), argv,
		int(codesource.DefaultFetchTimeout/time.Millisecond), stdin)
	if err != nil {
		return nil, "the fetch could not run: " + err.Error(), codesource.Classify(err.Error())
	}
	res, err := codesource.ParseResult(resp.Stdout, resp.ExitCode, resp.Stderr)
	if err != nil {
		var fe *codesource.FetchError
		if errors.As(err, &fe) {
			return nil, fe.Message, fe.Code
		}
		return nil, "the fetch did not report a result: " + err.Error(), codesource.Classify(err.Error() + "\n" + resp.Stderr)
	}
	if src.Auth == codesource.AuthSSH {
		s.recordSSHFetch(ctx, taskID, src, res)
	}
	return &db.CodeSourceRevision{
		Commit: res.Commit, Ref: res.Ref, CommitDate: res.CommitDate,
		FileCount: res.FileCount, SizeBytes: res.SizeBytes,
		PreviousCommit: args.PrevCommit, ChangedFiles: res.ChangedFiles, ChangedPaths: res.ChangedPaths,
		DurationMS: resp.DurationMS,
	}, "", ""
}

// fetchCommand is one run of the helper: what it is given, on its command
// line and on its standard input.
type fetchCommand struct {
	argv  []string
	stdin []byte
}

// gitFetchCommand is how a Git source is fetched: the helper's arguments,
// and what goes on its standard input, empty for a public repository. It
// fails as a FetchError whose code names the cause (args, credential,
// host_key); the message never carries any of the key.
func (s *Server) gitFetchCommand(ctx context.Context, src db.CodeSource, args codesource.Args) (fetchCommand, error) {
	u, err := src.Remote()
	if err != nil {
		return fetchCommand{}, &codesource.FetchError{Message: "the stored repository URL is not valid: " + err.Error(), Code: "args"}
	}
	pg := s.m.PG()
	sec := codesource.Secrets{}
	args.URL, args.Ref, args.Auth, args.FullHistory, args.SSHPort = src.URL, src.Ref, src.Auth, src.FullHistory, u.Port
	if src.Auth == codesource.AuthSSH {
		if src.CredentialID == nil {
			return fetchCommand{}, &codesource.FetchError{Message: "the source names no deploy key", Code: "credential"}
		}
		cred, err := pg.OpenGitCredential(ctx, *src.CredentialID, src.Host)
		if err != nil {
			return fetchCommand{}, &codesource.FetchError{Message: "cannot use the deploy key: " + err.Error(), Code: "credential"}
		}
		sec.PrivateKey, sec.Passphrase = cred.PrivateKey, cred.Passphrase
		args.SSHUser = cred.Username
		if sec.KnownHosts, err = pg.GitHostKey(ctx, u.Host, u.Port); err != nil {
			return fetchCommand{}, &codesource.FetchError{Message: "cannot read the pinned host key: " + err.Error(), Code: "host_key"}
		}
	}
	stdin := sec.Frame()
	if len(stdin) > sandbox.MaxStdinBytes {
		clear(stdin)
		return fetchCommand{}, &codesource.FetchError{Message: "the deploy key is larger than the sandbox accepts", Code: "credential"}
	}
	return fetchCommand{argv: args.Argv(), stdin: stdin}, nil
}

// recordSSHFetch notes that a fetch with a deploy key succeeded: on the first
// use of a Git host, it pins the key ssh accepted, so that from now on a
// different key is refused (the operator can replace it with the one the Git
// server's administrator published), and the key's last use is recorded.
func (s *Server) recordSSHFetch(ctx context.Context, taskID int64, src db.CodeSource, res codesource.Result) {
	if strings.TrimSpace(res.HostKey) == "" {
		return
	}
	pg := s.m.PG()
	u, err := src.Remote()
	if err != nil {
		return
	}
	// Nothing pinned for this host yet: what ssh accepted is what gets pinned.
	if keys, err := pg.GitHostKey(ctx, u.Host, u.Port); err == nil && keys == "" {
		if normalized, err := db.NormalizeKnownHosts(res.HostKey); err == nil {
			if err := pg.SetGitHostKey(ctx, u.Host, u.Port, normalized, "auto"); err != nil {
				log.Printf("[code-source] task %d: pin host key of %s: %v", taskID, u.Host, err)
			}
		}
	}
	if src.CredentialID != nil {
		if err := pg.TouchGitCredential(ctx, *src.CredentialID); err != nil {
			log.Printf("[code-source] task %d: record use of credential %d: %v", taskID, *src.CredentialID, err)
		}
	}
}

// seedRetestCodeSources puts a task's code into the workspace of a retest of
// one of its findings. The retest runs in a worker of its own, whose
// /workspace is its own directory, so it would not see the task's
// /workspace/sources/<name>: every source that is in place is copied there,
// and with it the revision a re-fetch kept beside it, for the comparison the
// retest makes. The copy is the retest's own: nothing it writes there reaches
// the task's checkout. A source that cannot be copied is left out and logged.
func (s *Server) seedRetestCodeSources(ctx context.Context, taskID string, retestDir string) {
	id, err := strconv.ParseInt(taskID, 10, 64)
	if err != nil || id <= 0 {
		return
	}
	sources, err := s.m.PG().ListCodeSources(ctx, id)
	if err != nil {
		log.Printf("[code-source] retest: read the code sources of task %d: %v", id, err)
		return
	}
	src := filepath.Join(s.m.dir, "tasks", taskID, codesource.SourcesDirName)
	dst := filepath.Join(retestDir, codesource.SourcesDirName)
	for _, source := range sources {
		rev := source.Latest()
		if source.Status != db.CodeSourceReady || rev == nil {
			continue
		}
		trees := []string{source.Name}
		if rev.Revision > 1 {
			trees = append(trees, codesource.PreviousDirName(source.Name, rev.Revision-1))
		}
		for _, tree := range trees {
			summary, err := codesource.CopyTree(ctx, filepath.Join(src, tree), filepath.Join(dst, tree))
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue // no earlier revision was kept beside this one
				}
				log.Printf("[code-source] retest: copy %s of task %d: %v", tree, id, err)
				_ = os.RemoveAll(filepath.Join(dst, tree))
				continue
			}
			log.Printf("[code-source] retest: copied %s of task %d (%d files, %s)", tree, id, summary.Files, humanSize(summary.Bytes))
		}
	}
}

// emitCodeSourceActivity tells the task's activity how a fetch went. A
// re-fetch that fails leaves an earlier checkout ready and the error beside
// it, so the error comes first.
func (s *Server) emitCodeSourceActivity(t *Task, src db.CodeSource) {
	rev := src.Latest()
	if src.Error != "" || src.Status != db.CodeSourceReady || rev == nil {
		meta, _ := json.Marshal(map[string]any{"code_source_id": src.ID, "code": src.ErrorCode})
		s.engine.emitActivity(t, db.Activity{
			Worker: "system", Kind: "result", IsError: true,
			Summary:  fmt.Sprintf("code source %s could not be put in place: %s", src.Name, src.Error),
			Metadata: meta,
		})
		return
	}
	summary := fmt.Sprintf("code source %s ready: %s, %d files (%s)", src.Name, codeSourceRevisionName(src, rev), rev.FileCount, humanSize(rev.SizeBytes))
	switch {
	case rev.Revision <= 1:
	case rev.ChangedFiles == 0 && src.Kind == "upload":
		summary = fmt.Sprintf("code source %s is the same code as before: nothing changed", src.Name)
	case rev.ChangedFiles == 0:
		summary = fmt.Sprintf("code source %s is already at %s: nothing to fetch", src.Name, shortCommit(rev.Commit))
	default:
		summary = fmt.Sprintf("code source %s updated: %s, %d file(s) changed; the previous checkout is kept as %s",
			src.Name, codeSourceRevisionName(src, rev), rev.ChangedFiles, codesource.PreviousDirName(src.Name, rev.Revision-1))
	}
	meta, _ := json.Marshal(map[string]any{
		"code_source_id": src.ID, "revision": rev.Revision, "commit": rev.Commit, "changed_files": rev.ChangedFiles,
	})
	s.engine.emitActivity(t, db.Activity{Worker: "system", Kind: "text", Summary: summary, Metadata: meta})
}

// codeSourceRevisionName says which revision a checkout is: a commit on a
// ref for a Git source, the uploaded archive for an upload.
func codeSourceRevisionName(src db.CodeSource, rev *db.CodeSourceRevision) string {
	if src.Kind == "upload" {
		return "the upload " + src.URL
	}
	return shortCommit(rev.Commit) + " on " + refName(rev.Ref)
}

func shortCommit(c string) string {
	if len(c) > 8 {
		return c[:8]
	}
	return c
}

func refName(ref string) string {
	if ref == "" {
		return "the default branch"
	}
	return ref
}

// humanSize is a byte count as an operator reads it: 9.4 MiB, not 9.4 GiB.
func humanSize(n int64) string {
	const unit = 1024
	v, exp := float64(n), 0
	for v >= unit && exp < len("KMGTPE") {
		v, exp = v/unit, exp+1
	}
	if exp == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %ciB", v, "KMGTPE"[exp-1])
}
