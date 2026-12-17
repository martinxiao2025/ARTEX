package db

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// deployedProject is a project that carries what a deployed-system category
// expects: a repository, a deployed address and a package name.
func deployedProject(t *testing.T, d *DB, name string) *Project {
	t.Helper()
	project, err := d.CreateProject(context.Background(), ProjectInput{
		Name:        name,
		Description: "the billing system",
		Resources: ProjectResources{
			RepoURL:     "git@gitlab.example.com:acme/billing",
			DeployURLs:  []string{"https://203.0.113.10:8443/", "billing.example.invalid"},
			PackageName: "com.example.billing",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "project", deleteProjectRow(d, project.ID)) })
	return project
}

func deleteProjectRow(d *DB, id int64) error {
	_, err := d.Exec(`DELETE FROM projects WHERE id=$1`, id)
	return err
}

func countRows(t *testing.T, d *DB, table string) int {
	t.Helper()
	var n int
	if err := d.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A task created for a project records the project, and the scope declared at
// creation is written the way an operator's scope row is: approved, source
// manual, inside the task's transaction.
func TestCreateTaskWithProjectAndScope(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanup below.
	t.Cleanup(func() { d.Close() })

	stamp := time.Now().UnixNano()
	category, err := d.CreateTaskCategory(TaskCategoryInput{
		Name:           fmt.Sprintf("Deployed %d", stamp),
		Description:    "One deployed system.",
		Goal:           "Assess it.",
		ResourceFields: []TaskCategoryResourceField{{Key: "deploy_urls", Required: true}, {Key: "repo_url"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := d.DeleteTaskCategory(category.ID)
		cleanupErr(t, "category", err)
	})
	project := deployedProject(t, d, fmt.Sprintf("Billing %d", stamp))

	categoryID := category.ID
	task, err := d.CreateTaskWithOptions("billing assessment", "goal", TaskCreateOptions{
		CategoryID: &categoryID,
		ProjectID:  project.ID,
		ScopeEntries: []TaskScopeEntry{
			{Kind: "ip", Value: " 203.0.113.10 "},
			{Kind: "subdomain", Value: "billing.example.invalid"},
			{Kind: "app", Value: "Com.Example.Billing"},
			{Kind: "subdomain", Value: "billing.example.invalid"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })

	if task.ProjectID == nil || *task.ProjectID != project.ID || task.ProjectName != project.Name {
		t.Fatalf("returned task project = %v %q, want %d %q", task.ProjectID, task.ProjectName, project.ID, project.Name)
	}
	loaded, err := d.GetTask(task.ID)
	if err != nil || loaded == nil || loaded.ProjectID == nil || *loaded.ProjectID != project.ID || loaded.ProjectName != project.Name {
		t.Fatalf("loaded task project: task=%+v err=%v", loaded, err)
	}
	if loaded.CategoryID == nil || *loaded.CategoryID != category.ID {
		t.Fatalf("category of the task = %v, want %d", loaded.CategoryID, category.ID)
	}
	listed, err := d.ListTasks()
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(listed, func(item *Task) bool { return item.ID == task.ID }); i < 0 ||
		listed[i].ProjectID == nil || *listed[i].ProjectID != project.ID || listed[i].ProjectName != project.Name {
		t.Fatalf("task as listed carries no project: %+v", listed[i])
	}

	scopes, err := d.Assets().ListTaskScope(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(scopes) != 3 {
		t.Fatalf("scope rows = %+v, want three (the duplicate is dropped)", scopes)
	}
	for _, row := range scopes {
		if !row.ApprovedByOperator || row.Source != "manual" || row.Reason != "project: "+project.Name {
			t.Fatalf("scope row not written as an operator row: %+v", row)
		}
	}
	byKind := map[string]TaskScope{}
	for _, row := range scopes {
		byKind[row.Kind] = row
	}
	if ip := byKind["ip"]; ip.Net != "203.0.113.10/32" {
		t.Fatalf("ip row = %+v, want the single-host network", ip)
	}
	if sub := byKind["subdomain"]; sub.Domain != "billing.example.invalid" {
		t.Fatalf("subdomain row = %+v", sub)
	}
	if app := byKind["app"]; app.Value != "com.example.billing" {
		t.Fatalf("app row = %+v, want the normalized package name", app)
	}
	// Declared scope is scope: the automatic target gate is on.
	if !loaded.TargetGate {
		t.Fatal("target gate is off although scope was declared")
	}

	// A task created by a path that declares no scope gets none, project or not.
	plain, err := d.CreateTaskWithOptions("plain task", "goal", TaskCreateOptions{ProjectID: project.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(plain.ID)) })
	if scopes, err := d.Assets().ListTaskScope(plain.ID); err != nil || len(scopes) != 0 {
		t.Fatalf("scope of a task created without scope entries = %+v, %v", scopes, err)
	}
	if plain.TargetGate {
		t.Fatal("target gate is on although nothing was declared")
	}
}

// Nothing is written when the project, the declared scope or the category's
// required project resources are wrong.
func TestCreateTaskProjectRefusals(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanup below.
	t.Cleanup(func() { d.Close() })

	stamp := time.Now().UnixNano()
	category, err := d.CreateTaskCategory(TaskCategoryInput{
		Name:           fmt.Sprintf("Needs deploy %d", stamp),
		Description:    "One deployed system.",
		Goal:           "Assess it.",
		ResourceFields: []TaskCategoryResourceField{{Key: "deploy_urls", Required: true}, {Key: "repo_url", Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := d.DeleteTaskCategory(category.ID)
		cleanupErr(t, "category", err)
	})
	deployed := deployedProject(t, d, fmt.Sprintf("Deployed %d", stamp))
	bare, err := d.CreateProject(context.Background(), ProjectInput{Name: fmt.Sprintf("Bare %d", stamp)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "project", deleteProjectRow(d, bare.ID)) })
	categoryID := category.ID
	unknown := int64(1 << 40)

	cases := map[string]struct {
		opts TaskCreateOptions
		want error
	}{
		"unknown project":              {TaskCreateOptions{ProjectID: unknown}, ErrProjectNotFound},
		"category needs a project":     {TaskCreateOptions{CategoryID: &categoryID}, ErrTaskCategoryResourcesMissing},
		"project lacks a resource":     {TaskCreateOptions{CategoryID: &categoryID, ProjectID: bare.ID}, ErrTaskCategoryResourcesMissing},
		"unsupported scope kind":       {TaskCreateOptions{ScopeEntries: []TaskScopeEntry{{Kind: "company", Value: "1"}}}, ErrTaskScopeInvalid},
		"empty scope value":            {TaskCreateOptions{ScopeEntries: []TaskScopeEntry{{Kind: "ip", Value: "  "}}}, ErrTaskScopeInvalid},
		"scope value the path refuses": {TaskCreateOptions{ScopeEntries: []TaskScopeEntry{{Kind: "ip", Value: "not-an-address"}}}, ErrTaskScopeInvalid},
		"too many scope entries":       {TaskCreateOptions{ScopeEntries: repeatScope(MaxTaskScopeEntries + 1)}, ErrTaskScopeInvalid},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tasks, explorations := countRows(t, d, "tasks"), countRows(t, d, "explorations")
			_, err := d.CreateTaskWithOptions("refused task", "goal", tc.opts)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if countRows(t, d, "tasks") != tasks || countRows(t, d, "explorations") != explorations {
				t.Fatal("a refused creation left a task or an exploration behind")
			}
		})
	}

	// The same category passes with a project that carries both resources.
	task, err := d.CreateTaskWithOptions("deployed task", "goal", TaskCreateOptions{CategoryID: &categoryID, ProjectID: deployed.ID})
	if err != nil {
		t.Fatalf("a project with the required resources was refused: %v", err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	// The refusal names what is missing.
	_, err = d.CreateTaskWithOptions("refused task", "goal", TaskCreateOptions{CategoryID: &categoryID, ProjectID: bare.ID})
	if err == nil || !strings.Contains(err.Error(), "deploy_urls, repo_url") {
		t.Fatalf("refusal does not name the missing resources: %v", err)
	}
}

func repeatScope(n int) []TaskScopeEntry {
	out := make([]TaskScopeEntry, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, TaskScopeEntry{Kind: "ip", Value: fmt.Sprintf("203.0.113.%d", i)})
	}
	return out
}

// Migration 0046 gives tasks a project link. Deleting the project keeps the task
// and only drops the link, and applying the migration again changes nothing.
// schema.sql carries the same DDL as migrations 0043 and 0046, so each must
// replay over what the other built without changing a definition.
func TestTasksProjectMigration0046(t *testing.T) {
	dsn := scratchDSN(t, "tasks_project_0046")

	// describe is the whole definition of the project schema: columns, constraints,
	// indexes and triggers, as PostgreSQL stores it.
	describe := func(d *DB) []string {
		t.Helper()
		rows, err := d.Query(`
			SELECT 'column '||table_name||'.'||column_name||' '||data_type||' nullable='||is_nullable
			  FROM information_schema.columns
			 WHERE table_name = 'projects' OR (table_name = 'tasks' AND column_name = 'project_id')
			UNION ALL
			SELECT 'constraint '||conrelid::regclass::text||'.'||conname||' '||pg_get_constraintdef(oid)
			  FROM pg_constraint
			 WHERE conrelid = 'projects'::regclass
			    OR (conrelid = 'tasks'::regclass AND pg_get_constraintdef(oid) LIKE '%project_id%')
			UNION ALL
			SELECT 'index '||indexdef FROM pg_indexes
			 WHERE tablename = 'projects' OR indexname = 'idx_tasks_project'
			UNION ALL
			SELECT 'trigger '||tgname FROM pg_trigger
			 WHERE tgrelid = 'projects'::regclass AND NOT tgisinternal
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

	d, err := Open(dsn)
	if err != nil {
		t.Fatalf("initial Open: %v", err)
	}
	for _, stmt := range []string{
		`DROP INDEX IF EXISTS idx_tasks_project`,
		`ALTER TABLE tasks DROP COLUMN IF EXISTS project_id`,
		`DELETE FROM schema_migrations WHERE version >= 46`,
	} {
		if _, err := d.Exec(stmt); err != nil {
			t.Fatalf("remove what migration 0046 adds (%s): %v", stmt, err)
		}
	}
	d.Close()

	d2, err := Open(dsn)
	if err != nil {
		t.Fatalf("re-Open with migration 0046: %v", err)
	}
	defer d2.Close()

	var dataType string
	if err := d2.QueryRow(`SELECT data_type FROM information_schema.columns WHERE table_name='tasks' AND column_name='project_id'`).Scan(&dataType); err != nil || dataType != "bigint" {
		t.Fatalf("tasks.project_id after migration 0046: type %q, err %v", dataType, err)
	}
	fresh := describe(d2)
	if len(fresh) < 12 {
		t.Fatalf("the project schema reads as %d definitions, which is too few", len(fresh))
	}
	// The scratch database is this test's own, so nothing needs a cleanup.
	project, err := d2.CreateProject(context.Background(), ProjectInput{
		Name: "Migration 46", Resources: ProjectResources{DeployURLs: []string{"203.0.113.10"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	task, err := d2.CreateTaskWithOptions("migration task", "goal", TaskCreateOptions{ProjectID: project.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := deleteProjectRow(d2, project.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err := d2.GetTask(task.ID)
	if err != nil || loaded == nil || loaded.ProjectID != nil || loaded.ProjectName != "" {
		t.Fatalf("task after its project was deleted = %+v, %v; want it kept and unlinked", loaded, err)
	}
	if _, err := d2.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID); err != nil {
		t.Fatal(err)
	}

	d2.Close()
	d3, err := Open(dsn)
	if err != nil {
		t.Fatalf("second Open replays nothing and must succeed: %v", err)
	}
	d3.Close()

	// A database last migrated before the projects table: schema.sql builds them,
	// then migrations 0043 to 0046 replay over what it built.
	migratedDSN := scratchDSN(t, "tasks_project_migrated")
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
	if got := describe(migrated); !reflect.DeepEqual(got, fresh) {
		t.Fatalf("the project schema differs once the migrations replayed over schema.sql:\nfresh:\n%s\nmigrated:\n%s",
			strings.Join(fresh, "\n"), strings.Join(got, "\n"))
	}
}

// The project link is part of the archived task row: it comes back with the
// task, and is dropped with a warning when the project was deleted meanwhile.
// The archived findings come back with the same project as their task.
func TestArchiveRestoreKeepsProjectLink(t *testing.T) {
	d := openTargetDB(t)
	ctx := context.Background()
	project := deployedProject(t, d, fmt.Sprintf("Archived %d", time.Now().UnixNano()))
	task := targetTask(t, d, TaskCreateOptions{ProjectID: project.ID})
	const vulnclass = "__archive_project__"
	finding, err := d.Exploration(task.ExplorationID).RecordFinding(ctx, RecordFindingInput{
		TaskID: task.ID, ExplorationID: task.ExplorationID, VulnClass: vulnclass,
		Name: "Finding of an archived project", Severity: "high", Summary: "summary", Evidence: "poc", Worker: "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Restoring leaves the task and its finding behind; the finding outlives the
	// task's cleanup, so it is removed on its own.
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM findings WHERE vulnclass=$1`, vulnclass) })
	projectOf := func(what string, kept bool) {
		t.Helper()
		got, err := d.GetFinding(finding.FindingID)
		if err != nil || got == nil {
			t.Fatalf("finding %s = %+v, %v", what, got, err)
		}
		hasProject := got.ProjectID != nil && *got.ProjectID == project.ID && got.ProjectName == project.Name
		if hasProject != kept {
			t.Fatalf("finding %s has project %v %q, want the project kept = %v", what, got.ProjectID, got.ProjectName, kept)
		}
	}

	archiveID, snapshot, records := archiveTargetTask(t, d, task.ID)
	if _, err := d.QueueTaskArchiveRestore(archiveID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ClaimTaskArchiveJob(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := d.RestoreTaskArchiveWithLLMRecords(archiveID, snapshot, 0, bytes.NewReader(records.Bytes())); err != nil {
		t.Fatal(err)
	}
	if err := d.CompleteTaskArchiveRestore(archiveID); err != nil {
		t.Fatal(err)
	}
	live, err := d.GetTask(task.ID)
	if err != nil || live == nil || live.ProjectID == nil || *live.ProjectID != project.ID || live.ProjectName != project.Name {
		t.Fatalf("restored task project: task=%+v err=%v", live, err)
	}
	projectOf("restored with its project", true)

	archiveID, snapshot, records = archiveTargetTask(t, d, task.ID)
	if err := deleteProjectRow(d, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.QueueTaskArchiveRestore(archiveID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ClaimTaskArchiveJob(ctx); err != nil {
		t.Fatal(err)
	}
	warnings, err := d.RestoreTaskArchiveWithLLMRecords(archiveID, snapshot, 0, bytes.NewReader(records.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.CompleteTaskArchiveRestore(archiveID); err != nil {
		t.Fatal(err)
	}
	live, err = d.GetTask(task.ID)
	if err != nil || live == nil || live.ProjectID != nil || live.ProjectName != "" {
		t.Fatalf("restored task kept a deleted project: task=%+v err=%v", live, err)
	}
	if !slices.ContainsFunc(warnings, func(warning string) bool {
		return strings.Contains(warning, fmt.Sprintf("project %d has been deleted", project.ID))
	}) {
		t.Fatalf("warnings = %q, want the deleted project named", warnings)
	}
	// The archive still names the deleted project in its findings; the restore
	// must follow the task rather than refuse on the missing row.
	projectOf("restored after its project was deleted", false)
}
