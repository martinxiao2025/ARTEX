package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Autumn-27/artex/db"
)

// maxTaskCategoryRequestBytes bounds the task move endpoints, whose body is
// a task id and a category id.
const maxTaskCategoryRequestBytes = 16 << 10

// maxTaskCategoryInfoRequestBytes bounds a category write: its description and
// goal may hold MaxTaskCategoryTextRunes characters each, next to the rules.
const maxTaskCategoryInfoRequestBytes = 512 << 10

// taskCategoryRequest uses pointers so PATCH can tell an omitted field from an
// explicit empty one, which clears it. The JSON columns arrive raw: whether
// their key is present decides if they are written at all, and their content
// is decoded strictly so nothing unknown is stored.
type taskCategoryRequest struct {
	Name           *string                `json:"name"`
	Description    *string                `json:"description"`
	Goal           *string                `json:"goal"`
	InterceptRules []taskInterceptRuleReq `json:"intercept_rules"`
	TaskDefaults   json.RawMessage        `json:"task_defaults"`
	ResourceFields json.RawMessage        `json:"resource_fields"`
}

// decodeTaskCategoryInfoRequest reads a category write and returns, with the
// request, the set of top-level keys present in the JSON body.
func decodeTaskCategoryInfoRequest(w http.ResponseWriter, r *http.Request) (*taskCategoryRequest, map[string]struct{}, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxTaskCategoryInfoRequestBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeErr(w, http.StatusBadRequest, err.Error())
		}
		return nil, nil, false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return nil, nil, false
	}
	var request taskCategoryRequest
	if err := json.Unmarshal(body, &request); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return nil, nil, false
	}
	present := make(map[string]struct{}, len(raw))
	for key := range raw {
		present[key] = struct{}{}
	}
	return &request, present, true
}

// decodeStrict decodes one JSON value and refuses unknown keys: a preset must
// not store what the server would never read back.
func decodeStrict(raw json.RawMessage, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func validateTaskCategoryRequest(request taskCategoryRequest) error {
	checks := []struct {
		name  string
		value *string
		limit int
	}{
		{name: "category name", value: request.Name, limit: db.MaxTaskCategoryNameRunes},
		{name: "description", value: request.Description, limit: db.MaxTaskCategoryTextRunes},
		{name: "goal", value: request.Goal, limit: db.MaxTaskCategoryTextRunes},
	}
	for _, check := range checks {
		if check.value == nil {
			continue
		}
		value := strings.TrimSpace(*check.value)
		if check.name == "category name" {
			value = strings.Join(strings.Fields(value), " ")
		}
		if utf8.RuneCountInString(value) > check.limit {
			return fmt.Errorf("%s must be at most %d characters", check.name, check.limit)
		}
	}
	return nil
}

// taskCategoryInfo is the initialization info of a category, validated.
type taskCategoryInfo struct {
	rules    []db.TaskInterceptRuleInput
	defaults db.TaskCategoryDefaults
	fields   []db.TaskCategoryResourceField
}

// buildTaskCategoryInfo validates the JSON columns of a category request. A
// key that is absent or null leaves the column empty.
func buildTaskCategoryInfo(request taskCategoryRequest) (taskCategoryInfo, error) {
	info := taskCategoryInfo{rules: []db.TaskInterceptRuleInput{}, fields: []db.TaskCategoryResourceField{}}
	var err error
	if info.rules, err = buildTaskInterceptRules(request.InterceptRules); err != nil {
		return info, fmt.Errorf("invalid intercept/allow rule: %w", err)
	}
	if info.rules == nil {
		info.rules = []db.TaskInterceptRuleInput{}
	}
	if len(request.TaskDefaults) > 0 {
		if err := decodeStrict(request.TaskDefaults, &info.defaults); err != nil {
			return info, fmt.Errorf("invalid task_defaults: %w", err)
		}
	}
	if len(request.ResourceFields) > 0 {
		if err := decodeStrict(request.ResourceFields, &info.fields); err != nil {
			return info, fmt.Errorf("invalid resource_fields: %w", err)
		}
		if info.fields == nil {
			info.fields = []db.TaskCategoryResourceField{}
		}
	}
	return info, nil
}

// textValue is the text a pointer field carries, "" when it was omitted.
func textValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func writeTaskCategoryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrTaskCategoryInvalid):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrTaskCategoryNameConflict):
		writeErr(w, http.StatusConflict, "category name already exists")
	case errors.Is(err, db.ErrTaskCategoryNotFound), errors.Is(err, db.ErrTaskCategoryTaskNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) pgListTaskCategories(w http.ResponseWriter, _ *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	categories, err := pg.ListTaskCategories()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": categories})
}

func (s *Server) pgCreateTaskCategory(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	request, _, ok := decodeTaskCategoryInfoRequest(w, r)
	if !ok {
		return
	}
	if request.Name == nil || strings.TrimSpace(*request.Name) == "" {
		writeErr(w, http.StatusBadRequest, "category name cannot be empty")
		return
	}
	if err := validateTaskCategoryRequest(*request); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := buildTaskCategoryInfo(*request)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	category, err := pg.CreateTaskCategory(db.TaskCategoryInput{
		Name:           *request.Name,
		Description:    textValue(request.Description),
		Goal:           textValue(request.Goal),
		InterceptRules: info.rules,
		TaskDefaults:   info.defaults,
		ResourceFields: info.fields,
	})
	if err != nil {
		writeTaskCategoryError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, category)
}

// pgUpdateTaskCategory changes a category. Only the keys present in the body
// are written; an explicit empty value clears what it names. The Manager
// refreshes the live task DTOs that show the category's name.
func (s *Server) pgUpdateTaskCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad task category id")
		return
	}
	request, present, ok := decodeTaskCategoryInfoRequest(w, r)
	if !ok {
		return
	}
	if err := validateTaskCategoryRequest(*request); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if request.Name != nil && strings.TrimSpace(*request.Name) == "" {
		writeErr(w, http.StatusBadRequest, "category name cannot be empty")
		return
	}
	_, rulesPresent := present["intercept_rules"]
	_, defaultsPresent := present["task_defaults"]
	_, fieldsPresent := present["resource_fields"]
	if request.Name == nil && request.Description == nil && request.Goal == nil &&
		!rulesPresent && !defaultsPresent && !fieldsPresent {
		writeErr(w, http.StatusBadRequest,
			"at least one of name, description, goal, intercept_rules, task_defaults, or resource_fields is required")
		return
	}
	patch := db.TaskCategoryPatch{Name: request.Name, Description: request.Description, Goal: request.Goal}
	if rulesPresent || defaultsPresent || fieldsPresent {
		info, err := buildTaskCategoryInfo(*request)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		patch.SetInterceptRules, patch.InterceptRules = rulesPresent, info.rules
		patch.SetTaskDefaults, patch.TaskDefaults = defaultsPresent, info.defaults
		patch.SetResourceFields, patch.ResourceFields = fieldsPresent, info.fields
	}
	category, err := s.m.UpdateTaskCategory(id, patch)
	if err != nil {
		writeTaskCategoryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, category)
}

func (s *Server) pgDeleteTaskCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad task category id")
		return
	}
	deleted, err := s.m.DeleteTaskCategory(id)
	if err != nil {
		writeTaskCategoryError(w, err)
		return
	}
	if !deleted {
		writeErr(w, http.StatusNotFound, "task category not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// parseCategoryIDField reads the category_id field shared by the single-task and
// batch endpoints. The field is required but may be null — that clears the
// category — so it arrives as RawMessage instead of *int64, which cannot tell
// an explicit null from an omitted key.
func parseCategoryIDField(w http.ResponseWriter, raw json.RawMessage) (*int64, bool) {
	if len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "category_id is required")
		return nil, false
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, true
	}
	var id int64
	if err := json.Unmarshal(raw, &id); err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid task category id")
		return nil, false
	}
	return &id, true
}

func (s *Server) updateTaskCategory(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("id")
	if _, ok := s.m.Task(taskID); !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTaskCategoryRequestBytes)
	var request struct {
		CategoryID json.RawMessage `json:"category_id"`
	}
	if err := decode(w, r, &request); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	categoryID, ok := parseCategoryIDField(w, request.CategoryID)
	if !ok {
		return
	}
	if _, err := s.m.SetTaskCategory(taskID, categoryID); err != nil {
		writeTaskCategoryError(w, err)
		return
	}
	task, _ := s.m.Task(taskID)
	writeJSON(w, http.StatusOK, taskDTO(task, s.resolvedTaskStatus(task)))
}

// batchCategoryItem reports one requested task. Unlike batch pause/resume there
// is no per-task runtime outcome, so only the failure reason is carried.
type batchCategoryItem struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// updateTasksCategoryBatch moves every selected task into one category, or
// clears it when category_id is null. The database write is atomic; per-task
// entries only distinguish ids that never resolved to a live task, so a partial
// success here means those tasks were deleted, not that the move half-applied.
func (s *Server) updateTasksCategoryBatch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxTaskCategoryRequestBytes)
	var request struct {
		TaskIDs    []string        `json:"task_ids"`
		CategoryID json.RawMessage `json:"category_id"`
	}
	if err := decode(w, r, &request); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeErr(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	categoryID, ok := parseCategoryIDField(w, request.CategoryID)
	if !ok {
		return
	}
	taskIDs := normalizeBatchTaskIDs(request.TaskIDs)
	if len(taskIDs) == 0 || len(taskIDs) > db.MaxTaskCategoryBatchSize {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("task_ids count must be 1-%d", db.MaxTaskCategoryBatchSize))
		return
	}
	items := make([]batchCategoryItem, 0, len(taskIDs))
	pending := make([]string, 0, len(taskIDs))
	for _, parsed := range taskIDs {
		item := batchCategoryItem{ID: parsed.id}
		switch {
		case !parsed.valid:
			item.Error = "bad task id"
		default:
			if _, live := s.m.Task(parsed.id); live {
				pending = append(pending, parsed.id)
			} else {
				item.Error = "task not found"
			}
		}
		items = append(items, item)
	}
	var category *db.TaskCategory
	if len(pending) > 0 {
		updated, moved, err := s.m.SetTasksCategory(pending, categoryID)
		if err != nil {
			writeTaskCategoryError(w, err)
			return
		}
		category = moved
		for i := range items {
			if items[i].Error != "" {
				continue
			}
			if updated[items[i].ID] {
				items[i].OK = true
			} else {
				items[i].Error = "task not found"
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "category": category})
}
