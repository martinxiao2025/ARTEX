-- A task belongs to the project it was created for: the system under test whose
-- resources it started from (migration 0046).
--
-- The link is a record, never a grant. Which of the project's addresses became the
-- task's scope was decided by the operator when the task was created, and lives in
-- task_scope like any other scope row. Deleting a project keeps its tasks and only
-- drops the link, the same way deleting a category keeps the task and clears
-- tasks.category_id.

ALTER TABLE tasks
    ADD COLUMN IF NOT EXISTS project_id BIGINT REFERENCES projects(id) ON DELETE SET NULL;

-- Partial: the lookup is always "the tasks of one project", and a task without a
-- project is never part of it.
CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id, created_at DESC)
    WHERE project_id IS NOT NULL;
