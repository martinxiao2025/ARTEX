package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// TestTaskCategoryBatchRoute pins the contract of the batch move endpoint: it is
// registered ahead of the /api/tasks/{id}/... patterns, it validates the request
// before touching the database, and it reports unknown ids per task instead of
// failing the whole batch.
func TestTaskCategoryBatchRoute(t *testing.T) {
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
		t.Fatalf("sign jwt: %v", err)
	}

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/tasks/category/batch", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// category_id is required, and omitting it must not be read as "uncategorize".
	if rec := post(`{"task_ids":["1"]}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "category_id is required") {
		t.Fatalf("missing category_id: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// An empty selection is rejected before any database work.
	if rec := post(`{"task_ids":[],"category_id":null}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "task_ids count must be") {
		t.Fatalf("empty task_ids: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Unknown and malformed ids come back as per-task failures on a 200, so the
	// caller can tell exactly which selections went stale.
	rec := post(`{"task_ids":["999999999","abc","999999999"],"category_id":null}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("batch status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Items []struct {
			ID    string `json:"id"`
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		} `json:"items"`
		Category *struct {
			ID int64 `json:"id"`
		} `json:"category"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	// The duplicate id is collapsed, so two entries remain.
	if len(response.Items) != 2 {
		t.Fatalf("items=%+v, want 2 after de-duplication", response.Items)
	}
	if response.Items[0].ID != "999999999" || response.Items[0].OK || response.Items[0].Error != "task not found" {
		t.Fatalf("unknown id entry=%+v", response.Items[0])
	}
	if response.Items[1].ID != "abc" || response.Items[1].OK || response.Items[1].Error != "bad task id" {
		t.Fatalf("malformed id entry=%+v", response.Items[1])
	}
	if response.Category != nil {
		t.Fatalf("category=%+v, want null when clearing", response.Category)
	}
}

// TestTaskCategoryInitRoutes pins the contract of the category write endpoints:
// they need a session, POST stores the initialization info, PATCH writes only
// the keys present in the body and refuses what it cannot store, and the
// retired template endpoints are gone.
func TestTaskCategoryInitRoutes(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	defer m.Close()
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	defer stopTestServer(t, s, cancel)
	h := s.Handler()
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}

	// call sends a raw JSON body; authenticated false sends no session.
	call := func(method, path, body string, authenticated bool) (int, map[string]any, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if authenticated {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Body.String()
	}

	// Without a session every category route refuses.
	for _, route := range [][2]string{
		{http.MethodGet, "/api/task-categories"},
		{http.MethodPost, "/api/task-categories"},
		{http.MethodPatch, "/api/task-categories/1"},
		{http.MethodDelete, "/api/task-categories/1"},
	} {
		if code, _, _ := call(route[0], route[1], `{}`, false); code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s %s: status=%d, want %d", route[0], route[1], code, http.StatusUnauthorized)
		}
	}

	// The task template endpoints are retired with the feature: /api/task-templates
	// is no longer a route.
	for _, route := range [][2]string{
		{http.MethodGet, "/api/task-templates"},
		{http.MethodPost, "/api/task-templates"},
		{http.MethodPatch, "/api/task-templates/1"},
		{http.MethodDelete, "/api/task-templates/1"},
	} {
		if code, _, _ := call(route[0], route[1], `{}`, true); code == http.StatusOK || code == http.StatusCreated {
			t.Fatalf("retired %s %s still answers: status=%d", route[0], route[1], code)
		}
	}

	name := fmt.Sprintf("http-category-%d", time.Now().UnixNano())
	code, created, _ := call(http.MethodPost, "/api/task-categories", fmt.Sprintf(`{
		"name": %q, "description": "Preset description", "goal": "Preset goal",
		"intercept_rules": [{"enabled": true, "action": "block", "kind": "domain_suffix", "pattern": "example.com", "note": ""}],
		"task_defaults": {"task_mode": "coverage", "coverage_profile": "web_api", "timeout_seconds": 3600, "seed_first_intent": true},
		"resource_fields": [{"key": "repo_url", "required": true}, {"key": "deploy_urls"}]
	}`, name), true)
	if code != http.StatusCreated {
		t.Fatalf("create status=%d body=%v", code, created)
	}
	id := int64(created["id"].(float64))
	t.Cleanup(func() { _, _ = m.pg.DeleteTaskCategory(id) })

	// The response carries the stored info, and its JSON columns are values.
	rules, _ := created["intercept_rules"].([]any)
	defaults, _ := created["task_defaults"].(map[string]any)
	fields, _ := created["resource_fields"].([]any)
	if created["description"] != "Preset description" || len(rules) != 1 || len(fields) != 2 ||
		defaults["task_mode"] != "coverage" || defaults["coverage_profile"] != "web_api" ||
		defaults["timeout_seconds"] != float64(3600) || defaults["seed_first_intent"] != true {
		t.Fatalf("created category=%v", created)
	}
	if code, _, _ := call(http.MethodPost, "/api/task-categories",
		fmt.Sprintf(`{"name": %q, "description": "x", "goal": "y"}`, "  "+strings.ToUpper(name)+"  "), true); code != http.StatusConflict {
		t.Fatalf("duplicate create status=%d, want %d", code, http.StatusConflict)
	}

	// A category created as a plain label has no info, and its JSON columns are
	// empty values rather than null.
	plainName := fmt.Sprintf("http-plain-%d", time.Now().UnixNano())
	code, plain, _ := call(http.MethodPost, "/api/task-categories", fmt.Sprintf(`{"name": %q}`, plainName), true)
	if code != http.StatusCreated {
		t.Fatalf("plain create status=%d body=%v", code, plain)
	}
	plainID := int64(plain["id"].(float64))
	t.Cleanup(func() { _, _ = m.pg.DeleteTaskCategory(plainID) })
	if plain["description"] != "" || plain["goal"] != "" || len(plain["intercept_rules"].([]any)) != 0 ||
		len(plain["resource_fields"].([]any)) != 0 || len(plain["task_defaults"].(map[string]any)) != 0 {
		t.Fatalf("plain category=%v", plain)
	}

	path := fmt.Sprintf("/api/task-categories/%d", id)

	// A key left out of a PATCH keeps its stored value.
	code, updated, _ := call(http.MethodPatch, path, fmt.Sprintf(`{"name": %q}`, name+" renamed"), true)
	if code != http.StatusOK || updated["name"] != name+" renamed" || updated["description"] != "Preset description" ||
		len(updated["intercept_rules"].([]any)) != 1 || len(updated["resource_fields"].([]any)) != 2 ||
		len(updated["task_defaults"].(map[string]any)) != 4 {
		t.Fatalf("name-only patch status=%d body=%v", code, updated)
	}

	// Each JSON column clears on an explicit empty value, on its own.
	code, updated, _ = call(http.MethodPatch, path, `{"task_defaults": {}}`, true)
	if code != http.StatusOK || len(updated["task_defaults"].(map[string]any)) != 0 || len(updated["intercept_rules"].([]any)) != 1 {
		t.Fatalf("cleared defaults status=%d body=%v", code, updated)
	}
	code, updated, _ = call(http.MethodPatch, path, `{"intercept_rules": null}`, true)
	if code != http.StatusOK || len(updated["intercept_rules"].([]any)) != 0 || len(updated["resource_fields"].([]any)) != 2 {
		t.Fatalf("cleared rules status=%d body=%v", code, updated)
	}
	code, updated, _ = call(http.MethodPatch, path, `{"resource_fields": []}`, true)
	if code != http.StatusOK || len(updated["resource_fields"].([]any)) != 0 || updated["goal"] != "Preset goal" {
		t.Fatalf("cleared resource fields status=%d body=%v", code, updated)
	}
	code, updated, _ = call(http.MethodPatch, path, `{"description": "", "goal": ""}`, true)
	if code != http.StatusOK || updated["description"] != "" || updated["goal"] != "" {
		t.Fatalf("cleared text status=%d body=%v", code, updated)
	}

	// What the endpoint cannot store is refused with 400 and changes nothing.
	refused := func(label, body string) {
		t.Helper()
		code, _, _ := call(http.MethodPatch, path, body, true)
		if code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d, want %d", label, code, http.StatusBadRequest)
		}
		after, err := m.pg.GetTaskCategory(id)
		if err != nil || after == nil || after.Name != name+" renamed" || after.Description != "" || after.Goal != "" ||
			len(after.InterceptRules) != 0 || len(after.ResourceFields) != 0 || after.TaskDefaults != (db.TaskCategoryDefaults{}) {
			t.Fatalf("%s: category after refusal=%+v err=%v", label, after, err)
		}
	}
	refused("empty patch", `{}`)
	refused("empty name", `{"name":""}`)
	refused("blank name", `{"name":"   "}`)
	refused("unknown task default", `{"task_defaults":{"turbo":true}}`)
	refused("unknown task mode", `{"task_defaults":{"task_mode":"turbo"}}`)
	refused("profile without coverage mode", `{"task_defaults":{"coverage_profile":"web_api"}}`)
	refused("negative timeout", `{"task_defaults":{"timeout_seconds":-1}}`)
	refused("timeout over one year", fmt.Sprintf(`{"task_defaults":{"timeout_seconds":%d}}`, db.MaxTaskCategoryTimeoutSeconds+1))
	refused("unknown project resource", `{"resource_fields":[{"key":"scope"}]}`)
	refused("project resource twice", `{"resource_fields":[{"key":"repo_url"},{"key":"repo_url"}]}`)
	refused("unknown resource field member", `{"resource_fields":[{"key":"repo_url","scope":true}]}`)
	refused("invalid intercept rule", `{"intercept_rules":[{"enabled":true,"action":"allow","kind":"exact_domain","pattern":"example.com.."}]}`)
	refused("overlong description", fmt.Sprintf(`{"description":%q,"goal":"goal"}`, strings.Repeat("x", db.MaxTaskCategoryTextRunes+1)))

	// One of the two texts alone would leave a half-filled preset: the table
	// check reports it, as a 400 that names the pair.
	code, _, body := call(http.MethodPatch, path, `{"description":"half"}`, true)
	if code != http.StatusBadRequest || !strings.Contains(body, "go together") {
		t.Fatalf("half text: status=%d body=%s", code, body)
	}

	// The body limit answers 413 before anything is parsed, and malformed JSON is 400.
	oversized, _ := json.Marshal(map[string]string{"description": strings.Repeat("x", maxTaskCategoryInfoRequestBytes+1), "goal": "goal"})
	if code, _, _ := call(http.MethodPatch, path, string(oversized), true); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized patch status=%d, want %d", code, http.StatusRequestEntityTooLarge)
	}
	if code, _, _ := call(http.MethodPatch, path, `{"name":`, true); code != http.StatusBadRequest {
		t.Fatalf("malformed json status=%d, want %d", code, http.StatusBadRequest)
	}

	// A missing category is 404, and a rename onto a taken name is 409.
	if code, _, _ := call(http.MethodPatch, "/api/task-categories/999999999", `{"name":"missing"}`, true); code != http.StatusNotFound {
		t.Fatalf("missing category status=%d, want %d", code, http.StatusNotFound)
	}
	if code, _, _ := call(http.MethodPatch, path, fmt.Sprintf(`{"name":%q}`, plainName), true); code != http.StatusConflict {
		t.Fatalf("rename onto a taken name status=%d, want %d", code, http.StatusConflict)
	}

	// The list carries each category as stored.
	code, listed, _ := call(http.MethodGet, "/api/task-categories", "", true)
	if code != http.StatusOK {
		t.Fatalf("list status=%d", code)
	}
	found := false
	for _, item := range listed["categories"].([]any) {
		category := item.(map[string]any)
		if int64(category["id"].(float64)) == id {
			found = category["name"] == name+" renamed" && category["description"] == ""
		}
	}
	if !found {
		t.Fatalf("the edited category is not in the list as stored: %v", listed)
	}

	code, deleted, _ := call(http.MethodDelete, path, "", true)
	if code != http.StatusOK || int64(deleted["deleted"].(float64)) != id {
		t.Fatalf("delete status=%d body=%v", code, deleted)
	}
	if code, _, _ := call(http.MethodDelete, path, "", true); code != http.StatusNotFound {
		t.Fatalf("second delete status=%d, want %d", code, http.StatusNotFound)
	}
}
