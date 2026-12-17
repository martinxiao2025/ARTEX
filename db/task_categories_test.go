package db

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTaskCategoryCRUDAndTaskAssignment(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanup below.
	t.Cleanup(func() { d.Close() })

	name := fmt.Sprintf("Category %d", time.Now().UnixNano())
	category, err := d.CreateTaskCategory(TaskCategoryInput{Name: "  " + strings.ReplaceAll(name, " ", "   ") + "  "})
	if err != nil {
		t.Fatal(err)
	}
	if category.Name != name {
		t.Fatalf("category name=%q, want %q", category.Name, name)
	}
	// A category created as a plain label carries no initialization info, and
	// its JSON columns read as empty values rather than null.
	if category.Description != "" || category.Goal != "" || category.TaskDefaults != (TaskCategoryDefaults{}) ||
		len(category.InterceptRules) != 0 || category.InterceptRules == nil ||
		len(category.ResourceFields) != 0 || category.ResourceFields == nil {
		t.Fatalf("plain category carries initialization info: %+v", category)
	}
	if _, err := d.CreateTaskCategory(TaskCategoryInput{Name: strings.ToUpper(name)}); !errors.Is(err, ErrTaskCategoryNameConflict) {
		t.Fatalf("duplicate error=%v, want %v", err, ErrTaskCategoryNameConflict)
	}

	task, err := d.CreateTaskWithOptions("categorized task", "goal", TaskCreateOptions{CategoryID: &category.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	loaded, err := d.GetTask(task.ID)
	if err != nil || loaded == nil || loaded.CategoryID == nil || *loaded.CategoryID != category.ID || loaded.CategoryName != name {
		t.Fatalf("categorized task=%+v err=%v", loaded, err)
	}

	renamed, err := d.PatchTaskCategory(category.ID, TaskCategoryPatch{Name: ptr(name + " renamed")})
	if err != nil {
		t.Fatal(err)
	}
	if renamed.TaskCount != 1 {
		t.Fatalf("renamed task count=%d, want 1", renamed.TaskCount)
	}
	loaded, _ = d.GetTask(task.ID)
	if loaded.CategoryName != renamed.Name {
		t.Fatalf("task category name=%q, want %q", loaded.CategoryName, renamed.Name)
	}

	if _, err := d.SetTaskCategory(task.ID, nil); err != nil {
		t.Fatal(err)
	}
	loaded, _ = d.GetTask(task.ID)
	if loaded.CategoryID != nil || loaded.CategoryName != "" {
		t.Fatalf("uncategorized task retained category: %+v", loaded)
	}
	if _, err := d.SetTaskCategory(task.ID, &category.ID); err != nil {
		t.Fatal(err)
	}
	deleted, err := d.DeleteTaskCategory(category.ID)
	if err != nil || !deleted {
		t.Fatalf("delete category=%v err=%v", deleted, err)
	}
	loaded, _ = d.GetTask(task.ID)
	if loaded.CategoryID != nil || loaded.CategoryName != "" {
		t.Fatalf("category deletion did not clear task: %+v", loaded)
	}
}

func TestTaskCategoryInitializationInfo(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanup below.
	t.Cleanup(func() { d.Close() })

	stamp := time.Now().UnixNano()
	name := fmt.Sprintf("Init category %d", stamp)
	enabled, seeded := true, false
	category, err := d.CreateTaskCategory(TaskCategoryInput{
		Name:           name,
		Description:    "  Preset description  ",
		Goal:           "  Preset goal  ",
		InterceptRules: []TaskInterceptRuleInput{{Enabled: true, Action: "block", Kind: "domain_suffix", Pattern: "example.com"}},
		TaskDefaults:   TaskCategoryDefaults{TaskMode: TaskModeCoverage, CoverageProfile: "web_api", CoverageEnabled: &enabled, SeedFirstIntent: &seeded, TimeoutSeconds: 3600},
		ResourceFields: []TaskCategoryResourceField{{Key: "repo_url", Required: true}, {Key: "deploy_urls"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := d.DeleteTaskCategory(category.ID)
		cleanupErr(t, "category", err)
	})

	// The text is trimmed; the rest is stored as given.
	if category.Description != "Preset description" || category.Goal != "Preset goal" {
		t.Fatalf("text=%q/%q", category.Description, category.Goal)
	}
	if len(category.InterceptRules) != 1 || category.InterceptRules[0].Pattern != "example.com" {
		t.Fatalf("intercept rules=%+v", category.InterceptRules)
	}
	if category.TaskDefaults.TaskMode != TaskModeCoverage || category.TaskDefaults.CoverageProfile != "web_api" ||
		category.TaskDefaults.CoverageEnabled == nil || !*category.TaskDefaults.CoverageEnabled ||
		category.TaskDefaults.SeedFirstIntent == nil || *category.TaskDefaults.SeedFirstIntent ||
		category.TaskDefaults.TimeoutSeconds != 3600 {
		t.Fatalf("task defaults=%+v", category.TaskDefaults)
	}
	if !slices.Equal(category.ResourceFields, []TaskCategoryResourceField{{Key: "repo_url", Required: true}, {Key: "deploy_urls"}}) {
		t.Fatalf("resource fields=%+v", category.ResourceFields)
	}

	// The list and the single read return the same initialization info.
	listed, err := d.ListTaskCategories()
	if err != nil {
		t.Fatal(err)
	}
	var found *TaskCategory
	for _, item := range listed {
		if item.ID == category.ID {
			found = item
		}
	}
	if found == nil || found.Description != category.Description || len(found.InterceptRules) != 1 ||
		found.TaskDefaults.TimeoutSeconds != 3600 || len(found.ResourceFields) != 2 {
		t.Fatalf("listed category=%+v", found)
	}
	if single, err := d.GetTaskCategory(category.ID); err != nil || single == nil || single.Goal != category.Goal {
		t.Fatalf("GetTaskCategory=%+v err=%v", single, err)
	}

	// A patch that leaves a field out keeps its stored value.
	patched, err := d.PatchTaskCategory(category.ID, TaskCategoryPatch{Name: ptr(name + " renamed")})
	if err != nil {
		t.Fatal(err)
	}
	if patched.Name != name+" renamed" || patched.Description != category.Description || patched.Goal != category.Goal ||
		len(patched.InterceptRules) != 1 || patched.TaskDefaults.TimeoutSeconds != 3600 || len(patched.ResourceFields) != 2 {
		t.Fatalf("name-only patch changed the initialization info: %+v", patched)
	}

	// Explicit empty values clear the info: the text as a pair, the rules, the
	// defaults and the resource fields each on their own.
	patched, err = d.PatchTaskCategory(category.ID, TaskCategoryPatch{
		Description:       ptr(""),
		Goal:              ptr(""),
		SetInterceptRules: true,
		SetTaskDefaults:   true,
		SetResourceFields: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if patched.Description != "" || patched.Goal != "" || len(patched.InterceptRules) != 0 ||
		patched.TaskDefaults != (TaskCategoryDefaults{}) || len(patched.ResourceFields) != 0 ||
		patched.InterceptRules == nil || patched.ResourceFields == nil {
		t.Fatalf("cleared category=%+v", patched)
	}

	// Invalid input changes nothing. Each case is refused with
	// ErrTaskCategoryInvalid and the category reads as before.
	refused := func(label string, err error) {
		t.Helper()
		if !errors.Is(err, ErrTaskCategoryInvalid) {
			t.Fatalf("%s: error=%v, want %v", label, err, ErrTaskCategoryInvalid)
		}
		after, err := d.GetTaskCategory(category.ID)
		if err != nil || after == nil || after.Name != patched.Name {
			t.Fatalf("%s: category after refusal=%+v err=%v", label, after, err)
		}
	}
	_, err = d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Half %d", stamp), Description: "no goal"})
	refused("half text on create", err)
	_, err = d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Half %d", stamp), Goal: "no description"})
	refused("other half on create", err)
	_, err = d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Long %d", stamp),
		Description: strings.Repeat("x", MaxTaskCategoryTextRunes+1), Goal: "goal"})
	refused("overlong description", err)
	_, err = d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Key %d", stamp),
		ResourceFields: []TaskCategoryResourceField{{Key: "repo_url"}, {Key: "production"}}})
	refused("unknown project resource", err)
	_, err = d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Twice %d", stamp),
		ResourceFields: []TaskCategoryResourceField{{Key: "repo_url"}, {Key: "repo_url", Required: true}}})
	refused("project resource listed twice", err)
	for label, defaults := range map[string]TaskCategoryDefaults{
		"unknown task mode":             {TaskMode: "turbo"},
		"unknown coverage profile":      {TaskMode: TaskModeCoverage, CoverageProfile: "everything"},
		"profile without coverage mode": {CoverageProfile: "web_api"},
		"negative timeout":              {TimeoutSeconds: -1},
		"timeout over one year":         {TimeoutSeconds: MaxTaskCategoryTimeoutSeconds + 1},
	} {
		_, err = d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Defaults %d", stamp), TaskDefaults: defaults})
		refused(label, err)
	}
	_, err = d.PatchTaskCategory(category.ID, TaskCategoryPatch{})
	refused("empty patch", err)
	_, err = d.PatchTaskCategory(category.ID, TaskCategoryPatch{Goal: ptr(strings.Repeat("x", MaxTaskCategoryTextRunes+1))})
	refused("overlong goal", err)
	_, err = d.PatchTaskCategory(category.ID, TaskCategoryPatch{SetResourceFields: true,
		ResourceFields: []TaskCategoryResourceField{{Key: "scope"}}})
	refused("unknown project resource on patch", err)

	// One of the two texts alone would leave a half-filled preset. With both
	// supplied the pair is refused up front; with one alone the table check
	// decides against the stored other half.
	_, err = d.PatchTaskCategory(category.ID, TaskCategoryPatch{Description: ptr("full again"), Goal: ptr("")})
	refused("half text with both supplied", err)
	if _, err := d.PatchTaskCategory(category.ID, TaskCategoryPatch{Description: ptr("full again"), Goal: ptr("full again")}); err != nil {
		t.Fatal(err)
	}
	_, err = d.PatchTaskCategory(category.ID, TaskCategoryPatch{Description: ptr("")})
	if !errors.Is(err, ErrTaskCategoryInvalid) || !strings.Contains(err.Error(), "go together") {
		t.Fatalf("half text by a single-field patch: error=%v, want ErrTaskCategoryInvalid naming the pair", err)
	}
	if after, err := d.GetTaskCategory(category.ID); err != nil || after == nil || after.Description != "full again" {
		t.Fatalf("refused half text changed the category: %+v err=%v", after, err)
	}
	if _, err := d.PatchTaskCategory(1<<62, TaskCategoryPatch{Name: ptr("missing")}); !errors.Is(err, ErrTaskCategoryNotFound) {
		t.Fatalf("missing category error=%v, want %v", err, ErrTaskCategoryNotFound)
	}
}

// TestTaskCategoryInitMigration0044 runs migration 0044 against the pre-0044
// shape: every template becomes the category of its name, a category that
// already exists and is empty takes the template's info, and a second run
// changes nothing.
func TestTaskCategoryInitMigration0044(t *testing.T) {
	dsn := scratchDSN(t, "category_init_0044")

	d, err := Open(dsn)
	if err != nil {
		t.Fatalf("initial Open: %v", err)
	}
	stmts := []string{
		`INSERT INTO task_categories(name, nkey) VALUES ('Mig44 Empty', 'mig44 empty')`,
		`INSERT INTO task_templates(name, nkey, description, goal, intercept_rules)
		 VALUES ('Mig44 Fresh', 'mig44 fresh', 'Fresh description', 'Fresh goal',
		         '[{"enabled":true,"action":"block","kind":"domain_suffix","pattern":"example.com","note":""}]')`,
		`INSERT INTO task_templates(name, nkey, description, goal)
		 VALUES ('Mig44 Empty', 'mig44 empty', 'Empty description', 'Empty goal')`,
		`INSERT INTO task_templates(name, nkey, description, goal)
		 VALUES ('Mig44 Blank', 'mig44 blank', 'A template whose goal is blank', '   ')`,
		// A template named like a seeded type (0045): the fold runs first, and
		// the seed must leave the folded category alone.
		`INSERT INTO task_templates(name, nkey, description, goal)
		 VALUES ('渗透测试', '渗透测试', 'Template description', 'Template goal')`,
		`ALTER TABLE task_categories
		     DROP COLUMN IF EXISTS description, DROP COLUMN IF EXISTS goal, DROP COLUMN IF EXISTS intercept_rules,
		     DROP COLUMN IF EXISTS task_defaults, DROP COLUMN IF EXISTS resource_fields`,
		`DELETE FROM schema_migrations WHERE version >= 44`,
	}
	for _, stmt := range stmts {
		if _, err := d.Exec(stmt); err != nil {
			t.Fatalf("seed pre-0044 state (%s): %v", stmt, err)
		}
	}
	d.Close()

	d2, err := Open(dsn)
	if err != nil {
		t.Fatalf("re-Open with migration 0044: %v", err)
	}
	defer d2.Close()

	byName := func(d *DB, name string) *TaskCategory {
		t.Helper()
		categories, err := d.ListTaskCategories()
		if err != nil {
			t.Fatal(err)
		}
		for _, category := range categories {
			if category.Name == name {
				return category
			}
		}
		return nil
	}
	fresh := byName(d2, "Mig44 Fresh")
	if fresh == nil || fresh.Description != "Fresh description" || fresh.Goal != "Fresh goal" ||
		len(fresh.InterceptRules) != 1 || fresh.InterceptRules[0].Pattern != "example.com" ||
		fresh.TaskDefaults != (TaskCategoryDefaults{}) || len(fresh.ResourceFields) != 0 {
		t.Fatalf("template without a category: %+v", fresh)
	}
	empty := byName(d2, "Mig44 Empty")
	if empty == nil || empty.Description != "Empty description" || empty.Goal != "Empty goal" {
		t.Fatalf("empty category did not take its template's info: %+v", empty)
	}
	if blank := byName(d2, "Mig44 Blank"); blank != nil {
		t.Fatalf("a template with a blank goal was folded: %+v", blank)
	}
	var templates int
	if err := d2.QueryRow(`SELECT count(*) FROM task_templates`).Scan(&templates); err != nil || templates != 4 {
		t.Fatalf("task_templates rows=%d err=%v, want the 4 seeded ones kept", templates, err)
	}
	if pentest := byName(d2, "渗透测试"); pentest == nil || pentest.Description != "Template description" {
		t.Fatalf("the seed overwrote a category folded from a template: %+v", pentest)
	}
	// The table now keeps the pair of texts together for every writer.
	if _, err := d2.Exec(`INSERT INTO task_categories(name, nkey, description) VALUES ('Mig44 Half', 'mig44 half', 'only half')`); err == nil {
		t.Fatal("the table accepted a category with a description and no goal")
	}

	// A second run leaves a category the operator has edited alone, and creates
	// no duplicate.
	if _, err := d2.Exec(`UPDATE task_categories SET description='Operator text' WHERE nkey='mig44 fresh'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d2.Exec(`DELETE FROM schema_migrations WHERE version >= 44`); err != nil {
		t.Fatal(err)
	}
	d2.Close()

	d3, err := Open(dsn)
	if err != nil {
		t.Fatalf("second re-Open: %v", err)
	}
	defer d3.Close()
	if fresh = byName(d3, "Mig44 Fresh"); fresh == nil || fresh.Description != "Operator text" || fresh.Goal != "Fresh goal" {
		t.Fatalf("second run overwrote an edited category: %+v", fresh)
	}
	if empty = byName(d3, "Mig44 Empty"); empty == nil || empty.Goal != "Empty goal" {
		t.Fatalf("second run changed a filled category: %+v", empty)
	}
	// Exactly the two folded test categories remain: no duplicate from the second
	// run, and the refused half-filled row never existed.
	var folded int
	if err := d3.QueryRow(`SELECT count(*) FROM task_categories WHERE name LIKE 'Mig44%'`).Scan(&folded); err != nil || folded != 2 {
		t.Fatalf("folded test categories after the second run=%d err=%v, want Mig44 Fresh and Mig44 Empty only", folded, err)
	}
}

// TestTaskCategorySeedMigration0045 checks the task categories an installation
// starts with: all seven exist with info the store accepts, the seed neither
// duplicates itself nor overwrites an edit on a second run, and its name keys
// are the ones the store computes.
func TestTaskCategorySeedMigration0045(t *testing.T) {
	dsn := scratchDSN(t, "category_seed_0045")

	d, err := Open(dsn)
	if err != nil {
		t.Fatalf("initial Open: %v", err)
	}
	want := map[string]struct {
		defaults TaskCategoryDefaults
		fields   []TaskCategoryResourceField
	}{
		"静态应用安全测试（SAST）":     {fields: []TaskCategoryResourceField{{Key: "repo_url", Required: true}, {Key: "repo_ref"}, {Key: "package_name"}}},
		"软件成分分析（SCA）/ 包引用扫描": {fields: []TaskCategoryResourceField{{Key: "repo_url", Required: true}, {Key: "repo_ref"}}},
		"动态应用安全测试（DAST）": {
			defaults: TaskCategoryDefaults{TaskMode: TaskModeCoverage, CoverageProfile: "web_api"},
			fields:   []TaskCategoryResourceField{{Key: "deploy_urls", Required: true}, {Key: "prod_urls"}},
		},
		"交互式应用安全测试（IAST）":       {fields: []TaskCategoryResourceField{{Key: "deploy_urls", Required: true}, {Key: "repo_url"}, {Key: "prod_urls"}}},
		"机密扫描（Secret Scanning）": {fields: []TaskCategoryResourceField{{Key: "repo_url", Required: true}, {Key: "repo_ref"}}},
		"API 安全测试": {
			defaults: TaskCategoryDefaults{TaskMode: TaskModeCoverage, CoverageProfile: "web_api"},
			fields:   []TaskCategoryResourceField{{Key: "deploy_urls", Required: true}, {Key: "prod_urls"}},
		},
		"渗透测试": {fields: []TaskCategoryResourceField{{Key: "deploy_urls", Required: true}, {Key: "prod_urls"}, {Key: "package_name"}}},
	}
	categories, err := d.ListTaskCategories()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, category := range categories {
		expected, seeded := want[category.Name]
		if !seeded {
			continue
		}
		seen[category.Name] = true
		// The info round-trips through the store's own validators, so a task
		// created from the category passes the checks a direct write would.
		if _, _, err := normalizeTaskCategoryText(category.Description, category.Goal); err != nil {
			t.Fatalf("seed %q text: %v", category.Name, err)
		}
		if _, err := normalizeTaskCategoryDefaults(category.TaskDefaults); err != nil {
			t.Fatalf("seed %q task defaults: %v", category.Name, err)
		}
		if _, err := normalizeTaskCategoryResourceFields(category.ResourceFields); err != nil {
			t.Fatalf("seed %q resource fields: %v", category.Name, err)
		}
		if category.TaskDefaults != expected.defaults || !slices.Equal(category.ResourceFields, expected.fields) {
			t.Fatalf("seed %q defaults=%+v resource fields=%+v, want %+v and %+v",
				category.Name, category.TaskDefaults, category.ResourceFields, expected.defaults, expected.fields)
		}
	}
	for name := range want {
		if !seen[name] {
			t.Fatalf("seeded category %q is missing", name)
		}
	}
	// The seed's name key is the one the store computes: a type that exists is
	// reported as a conflict, whatever the case of its Latin letters.
	for _, name := range []string{"API 安全测试", "静态应用安全测试（sast）", "机密扫描（Secret Scanning）"} {
		if _, err := d.CreateTaskCategory(TaskCategoryInput{Name: name}); !errors.Is(err, ErrTaskCategoryNameConflict) {
			t.Fatalf("create %q error=%v, want %v", name, err, ErrTaskCategoryNameConflict)
		}
	}

	// An edited category survives a second run, which adds nothing.
	if _, err := d.Exec(`UPDATE task_categories SET description='Operator text' WHERE nkey='api 安全测试'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`DELETE FROM schema_migrations WHERE version >= 45`); err != nil {
		t.Fatal(err)
	}
	d.Close()

	d2, err := Open(dsn)
	if err != nil {
		t.Fatalf("second re-Open: %v", err)
	}
	defer d2.Close()
	var rows, distinct int
	if err := d2.QueryRow(`SELECT count(*), count(DISTINCT nkey) FROM task_categories`).Scan(&rows, &distinct); err != nil || rows != len(want) || distinct != len(want) {
		t.Fatalf("categories after the second run: rows=%d distinct=%d err=%v, want %d", rows, distinct, err, len(want))
	}
	var description string
	if err := d2.QueryRow(`SELECT description FROM task_categories WHERE nkey='api 安全测试'`).Scan(&description); err != nil || description != "Operator text" {
		t.Fatalf("second run overwrote an edit: description=%q err=%v", description, err)
	}
}

func ptr[T any](value T) *T { return &value }

func TestCreateTaskRejectsMissingCategoryAtomically(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	defer d.Close()

	missing := int64(1 << 62)
	description := fmt.Sprintf("missing-category-%d", time.Now().UnixNano())
	if _, err := d.CreateTaskWithOptions(description, "goal", TaskCreateOptions{CategoryID: &missing}); !errors.Is(err, ErrTaskCategoryNotFound) {
		t.Fatalf("create error=%v, want %v", err, ErrTaskCategoryNotFound)
	}
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM explorations WHERE description=$1`, description).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("failed create leaked %d exploration rows", count)
	}
}

func TestSetTasksCategoryBatch(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanups below.
	t.Cleanup(func() { d.Close() })

	stamp := time.Now().UnixNano()
	category, err := d.CreateTaskCategory(TaskCategoryInput{Name: fmt.Sprintf("Batch %d", stamp)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := d.DeleteTaskCategory(category.ID)
		cleanupErr(t, "category", err)
	})

	ids := make([]int64, 0, 3)
	for i := range 3 {
		task, err := d.CreateTaskWithOptions(fmt.Sprintf("batch-move-%d-%d", stamp, i), "goal", TaskCreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
		ids = append(ids, task.ID)
	}

	// A deleted id must not abort the move for the surviving tasks; it is simply
	// absent from the returned slice so the caller can report it.
	missing := int64(1 << 62)
	updated, moved, err := d.SetTasksCategory(append(append([]int64{}, ids...), missing), &category.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != len(ids) {
		t.Fatalf("updated=%v, want the %d live ids only", updated, len(ids))
	}
	if moved == nil || moved.TaskCount != len(ids) {
		t.Fatalf("category=%+v, want task_count=%d", moved, len(ids))
	}
	for _, id := range ids {
		loaded, err := d.GetTask(id)
		if err != nil || loaded.CategoryID == nil || *loaded.CategoryID != category.ID {
			t.Fatalf("task %d not moved: %+v err=%v", id, loaded, err)
		}
	}

	// A nil category clears the assignment for the whole batch.
	updated, moved, err = d.SetTasksCategory(ids, nil)
	if err != nil || len(updated) != len(ids) || moved != nil {
		t.Fatalf("clear updated=%v category=%+v err=%v", updated, moved, err)
	}
	for _, id := range ids {
		loaded, _ := d.GetTask(id)
		if loaded.CategoryID != nil || loaded.CategoryName != "" {
			t.Fatalf("task %d still categorized: %+v", id, loaded)
		}
	}
}

func TestSetTasksCategoryRejectsBadInputAtomically(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	// Registered FIRST so it runs LAST, after the row cleanup below.
	t.Cleanup(func() { d.Close() })

	stamp := time.Now().UnixNano()
	task, err := d.CreateTaskWithOptions(fmt.Sprintf("batch-reject-%d", stamp), "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })

	missingCategory := int64(1 << 62)
	if _, _, err := d.SetTasksCategory([]int64{task.ID}, &missingCategory); !errors.Is(err, ErrTaskCategoryNotFound) {
		t.Fatalf("missing category error=%v, want %v", err, ErrTaskCategoryNotFound)
	}
	if _, _, err := d.SetTasksCategory(nil, nil); !errors.Is(err, ErrTaskCategoryInvalid) {
		t.Fatalf("empty ids error=%v, want %v", err, ErrTaskCategoryInvalid)
	}
	oversized := make([]int64, MaxTaskCategoryBatchSize+1)
	for i := range oversized {
		oversized[i] = task.ID
	}
	if _, _, err := d.SetTasksCategory(oversized, nil); !errors.Is(err, ErrTaskCategoryInvalid) {
		t.Fatalf("oversized error=%v, want %v", err, ErrTaskCategoryInvalid)
	}
	// The rejected calls must leave the task untouched.
	loaded, _ := d.GetTask(task.ID)
	if loaded.CategoryID != nil {
		t.Fatalf("rejected batch mutated task: %+v", loaded)
	}
}
