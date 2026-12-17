package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// TestProjectRoutes covers the project API end to end on a real PostgreSQL:
// that every route is authenticated, what is refused and why, and that a patch
// writes only the keys it carries.
func TestProjectRoutes(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	defer m.Close()

	td := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, td, td, td)
	defer stopTestServer(t, s, cancel)
	h := s.Handler()
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	pg := m.PG()

	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, code int, substring string) {
		t.Helper()
		if w.Code != code || !strings.Contains(w.Body.String(), substring) {
			t.Fatalf("status=%d body=%s, want %d containing %q", w.Code, w.Body.String(), code, substring)
		}
	}

	// Every route is behind the same authentication as the rest of the API.
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/projects"},
		{http.MethodPost, "/api/projects"},
		{http.MethodGet, "/api/projects/1"},
		{http.MethodPatch, "/api/projects/1"},
		{http.MethodDelete, "/api/projects/1"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(route.method, route.path, strings.NewReader("{}")))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s %s status=%d, want 401", route.method, route.path, w.Code)
		}
	}

	// Refusals name the field to fix.
	expect(call(http.MethodPost, "/api/projects", `{"name":`), http.StatusBadRequest, "")
	expect(call(http.MethodPost, "/api/projects", `{"description":"no name"}`), http.StatusBadRequest, "name is required")
	expect(call(http.MethodPost, "/api/projects",
		fmt.Sprintf(`{"name":%s,"company_id":0}`, jsonString("Zero company "+fmt.Sprint(time.Now().UnixNano())))),
		http.StatusBadRequest, "invalid company_id")
	expect(call(http.MethodPost, "/api/projects",
		fmt.Sprintf(`{"name":%s,"resources":{"deploy_urls":["ftp://a.example.com"]}}`, jsonString("Bad address "+fmt.Sprint(time.Now().UnixNano())))),
		http.StatusBadRequest, "deploy_urls[0]")
	expect(call(http.MethodPost, "/api/projects",
		strings.Repeat(" ", maxProjectRequestBytes+1)), http.StatusRequestEntityTooLarge, "too large")
	if listed := call(http.MethodGet, "/api/projects?company_id=-1", ""); listed.Code != http.StatusBadRequest {
		t.Fatalf("negative company filter status=%d body=%s", listed.Code, listed.Body.String())
	}

	companyID, _, err := pg.Companies().UpsertCompany(fmt.Sprintf("Project routes company %d", time.Now().UnixNano()), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pg.Companies().DeleteCompanyWithAssets(companyID, false); err != nil {
			t.Errorf("cleanup company: %v", err)
		}
	}()

	// Create records the request's principal and stores the resources in their
	// normalized form; a project starts without a company.
	name := fmt.Sprintf("Billing Portal %d", time.Now().UnixNano())
	w := call(http.MethodPost, "/api/projects", jsonBody(map[string]any{
		"name": "  " + name + "  ", "company_id": nil, "description": " the billing system ",
		"resources": map[string]any{
			"repo_url": "git@gitlab.corp.example:acme/app.git", "repo_ref": "main",
			"deploy_urls": []string{" https://App.Example.COM/ ", "app.example.com", ""},
			"prod_urls":   []string{"prod.example.com"}, "package_name": "Com.Example.Billing", "owner": "Alice",
		},
	}))
	expect(w, http.StatusCreated, name)
	var created db.Project
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v body=%s", err, w.Body.String())
	}
	defer func() { _, _ = pg.DeleteProject(context.Background(), created.ID) }()
	wantResources := db.ProjectResources{
		RepoURL: "git@gitlab.corp.example:acme/app", RepoRef: "main",
		DeployURLs: []string{"https://app.example.com/", "app.example.com"},
		ProdURLs:   []string{"prod.example.com"}, PackageName: "com.example.billing", Owner: "Alice",
	}
	if created.ID <= 0 || created.CreatedBy != artexUsername || created.CompanyID != nil || created.NKey != "" ||
		created.Description != "the billing system" || fmt.Sprint(created.Resources) != fmt.Sprint(wantResources) {
		t.Fatalf("created=%+v", created)
	}
	// The name's case-insensitive identity is what conflicts, on create and on rename.
	identity := strings.ToLower(name)
	expect(call(http.MethodPost, "/api/projects", jsonBody(map[string]string{"name": identity})),
		http.StatusConflict, "already exists")

	// A patch changes only what it names.
	path := fmt.Sprintf("/api/projects/%d", created.ID)
	expect(call(http.MethodPatch, path, `{}`), http.StatusBadRequest, "no fields supplied")
	expect(call(http.MethodPatch, path, `{"company_id":0}`), http.StatusBadRequest, "invalid company_id")
	expect(call(http.MethodPatch, path, `{"company_id":1152921504606846976}`), http.StatusBadRequest, "does not exist")
	expect(call(http.MethodPatch, path, `{"description":"updated"}`), http.StatusOK, name)
	loaded, err := pg.GetProject(context.Background(), created.ID)
	if err != nil || loaded == nil || loaded.Description != "updated" || loaded.Name != name || loaded.CompanyID != nil ||
		fmt.Sprint(loaded.Resources) != fmt.Sprint(wantResources) {
		t.Fatalf("after a description patch: project=%+v err=%v", loaded, err)
	}

	// An explicit null clears the company; an omitted key keeps it.
	company := fmt.Sprint(companyID)
	expect(call(http.MethodPatch, path, jsonBody(map[string]any{"company_id": companyID})), http.StatusOK, company)
	expect(call(http.MethodPatch, path, `{"description":"kept"}`), http.StatusOK, company)
	expect(call(http.MethodGet, fmt.Sprintf("/api/projects?company_id=%d", companyID), ""), http.StatusOK, name)
	expect(call(http.MethodPatch, path, `{"company_id":null}`), http.StatusOK, `"company_id":null`)

	// A deploy key is accepted only for its own host, and is then in use.
	cred, err := pg.CreateGitCredential(context.Background(), db.GitCredentialInput{
		Name: fmt.Sprintf("project routes key %d", time.Now().UnixNano()), Host: "gitlab.corp.example", PrivateKey: testDeployKey(t), CreatedBy: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := pg.DeleteGitCredential(context.Background(), cred.ID); err != nil && !errors.Is(err, db.ErrGitCredentialNotFound) {
			t.Errorf("cleanup git credential: %v", err)
		}
	}()
	mismatch := db.ProjectResources{RepoURL: "git@github.com:acme/app.git", RepoCredentialID: cred.ID}
	expect(call(http.MethodPatch, path, jsonBody(map[string]any{"resources": mismatch})), http.StatusBadRequest, "another git host")
	match := db.ProjectResources{RepoURL: "git@gitlab.corp.example:acme/app.git", RepoCredentialID: cred.ID}
	expect(call(http.MethodPatch, path, jsonBody(map[string]any{"resources": match})), http.StatusOK, `"repo_credential_id":`+fmt.Sprint(cred.ID))
	if used, err := pg.GitCredentialUseCount(context.Background(), cred.ID); err != nil || used != 1 {
		t.Fatalf("credential use count=%d err=%v, want 1", used, err)
	}
	// Resources are replaced whole, and an empty object empties them.
	expect(call(http.MethodPatch, path, `{"resources":{}}`), http.StatusOK, `"deploy_urls":[]`)

	// Ids that are not a positive integer or name no row are told apart.
	expect(call(http.MethodGet, "/api/projects/abc", ""), http.StatusBadRequest, "bad project id")
	expect(call(http.MethodGet, "/api/projects/0", ""), http.StatusBadRequest, "bad project id")
	expect(call(http.MethodGet, "/api/projects/1152921504606846976", ""), http.StatusNotFound, "project not found")
	expect(call(http.MethodPatch, "/api/projects/1152921504606846976", `{"description":"x"}`), http.StatusNotFound, "project not found")
	expect(call(http.MethodDelete, "/api/projects/1152921504606846976", ""), http.StatusNotFound, "project not found")
	expect(call(http.MethodGet, path, ""), http.StatusOK, name)
	expect(call(http.MethodDelete, path, ""), http.StatusOK, fmt.Sprintf(`"deleted":%d`, created.ID))
	expect(call(http.MethodDelete, path, ""), http.StatusNotFound, "project not found")
}
