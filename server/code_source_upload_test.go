package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/sandbox"
)

// finishTask makes a fixture task finished: an upload then neither pauses
// nor resumes it, which keeps these tests to the code sources.
func finishTask(t *testing.T, pg *db.DB, task *Task) {
	t.Helper()
	task.updateLifecycle(func(st *taskLifecycleState) { st.Status = "done" })
	if _, err := pg.Exec(`UPDATE tasks SET status='done' WHERE id=$1`, idOf(task.ID)); err != nil {
		t.Fatal(err)
	}
}

// testZip is a small archive of the files named.
func testZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// uploadCodeSource posts archive to the upload endpoint as the multipart
// file fileName, with the checkout name when one is given.
func uploadCodeSource(t *testing.T, s *Server, url, fileName, name string, archive []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if name != "" {
		if err := form.WriteField("name", name); err != nil {
			t.Fatal(err)
		}
	}
	part, err := form.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(archive); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, url, &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	return rec
}

// waitCodeSource waits until the source of a task meets done and returns it.
func waitCodeSource(t *testing.T, pg *db.DB, taskID, sourceID int64, done func(db.CodeSource) bool) db.CodeSource {
	t.Helper()
	waitUntil(t, "the code source", func() bool {
		got, _ := pg.CodeSource(context.Background(), taskID, sourceID)
		return done(got)
	})
	got, err := pg.CodeSource(context.Background(), taskID, sourceID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// placed says a source is in place or has failed for good: no fetch of it is
// running or waiting.
func placed(src db.CodeSource) bool {
	return src.Status == db.CodeSourceReady || src.Status == db.CodeSourceFailed
}

// TestCodeSourceUploadIsUnpacked: an archive becomes a code source of the
// task, is unpacked in the sandbox by the helper's "extract", and is removed
// once its revision is recorded. The fixed code uploaded under the same name
// is the next revision of that source. An upload has no upstream, so the
// fetch endpoint refuses it.
func TestCodeSourceUploadIsUnpacked(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source upload", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	finishTask(t, pg, task)
	taskID := idOf(task.ID)
	archive := testZip(t, map[string]string{"README.md": "hello\n", "src/app.py": "print(1)\n"})

	// The unpack waits until the test has seen the archive in the task directory.
	release := make(chan struct{})
	var first sync.Once
	rec := installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		first.Do(func() { <-release })
		return fetchOK(codesource.Result{Upload: "shop.zip", FileCount: 2, SizeBytes: 13, ChangedFiles: -1})
	})
	uploadURL := "/api/tasks/" + task.ID + "/code-sources/upload"
	resp := uploadCodeSource(t, s, uploadURL, "shop.zip", "", archive)
	if resp.Code != http.StatusAccepted || !strings.Contains(resp.Body.String(), `"name":"shop"`) || !strings.Contains(resp.Body.String(), `"status":"fetching"`) {
		t.Fatalf("upload: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var accepted struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &accepted); err != nil || accepted.ID == 0 {
		t.Fatalf("upload answered %s (%v)", resp.Body.String(), err)
	}
	// Stored where the worker sees /workspace/uploads/code-sources/shop.zip.
	staged := filepath.Join(s.m.dir, codeSourceArchiveRel(taskID, "shop", ".zip"))
	if got, err := os.ReadFile(staged); err != nil || !bytes.Equal(got, archive) {
		t.Fatalf("the staged archive = %d bytes, %v", len(got), err)
	}
	close(release)
	src := waitCodeSource(t, pg, taskID, accepted.ID, placed)
	if src.Kind != "upload" || src.URL != "shop.zip" || src.Host != "" || src.Auth != "none" || src.Error != "" ||
		len(src.Revisions) != 1 || src.Latest().Commit != "" || src.Latest().FileCount != 2 || src.Latest().ChangedFiles != -1 {
		t.Fatalf("the upload after its unpack = %+v", src)
	}
	execs := rec.snapshot()
	if len(execs) != 1 {
		t.Fatalf("the worker ran %d command(s)", len(execs))
	}
	if want := codesource.FetchBin + " extract --archive /workspace/uploads/code-sources/shop.zip --dest /workspace/sources/shop --prev-rev 0 --prev-commit "; strings.Join(execs[0].Argv, " ") != want ||
		len(execs[0].Stdin) != 0 || len(execs[0].Env) != 0 {
		t.Errorf("exec = %+v", execs[0])
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Errorf("the archive is still stored after its revision was recorded: %v", err)
	}
	acts := taskActivitySummaries(t, task)
	if !summariesContain(acts, "unpacking code source shop (the upload shop.zip)") || !summariesContain(acts, "code source shop ready: the upload shop.zip, 2 files") {
		t.Errorf("the activity does not report the unpack: %v", acts)
	}

	// No upstream to fetch again.
	fetchURL := "/api/tasks/" + task.ID + "/code-sources/" + strconv.FormatInt(src.ID, 10) + "/fetch"
	if resp := request("POST", fetchURL, ""); resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "no upstream") {
		t.Errorf("fetching an upload: HTTP %d, want 409: %s", resp.Code, resp.Body.String())
	}

	// The fixed code, uploaded under the same name: revision 2 of the same
	// source, with the changed files and the earlier checkout kept beside it.
	rec = installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Upload: "fix.tgz", FileCount: 2, SizeBytes: 14, ChangedFiles: 1, ChangedPaths: []string{"src/app.py"}, PrevPath: "shop.rev1"})
	})
	resp = uploadCodeSource(t, s, uploadURL, "fix.tgz", "shop", []byte("a tarball"))
	if resp.Code != http.StatusAccepted || !strings.Contains(resp.Body.String(), `"id":`+strconv.FormatInt(src.ID, 10)) {
		t.Fatalf("upload again: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	fixed := waitCodeSource(t, pg, taskID, src.ID, func(got db.CodeSource) bool { return len(got.Revisions) == 2 })
	if fixed.URL != "fix.tgz" || len(fixed.Revisions) != 2 || fixed.Latest().Revision != 2 || fixed.Latest().Commit != "" ||
		fixed.Latest().PreviousCommit != "" || fixed.Latest().ChangedFiles != 1 || strings.Join(fixed.Latest().ChangedPaths, ",") != "src/app.py" || fixed.Error != "" {
		t.Fatalf("the upload after the fixed code = %+v", fixed)
	}
	execs = rec.snapshot()
	if len(execs) != 1 || flagValue(execs[0].Argv, "--archive") != "/workspace/uploads/code-sources/shop.tgz" || flagValue(execs[0].Argv, "--prev-rev") != "1" || flagValue(execs[0].Argv, "--prev-commit") != "" {
		t.Errorf("the unpack of the fixed code = %+v", execs)
	}
	if _, err := os.Stat(filepath.Join(s.m.dir, codeSourceArchiveRel(taskID, "shop", ".tgz"))); !os.IsNotExist(err) {
		t.Errorf("the fixed archive is still stored: %v", err)
	}
	if acts = taskActivitySummaries(t, task); !summariesContain(acts, "code source shop updated: the upload fix.tgz, 1 file(s) changed; the previous checkout is kept as shop.rev1") {
		t.Errorf("the activity does not report the new revision: %v", acts)
	}

	// The list names it an upload with both revisions.
	resp = request("GET", "/api/tasks/"+task.ID+"/code-sources", "")
	var list []codeSourceDTO
	if err := json.Unmarshal(resp.Body.Bytes(), &list); err != nil || resp.Code != http.StatusOK {
		t.Fatalf("list: HTTP %d: %s (%v)", resp.Code, resp.Body.String(), err)
	}
	if len(list) != 1 || list[0].Kind != "upload" || list[0].URL != "fix.tgz" || len(list[0].Revisions) != 2 || list[0].Revision == nil || list[0].Revision.Revision != 2 {
		t.Fatalf("listed = %+v", list)
	}
}

// TestCodeSourceUploadRefused: what cannot become a code source is refused
// before anything is stored: not an archive, a name that is not a directory
// name, the name of a Git source, or an upload whose unpack is running.
func TestCodeSourceUploadRefused(t *testing.T) {
	s, stub, _ := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source upload refused", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	finishTask(t, pg, task)
	if _, err := pg.InsertCodeSources(t.Context(), idOf(task.ID), []db.CodeSourceSpec{
		codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/shop.git", Name: "shop"}),
	}); err != nil {
		t.Fatal(err)
	}
	archive := testZip(t, map[string]string{"a.txt": "a\n"})
	uploadURL := "/api/tasks/" + task.ID + "/code-sources/upload"
	for name, tc := range map[string]struct {
		url, file, field string
		code             int
	}{
		"unknown task":   {"/api/tasks/999999999/code-sources/upload", "web.zip", "", http.StatusNotFound},
		"not an archive": {uploadURL, "web.7z", "", http.StatusBadRequest},
		"no name":        {uploadURL, "我的代码.zip", "", http.StatusBadRequest},
		"option as name": {uploadURL, "web.zip", "-x", http.StatusBadRequest},
		"a git source":   {uploadURL, "shop.zip", "", http.StatusConflict},
	} {
		if resp := uploadCodeSource(t, s, tc.url, tc.file, tc.field, archive); resp.Code != tc.code {
			t.Errorf("%s: HTTP %d, want %d: %s", name, resp.Code, tc.code, resp.Body.String())
		}
	}
	if _, err := os.Stat(filepath.Join(s.m.dir, "tasks", task.ID, "uploads")); !os.IsNotExist(err) {
		t.Errorf("a refused upload left something in the task directory: %v", err)
	}
	if list, _ := pg.ListCodeSources(t.Context(), idOf(task.ID)); len(list) != 1 {
		t.Errorf("a refused upload was stored: %+v", list)
	}

	// Accepted with a name of its own, then refused while it is unpacked.
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Upload: "web.zip", FileCount: 1, SizeBytes: 2, ChangedFiles: -1})
	})
	resp := uploadCodeSource(t, s, uploadURL, "web.zip", "", archive)
	if resp.Code != http.StatusAccepted {
		t.Fatalf("upload: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	list, _ := pg.ListCodeSources(t.Context(), idOf(task.ID))
	src := waitCodeSource(t, pg, idOf(task.ID), list[1].ID, placed)
	if src.Name != "web" || src.Kind != "upload" || src.Status != db.CodeSourceReady {
		t.Fatalf("the accepted upload = %+v", src)
	}
	if _, err := pg.Exec(`UPDATE task_code_sources SET status='fetching', updated_at=now() WHERE id=$1`, src.ID); err != nil {
		t.Fatal(err)
	}
	if resp := uploadCodeSource(t, s, uploadURL, "web.zip", "", archive); resp.Code != http.StatusConflict {
		t.Errorf("an upload while one is unpacked: HTTP %d, want 409: %s", resp.Code, resp.Body.String())
	}
}

// TestCodeSourceUploadOneAtATime: an upload claims its unpack before its
// archive is stored. While an unpack runs, a second upload under the same
// name is refused and leaves the archive being unpacked where it is. An
// archive that cannot be stored fails its source at once, so its claim does
// not stay behind to refuse every later upload.
func TestCodeSourceUploadOneAtATime(t *testing.T) {
	s, stub, _ := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := t.Context()
	task, err := s.m.CreateTask("code source upload one at a time", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	finishTask(t, pg, task)
	taskID := idOf(task.ID)
	archive := testZip(t, map[string]string{"README.md": "v1\n"})
	fixed := testZip(t, map[string]string{"README.md": "v2\n"})
	uploadURL := "/api/tasks/" + task.ID + "/code-sources/upload"

	// The unpack of the first archive waits until the test lets it go.
	release := make(chan struct{})
	var first sync.Once
	rec := installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		first.Do(func() { <-release })
		return fetchOK(codesource.Result{Upload: "shop.zip", FileCount: 1, ChangedFiles: -1})
	})
	resp := uploadCodeSource(t, s, uploadURL, "shop.zip", "", archive)
	if resp.Code != http.StatusAccepted {
		t.Fatalf("upload: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var accepted struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &accepted); err != nil || accepted.ID == 0 {
		t.Fatalf("upload answered %s (%v)", resp.Body.String(), err)
	}
	staged := filepath.Join(s.m.dir, codeSourceArchiveRel(taskID, "shop", ".zip"))

	// The fixed code while the first archive is being unpacked: refused,
	// and the archive being unpacked is not replaced under the helper.
	resp = uploadCodeSource(t, s, uploadURL, "fix.zip", "shop", fixed)
	if resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "already running") {
		t.Errorf("an upload while one is unpacked: HTTP %d, want 409: %s", resp.Code, resp.Body.String())
	}
	if got, err := os.ReadFile(staged); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("the refused upload replaced the archive being unpacked: %d bytes, %v", len(got), err)
	}
	close(release)
	src := waitCodeSource(t, pg, taskID, accepted.ID, placed)
	if src.Status != db.CodeSourceReady || src.URL != "shop.zip" || len(src.Revisions) != 1 {
		t.Fatalf("the upload after its unpack = %+v", src)
	}
	if n := len(rec.snapshot()); n != 1 {
		t.Errorf("the worker unpacked %d archive(s)", n)
	}

	// An archive that cannot be stored: a directory stands where the file
	// goes. The source fails with the reason instead of staying fetching.
	blocked := filepath.Join(s.m.dir, codeSourceArchiveRel(taskID, "api", ".zip"))
	if err := os.MkdirAll(filepath.Join(blocked, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	resp = uploadCodeSource(t, s, uploadURL, "api.zip", "", archive)
	if resp.Code != http.StatusInternalServerError || !strings.Contains(resp.Body.String(), "could not be stored") {
		t.Fatalf("an archive that cannot be stored: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	list, err := pg.ListCodeSources(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	var failed *db.CodeSource
	for i := range list {
		if list[i].Name == "api" {
			failed = &list[i]
		}
	}
	if failed == nil || failed.Status != db.CodeSourceFailed || failed.ErrorCode != "upload" || !strings.Contains(failed.Error, "could not be stored") {
		t.Fatalf("the upload that could not be stored = %+v", failed)
	}
	if acts := taskActivitySummaries(t, task); !summariesContain(acts, "code source api could not be put in place: the archive could not be stored") {
		t.Errorf("the activity does not report it: %v", acts)
	}

	// Once the way is free, the upload goes through.
	if err := os.RemoveAll(blocked); err != nil {
		t.Fatal(err)
	}
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Upload: "api.zip", FileCount: 1, ChangedFiles: -1})
	})
	resp = uploadCodeSource(t, s, uploadURL, "api.zip", "", archive)
	if resp.Code != http.StatusAccepted {
		t.Fatalf("upload again: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	if src = waitCodeSource(t, pg, taskID, failed.ID, placed); src.Status != db.CodeSourceReady || len(src.Revisions) != 1 || src.Error != "" {
		t.Errorf("the upload once the way was free = %+v", src)
	}
}

// TestCodeSourceUploadFailureKeepsTheArchive: an archive that cannot be
// unpacked fails its source with the reason and stays in the task directory,
// so the unpack can be tried again once the cause is fixed; the retry is the
// fetch endpoint's, since the source has no checkout yet.
func TestCodeSourceUploadFailureKeepsTheArchive(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	task, err := s.m.CreateTask("code source upload failure", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	finishTask(t, pg, task)
	taskID := idOf(task.ID)
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return sandbox.ExecResponse{ExitCode: 1, Stdout: codesource.Result{Error: "cannot unpack the archive: zip: not a valid zip file", Code: "upload"}.ResultLine() + "\n"}
	})
	resp := uploadCodeSource(t, s, "/api/tasks/"+task.ID+"/code-sources/upload", "shop.zip", "", []byte("not a zip"))
	if resp.Code != http.StatusAccepted {
		t.Fatalf("upload: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var accepted struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	src := waitCodeSource(t, pg, taskID, accepted.ID, placed)
	if src.Status != db.CodeSourceFailed || src.ErrorCode != "upload" || !strings.Contains(src.Error, "not a valid zip file") || src.Latest() != nil {
		t.Fatalf("the failed upload = %+v", src)
	}
	staged := filepath.Join(s.m.dir, codeSourceArchiveRel(taskID, "shop", ".zip"))
	if _, err := os.Stat(staged); err != nil {
		t.Fatalf("the archive of a failed unpack is gone: %v", err)
	}
	if acts := taskActivitySummaries(t, task); !summariesContain(acts, "code source shop could not be put in place: cannot unpack the archive") {
		t.Errorf("the activity does not report the failure: %v", acts)
	}

	// No checkout yet, so the fetch endpoint unpacks it again.
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Upload: "shop.zip", FileCount: 1, SizeBytes: 11, ChangedFiles: -1})
	})
	fetchURL := "/api/tasks/" + task.ID + "/code-sources/" + strconv.FormatInt(src.ID, 10) + "/fetch"
	if resp := request("POST", fetchURL, ""); resp.Code != http.StatusAccepted {
		t.Fatalf("retry: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	if src = waitCodeSource(t, pg, taskID, src.ID, func(got db.CodeSource) bool { return len(got.Revisions) == 1 }); src.Status != db.CodeSourceReady || src.Error != "" {
		t.Fatalf("after the retry = %+v", src)
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Errorf("the archive outlived the revision it became: %v", err)
	}
}

// TestRetestFetchesOnlyWhatHasAnUpstream: a retest that fetches the code
// again skips an upload that is in place (nothing to fetch) and still
// fetches a Git source, and an upload whose archive is not unpacked yet.
func TestRetestFetchesOnlyWhatHasAnUpstream(t *testing.T) {
	s, _, _ := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := t.Context()
	task, err := s.m.CreateTask("code source retest uploads", "audit the code", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(idOf(task.ID)) })
	taskID := idOf(task.ID)
	if _, err := pg.InsertCodeSources(ctx, taskID, []db.CodeSourceSpec{codeSpec(t, db.CodeSourceInput{URL: "https://github.com/org/shop.git", Name: "shop"})}); err != nil {
		t.Fatal(err)
	}
	placed, err := pg.AttachUploadCodeSource(ctx, taskID, "web", "web.zip")
	if err != nil {
		t.Fatal(err)
	}
	if claimed, err := pg.ClaimCodeSourceFetch(ctx, taskID, placed.ID); err != nil {
		t.Fatal(err)
	} else if err := pg.FinishCodeSourceFetch(ctx, claimed.ID, &db.CodeSourceRevision{FileCount: 1, ChangedFiles: -1}, "", ""); err != nil {
		t.Fatal(err)
	}
	waiting, err := pg.AttachUploadCodeSource(ctx, taskID, "api", "api.tar.gz")
	if err != nil {
		t.Fatal(err)
	}

	finding := &db.DBFinding{TaskID: &taskID}
	_, sources := s.retestCodeSourceTask(finding)
	if len(sources) != 2 || sources[0].Kind != "git" || sources[1].ID != waiting.ID {
		t.Fatalf("a retest fetches %+v, want the git source and the upload not yet unpacked", sources)
	}
}

// createTaskWithArchives posts a task creation as multipart: payload (JSON)
// in its "payload" part, empty for none, and each archive as a file.
func createTaskWithArchives(t *testing.T, s *Server, payload string, files map[string][]byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if payload != "" {
		if err := form.WriteField("payload", payload); err != nil {
			t.Fatal(err)
		}
	}
	for name, archive := range files {
		part, err := form.CreateFormFile("code_source", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(archive); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/tasks", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	return rec
}

// TestTaskCreatedWithUploads: archives uploaded with the task are its code
// sources, stored in its directory for the launch to unpack beside the
// repositories it fetches. One that cannot be a source fails the whole
// request before a task exists.
func TestTaskCreatedWithUploads(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	const goal = "Audit the code source of the application at https://app.example.com for injection flaws and record one verified finding as evidence."
	creation := func(sources string) string {
		return `{"description":"code source upload","goal":"` + goal + `","sources":` + sources + `}`
	}
	archive := testZip(t, map[string]string{"README.md": "hello\n", "src/app.py": "print(1)\n"})
	for name, tc := range map[string]struct {
		payload string
		files   map[string][]byte
	}{
		"not an archive":   {creation(`[{"upload":"web.7z"}]`), map[string][]byte{"web.7z": archive}},
		"not in request":   {creation(`[{"upload":"web.zip"}]`), map[string][]byte{"other.zip": archive}},
		"unusable name":    {creation(`[{"upload":"我的代码.zip"}]`), map[string][]byte{"我的代码.zip": archive}},
		"same name twice":  {creation(`[{"upload":"Shop.ZIP"},{"upload":"web.zip","name":"shop"}]`), map[string][]byte{"Shop.ZIP": archive, "web.zip": archive}},
		"a git source too": {creation(`[{"upload":"shop.zip"},{"url":"https://github.com/org/shop.git"}]`), map[string][]byte{"shop.zip": archive}},
		"no payload":       {``, map[string][]byte{"web.zip": archive}},
		"malformed":        {`{"goal":`, map[string][]byte{"web.zip": archive}},
	} {
		if resp := createTaskWithArchives(t, s, tc.payload, tc.files); resp.Code != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, want 400: %s", name, resp.Code, resp.Body.String())
		}
	}
	var created int
	if err := pg.QueryRow(`SELECT count(*) FROM tasks WHERE description = 'code source upload'`).Scan(&created); err != nil || created != 0 {
		t.Fatalf("%d task(s) of refused requests were created (%v)", created, err)
	}

	// The launch tries to unpack at once and fails here: the archive stays.
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return sandbox.ExecResponse{ExitCode: 1, Stderr: "fatal: not now"}
	})
	resp := createTaskWithArchives(t, s, creation(`[{"upload":"Shop.ZIP"},{"url":"https://github.com/org/api.git","name":"api"}]`), map[string][]byte{"Shop.ZIP": archive})
	if resp.Code != http.StatusCreated {
		t.Fatalf("create with an upload: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var task struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if created, ok := s.m.Task(task.ID); ok {
			s.engine.BeginDelete(created.ID)
		}
		_ = pg.DeleteTask(idOf(task.ID))
	})
	resp = request("GET", "/api/tasks/"+task.ID+"/code-sources", "")
	var list []codeSourceDTO
	if err := json.Unmarshal(resp.Body.Bytes(), &list); err != nil || resp.Code != http.StatusOK || len(list) != 2 {
		t.Fatalf("list: HTTP %d: %s (%v)", resp.Code, resp.Body.String(), err)
	}
	var shop, api *codeSourceDTO
	for i, src := range list {
		switch src.Name {
		case "Shop":
			shop = &list[i]
		case "api":
			api = &list[i]
		}
	}
	// The repositories were declared first, the archive after them.
	if list[0].Name != "api" || shop == nil || api == nil {
		t.Fatalf("listed = %+v", list)
	}
	if shop.Kind != "upload" || shop.URL != "Shop.ZIP" || shop.Auth != "none" || shop.Host != "" {
		t.Errorf("the upload source = %+v", shop)
	}
	if api.Kind != "git" || api.Host != "github.com" {
		t.Errorf("the git source = %+v", api)
	}
	staged := filepath.Join(s.m.dir, codeSourceArchiveRel(idOf(task.ID), "Shop", ".zip"))
	if got, err := os.ReadFile(staged); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("the archive of the new task = %d bytes, %v", len(got), err)
	}
}

// TestTaskWithCodeSourceNeedsNoTargetInItsGoal: a task that declares code
// sources audits those checkouts, so its goal is not refused for naming no
// URL or path; without a source the same goal still is, and a goal too short
// to say what to do is refused either way.
func TestTaskWithCodeSourceNeedsNoTargetInItsGoal(t *testing.T) {
	s, stub, request := newCodeSourceServer(t)
	pg := s.m.PG()
	const bare = "Do a thorough security review of the project and report anything interesting that comes up during the exploration phase of this audit, with file and line references."
	creation := func(sources string) string {
		return `{"description":"code source goal gate","goal":"` + bare + `","sources":` + sources + `}`
	}
	installFetchScript(stub, func(sandbox.ExecRequest, int) sandbox.ExecResponse {
		return fetchOK(codesource.Result{Commit: commit1, FileCount: 1, ChangedFiles: -1, Ref: "main"})
	})
	resp := request("POST", "/api/tasks", creation(`[]`))
	if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "names no target") {
		t.Errorf("without a code source: HTTP %d, want 400 for a goal that names no target: %s", resp.Code, resp.Body.String())
	}
	resp = request("POST", "/api/tasks", creation(`[{"url":"https://github.com/org/repo.git"}]`))
	if resp.Code != http.StatusCreated {
		t.Fatalf("with a code source: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var task struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &task); err != nil || task.ID == "" {
		t.Fatalf("created = %s (%v)", resp.Body.String(), err)
	}
	t.Cleanup(func() {
		if created, ok := s.m.Task(task.ID); ok {
			s.engine.BeginDelete(created.ID)
		}
		_ = pg.DeleteTask(idOf(task.ID))
	})
	resp = request("POST", "/api/tasks", `{"description":"code source goal gate","goal":"audit it","sources":[{"url":"https://github.com/org/repo.git"}]}`)
	if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "too short") {
		t.Errorf("a goal that says nothing: HTTP %d, want 400: %s", resp.Code, resp.Body.String())
	}
}
