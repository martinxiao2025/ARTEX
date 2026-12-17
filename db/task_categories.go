package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
)

const MaxTaskCategoryNameRunes = 80

// MaxTaskCategoryBatchSize bounds one batch move so a single request cannot lock
// an unbounded number of task rows.
const MaxTaskCategoryBatchSize = 100

// MaxTaskCategoryTextRunes bounds the description and the goal of a category's
// initialization info.
const MaxTaskCategoryTextRunes = 16000

// MaxTaskCategoryTimeoutSeconds bounds the task timeout a category presets at
// one year, so a wrong unit in a client cannot become an unbounded deadline.
const MaxTaskCategoryTimeoutSeconds = 365 * 24 * 60 * 60

var (
	ErrTaskCategoryInvalid      = errors.New("invalid task category")
	ErrTaskCategoryNameConflict = errors.New("task category name already exists")
	ErrTaskCategoryNotFound     = errors.New("task category not found")
	ErrTaskCategoryTaskNotFound = errors.New("task not found")
)

// TaskCategory is a grouping label for tasks that can also carry the
// initialization info of one kind of task. The info is copied into the
// create-task form when the category is chosen and reaches a task no other way,
// so editing a category never changes an existing task (migration 0044).
type TaskCategory struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	NKey      string `json:"-"`
	TaskCount int    `json:"task_count"`
	// Description and Goal are the text a new task of this kind starts from.
	// Both are empty for a category that only groups tasks.
	Description    string                      `json:"description"`
	Goal           string                      `json:"goal"`
	InterceptRules []TaskInterceptRuleInput    `json:"intercept_rules"`
	TaskDefaults   TaskCategoryDefaults        `json:"task_defaults"`
	ResourceFields []TaskCategoryResourceField `json:"resource_fields"`
	CreatedAt      time.Time                   `json:"created_at"`
	UpdatedAt      time.Time                   `json:"updated_at"`
}

// TaskCategoryDefaults are the task settings a category presets; one it leaves
// out keeps the task's own default. The approval switches (turbo, target_gate)
// are deliberately not among them: a task decides those itself.
type TaskCategoryDefaults struct {
	TaskMode        string `json:"task_mode,omitempty"`        // "" or "goal", or "coverage"
	CoverageProfile string `json:"coverage_profile,omitempty"` // a built-in profile, with task_mode coverage
	CoverageEnabled *bool  `json:"coverage_enabled,omitempty"`
	SeedFirstIntent *bool  `json:"seed_first_intent,omitempty"`
	TimeoutSeconds  int    `json:"timeout_seconds,omitempty"` // 0 = no limit
}

// TaskCategoryResourceField names one key of ProjectResourceKeys that a task of
// the category expects its project to carry.
type TaskCategoryResourceField struct {
	Key      string `json:"key"`
	Required bool   `json:"required"`
}

// TaskCategoryInput is the create payload after normalization.
type TaskCategoryInput struct {
	Name           string
	Description    string
	Goal           string
	InterceptRules []TaskInterceptRuleInput
	TaskDefaults   TaskCategoryDefaults
	ResourceFields []TaskCategoryResourceField
}

// TaskCategoryPatch changes only the fields flagged as set. Name, Description
// and Goal use non-nil pointers; the JSON columns use explicit Set flags, so a
// patch can store an empty rule list or no defaults at all.
type TaskCategoryPatch struct {
	Name              *string
	Description       *string
	Goal              *string
	SetInterceptRules bool
	InterceptRules    []TaskInterceptRuleInput
	SetTaskDefaults   bool
	TaskDefaults      TaskCategoryDefaults
	SetResourceFields bool
	ResourceFields    []TaskCategoryResourceField
}

// taskCategorySelect lists the columns scanTaskCategory reads, in its order:
// alias names the task_categories row and count is the expression that yields
// its number of live tasks.
func taskCategorySelect(alias, count string) string {
	prefix := alias + "."
	return strings.Join([]string{
		prefix + "id", prefix + "name", prefix + "nkey", count,
		prefix + "description", prefix + "goal", prefix + "intercept_rules", prefix + "task_defaults",
		prefix + "resource_fields", prefix + "created_at", prefix + "updated_at",
	}, ", ")
}

const (
	taskCategoryLiveCount = `count(task.id) FILTER (WHERE task.deleted_at IS NULL)`
	taskCategoryFrom      = ` FROM task_categories category LEFT JOIN tasks task ON task.category_id=category.id`
)

func scanTaskCategory(row interface{ Scan(...any) error }) (TaskCategory, error) {
	var category TaskCategory
	var rules, defaults, fields []byte
	if err := row.Scan(&category.ID, &category.Name, &category.NKey, &category.TaskCount,
		&category.Description, &category.Goal, &rules, &defaults, &fields,
		&category.CreatedAt, &category.UpdatedAt); err != nil {
		return category, err
	}
	category.InterceptRules = []TaskInterceptRuleInput{}
	category.ResourceFields = []TaskCategoryResourceField{}
	if len(rules) > 0 {
		if err := json.Unmarshal(rules, &category.InterceptRules); err != nil {
			return category, fmt.Errorf("category %d intercept rules: %w", category.ID, err)
		}
		if category.InterceptRules == nil {
			category.InterceptRules = []TaskInterceptRuleInput{}
		}
	}
	if len(fields) > 0 {
		if err := json.Unmarshal(fields, &category.ResourceFields); err != nil {
			return category, fmt.Errorf("category %d resource fields: %w", category.ID, err)
		}
		if category.ResourceFields == nil {
			category.ResourceFields = []TaskCategoryResourceField{}
		}
	}
	if len(defaults) > 0 {
		if err := json.Unmarshal(defaults, &category.TaskDefaults); err != nil {
			return category, fmt.Errorf("category %d task defaults: %w", category.ID, err)
		}
	}
	return category, nil
}

// marshalTaskCategoryInfo serializes a category's JSONB columns in the shape
// the table checks for: a list, an object and a list, never null.
func marshalTaskCategoryInfo(
	rules []TaskInterceptRuleInput,
	defaults TaskCategoryDefaults,
	fields []TaskCategoryResourceField,
) ([]byte, []byte, []byte, error) {
	if rules == nil {
		rules = []TaskInterceptRuleInput{}
	}
	if fields == nil {
		fields = []TaskCategoryResourceField{}
	}
	rulesJSON, err := json.Marshal(rules)
	if err != nil {
		return nil, nil, nil, err
	}
	defaultsJSON, err := json.Marshal(defaults)
	if err != nil {
		return nil, nil, nil, err
	}
	fieldsJSON, err := json.Marshal(fields)
	return rulesJSON, defaultsJSON, fieldsJSON, err
}

func normalizeTaskCategoryName(name string) (string, string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", "", fmt.Errorf("%w: name is required", ErrTaskCategoryInvalid)
	}
	if utf8.RuneCountInString(name) > MaxTaskCategoryNameRunes {
		return "", "", fmt.Errorf("%w: name exceeds %d characters", ErrTaskCategoryInvalid, MaxTaskCategoryNameRunes)
	}
	return name, strings.ToLower(name), nil
}

// checkTaskCategoryTextPair keeps the description and the goal together: a
// category presets both or only groups tasks.
func checkTaskCategoryTextPair(description, goal string) error {
	if (description == "") != (goal == "") {
		return fmt.Errorf("%w: description and goal go together", ErrTaskCategoryInvalid)
	}
	return nil
}

func checkTaskCategoryTextLength(texts ...string) error {
	for _, text := range texts {
		if utf8.RuneCountInString(text) > MaxTaskCategoryTextRunes {
			return fmt.Errorf("%w: description and goal are limited to %d characters each",
				ErrTaskCategoryInvalid, MaxTaskCategoryTextRunes)
		}
	}
	return nil
}

func normalizeTaskCategoryText(description, goal string) (string, string, error) {
	description, goal = strings.TrimSpace(description), strings.TrimSpace(goal)
	if err := checkTaskCategoryTextPair(description, goal); err != nil {
		return "", "", err
	}
	return description, goal, checkTaskCategoryTextLength(description, goal)
}

func normalizeTaskCategoryDefaults(defaults TaskCategoryDefaults) (TaskCategoryDefaults, error) {
	defaults.TaskMode = strings.ToLower(strings.TrimSpace(defaults.TaskMode))
	defaults.CoverageProfile = strings.ToLower(strings.TrimSpace(defaults.CoverageProfile))
	if defaults.TaskMode != "" && defaults.TaskMode != TaskModeGoal && defaults.TaskMode != TaskModeCoverage {
		return defaults, fmt.Errorf("%w: task_mode must be goal or coverage", ErrTaskCategoryInvalid)
	}
	if defaults.CoverageProfile != "" {
		if defaults.TaskMode != TaskModeCoverage {
			return defaults, fmt.Errorf("%w: coverage_profile is only used with task_mode coverage", ErrTaskCategoryInvalid)
		}
		if _, ok := CoverageProfileClasses(defaults.CoverageProfile); !ok {
			return defaults, fmt.Errorf("%w: unknown coverage_profile (valid: %s)",
				ErrTaskCategoryInvalid, strings.Join(CoverageProfileNames(), ", "))
		}
	}
	if defaults.TimeoutSeconds < 0 || defaults.TimeoutSeconds > MaxTaskCategoryTimeoutSeconds {
		return defaults, fmt.Errorf("%w: timeout_seconds must be 0 to %d",
			ErrTaskCategoryInvalid, MaxTaskCategoryTimeoutSeconds)
	}
	return defaults, nil
}

func normalizeTaskCategoryResourceFields(fields []TaskCategoryResourceField) ([]TaskCategoryResourceField, error) {
	out := make([]TaskCategoryResourceField, 0, len(fields))
	for _, field := range fields {
		if !slices.Contains(ProjectResourceKeys, field.Key) {
			return nil, fmt.Errorf("%w: unknown project resource %q", ErrTaskCategoryInvalid, field.Key)
		}
		if slices.ContainsFunc(out, func(seen TaskCategoryResourceField) bool { return seen.Key == field.Key }) {
			return nil, fmt.Errorf("%w: project resource %q is listed twice", ErrTaskCategoryInvalid, field.Key)
		}
		out = append(out, field)
	}
	return out, nil
}

func (d *DB) CreateTaskCategory(input TaskCategoryInput) (*TaskCategory, error) {
	name, nkey, err := normalizeTaskCategoryName(input.Name)
	if err != nil {
		return nil, err
	}
	if input.Description, input.Goal, err = normalizeTaskCategoryText(input.Description, input.Goal); err != nil {
		return nil, err
	}
	if input.TaskDefaults, err = normalizeTaskCategoryDefaults(input.TaskDefaults); err != nil {
		return nil, err
	}
	if input.ResourceFields, err = normalizeTaskCategoryResourceFields(input.ResourceFields); err != nil {
		return nil, err
	}
	rulesJSON, defaultsJSON, fieldsJSON, err := marshalTaskCategoryInfo(input.InterceptRules, input.TaskDefaults, input.ResourceFields)
	if err != nil {
		return nil, err
	}
	category, err := scanTaskCategory(d.QueryRow(`
WITH inserted AS (
    INSERT INTO task_categories(name, nkey, description, goal, intercept_rules, task_defaults, resource_fields)
    VALUES ($1,$2,$3,$4,$5,$6,$7)
    ON CONFLICT (nkey) DO NOTHING
    RETURNING *
)
SELECT `+taskCategorySelect("inserted", "0")+`
FROM inserted`, name, nkey, input.Description, input.Goal, rulesJSON, defaultsJSON, fieldsJSON))
	if err == sql.ErrNoRows {
		return nil, ErrTaskCategoryNameConflict
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

func (d *DB) ListTaskCategories() ([]*TaskCategory, error) {
	rows, err := d.Query(`SELECT ` + taskCategorySelect("category", taskCategoryLiveCount) + taskCategoryFrom + `
GROUP BY category.id
ORDER BY category.name, category.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categories := []*TaskCategory{}
	for rows.Next() {
		category, err := scanTaskCategory(rows)
		if err != nil {
			return nil, err
		}
		categories = append(categories, &category)
	}
	return categories, rows.Err()
}

func (d *DB) GetTaskCategory(id int64) (*TaskCategory, error) {
	category, err := scanTaskCategory(d.QueryRow(`SELECT `+taskCategorySelect("category", taskCategoryLiveCount)+
		taskCategoryFrom+`
WHERE category.id=$1
GROUP BY category.id`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

func taskCategoryUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// taskCategoryTextViolation reports the check that keeps a category's
// description and goal together.
func taskCategoryTextViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == "task_categories_text_check"
}

// PatchTaskCategory atomically changes only the supplied fields. Keeping the
// merge in one UPDATE prevents concurrent disjoint PATCH requests from losing
// each other's changes. A patch that supplies one of the two texts alone is
// judged by the table: the check keeping description and goal together reports a
// half-filled preset as ErrTaskCategoryInvalid.
func (d *DB) PatchTaskCategory(id int64, patch TaskCategoryPatch) (*TaskCategory, error) {
	if patch.Name == nil && patch.Description == nil && patch.Goal == nil &&
		!patch.SetInterceptRules && !patch.SetTaskDefaults && !patch.SetResourceFields {
		return nil, fmt.Errorf("%w: no fields supplied", ErrTaskCategoryInvalid)
	}
	name, nkey := "", ""
	if patch.Name != nil {
		var err error
		if name, nkey, err = normalizeTaskCategoryName(*patch.Name); err != nil {
			return nil, err
		}
	}
	description, goal := "", ""
	if patch.Description != nil {
		description = strings.TrimSpace(*patch.Description)
	}
	if patch.Goal != nil {
		goal = strings.TrimSpace(*patch.Goal)
	}
	if err := checkTaskCategoryTextLength(description, goal); err != nil {
		return nil, err
	}
	// With both texts supplied the pair is refused here; with one alone the
	// table check below decides against the stored other half.
	if patch.Description != nil && patch.Goal != nil {
		if err := checkTaskCategoryTextPair(description, goal); err != nil {
			return nil, err
		}
	}
	if patch.SetTaskDefaults {
		var err error
		if patch.TaskDefaults, err = normalizeTaskCategoryDefaults(patch.TaskDefaults); err != nil {
			return nil, err
		}
	}
	if patch.SetResourceFields {
		var err error
		if patch.ResourceFields, err = normalizeTaskCategoryResourceFields(patch.ResourceFields); err != nil {
			return nil, err
		}
	}
	rulesJSON, defaultsJSON, fieldsJSON, err := marshalTaskCategoryInfo(patch.InterceptRules, patch.TaskDefaults, patch.ResourceFields)
	if err != nil {
		return nil, err
	}
	category, err := scanTaskCategory(d.QueryRow(`
WITH updated AS (
    UPDATE task_categories
    SET name=CASE WHEN $2 THEN $3::text ELSE name END,
        nkey=CASE WHEN $2 THEN $4::text ELSE nkey END,
        description=CASE WHEN $5 THEN $6::text ELSE description END,
        goal=CASE WHEN $7 THEN $8::text ELSE goal END,
        intercept_rules=CASE WHEN $9 THEN $10::jsonb ELSE intercept_rules END,
        task_defaults=CASE WHEN $11 THEN $12::jsonb ELSE task_defaults END,
        resource_fields=CASE WHEN $13 THEN $14::jsonb ELSE resource_fields END
    WHERE id=$1
    RETURNING *
)
SELECT `+taskCategorySelect("updated", `(SELECT count(*) FROM tasks WHERE category_id=updated.id AND deleted_at IS NULL)`)+`
FROM updated`,
		id,
		patch.Name != nil, name, nkey,
		patch.Description != nil, description,
		patch.Goal != nil, goal,
		patch.SetInterceptRules, rulesJSON,
		patch.SetTaskDefaults, defaultsJSON,
		patch.SetResourceFields, fieldsJSON,
	))
	if err == sql.ErrNoRows {
		return nil, ErrTaskCategoryNotFound
	}
	if taskCategoryTextViolation(err) {
		return nil, fmt.Errorf("%w: description and goal go together", ErrTaskCategoryInvalid)
	}
	if taskCategoryUniqueViolation(err) {
		return nil, ErrTaskCategoryNameConflict
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

// DeleteTaskCategory moves affected tasks to the uncategorized bucket through
// the tasks.category_id ON DELETE SET NULL foreign key.
func (d *DB) DeleteTaskCategory(id int64) (bool, error) {
	result, err := d.Exec(`DELETE FROM task_categories WHERE id=$1`, id)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskCategory updates one live task. A nil category means uncategorized.
func (d *DB) SetTaskCategory(taskID int64, categoryID *int64) (*TaskCategory, error) {
	if categoryID == nil {
		result, err := d.Exec(`UPDATE tasks SET category_id=NULL WHERE id=$1 AND deleted_at IS NULL`, taskID)
		if err != nil {
			return nil, err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if rows == 0 {
			return nil, ErrTaskCategoryTaskNotFound
		}
		return nil, nil
	}
	if *categoryID <= 0 {
		return nil, fmt.Errorf("%w: category id must be positive", ErrTaskCategoryInvalid)
	}
	category, err := scanTaskCategory(d.QueryRow(`
WITH selected AS (
    SELECT * FROM task_categories WHERE id=$2
), updated AS (
    UPDATE tasks SET category_id=$2
    WHERE id=$1 AND deleted_at IS NULL AND EXISTS (SELECT 1 FROM selected)
    RETURNING id
)
SELECT `+taskCategorySelect("selected", `(SELECT count(*) FROM tasks WHERE category_id=selected.id AND deleted_at IS NULL)`)+`
FROM selected, updated`, taskID, *categoryID))
	if err == sql.ErrNoRows {
		var taskExists bool
		if checkErr := d.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks WHERE id=$1 AND deleted_at IS NULL)`, taskID).Scan(&taskExists); checkErr != nil {
			return nil, checkErr
		}
		if !taskExists {
			return nil, ErrTaskCategoryTaskNotFound
		}
		return nil, ErrTaskCategoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return &category, nil
}

// SetTasksCategory moves several tasks into one category (nil = uncategorized)
// inside a single transaction, so a half-applied batch is never observable.
// It returns the ids that were actually updated — ids missing from that slice
// were deleted between selection and submit — plus the refreshed category row
// whose task_count already reflects this move.
func (d *DB) SetTasksCategory(taskIDs []int64, categoryID *int64) ([]int64, *TaskCategory, error) {
	if len(taskIDs) == 0 {
		return nil, nil, fmt.Errorf("%w: task ids are required", ErrTaskCategoryInvalid)
	}
	if len(taskIDs) > MaxTaskCategoryBatchSize {
		return nil, nil, fmt.Errorf("%w: at most %d tasks per request", ErrTaskCategoryInvalid, MaxTaskCategoryBatchSize)
	}
	for _, id := range taskIDs {
		if id <= 0 {
			return nil, nil, fmt.Errorf("%w: task id must be positive", ErrTaskCategoryInvalid)
		}
	}
	if categoryID != nil && *categoryID <= 0 {
		return nil, nil, fmt.Errorf("%w: category id must be positive", ErrTaskCategoryInvalid)
	}
	tx, err := d.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	// Checking the category inside the transaction keeps a concurrent delete from
	// turning the UPDATE below into a foreign key violation.
	if categoryID != nil {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM task_categories WHERE id=$1)`, *categoryID).Scan(&exists); err != nil {
			return nil, nil, err
		}
		if !exists {
			return nil, nil, ErrTaskCategoryNotFound
		}
	}
	rows, err := tx.Query(`
UPDATE tasks SET category_id=$2
WHERE id=ANY($1::bigint[]) AND deleted_at IS NULL
RETURNING id`, taskIDs, categoryID)
	if err != nil {
		return nil, nil, err
	}
	updated := make([]int64, 0, len(taskIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, err
		}
		updated = append(updated, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	var category *TaskCategory
	if categoryID != nil {
		fetched, err := scanTaskCategory(tx.QueryRow(`SELECT `+taskCategorySelect("category", taskCategoryLiveCount)+
			taskCategoryFrom+`
WHERE category.id=$1
GROUP BY category.id`, *categoryID))
		if err != nil {
			return nil, nil, err
		}
		category = &fetched
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return updated, category, nil
}
