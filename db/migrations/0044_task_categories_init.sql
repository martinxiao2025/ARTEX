-- A task category takes over from task templates: next to the grouping label it
-- can carry the initialization info of one kind of task, which the create-task
-- form copies when the category is chosen.
--
--   description, goal   the text a new task starts from (both, or neither)
--   intercept_rules     task-level asset intercept/allow rules, an AssetInterceptRuleInput array
--   task_defaults       task_mode, coverage_profile, coverage_enabled, seed_first_intent, timeout_seconds
--   resource_fields     the project resources [{key, required}] a task of this kind expects
--
-- The approval switches (turbo, target_gate) are deliberately not presets: a
-- task decides them, never the category it was created from.
ALTER TABLE task_categories ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE task_categories ADD COLUMN IF NOT EXISTS goal TEXT NOT NULL DEFAULT '';
ALTER TABLE task_categories ADD COLUMN IF NOT EXISTS intercept_rules JSONB NOT NULL DEFAULT '[]';
ALTER TABLE task_categories ADD COLUMN IF NOT EXISTS task_defaults JSONB NOT NULL DEFAULT '{}';
ALTER TABLE task_categories ADD COLUMN IF NOT EXISTS resource_fields JSONB NOT NULL DEFAULT '[]';

ALTER TABLE task_categories DROP CONSTRAINT IF EXISTS task_categories_text_check;
ALTER TABLE task_categories ADD CONSTRAINT task_categories_text_check
    CHECK ((description = '' AND goal = '') OR (description <> '' AND goal <> ''));

ALTER TABLE task_categories DROP CONSTRAINT IF EXISTS task_categories_json_shape_check;
ALTER TABLE task_categories ADD CONSTRAINT task_categories_json_shape_check
    CHECK (jsonb_typeof(intercept_rules) = 'array'
           AND jsonb_typeof(task_defaults) = 'object'
           AND jsonb_typeof(resource_fields) = 'array');

-- Every existing template becomes the category of the same name. A template
-- without such a category founds it; one whose category exists but carries no
-- initialization info yet fills it. A category an operator already filled in is
-- left alone, and a template with a blank description or goal is not folded at
-- all. Both statements are no-ops on a second run. The task_templates table and
-- its rows stay as they are; nothing reads them any more.
INSERT INTO task_categories(name, nkey, description, goal, intercept_rules, created_at, updated_at)
SELECT template.name, template.nkey, template.description, template.goal, template.intercept_rules,
       template.created_at, template.updated_at
FROM task_templates template
WHERE btrim(template.description) <> '' AND btrim(template.goal) <> ''
ON CONFLICT (nkey) DO NOTHING;

UPDATE task_categories category
SET description = template.description,
    goal = template.goal,
    intercept_rules = template.intercept_rules
FROM task_templates template
WHERE template.nkey = category.nkey
  AND btrim(template.description) <> '' AND btrim(template.goal) <> ''
  AND category.description = '' AND category.goal = ''
  AND category.intercept_rules = '[]'::jsonb
  AND category.task_defaults = '{}'::jsonb
  AND category.resource_fields = '[]'::jsonb;
