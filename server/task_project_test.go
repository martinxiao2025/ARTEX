package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// TestCreateTaskWithProjectRoute: a task created through the API records its
// project and writes its declared scope as operator-approved rows. An unknown
// project, a bad scope entry and a category whose required project resources
// are missing are each refused with 400 and leave no task behind.
func TestCreateTaskWithProjectRoute(t *testing.T) {
	s, _, request := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	// A goal that names a target, as the goal gate requires.
	const goal = "Run a thorough assessment of https://203.0.113.10/ and report every weakness you can confirm on that host."

	category, err := pg.CreateTaskCategory(db.TaskCategoryInput{
		Name:           fmt.Sprintf("Deployed route %d", stamp),
		Description:    "One deployed system.",
		Goal:           "Assess it.",
		ResourceFields: []db.TaskCategoryResourceField{{Key: "deploy_urls", Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pg.DeleteTaskCategory(category.ID)
	})
	project, err := pg.CreateProject(ctx, db.ProjectInput{
		Name:      fmt.Sprintf("Billing route %d", stamp),
		Resources: db.ProjectResources{DeployURLs: []string{"https://203.0.113.10:8443/"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pg.DeleteProject(ctx, project.ID)
	})
	bare, err := pg.CreateProject(ctx, db.ProjectInput{Name: fmt.Sprintf("Bare route %d", stamp)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pg.DeleteProject(ctx, bare.ID)
	})

	body := func(parts string) string {
		return `{"description":"project task","goal":"` + goal + `"` + parts + `}`
	}
	withScope := `,"category_id":` + fmt.Sprint(category.ID) + `,"project_id":` + fmt.Sprint(project.ID) +
		`,"scope":[{"kind":"ip","value":"203.0.113.10"},{"kind":"subdomain","value":"billing.example.invalid"}]`

	live := func() int {
		tasks, err := pg.ListTasks()
		if err != nil {
			t.Fatal(err)
		}
		return len(tasks)
	}
	before := live()
	resp := request("POST", "/api/tasks", body(withScope))
	if resp.Code != http.StatusCreated {
		t.Fatalf("create with a project and scope: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var created struct {
		ID          string `json:"id"`
		ProjectID   *int64 `json:"project_id"`
		ProjectName string `json:"project_name"`
		TargetGate  bool   `json:"target_gate"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("created = %s (%v)", resp.Body.String(), err)
	}
	t.Cleanup(func() {
		if task, ok := s.m.Task(created.ID); ok {
			s.engine.BeginDelete(task.ID)
		}
		_ = pg.DeleteTask(idOf(created.ID))
	})
	if created.ProjectID == nil || *created.ProjectID != project.ID || created.ProjectName != project.Name {
		t.Fatalf("created task project = %v %q, want %d %q", created.ProjectID, created.ProjectName, project.ID, project.Name)
	}
	if !created.TargetGate {
		t.Fatal("the target gate is off although scope was declared")
	}
	scope, err := pg.Assets().ListTaskScope(idOf(created.ID))
	if err != nil || len(scope) != 2 {
		t.Fatalf("scope rows of the created task = %+v, %v", scope, err)
	}
	for _, row := range scope {
		if !row.ApprovedByOperator || row.Source != "manual" {
			t.Fatalf("scope row is not an operator row: %+v", row)
		}
	}

	// The list carries the project the same way.
	resp = request("GET", "/api/tasks", "")
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"project_name":"`+project.Name+`"`) {
		t.Fatalf("task list does not carry the project: HTTP %d: %s", resp.Code, resp.Body.String())
	}

	for name, tc := range map[string]struct {
		body string
		want string
	}{
		"unknown project":        {`,"project_id":1099511627776`, "project not found"},
		"non-positive project":   {`,"project_id":0`, "project not found"},
		"unsupported scope":      {`,"scope":[{"kind":"company","value":"1"}]`, "invalid scope"},
		"unparsable scope":       {`,"scope":[{"kind":"ip","value":"not-an-address"}]`, "invalid scope"},
		"category needs project": {`,"category_id":` + fmt.Sprint(category.ID), "deploy_urls"},
		"project lacks resource": {`,"category_id":` + fmt.Sprint(category.ID) + `,"project_id":` + fmt.Sprint(bare.ID), "deploy_urls"},
	} {
		t.Run(name, func(t *testing.T) {
			resp := request("POST", "/api/tasks", body(tc.body))
			if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), tc.want) {
				t.Fatalf("HTTP %d: %s, want 400 mentioning %q", resp.Code, resp.Body.String(), tc.want)
			}
			if live() != before+1 {
				t.Fatal("a refused creation changed the number of tasks")
			}
		})
	}
}

// A project rename reaches the task list without a restart, and deleting the
// project leaves the task there without one.
func TestProjectRenameAndDeleteReachTasks(t *testing.T) {
	s, _, request := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	project, err := pg.CreateProject(ctx, db.ProjectInput{Name: fmt.Sprintf("Renamed %d", stamp)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pg.DeleteProject(ctx, project.ID) })

	// Created through the API, so the manager holds the live task.
	const goal = "Run a thorough assessment of https://203.0.113.10/ and report every weakness you can confirm on that host."
	resp := request("POST", "/api/tasks", `{"description":"project rename","goal":"`+goal+`","project_id":`+fmt.Sprint(project.ID)+`}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("created = %s (%v)", resp.Body.String(), err)
	}
	t.Cleanup(func() {
		if task, ok := s.m.Task(created.ID); ok {
			s.engine.BeginDelete(task.ID)
		}
		_ = pg.DeleteTask(idOf(created.ID))
	})

	renamed := fmt.Sprintf("Renamed again %d", stamp)
	resp = request("PATCH", fmt.Sprintf("/api/projects/%d", project.ID), `{"name":"`+renamed+`"}`)
	if resp.Code != http.StatusOK {
		t.Fatalf("rename: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	resp = request("GET", "/api/tasks", "")
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"project_name":"`+renamed+`"`) {
		t.Fatalf("the task list kept the old project name: HTTP %d: %s", resp.Code, resp.Body.String())
	}

	resp = request("DELETE", fmt.Sprintf("/api/projects/%d", project.ID), "")
	if resp.Code != http.StatusOK {
		t.Fatalf("delete: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	resp = request("GET", "/api/tasks", "")
	if resp.Code != http.StatusOK || strings.Contains(resp.Body.String(), renamed) {
		t.Fatalf("the task list still shows the deleted project: HTTP %d: %s", resp.Code, resp.Body.String())
	}
}
