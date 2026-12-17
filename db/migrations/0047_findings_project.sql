-- A finding belongs to the project of the task that recorded it (migration 0047).
--
-- A finding's task link does not outlive the task: deleting a task keeps its
-- findings and only drops tasks from them. The project link is kept, so a
-- retained finding still says which system it is about. Deleting a project
-- keeps the findings and drops the link, as it does for tasks.

ALTER TABLE findings
    ADD COLUMN IF NOT EXISTS project_id BIGINT REFERENCES projects(id) ON DELETE SET NULL;

-- Findings recorded before the column take the project of their task. Findings
-- whose task is already gone, or that never had one, keep none: nothing records
-- which system they were about.
UPDATE findings f
   SET project_id = t.project_id
  FROM tasks t
 WHERE f.task_id = t.id
   AND t.project_id IS NOT NULL
   AND f.project_id IS NULL;

-- Partial: the lookup is always "the findings of one project", and a finding
-- without a project is never part of it.
CREATE INDEX IF NOT EXISTS idx_findings_project ON findings(project_id, created_at DESC)
    WHERE project_id IS NOT NULL;
