package db

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestProjectResourceKeysMatchCatalog pins ProjectResourceKeys to the JSON tags
// of ProjectResources: a task category names project resources by these keys,
// so a key that is listed but no longer exists could never be filled.
func TestProjectResourceKeysMatchCatalog(t *testing.T) {
	catalog := reflect.TypeOf(ProjectResources{})
	want := make([]string, 0, catalog.NumField())
	for i := range catalog.NumField() {
		want = append(want, catalog.Field(i).Tag.Get("json"))
	}
	if !slices.Equal(want, ProjectResourceKeys) {
		t.Fatalf("ProjectResourceKeys=%v, want the ProjectResources keys in form order %v", ProjectResourceKeys, want)
	}
}

func TestNormalizeTargetAddress(t *testing.T) {
	accepted := []struct{ raw, want string }{
		{"https://App.Example.COM/", "https://app.example.com/"},
		{"http://203.0.113.10:8080/api", "http://203.0.113.10:8080/api"},
		{"https://app.example.com/path#fragment", "https://app.example.com/path"},
		{"app.example.com", "app.example.com"},
		{"app.example.com/", "app.example.com"},
		{"app.example.com:8443", "app.example.com:8443"},
		{"portal/api?v=2", "portal/api?v=2"},
		{"http://[2001:db8::1]:8080/x", "http://[2001:db8::1]:8080/x"},
		{"[2001:db8::1]:8080", "[2001:db8::1]:8080"},
		{"  203.0.113.10  ", "203.0.113.10"},
	}
	for _, c := range accepted {
		got, err := NormalizeTargetAddress(c.raw)
		if err != nil || got != c.want {
			t.Errorf("NormalizeTargetAddress(%q)=%q, %v; want %q", c.raw, got, err, c.want)
		}
	}

	refused := []string{
		"",
		"ftp://app.example.com",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"https://user:pw@app.example.com/",
		"https://app.example.com/a b",
		`https://app.example.com\a`,
		"https://",
		"https://bad host.example.com/",
		"app.example.com:abc",
		"-bad-.example.com",
		"app..example.com",
		strings.Repeat("a", 300) + ".com",
	}
	for _, raw := range refused {
		if got, err := NormalizeTargetAddress(raw); err == nil {
			t.Errorf("NormalizeTargetAddress(%q)=%q, want a refusal", raw, got)
		}
	}
}

func TestProjectResourcesNormalize(t *testing.T) {
	in := ProjectResources{
		RepoURL:     "  git@gitlab.corp.example:acme/app.git  ",
		RepoRef:     " main ",
		DeployURLs:  []string{"https://a.example.com/", "a.example.com", "", "https://a.example.com/"},
		ProdURLs:    []string{"  "},
		PackageName: " Com.Example.App ",
		Owner:       " Alice ",
	}
	got, err := in.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	want := ProjectResources{
		RepoURL:     "git@gitlab.corp.example:acme/app",
		RepoRef:     "main",
		DeployURLs:  []string{"https://a.example.com/", "a.example.com"},
		ProdURLs:    []string{},
		PackageName: "com.example.app",
		Owner:       "Alice",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("normalized=%+v, want %+v", got, want)
	}

	bad := map[string]ProjectResources{
		"repository":       {RepoURL: "file:///srv/app"},
		"ref":              {RepoURL: "git@host:acme/app", RepoRef: "a b"},
		"key without repo": {RepoCredentialID: 3},
		"negative key":     {RepoCredentialID: -1},
		"deploy address":   {DeployURLs: []string{"ftp://a.example.com"}},
		"prod address":     {ProdURLs: []string{"https://u:p@a.example.com"}},
		"package name":     {PackageName: "one-segment"},
		"owner too long":   {Owner: strings.Repeat("x", MaxProjectTextRunes+1)},
		"contact control":  {Contact: "alice\x00"},
	}
	for name, resources := range bad {
		if _, err := resources.Normalize(); !errors.Is(err, ErrProjectInvalid) {
			t.Errorf("%s: error=%v, want %v", name, err, ErrProjectInvalid)
		}
	}
	many := make([]string, MaxProjectAddresses+1)
	for i := range many {
		many[i] = fmt.Sprintf("h%d.example.com", i)
	}
	if _, err := (ProjectResources{DeployURLs: many}).Normalize(); !errors.Is(err, ErrProjectInvalid) {
		t.Errorf("too many addresses: error=%v, want %v", err, ErrProjectInvalid)
	}
}

func TestProjectCRUDAndCredentialUse(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanups below.
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()
	stamp := time.Now().UnixNano()

	cred, err := d.CreateGitCredential(ctx, GitCredentialInput{
		Name: fmt.Sprintf("project key %d", stamp), Host: "gitlab.corp.example", PrivateKey: testGitKey(t, ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	// The test deletes the key itself at its end, once the project no longer
	// uses it, so a second delete in the cleanup is not an error.
	t.Cleanup(func() {
		if err := d.DeleteGitCredential(ctx, cred.ID); !errors.Is(err, ErrGitCredentialNotFound) {
			cleanupErr(t, "git credential", err)
		}
	})

	companyID, _, err := d.Companies().UpsertCompany(fmt.Sprintf("Project company %d", stamp), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupErr(t, "company", func() error { _, err := d.Companies().DeleteCompanyWithAssets(companyID, false); return err }())
	})

	// A key is handed out for its own host only, so a project may not name a
	// key registered for another host than its repository.
	_, err = d.CreateProject(ctx, ProjectInput{
		Name:      fmt.Sprintf("Mismatch %d", stamp),
		Resources: ProjectResources{RepoURL: "git@github.com:acme/app.git", RepoCredentialID: cred.ID},
	})
	if !errors.Is(err, ErrProjectCredentialHost) {
		t.Fatalf("mismatched key error=%v, want %v", err, ErrProjectCredentialHost)
	}
	if _, err := d.CreateProject(ctx, ProjectInput{
		Name:      fmt.Sprintf("Missing key %d", stamp),
		Resources: ProjectResources{RepoURL: "git@gitlab.corp.example:acme/app.git", RepoCredentialID: 1 << 62},
	}); !errors.Is(err, ErrProjectInvalid) {
		t.Fatalf("missing key error=%v, want %v", err, ErrProjectInvalid)
	}

	project, err := d.CreateProject(ctx, ProjectInput{
		Name:        "  Billing   Portal ",
		CompanyID:   &companyID,
		Description: " the billing system ",
		Resources: ProjectResources{
			RepoURL: "git@gitlab.corp.example:acme/app.git", RepoRef: "main", RepoCredentialID: cred.ID,
			DeployURLs:  []string{" https://App.Example.COM/ ", "app.example.com", ""},
			ProdURLs:    []string{"prod.example.com"},
			PackageName: "Com.Example.Billing", Owner: "Alice",
		},
		CreatedBy: "alice",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupErr(t, "project", func() error { _, err := d.DeleteProject(ctx, project.ID); return err }())
	})
	if project.Name != "Billing Portal" || project.CompanyName == "" || project.CompanyID == nil || *project.CompanyID != companyID {
		t.Fatalf("project=%+v", project)
	}
	wantResources := ProjectResources{
		RepoURL: "git@gitlab.corp.example:acme/app", RepoRef: "main", RepoCredentialID: cred.ID,
		DeployURLs: []string{"https://app.example.com/", "app.example.com"},
		ProdURLs:   []string{"prod.example.com"}, PackageName: "com.example.billing", Owner: "Alice",
	}
	if fmt.Sprint(project.Resources) != fmt.Sprint(wantResources) || project.Description != "the billing system" {
		t.Fatalf("resources=%+v description=%q", project.Resources, project.Description)
	}

	// The name's case-insensitive identity is what conflicts.
	if _, err := d.CreateProject(ctx, ProjectInput{Name: "billing  portal"}); !errors.Is(err, ErrProjectNameConflict) {
		t.Fatalf("duplicate error=%v, want %v", err, ErrProjectNameConflict)
	}
	missingCompany := int64(1 << 62)
	if _, err := d.CreateProject(ctx, ProjectInput{Name: fmt.Sprintf("Orphan %d", stamp), CompanyID: &missingCompany}); !errors.Is(err, ErrProjectInvalid) {
		t.Fatalf("missing company error=%v, want %v", err, ErrProjectInvalid)
	}

	other, err := d.CreateProject(ctx, ProjectInput{Name: fmt.Sprintf("Standalone %d", stamp)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupErr(t, "project", func() error { _, err := d.DeleteProject(ctx, other.ID); return err }())
	})

	listed, err := d.ListProjects(ctx, companyID)
	if err != nil || len(listed) != 1 || listed[0].ID != project.ID {
		t.Fatalf("company projects=%+v err=%v", listed, err)
	}
	all, err := d.ListProjects(ctx, 0)
	if err != nil || len(all) < 2 {
		t.Fatalf("all projects=%+v err=%v", all, err)
	}

	// A patch changes only what it names, and a refused patch changes nothing.
	loaded, _ := d.GetProject(ctx, project.ID)
	if loaded.Resources.RepoRef != "main" {
		t.Fatalf("loaded=%+v", loaded)
	}
	if _, err := d.PatchProject(ctx, project.ID, ProjectPatch{
		SetResources: true,
		Resources:    ProjectResources{RepoURL: "git@github.com:acme/app.git", RepoCredentialID: cred.ID},
	}); !errors.Is(err, ErrProjectCredentialHost) {
		t.Fatalf("patched mismatched key error=%v, want %v", err, ErrProjectCredentialHost)
	}
	if _, err := d.PatchProject(ctx, project.ID, ProjectPatch{Name: &other.Name}); !errors.Is(err, ErrProjectNameConflict) {
		t.Fatalf("patched name conflict error=%v, want %v", err, ErrProjectNameConflict)
	}
	if _, err := d.PatchProject(ctx, project.ID, ProjectPatch{}); !errors.Is(err, ErrProjectInvalid) {
		t.Fatalf("empty patch error=%v, want %v", err, ErrProjectInvalid)
	}
	loaded, _ = d.GetProject(ctx, project.ID)
	if loaded.Name != "Billing Portal" || loaded.Resources.RepoURL != "git@gitlab.corp.example:acme/app" {
		t.Fatalf("a refused patch changed the project: %+v", loaded)
	}

	description := "updated"
	freshName := fmt.Sprintf("Billing Portal v2 %d", stamp)
	patched, err := d.PatchProject(ctx, project.ID, ProjectPatch{Name: &freshName, SetCompany: true, Description: &description})
	if err != nil {
		t.Fatal(err)
	}
	if patched.Name != freshName || patched.CompanyID != nil || patched.CompanyName != "" || patched.Description != description {
		t.Fatalf("patched=%+v", patched)
	}
	if patched.Resources.RepoURL != "git@gitlab.corp.example:acme/app" || patched.Resources.RepoCredentialID != cred.ID {
		t.Fatalf("a patch without resources changed them: %+v", patched.Resources)
	}
	// Renaming frees the old identity.
	renamed := "Billing Portal"
	if _, err := d.PatchProject(ctx, project.ID, ProjectPatch{Name: &renamed}); err != nil {
		t.Fatal(err)
	}

	if got, err := d.GetProject(ctx, 1<<62); err != nil || got != nil {
		t.Fatalf("missing project=%+v err=%v, want nil", got, err)
	}
	if _, err := d.PatchProject(ctx, 1<<62, ProjectPatch{SetCompany: true}); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("missing project patch error=%v, want %v", err, ErrProjectNotFound)
	}

	// The project keeps its key in use: it is counted, and the key stays.
	used, err := d.GitCredentialUseCount(ctx, cred.ID)
	if err != nil || used != 1 {
		t.Fatalf("credential use count=%d err=%v, want 1", used, err)
	}
	if err := d.DeleteGitCredential(ctx, cred.ID); !errors.Is(err, ErrGitCredentialInUse) {
		t.Fatalf("delete used key error=%v, want %v", err, ErrGitCredentialInUse)
	}

	if deleted, err := d.DeleteProject(ctx, project.ID); err != nil || !deleted {
		t.Fatalf("delete project=%v err=%v", deleted, err)
	}
	if deleted, err := d.DeleteProject(ctx, project.ID); err != nil || deleted {
		t.Fatalf("second delete=%v err=%v, want false", deleted, err)
	}
	if used, err := d.GitCredentialUseCount(ctx, cred.ID); err != nil || used != 0 {
		t.Fatalf("use count after delete=%d err=%v, want 0", used, err)
	}
	if err := d.DeleteGitCredential(ctx, cred.ID); err != nil {
		t.Fatalf("delete unused key: %v", err)
	}
}
