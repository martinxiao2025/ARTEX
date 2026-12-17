package db

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestCodeSourceInputNormalize(t *testing.T) {
	spec, err := CodeSourceInput{URL: "  https://github.com/Org/RepoName.git "}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	want := CodeSourceSpec{Name: "RepoName", URL: "https://github.com/Org/RepoName", Host: "github.com", Auth: "none"}
	if spec != want {
		t.Errorf("Normalize = %+v, want %+v", spec, want)
	}

	spec, err = CodeSourceInput{URL: "git@gitlab.corp.example:group/shop-front.git", Ref: "release/1.2", CredentialID: 7, FullHistory: true, Name: "shop"}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if spec.Name != "shop" || spec.Auth != "ssh" || spec.Ref != "release/1.2" || spec.CredentialID != 7 || !spec.FullHistory || spec.Host != "gitlab.corp.example" || spec.URL != "git@gitlab.corp.example:group/shop-front" {
		t.Errorf("Normalize = %+v", spec)
	}

	bad := map[string]func(in *CodeSourceInput){
		"no url":                func(in *CodeSourceInput) { in.URL = "" },
		"local path":            func(in *CodeSourceInput) { in.URL = "/srv/git/repo.git" },
		"bad ref":               func(in *CodeSourceInput) { in.Ref = "-x" },
		"commit as ref":         func(in *CodeSourceInput) { in.Ref = "0123456789abcdef0123456789abcdef01234567" },
		"reserved name":         func(in *CodeSourceInput) { in.Name = ".git" },
		"name with a separator": func(in *CodeSourceInput) { in.Name = "a/b" },
		"credential on https":   func(in *CodeSourceInput) { in.URL = "https://github.com/a/b.git"; in.CredentialID = 3 },
		"negative credential":   func(in *CodeSourceInput) { in.CredentialID = -1 },
	}
	for name, mutate := range bad {
		in := CodeSourceInput{URL: "git@gitlab.corp.example:a/b.git"}
		mutate(&in)
		if _, err := in.Normalize(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestCodeSourceStore is PostgreSQL-backed and skips itself without a
// database.
func TestCodeSourceStore(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	t.Setenv(secretKeyEnv, base64.StdEncoding.EncodeToString(testSecretKey))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cred, err := d.CreateGitCredential(ctx, GitCredentialInput{Name: "code source store", Host: "gitlab.corp.example", PrivateKey: testGitKey(t, "")})
	if err != nil {
		t.Fatal(err)
	}
	otherCred, err := d.CreateGitCredential(ctx, GitCredentialInput{Name: "code source store (other host)", Host: "github.com", PrivateKey: testGitKey(t, "")})
	if err != nil {
		t.Fatal(err)
	}
	task, err := d.CreateTask("code source store", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		d.DeleteTask(task.ID)
		d.DeleteGitCredential(ctx, cred.ID)
		d.DeleteGitCredential(ctx, otherCred.ID)
	})

	sshSpec, _ := CodeSourceInput{URL: "git@gitlab.corp.example:group/shop.git", CredentialID: cred.ID}.Normalize()
	httpsSpec, _ := CodeSourceInput{URL: "https://github.com/org/shop.git", Name: "shop-web"}.Normalize()
	wrongHost, _ := CodeSourceInput{URL: "git@gitlab.corp.example:group/other.git", CredentialID: otherCred.ID}.Normalize()
	dup, _ := CodeSourceInput{URL: "git@gitlab.example.com:team/shop.git"}.Normalize()

	if _, err := d.InsertCodeSources(ctx, task.ID, []CodeSourceSpec{sshSpec, wrongHost}); !errors.Is(err, ErrTaskCredentialHost) {
		t.Errorf("a credential for another host: err = %v, want ErrTaskCredentialHost", err)
	}
	if _, err := d.InsertCodeSources(ctx, task.ID, []CodeSourceSpec{sshSpec, dup}); !errors.Is(err, ErrCodeSourceNameTaken) {
		t.Errorf("two sources with one directory: err = %v, want ErrCodeSourceNameTaken", err)
	}
	if list, _ := d.ListCodeSources(ctx, task.ID); len(list) != 0 {
		t.Fatalf("a refused declaration wrote rows: %+v", list)
	}
	tooMany := make([]CodeSourceSpec, MaxCodeSources+1)
	if _, err := d.InsertCodeSources(ctx, task.ID, tooMany); err == nil {
		t.Error("more than the limit was accepted")
	}

	inserted, err := d.InsertCodeSources(ctx, task.ID, []CodeSourceSpec{sshSpec, httpsSpec})
	if err != nil {
		t.Fatal(err)
	}
	if len(inserted) != 2 || inserted[0].Status != CodeSourcePending || inserted[0].Kind != "git" || *inserted[0].CredentialID != cred.ID || inserted[1].CredentialID != nil {
		t.Fatalf("inserted = %+v", inserted)
	}

	// The egress grant is the hosts of the git sources, an address as a CIDR.
	if _, err := d.InsertCodeSources(ctx, task.ID, []CodeSourceSpec{mustSpec(t, CodeSourceInput{URL: "git@10.1.2.3:org/repo.git"})}); err != nil {
		t.Fatal(err)
	}
	domains, cidrs, err := d.CodeSourceEgress(ctx, task.ID)
	if err != nil || strings.Join(domains, ",") != "github.com,gitlab.corp.example" || strings.Join(cidrs, ",") != "10.1.2.3/32" {
		t.Fatalf("CodeSourceEgress = %v, %v, %v", domains, cidrs, err)
	}

	src := inserted[0]
	// One fetch at a time.
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, src.ID); !errors.Is(err, ErrCodeSourceAlreadyBusy) {
		t.Errorf("a second claim: err = %v, want ErrCodeSourceAlreadyBusy", err)
	}
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID+999999, src.ID); !errors.Is(err, ErrCodeSourceNotFound) {
		t.Errorf("a claim for another task: err = %v, want ErrCodeSourceNotFound", err)
	}
	// A first fetch that fails leaves nothing to audit.
	if err := d.FinishCodeSourceFetch(ctx, src.ID, nil, "Permission denied (publickey)", "auth"); err != nil {
		t.Fatal(err)
	}
	got, _ := d.CodeSource(ctx, task.ID, src.ID)
	if got.Status != CodeSourceFailed || got.ErrorCode != "auth" || got.Error == "" || got.Latest() != nil {
		t.Fatalf("after a failed first fetch: %+v", got)
	}
	// A later one that succeeds stores revision 1.
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	rev := &CodeSourceRevision{Commit: "0123456789abcdef0123456789abcdef01234567", Ref: "main", FileCount: 3, SizeBytes: 30, ChangedFiles: -1, DurationMS: 12}
	if err := d.FinishCodeSourceFetch(ctx, src.ID, rev, "", ""); err != nil {
		t.Fatal(err)
	}
	if rev.ID == 0 || rev.Revision != 1 {
		t.Errorf("stored revision = %+v", rev)
	}
	got, _ = d.CodeSource(ctx, task.ID, src.ID)
	if got.Status != CodeSourceReady || got.Error != "" || len(got.Revisions) != 1 || got.Latest().Commit != rev.Commit {
		t.Fatalf("after a successful fetch: %+v", got)
	}
	// A failed re-fetch keeps the checkout and records why.
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishCodeSourceFetch(ctx, src.ID, nil, "egress denied", "egress"); err != nil {
		t.Fatal(err)
	}
	got, _ = d.CodeSource(ctx, task.ID, src.ID)
	if got.Status != CodeSourceReady || got.ErrorCode != "egress" || len(got.Revisions) != 1 {
		t.Fatalf("after a failed re-fetch: %+v", got)
	}
	// A re-fetch that moves the tip stores revision 2 with what changed.
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, src.ID); err != nil {
		t.Fatal(err)
	}
	rev2 := &CodeSourceRevision{Commit: "89abcdef0123456789abcdef0123456789abcdef", PreviousCommit: rev.Commit, ChangedFiles: 2, ChangedPaths: []string{"a.txt", "b/c.txt"}}
	if err := d.FinishCodeSourceFetch(ctx, src.ID, rev2, "", ""); err != nil {
		t.Fatal(err)
	}
	got, _ = d.CodeSource(ctx, task.ID, src.ID)
	if rev2.Revision != 2 || len(got.Revisions) != 2 || strings.Join(got.Latest().ChangedPaths, ",") != "a.txt,b/c.txt" || got.Latest().PreviousCommit != rev.Commit {
		t.Fatalf("after a re-fetch: %+v, revision %+v", got, rev2)
	}
	revs, err := d.ListCodeSourceRevisions(ctx, task.ID, 0)
	if err != nil || len(revs[src.ID]) != 2 {
		t.Fatalf("ListCodeSourceRevisions = %v, %v", revs, err)
	}

	// A key a source uses is not deleted under it.
	if n, _ := d.GitCredentialUseCount(ctx, cred.ID); n != 1 {
		t.Errorf("use count = %d, want 1", n)
	}
	if err := d.DeleteGitCredential(ctx, cred.ID); !errors.Is(err, ErrGitCredentialInUse) {
		t.Errorf("deleting a key in use: err = %v, want ErrGitCredentialInUse", err)
	}
	if _, err := d.UpdateGitCredential(ctx, cred.ID, GitCredentialPatch{Host: ptrString("gitlab.example.org")}); !errors.Is(err, ErrGitCredentialInUse) {
		t.Errorf("changing the host of a key in use: err = %v, want ErrGitCredentialInUse", err)
	}

	// Deleting the task removes its sources and revisions with it.
	if err := d.DeleteTask(task.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := d.ListCodeSources(ctx, task.ID); len(list) != 0 {
		t.Errorf("sources survived their task: %+v", list)
	}
	var left int64
	d.QueryRow(`SELECT count(*) FROM task_code_source_revisions WHERE task_id=$1`, task.ID).Scan(&left)
	if left != 0 {
		t.Errorf("%d revisions survived their task", left)
	}
	if err := d.DeleteGitCredential(ctx, cred.ID); err != nil {
		t.Errorf("after the task is gone the key is no longer in use: %v", err)
	}
}

func mustSpec(t *testing.T, in CodeSourceInput) CodeSourceSpec {
	t.Helper()
	spec, err := in.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

// TestAttachUploadCodeSource: an uploaded archive is a source of its own
// kind, and a later upload under the same name is the same source with the
// new archive, so what it unpacks to is that source's next revision. A Git
// source's name is never taken, and an upload grants no egress.
func TestAttachUploadCodeSource(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	t.Setenv(secretKeyEnv, base64.StdEncoding.EncodeToString(testSecretKey))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	task, err := d.CreateTask("upload code source", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteTask(task.ID) })
	if _, err := d.InsertCodeSources(ctx, task.ID, []CodeSourceSpec{mustSpec(t, CodeSourceInput{URL: "https://github.com/org/shop.git", Name: "web"})}); err != nil {
		t.Fatal(err)
	}

	first, err := d.AttachUploadCodeSource(ctx, task.ID, "shop", "Shop.ZIP")
	if err != nil || first.Kind != "upload" || first.Status != CodeSourcePending || first.URL != "Shop.ZIP" ||
		first.Host != "" || first.Auth != "none" || first.CredentialID != nil || first.Latest() != nil {
		t.Fatalf("attached = %+v, %v", first, err)
	}
	// The first unpack fails. A new archive under the same name is still that
	// source, now waiting to be unpacked again.
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishCodeSourceFetch(ctx, first.ID, nil, "cannot unpack the archive: zip: not a valid zip file", "upload"); err != nil {
		t.Fatal(err)
	}
	again, err := d.AttachUploadCodeSource(ctx, task.ID, "shop", "shop.tar.gz")
	if err != nil || again.ID != first.ID || again.URL != "shop.tar.gz" || again.Status != CodeSourceFailed || again.ErrorCode != "upload" {
		t.Fatalf("attached again = %+v, %v", again, err)
	}
	if _, err := d.AttachUploadCodeSource(ctx, task.ID, "web", "web.zip"); !errors.Is(err, ErrCodeSourceNameTaken) {
		t.Errorf("a git source's name: err = %v, want ErrCodeSourceNameTaken", err)
	}
	if _, err := d.AttachUploadCodeSource(ctx, task.ID, "../x", "x.zip"); err == nil {
		t.Error("an unusable name was accepted")
	}
	domains, cidrs, err := d.CodeSourceEgress(ctx, task.ID)
	if err != nil || strings.Join(domains, ",") != "github.com" || len(cidrs) != 0 {
		t.Errorf("CodeSourceEgress = %v, %v, %v: an upload must grant nothing", domains, cidrs, err)
	}

	// The unpacked upload is a revision without a commit; a second upload of
	// the same name is the next revision, compared with the first.
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, again.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishCodeSourceFetch(ctx, again.ID, &CodeSourceRevision{FileCount: 2, SizeBytes: 20, ChangedFiles: -1}, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, again.ID); err != nil {
		t.Fatal(err)
	}
	fixed := &CodeSourceRevision{FileCount: 2, SizeBytes: 21, ChangedFiles: 1, ChangedPaths: []string{"src/app.py"}}
	if err := d.FinishCodeSourceFetch(ctx, again.ID, fixed, "", ""); err != nil {
		t.Fatal(err)
	}
	if fixed.Revision != 2 {
		t.Errorf("the second upload is revision %d, want 2", fixed.Revision)
	}
	list, err := d.ListCodeSources(ctx, task.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListCodeSources = %+v, %v", list, err)
	}
	shop := list[1]
	if shop.Kind != "upload" || shop.Status != CodeSourceReady || shop.Error != "" || len(shop.Revisions) != 2 ||
		shop.Latest().Commit != "" || shop.Latest().PreviousCommit != "" || shop.Latest().ChangedFiles != 1 || strings.Join(shop.Latest().ChangedPaths, ",") != "src/app.py" {
		t.Errorf("the upload after two archives = %+v", shop)
	}
}

// TestClaimUploadCodeSource: an archive uploaded to a task that exists
// claims its unpack as it becomes its source's archive. While that unpack
// runs, a second upload under the name is refused and changes nothing, and
// neither does the fetch endpoint; a claim abandoned hours ago may be taken;
// a Git source's name is never taken.
func TestClaimUploadCodeSource(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	t.Setenv(secretKeyEnv, base64.StdEncoding.EncodeToString(testSecretKey))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	task, err := d.CreateTask("claimed code source upload", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteTask(task.ID) })
	if _, err := d.InsertCodeSources(ctx, task.ID, []CodeSourceSpec{mustSpec(t, CodeSourceInput{URL: "https://github.com/org/shop.git", Name: "web"})}); err != nil {
		t.Fatal(err)
	}

	first, err := d.ClaimUploadCodeSource(ctx, task.ID, "api", "api.zip")
	if err != nil || first.Kind != "upload" || first.Status != CodeSourceFetching || first.URL != "api.zip" {
		t.Fatalf("claimed = %+v, %v", first, err)
	}
	// The unpack runs: a second upload under the name is refused, and the
	// archive it would replace is still the one being unpacked.
	if again, err := d.ClaimUploadCodeSource(ctx, task.ID, "api", "api.tar.gz"); !errors.Is(err, ErrCodeSourceAlreadyBusy) || again.ID != 0 {
		t.Errorf("a second upload while one is unpacked = %+v, %v, want ErrCodeSourceAlreadyBusy", again, err)
	}
	if got, err := d.CodeSource(ctx, task.ID, first.ID); err != nil || got.URL != "api.zip" || got.Status != CodeSourceFetching {
		t.Errorf("the upload after the refused second one = %+v, %v", got, err)
	}
	if _, err := d.ClaimCodeSourceFetch(ctx, task.ID, first.ID); !errors.Is(err, ErrCodeSourceAlreadyBusy) {
		t.Errorf("the fetch endpoint's claim while an unpack runs: err = %v, want ErrCodeSourceAlreadyBusy", err)
	}
	// A claim abandoned hours ago may be taken: the panel that held it is gone.
	if _, err := d.Exec(`UPDATE task_code_sources SET updated_at = now() - interval '3 hours' WHERE id=$1`, first.ID); err != nil {
		t.Fatal(err)
	}
	if again, err := d.ClaimUploadCodeSource(ctx, task.ID, "api", "api-v2.zip"); err != nil || again.ID != first.ID || again.URL != "api-v2.zip" || again.Status != CodeSourceFetching {
		t.Fatalf("an abandoned claim taken again = %+v, %v", again, err)
	}
	if err := d.FinishCodeSourceFetch(ctx, first.ID, &CodeSourceRevision{FileCount: 3, ChangedFiles: -1}, "", ""); err != nil {
		t.Fatal(err)
	}
	// In place, the fixed code is the next revision, claimed the same way.
	if fixed, err := d.ClaimUploadCodeSource(ctx, task.ID, "api", "api-v3.zip"); err != nil || fixed.ID != first.ID || fixed.URL != "api-v3.zip" || fixed.Status != CodeSourceFetching {
		t.Fatalf("the fixed code's claim = %+v, %v", fixed, err)
	}
	if err := d.FinishCodeSourceFetch(ctx, first.ID, &CodeSourceRevision{FileCount: 3, ChangedFiles: 1}, "", ""); err != nil {
		t.Fatal(err)
	}
	if got, err := d.CodeSource(ctx, task.ID, first.ID); err != nil || got.Status != CodeSourceReady || len(got.Revisions) != 2 || got.URL != "api-v3.zip" {
		t.Errorf("after the fixed code = %+v, %v", got, err)
	}
	if _, err := d.ClaimUploadCodeSource(ctx, task.ID, "web", "web.zip"); !errors.Is(err, ErrCodeSourceNameTaken) {
		t.Errorf("a git source's name: err = %v, want ErrCodeSourceNameTaken", err)
	}
	if got, err := d.CodeSource(ctx, task.ID, first.ID); err != nil || len(got.Revisions) != 2 || got.Status != CodeSourceReady {
		t.Errorf("a refused claim changed the upload: %+v, %v", got, err)
	}
}
