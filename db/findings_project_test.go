package db

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// findingProjectFixture is a project with a task of its own and a task without
// a project. Every finding the tests add carries the fixture's vulnclass, so
// the rows are told apart and removed.
type findingProjectFixture struct {
	project *Project
	task    *Task
	bare    *Task
	vc      string
}

func newFindingProjectFixture(t *testing.T, d *DB) *findingProjectFixture {
	t.Helper()
	stamp := time.Now().UnixNano()
	f := &findingProjectFixture{vc: fmt.Sprintf("__test_vc_finding_project_%d__", stamp)}
	var err error
	if f.project, err = d.CreateProject(context.Background(), ProjectInput{Name: fmt.Sprintf("Finding project %d", stamp)}); err != nil {
		t.Fatal(err)
	}
	if f.task, err = d.CreateTaskWithOptions("finding of a project", "goal", TaskCreateOptions{ProjectID: f.project.ID}); err != nil {
		t.Fatal(err)
	}
	if f.bare, err = d.CreateTask("finding without a project", "goal", nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	// Cleanups run last registered first: the findings, then the tasks (which
	// keep their findings), then the project the task points to.
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, f.vc)
		_ = d.DeleteTask(f.task.ID)
		_ = d.DeleteTask(f.bare.ID)
		_ = deleteProjectRow(d, f.project.ID)
	})
	return f
}

func (f *findingProjectFixture) add(t *testing.T, d *DB, taskID int64, name, severity string) int64 {
	t.Helper()
	id, err := d.AddFinding(taskID, 0, f.vc, name, severity, "summary of "+name, "evidence", "tester", nil)
	if err != nil {
		t.Fatalf("AddFinding %s: %v", name, err)
	}
	return id
}

func (f *findingProjectFixture) total(t *testing.T, d *DB, extra FindingFilter) int {
	t.Helper()
	extra.VulnClass = f.vc
	_, total, err := d.ListFindingsPage(extra, 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	return total
}

// A finding takes the project of the task that recorded it, by either insert
// path, and keeps it when that task is deleted; it loses it only when the
// project is deleted.
func TestFindingTakesTheProjectOfItsTask(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	ctx := context.Background()
	f := newFindingProjectFixture(t, d)

	recorded, err := d.Exploration(f.task.ExplorationID).RecordFinding(ctx, RecordFindingInput{
		TaskID: f.task.ID, ExplorationID: f.task.ExplorationID, VulnClass: f.vc,
		Name: "Recorded for the project", Severity: "High", Summary: "recorded summary", Evidence: "poc", Worker: "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	added := f.add(t, d, f.task.ID, "Added for the project", "critical")
	bare := f.add(t, d, f.bare.ID, "Task without a project", "high")
	orphan := f.add(t, d, 0, "No task at all", "low")

	for _, tc := range []struct {
		id      int64
		project *Project
	}{{recorded.FindingID, f.project}, {added, f.project}, {bare, nil}, {orphan, nil}} {
		got, err := d.GetFinding(tc.id)
		if err != nil || got == nil {
			t.Fatalf("GetFinding %d = %+v, %v", tc.id, got, err)
		}
		if tc.project == nil {
			if got.ProjectID != nil || got.ProjectName != "" {
				t.Fatalf("finding %d has project %v %q, want none", tc.id, got.ProjectID, got.ProjectName)
			}
			continue
		}
		if got.ProjectID == nil || *got.ProjectID != tc.project.ID || got.ProjectName != tc.project.Name {
			t.Fatalf("finding %d has project %v %q, want %d %q", tc.id, got.ProjectID, got.ProjectName, tc.project.ID, tc.project.Name)
		}
	}

	// The project filter narrows to one project or to the findings without one.
	if total := f.total(t, d, FindingFilter{Project: fmt.Sprint(f.project.ID)}); total != 2 {
		t.Fatalf("findings of the project = %d, want 2", total)
	}
	if total := f.total(t, d, FindingFilter{Project: FindingNoProject}); total != 2 {
		t.Fatalf("findings without a project = %d, want 2", total)
	}
	if total := f.total(t, d, FindingFilter{}); total != 4 {
		t.Fatalf("findings without a project filter = %d, want 4", total)
	}

	// The project counts its findings by severity.
	counts, err := d.GetProject(ctx, f.project.ID)
	if err != nil || counts == nil || counts.Findings == nil || *counts.Findings != (ProjectFindingCounts{Total: 2, Critical: 1, High: 1}) {
		t.Fatalf("findings of the project = %+v, %v; want 2 (1 critical, 1 high)", counts, err)
	}

	// Deleting the task keeps its findings, and with them the project.
	if err := d.DeleteTask(f.task.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.GetFinding(added); got == nil || got.TaskID != nil || got.ProjectID == nil || *got.ProjectID != f.project.ID {
		t.Fatalf("finding kept after its task was deleted = %+v; want no task and the project kept", got)
	}

	// Deleting the project keeps the findings and drops the link.
	if err := deleteProjectRow(d, f.project.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.GetFinding(recorded.FindingID); got == nil || got.ProjectID != nil || got.ProjectName != "" {
		t.Fatalf("finding after its project was deleted = %+v, want it kept without a project", got)
	}
	if total := f.total(t, d, FindingFilter{Project: FindingNoProject}); total != 4 {
		t.Fatalf("findings without a project = %d, want all 4", total)
	}
}

// Groups and the stats task dropdown name the one project every finding of the
// group has, and none when the findings have no project.
func TestFindingGroupsAndStatsNameTheProject(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()
	f := newFindingProjectFixture(t, d)
	f.add(t, d, f.task.ID, "Of the project", "high")
	f.add(t, d, f.bare.ID, "Of no project", "low")

	groups, _, _, err := d.ListFindingGroups(FindingFilter{VulnClass: f.vc}, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range groups {
		if group.TaskID == nil {
			continue
		}
		if *group.TaskID == f.task.ID {
			if group.ProjectID == nil || *group.ProjectID != f.project.ID || group.ProjectName != f.project.Name {
				t.Fatalf("the project's task group has project %v %q, want %d %q", group.ProjectID, group.ProjectName, f.project.ID, f.project.Name)
			}
			continue
		}
		if group.ProjectID != nil || group.ProjectName != "" {
			t.Fatalf("a group without a project names project %v %q", group.ProjectID, group.ProjectName)
		}
	}
	stats, err := d.FindingStats()
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range stats.Tasks {
		if option.ID != f.task.ID {
			continue
		}
		if option.ProjectID == nil || *option.ProjectID != f.project.ID || option.ProjectName != f.project.Name {
			t.Fatalf("the task option has project %v %q, want %d %q", option.ProjectID, option.ProjectName, f.project.ID, f.project.Name)
		}
	}
}

// describeFindingProject is the definition of the findings project link as
// PostgreSQL stores it: the column, its foreign key and the index.
func describeFindingProject(t *testing.T, d *DB) []string {
	t.Helper()
	rows, err := d.Query(`
		SELECT 'column '||column_name||' '||data_type||' nullable='||is_nullable
		  FROM information_schema.columns WHERE table_name = 'findings' AND column_name = 'project_id'
		UNION ALL
		SELECT 'constraint '||conname||' '||pg_get_constraintdef(oid)
		  FROM pg_constraint
		 WHERE conrelid = 'findings'::regclass AND pg_get_constraintdef(oid) LIKE '%project_id%'
		UNION ALL
		SELECT 'index '||indexdef FROM pg_indexes WHERE indexname = 'idx_findings_project'
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	return out
}

// Migration 0047 gives findings the project of their task: rows recorded before
// the column take it from a task that still has one, rows without such a task
// keep none, and the migrations replay over schema.sql without changing the
// definition.
func TestFindingsProjectMigration0047(t *testing.T) {
	dsn := scratchDSN(t, "findings_project_0047")

	d, err := Open(dsn)
	if err != nil {
		t.Fatalf("initial Open: %v", err)
	}
	project, err := d.CreateProject(context.Background(), ProjectInput{Name: "Migration 47"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := d.CreateTaskWithOptions("migration finding", "goal", TaskCreateOptions{ProjectID: project.ID})
	if err != nil {
		t.Fatal(err)
	}
	// Written the way a binary from before the migration did: no project column.
	// NULLIF turns the taskless row into no task, as the insert path does.
	const legacy = `INSERT INTO findings(task_id,node_id,vulnclass,name,severity,summary,evidence,worker,asset_ids)
		VALUES(NULLIF($1,0), NULL, $2, '', 'high', 'summary', 'evidence', 'tester', '[]') RETURNING id`
	var withProject, withoutProject int64
	if err := d.QueryRow(legacy, task.ID, "migration_47_with").Scan(&withProject); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(legacy, 0, "migration_47_without").Scan(&withoutProject); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`DROP INDEX IF EXISTS idx_findings_project`,
		`ALTER TABLE findings DROP COLUMN IF EXISTS project_id`,
		`DELETE FROM schema_migrations WHERE version >= 47`,
	} {
		if _, err := d.Exec(stmt); err != nil {
			t.Fatalf("remove what migration 0047 adds (%s): %v", stmt, err)
		}
	}
	d.Close()

	d2, err := Open(dsn)
	if err != nil {
		t.Fatalf("re-Open with migration 0047: %v", err)
	}
	defer d2.Close()
	fresh := describeFindingProject(t, d2)
	if len(fresh) != 3 {
		t.Fatalf("the findings project link reads as %d definitions (%q), want the column, its key and the index", len(fresh), strings.Join(fresh, "; "))
	}
	for _, tc := range []struct {
		id      int64
		project *int64
	}{{withProject, &project.ID}, {withoutProject, nil}} {
		got, err := d2.GetFinding(tc.id)
		if err != nil || got == nil {
			t.Fatalf("GetFinding %d = %+v, %v", tc.id, got, err)
		}
		if (got.ProjectID == nil) != (tc.project == nil) || (tc.project != nil && *got.ProjectID != *tc.project) {
			t.Fatalf("finding %d has project %v after the migration, want %v", tc.id, got.ProjectID, tc.project)
		}
	}

	// A database last migrated before the projects table: schema.sql builds the
	// link, then migrations 0043 to 0047 replay over it.
	migratedDSN := scratchDSN(t, "findings_project_migrated")
	base, err := openWithMigrations(migratedDSN, dreamerMigrationsThrough(t, 42))
	if err != nil {
		t.Fatalf("open with the migrations before the projects table: %v", err)
	}
	base.Close()
	migrated, err := Open(migratedDSN)
	if err != nil {
		t.Fatalf("migrate over the base schema: %v", err)
	}
	defer migrated.Close()
	if got := describeFindingProject(t, migrated); !reflect.DeepEqual(got, fresh) {
		t.Fatalf("the findings project link differs once the migrations replayed over schema.sql:\nfresh:\n%s\nmigrated:\n%s",
			strings.Join(fresh, "\n"), strings.Join(got, "\n"))
	}
}
