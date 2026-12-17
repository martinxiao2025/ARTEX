package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// TestFindingsRouteCarriesTheProject: the findings list carries the project of
// the task that recorded each finding, and the project query narrows to one
// project or to the findings of none.
func TestFindingsRouteCarriesTheProject(t *testing.T) {
	s, _, request := newCodeSourceServer(t)
	pg := s.m.PG()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	vc := fmt.Sprintf("__route_project_%d__", stamp)

	project, err := pg.CreateProject(ctx, db.ProjectInput{Name: fmt.Sprintf("Finding route %d", stamp)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pg.DeleteProject(ctx, project.ID) })

	const goal = "Run a thorough assessment of https://203.0.113.10/ and report every weakness you can confirm on that host."
	resp := request("POST", "/api/tasks", `{"description":"finding project route","goal":"`+goal+`","project_id":`+fmt.Sprint(project.ID)+`}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create: HTTP %d: %s", resp.Code, resp.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("created = %s (%v)", resp.Body.String(), err)
	}
	taskID := idOf(created.ID)
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM findings WHERE vulnclass=$1`, vc)
		if task, ok := s.m.Task(created.ID); ok {
			s.engine.BeginDelete(task.ID)
		}
		_ = pg.DeleteTask(taskID)
	})

	if _, err := pg.AddFinding(taskID, 0, vc, "Of the project", "high", "summary", "evidence", "tester", nil); err != nil {
		t.Fatal(err)
	}
	bare, err := pg.CreateTask("finding route bare", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(bare.ID) })
	if _, err := pg.AddFinding(bare.ID, 0, vc, "Of no project", "low", "summary", "evidence", "tester", nil); err != nil {
		t.Fatal(err)
	}

	type page struct {
		Items []struct {
			ProjectID   *int64 `json:"project_id"`
			ProjectName string `json:"project_name"`
		} `json:"items"`
		Total int `json:"total"`
	}
	get := func(project string) page {
		t.Helper()
		url := fmt.Sprintf("/api/exploration/findings?vulnclass=%s&page=1&limit=20", vc)
		if project != "" {
			url += "&project=" + project
		}
		resp := request("GET", url, "")
		if resp.Code != http.StatusOK {
			t.Fatalf("findings: HTTP %d: %s", resp.Code, resp.Body.String())
		}
		var out page
		if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out
	}

	ofProject := get(fmt.Sprint(project.ID))
	if ofProject.Total != 1 || len(ofProject.Items) != 1 {
		t.Fatalf("findings of the project: %d of %d, want 1", len(ofProject.Items), ofProject.Total)
	}
	if ofProject.Items[0].ProjectID == nil || *ofProject.Items[0].ProjectID != project.ID || ofProject.Items[0].ProjectName != project.Name {
		t.Fatalf("the finding DTO carries %v %q, want %d %q", ofProject.Items[0].ProjectID, ofProject.Items[0].ProjectName, project.ID, project.Name)
	}
	if none := get("__none__"); none.Total != 1 || len(none.Items) != 1 || none.Items[0].ProjectID != nil {
		t.Fatalf("findings of no project = %+v (%d), want the bare task's finding", none.Items, none.Total)
	}
	if all := get(""); all.Total != 2 {
		t.Fatalf("findings without a project filter = %d, want 2", all.Total)
	}
}
