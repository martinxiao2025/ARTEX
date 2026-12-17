-- Code sources: managed git SSH credentials, pinned SSH host keys and the git
-- repositories a task audits.
--
-- A code source is declared by the operator with the task. The platform
-- fetches it into the task workspace before the engine starts, so the agents
-- audit a checkout pinned to a commit instead of fetching code themselves, and
-- a later fetch of the same source becomes the next revision: a fix can then
-- be re-checked against the revision that found the issue. An uploaded
-- archive is the fallback for code without a Git host the platform can
-- reach; it has no upstream, so the fixed code is uploaded again under the
-- same name and becomes the next revision the same way.
--
-- Every CHECK constraint is named, so a later migration can ALTER or DROP it
-- by name (same rule as 0029_users.sql).

-- A deploy key. private_key and passphrase are sealed at rest (secrets.go).
-- The row is bound to one git host: a fetch that names another host is
-- refused before any key leaves the panel, so a source can never send a key
-- to a host its owner did not choose. public_key and fingerprint are derived
-- from the private key when the row is written and are what the API returns:
-- the operator installs public_key as the server-side deploy key and checks
-- fingerprint against what the server shows.
CREATE TABLE IF NOT EXISTS git_credentials (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT NOT NULL
                 CONSTRAINT git_credentials_name_nonblank CHECK (btrim(name) <> '')
                 CONSTRAINT git_credentials_name_limits CHECK (length(name) <= 128 AND name !~ '[[:cntrl:]]'),
    host         TEXT NOT NULL
                 CONSTRAINT git_credentials_host_nonblank CHECK (host <> '')
                 CONSTRAINT git_credentials_host_lower CHECK (host = lower(host)),
    username     TEXT NOT NULL DEFAULT 'git'
                 CONSTRAINT git_credentials_username_valid CHECK (username ~ '^[A-Za-z_][A-Za-z0-9_.-]{0,63}$'),
    private_key  TEXT NOT NULL
                 CONSTRAINT git_credentials_private_key_nonblank CHECK (private_key <> ''),
    -- Sealed; '' when the key needs no passphrase.
    passphrase   TEXT NOT NULL DEFAULT ''
                 CONSTRAINT git_credentials_passphrase_valid CHECK (passphrase = '' OR passphrase LIKE 'enc:v1:%'),
    public_key   TEXT NOT NULL
                 CONSTRAINT git_credentials_public_key_nonblank CHECK (public_key <> ''),
    fingerprint  TEXT NOT NULL
                 CONSTRAINT git_credentials_fingerprint_valid CHECK (fingerprint ~ '^SHA256:[A-Za-z0-9+/]{43}$'),
    note         TEXT NOT NULL DEFAULT '',
    -- Who registered the key: the user name of the request's principal.
    created_by   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_git_credentials_name_lower ON git_credentials (lower(name));

-- The SSH host key ARTEX accepted for a git host and port. It is learned on
-- the first successful fetch (trust on first use) and pinned from then on: a
-- later fetch that is shown a different key fails instead of connecting. An
-- operator replaces the lines when a server's key legitimately rotates.
CREATE TABLE IF NOT EXISTS git_host_keys (
    host       TEXT NOT NULL
               CONSTRAINT git_host_keys_host_nonblank CHECK (host <> ''),
    port       INTEGER NOT NULL DEFAULT 22
               CONSTRAINT git_host_keys_port_valid CHECK (port BETWEEN 1 AND 65535),
    -- known_hosts lines, as ssh-keyscan prints them ([host]:port for a non-default port).
    keys       TEXT NOT NULL
               CONSTRAINT git_host_keys_keys_nonblank CHECK (btrim(keys) <> ''),
    -- 'auto' when a fetch pinned the key, else the operator's user name.
    set_by     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (host, port)
);

-- A git repository (or an uploaded archive) a task audits. The directory
-- name of the checkout is unique per task.
CREATE TABLE IF NOT EXISTS task_code_sources (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    name        TEXT NOT NULL
                -- Also the name of the checkout directory; it cannot start
                -- with a dot or a hyphen, so it is never .git or an option.
                CONSTRAINT task_code_sources_name_valid CHECK (name ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    kind        TEXT NOT NULL DEFAULT 'git'
                CONSTRAINT task_code_sources_kind_valid CHECK (kind IN ('git', 'upload')),
    -- git: the normalized remote the helper clones. upload: the archive's
    -- original file name.
    url         TEXT NOT NULL DEFAULT '',
    -- host is the egress grant of a git source ('' for an upload): the task's
    -- proxy allows exactly this name or address. It is never a coverage root
    -- and never enters the asset graph, so the git server is not a target.
    host        TEXT NOT NULL DEFAULT '',
    auth        TEXT NOT NULL DEFAULT 'none'
                CONSTRAINT task_code_sources_auth_valid CHECK (auth IN ('ssh', 'none')),
    -- The branch or tag a git source tracks; '' is the remote's default branch.
    ref         TEXT NOT NULL DEFAULT '',
    -- The deploy key of an SSH source. RESTRICT: a key a task still uses is
    -- not deleted under it.
    credential_id BIGINT REFERENCES git_credentials(id) ON DELETE RESTRICT,
    full_history  BOOLEAN NOT NULL DEFAULT FALSE,
    -- pending: declared, not fetched yet. fetching: a fetch is running.
    -- ready: a checkout is in place. failed: the first fetch failed and there
    -- is nothing to audit. A failed later fetch leaves ready and sets error.
    status      TEXT NOT NULL DEFAULT 'pending'
                CONSTRAINT task_code_sources_status_valid CHECK (status IN ('pending', 'fetching', 'ready', 'failed')),
    -- Why the last fetch failed, '' after a successful one.
    error       TEXT NOT NULL DEFAULT '',
    -- A short machine-readable cause of error, for a hint the UI translates.
    error_code  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_task_code_sources_task_name UNIQUE (task_id, name)
);

CREATE INDEX IF NOT EXISTS idx_task_code_sources_credential ON task_code_sources (credential_id) WHERE credential_id IS NOT NULL;

-- One checkout of a source. Revision 1 is the fetch at task start, every
-- later one a re-fetch; each names the commit it audited, so a finding can
-- be tied to the code it was found in and compared with a later revision.
CREATE TABLE IF NOT EXISTS task_code_source_revisions (
    id             BIGSERIAL PRIMARY KEY,
    task_id        BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    task_code_source_id BIGINT NOT NULL REFERENCES task_code_sources(id) ON DELETE CASCADE,
    revision       INTEGER NOT NULL
                   CONSTRAINT task_code_source_revisions_positive CHECK (revision > 0),
    -- 40 or 64 hex digits for git; '' for an upload.
    commit         TEXT NOT NULL DEFAULT '',
    -- The ref the checkout was taken from, as git reports it.
    ref            TEXT NOT NULL DEFAULT '',
    commit_date    TEXT NOT NULL DEFAULT '',
    file_count     INTEGER NOT NULL DEFAULT 0,
    size_bytes     BIGINT NOT NULL DEFAULT 0,
    -- The commit of revision - 1 and how many paths differ between the two
    -- working trees (-1: nothing to compare with, or not a git source).
    previous_commit TEXT NOT NULL DEFAULT '',
    changed_files   INTEGER NOT NULL DEFAULT -1,
    -- Newline-separated changed paths, at most the first 200.
    changed_paths  TEXT NOT NULL DEFAULT '',
    duration_ms    BIGINT NOT NULL DEFAULT 0,
    fetched_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_task_code_source_revisions UNIQUE (task_code_source_id, revision)
);

CREATE INDEX IF NOT EXISTS idx_task_code_source_revisions_task ON task_code_source_revisions (task_id, id);
