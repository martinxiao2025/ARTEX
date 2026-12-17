-- Projects: the systems an operator has tested, and the resources a task on
-- such a system needs (migration 0043).
--
-- A project is one line of business of a company: a site, an app, a service.
-- It carries where its code is, where it is deployed for testing and where it
-- runs in production, so that a task does not have to collect them again.
--
-- A project is context, never a grant. Nothing in `resources` reaches a task's
-- scope or its egress by itself: when a task is created for a project the
-- operator sees the project's addresses and chooses which of them become
-- scope, through the same operator-approved path as any other scope entry.
-- A project without a company (company_id NULL) is a standalone system.
--
-- Every CHECK constraint is named, so a later migration can ALTER or DROP it
-- by name (same rule as 0029_users.sql).

CREATE TABLE IF NOT EXISTS projects (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL
                CONSTRAINT projects_name_nonblank CHECK (btrim(name) <> '')
                CONSTRAINT projects_name_limits CHECK (length(name) <= 120 AND name !~ '[[:cntrl:]]'),
    -- The lower-cased, whitespace-collapsed name: the case-insensitive identity.
    nkey        TEXT NOT NULL
                CONSTRAINT projects_nkey_nonblank CHECK (nkey <> ''),
    -- The company whose system this is. Deleting the company keeps the project.
    company_id  BIGINT REFERENCES companies(id) ON DELETE SET NULL,
    description TEXT NOT NULL DEFAULT '',
    -- The fixed resource catalog the API validates (db/projects.go): repo_url,
    -- repo_ref, repo_credential_id, deploy_urls, prod_urls, package_name,
    -- owner, contact.
    resources   JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Who registered the project: the user name of the request's principal.
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_projects_nkey ON projects (nkey);
CREATE INDEX IF NOT EXISTS idx_projects_company ON projects (company_id) WHERE company_id IS NOT NULL;
-- Dropping first keeps the migration replayable (schema.sql and every migration
-- run again on an existing schema).
DROP TRIGGER IF EXISTS trg_projects_upd ON projects;
CREATE TRIGGER trg_projects_upd BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
