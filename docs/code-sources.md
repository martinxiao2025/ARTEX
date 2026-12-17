# Code Sources (Git repositories and uploaded archives a task audits)

A code source is code the **platform** puts into a task's sandbox for the agents to audit: a Git
repository, fetched over SSH with a managed deploy key or over HTTP(S), or an archive the operator
uploads. The agents read a checkout that is pinned to a commit instead of fetching code themselves,
every fetch is recorded as a revision, and after a fix the same task fetches the source again and
retests the finding against the new revision.

For code that has no Git host the platform can reach, an uploaded archive is the fallback: the fixed
code is uploaded again under the same name and becomes the next revision the same way.

This page covers declaring sources, deploy keys and host keys, what a fetch does, the retest flow,
uploads, the failure codes, and the API.

---

## Requirements

- `ARTEX_SANDBOX=required`. A source is only ever put in place inside the task sandbox; with the
  sandbox off every source fails with code `sandbox` and the task runs without code.
- A worker image and a runner built from this version or later. `Dockerfile.worker` installs the
  helper `/usr/local/bin/artex-git-fetch`, and the runner's exec API carries the key on the command's
  standard input. An older worker image fails with code `worker_image`; rebuild the worker and runner
  images together (`./update.sh` does).
- The panel and the workers must see the same task directory: the panel stores an archive and the
  worker unpacks it, and a retest is given a copy of the task's checkouts. The default Compose file
  and the Helm chart share it. On Docker Desktop layer `docker-compose.desktop.yml`, which gives the
  runner the panel's data volume; without it every worker gets an empty workspace and an upload
  fails with code `not_found`.
- Migration `0042_code_sources.sql` adds `git_credentials`, `git_host_keys`, `task_code_sources` and
  `task_code_source_revisions`. The private key and its passphrase are sealed at rest like the other
  secrets (`db/secrets.go`).

## Declaring sources

**When the task is created**: under **Code sources (optional)** in the *New task* sheet, add each
repository's URL, optionally a branch or tag (the remote's default branch when empty), a checkout
name (the repository's name when empty) and, for a private repository, the deploy key to fetch with.
*Upload archive* attaches a `.zip`, `.tar`, `.tar.gz` or `.tgz`; it travels with the creation itself,
so the task starts with its uploaded code already declared.

**For a task that exists**: the task's **Code sources** tab. A repository declared at creation is
listed there; an archive can be added at any time with *Upload archive*. The API behind both is
listed under [API](#api).

The sources are put in place before the first agent round: when a task starts, every source that is
pending or failed last time is fetched, and only then does the goal decomposition run. A source that
cannot be fetched does not stop the task: it is marked failed with the reason, the agents are told
that its code is missing, and the operator can fetch it again once the cause is fixed.

### Rules

| What | Rule |
| --- | --- |
| URL | `git@host:group/repo.git`, `ssh://git@host:port/group/repo.git`, `https://…`, `http://…` (intranet servers only) |
| Ref | A branch or a tag. A commit id is refused: the commit is what every revision records |
| Checkout name | Letters, digits, dot, underscore and hyphen, starting with a letter or digit, at most 64 characters; `.git` is reserved. Two sources of a task may not share a name, not even up to case |
| Sources per task | 16 |
| One fetch | 10 minutes at most |

## Where the code is, in the sandbox

| Path in the worker | What |
| --- | --- |
| `/workspace/sources/<name>` | The checkout in place |
| `/workspace/sources/<name>.rev<N>` | The revision a re-fetch replaced, kept beside the current one for comparison (one is kept) |
| `/workspace/uploads/code-sources/<name>.zip` | An archive waiting to be unpacked; removed once its revision is recorded |

`.git` is part of a Git checkout; the working tree is what the agents audit. The agents are told
where each source is, which revision is in place, and to treat the checkout as read-only because a
later fetch replaces it. An entry whose status is not ready has no checkout and is reported as
missing, so the agents do not guess at the code.

## Deploy keys (Git SSH keys)

**Administration → Git SSH keys** manages the keys private repositories are fetched with.

1. Generate a key pair for this purpose alone (`ssh-keygen -t ed25519 -C "artex-deploy"`), and add
   the private key under **Deploy keys**, with the Git host it belongs to and, if the key is
   encrypted, its passphrase.
2. Copy the public key from the list (**Copy public key**) and install it on the Git server as the
   repository's or the group's deploy key, read-only. The fingerprint shown is what the Git server
   displays for the installed key.
3. Declare the source with that key. The picker only offers the keys of the repository's host.

A key is bound to one host: a source on another host is refused before the task is created, so a key
can never be sent to a server its owner did not choose. A key for another server is a new entry.
Renaming a key or changing its note resends no secret: leave the private key empty to keep the stored
one. A key a task still uses is not deleted.

### How a key travels

The private key is written once and never read back: the API returns the public half and the
fingerprint only. For a fetch the panel puts the key, its passphrase and the pinned host key on the
fetch command's **standard input** (`ExecRequest.Stdin`), never in an argument, an environment entry,
a log line, an error message or a model's context. The worker-side helper reads exactly those bytes,
stages them in a private directory for the one `git` process, and removes it when the fetch is over.
The input is bounded at 64 KiB.

## Host keys

The SSH host key of each Git server is learned on the first successful fetch (trust on first use) and
pinned: a later fetch that is shown a different key fails with code `host_key` instead of connecting.
When a server's key legitimately rotates, replace the pin under **Host keys** with the lines
`ssh-keyscan` prints, or remove it and let the next fetch pin the key the server presents. Removing a
pin is only for when the new key cannot be obtained.

## What a fetch does

1. The panel runs `/usr/local/bin/artex-git-fetch run …` in the task's worker, with the key on its
   standard input.
2. The helper clones into a staging directory: every revision is a fresh clone, never a pull.
3. It compares the new tree with the checkout in place and moves it into place only once it is
   whole. The previous checkout is renamed to `<name>.rev<N>`; an identical tree is left as it is.
4. The panel records a revision (commit, ref, commit date, file count, size, which paths changed) and
   reports the outcome in the task's activity.

The Git host is reached through the task's egress proxy, as one SOCKS5 connection, and is granted to
the task's sandbox **for egress only**: it is never a scope row, never enters the asset graph and is
not a target of the task. As with any egress grant, the host is then reachable from the task's worker
for every command, not only for the fetch; the key is not.

A re-fetch of a **running** task pauses it first (its runs are cancelled and its processes are killed
in the worker, as *Pause* does), fetches, and resumes it. A paused, queued or finished task is
fetched as it is. Fetches that overlap on one task hold that pause together: the task resumes once the
last of them is over, not while another is still replacing a checkout.

## Retesting a finding against a fix

1. Fix the code on the Git server, or upload the fixed archive on the task's **Code sources** tab
   under the same name as the source it replaces.
2. Start the retest from the finding. When the finding's task has a repository in place, the dialog
   offers **Fetch the task's code again first** (on by default): every repository is fetched again,
   and the retest starts once the new revisions are in place. Without it, the retest runs against
   what is in place now. An archive in place has no upstream: upload the fixed code first.
3. The retest runs in a sandbox of its own. When it starts, the task's checkouts are **copied** into
   its workspace at the same paths (`/workspace/sources/<name>`, and the kept previous revision beside
   them), as the task holds them at that moment. The copy is the retest's own: nothing it writes
   reaches the task's checkout. It is a plain tree, without `.git`, and the retest's agents can read it
   but, as with anything the panel writes into a workspace, may not be able to write into it: to build
   or run tests they copy what they need elsewhere in the workspace first.

The retest's context lists every source with its path, the revision in place, and for a revision that
replaced another, the files that changed; the retest agent is asked to verify the fix against the
current checkout and to name the revision it examined.

## Uploaded archives

- `.zip`, `.tar`, `.tar.gz` and `.tgz`, at most 256 MiB each. A task creation carries at most
  512 MiB of archives; add more on the task's **Code sources** tab.
- The archive is unpacked **inside the sandbox** by the same helper, with the guarantees of a fetch:
  the tree appears whole or not at all, the previous revision is kept beside the new one, and nothing
  from the archive lands outside the checkout. An entry that would escape (`..`, an absolute path, a
  backslash path), a device or other special file, a link that points outside the checkout, and
  writing through a link are refused. At most 60,000 files and 2 GiB are unpacked.
- An export that wraps everything in one directory (a GitHub or GitLab download) is unwrapped;
  `__MACOSX` is skipped. A single top-level directory's content becomes the checkout.
- The checkout name defaults to the archive's name without its extension, and can be changed. An
  upload under the name of an existing upload replaces its code: the unpack becomes that source's
  next revision and the earlier checkout is kept beside it.
- The panel stores the archive in the task directory (`tasks/<id>/uploads/code-sources/`) and never
  opens it. It removes the archive once the revision is recorded; an archive that could not be
  unpacked stays in place, so the unpack can be tried again from the tab. An upload is claimed for
  its unpack before its archive is stored: a second one under the same name is refused (409) while
  an unpack runs, instead of replacing the archive under it.

## Failure codes

The source carries a short `error_code` next to the message; the UI turns it into a hint.

| Code | Meaning |
| --- | --- |
| `sandbox` | The task sandbox is unavailable or off |
| `worker_image` | The worker image predates code sources: rebuild it |
| `credential` | The deploy key is missing or cannot be used |
| `auth` | The Git server refused the credentials: the deploy key, or a private repository over HTTPS (only a public one can be read that way) |
| `not_found` | The repository does not exist, or the key may not read it |
| `ref` | The branch or tag does not exist |
| `host_key` | The server presented another host key than the pinned one |
| `egress`, `egress_private`, `egress_management` | The Git host is outside what the task's sandbox may reach |
| `egress_dns` | The Git host could not be resolved from the sandbox |
| `proxy` | The egress proxy refused the connection |
| `unreachable` | The Git host could not be reached |
| `timeout`, `cancelled` | The fetch did not finish in time or was cancelled |
| `upload` | The archive could not be unpacked |
| `args` | The request is not valid |
| `fetch` | Anything else; the task's activity has what git reported |

## API

| Method and path | What |
| --- | --- |
| `POST /api/tasks` | Creates a task. `sources` is a list: `{url, ref?, name?, credential_id?, full_history?}` for a repository, `{upload, name?}` for an archive. With archives the request is `multipart/form-data`: the JSON in a `payload` part, each archive a file named by `upload`. Everything is checked before a task is created |
| `GET /api/tasks/{id}/code-sources` | The task's sources with their revisions |
| `POST /api/tasks/{id}/code-sources/{sid}/fetch` | Fetch again (202). Refuses a second fetch while one runs (409) and an archive that is already in place (409) |
| `POST /api/tasks/{id}/code-sources/upload` | Multipart `file` and optional `name` (202): a new source, or the next revision of the upload of that name |
| `POST /api/exploration/findings/{id}/retests` | With `refetch_code_sources: true`, fetches the task's sources first and answers `{queued: true, refetching_code_sources: n}` |
| `GET /api/git-credentials`, `POST /api/git-credentials` | List (`?host=` narrows) and add deploy keys |
| `PUT /api/git-credentials/{id}`, `DELETE /api/git-credentials/{id}` | Update (the name and the host are sent again; a field left out keeps its stored value, the private key included) and delete (409 while a task uses it) |
| `GET /api/git-host-keys`, `PUT /api/git-host-keys`, `DELETE /api/git-host-keys?host=&port=` | List, pin and remove host keys |

## Code

| Where | What |
| --- | --- |
| `codesource/` | URL, ref and name validation; the framed stdin input; `Run` (a fetch), `Extract` (an upload), `CopyTree` (a copy for a retest); the result line and the failure codes |
| `cmd/artex-git-fetch/` | The worker-side helper: `run`, `extract`, and `connect`, the `ProxyCommand` git's ssh reaches the Git host through |
| `sandbox/` | `ExecRequest.Stdin`; `DialSOCKS5` with a domain name |
| `server/code_sources.go`, `server/code_source_upload.go` | The orchestration: fetches at start, re-fetch, pause and resume, revisions, uploads |
| `server/git_credentials.go` | Deploy keys and host keys |
| `agent/tools_code_sources.go` | What the agents see: the `code_sources` block of the overview, the goal decomposition, and a retest's context |
