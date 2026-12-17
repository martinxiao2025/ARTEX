package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Autumn-27/artex/codesource"
	"github.com/jackc/pgx/v5/pgconn"
)

// Status of a code source.
const (
	CodeSourcePending  = "pending"
	CodeSourceFetching = "fetching"
	CodeSourceReady    = "ready"
	CodeSourceFailed   = "failed"
)

// MaxCodeSources bounds the sources one task declares.
const MaxCodeSources = 16

var (
	ErrCodeSourceNotFound    = errors.New("code source not found")
	ErrCodeSourceNameTaken   = errors.New("two code sources resolve to the same directory name; give one of them a distinct name")
	ErrTaskCredentialHost    = errors.New("the git credential is registered for another host")
	ErrTaskCredentialMissing = errors.New("the git credential does not exist")
)

// CodeSource is a git repository (or an uploaded archive) a task audits.
type CodeSource struct {
	ID           int64  `json:"id"`
	TaskID       int64  `json:"task_id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // git | upload
	URL          string `json:"url,omitempty"`
	Host         string `json:"host,omitempty"`
	Auth         string `json:"auth"` // ssh | none
	Ref          string `json:"ref,omitempty"`
	CredentialID *int64 `json:"credential_id,omitempty"`
	FullHistory  bool   `json:"full_history"`
	Status       string `json:"status"`
	// Error and ErrorCode are why the last fetch failed; empty after a
	// successful one.
	Error     string    `json:"error,omitempty"`
	ErrorCode string    `json:"error_code,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Revisions []CodeSourceRevision `json:"revisions,omitempty"`
}

// Latest is the revision in place, nil when no fetch succeeded.
func (s CodeSource) Latest() *CodeSourceRevision {
	if len(s.Revisions) == 0 {
		return nil
	}
	return &s.Revisions[len(s.Revisions)-1]
}

// CodeSourceRevision is one checkout of a source: revision 1 is the fetch at
// task start, every later one a re-fetch.
type CodeSourceRevision struct {
	ID       int64  `json:"id"`
	Revision int    `json:"revision"`
	Commit   string `json:"commit"`
	// Ref is the ref the checkout was taken from, as git reported it.
	Ref        string `json:"ref,omitempty"`
	CommitDate string `json:"commit_date,omitempty"`
	FileCount  int64  `json:"file_count"`
	SizeBytes  int64  `json:"size_bytes"`
	// PreviousCommit is the commit of revision - 1 and ChangedFiles how many
	// paths differ between the two checkouts (-1: nothing to compare with).
	PreviousCommit string    `json:"previous_commit,omitempty"`
	ChangedFiles   int       `json:"changed_files"`
	ChangedPaths   []string  `json:"changed_paths,omitempty"`
	DurationMS     int64     `json:"duration_ms"`
	FetchedAt      time.Time `json:"fetched_at"`
}

// CodeSourceInput is one git source as declared with a task.
type CodeSourceInput struct {
	URL string
	Ref string
	// Name is the checkout directory; derived from the repository name when
	// empty.
	Name         string
	CredentialID int64 // 0: no key
	FullHistory  bool
}

// CodeSourceSpec is a validated source, ready to be stored.
type CodeSourceSpec struct {
	Name         string
	URL          string // the normalized remote
	Host         string
	Auth         string
	Ref          string
	CredentialID int64
	FullHistory  bool
}

// Normalize validates a declared source. The credential itself is checked
// when the source is stored, next to the task.
func (in CodeSourceInput) Normalize() (CodeSourceSpec, error) {
	u, err := codesource.ParseGitURL(in.URL)
	if err != nil {
		return CodeSourceSpec{}, err
	}
	ref, err := codesource.NormalizeRef(in.Ref)
	if err != nil {
		return CodeSourceSpec{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = u.DirName()
	} else if err := codesource.CheckDirName(name); err != nil {
		return CodeSourceSpec{}, fmt.Errorf("code source name: %w", err)
	}
	if in.CredentialID < 0 {
		return CodeSourceSpec{}, errors.New("the credential id is not valid")
	}
	spec := CodeSourceSpec{Name: name, URL: u.Remote(), Host: u.Host, Auth: codesource.AuthNone, Ref: ref, CredentialID: in.CredentialID, FullHistory: in.FullHistory}
	if in.CredentialID > 0 {
		if u.Transport != codesource.TransportSSH {
			return CodeSourceSpec{}, errors.New("a git credential is used with an SSH URL; an HTTP(S) source needs none")
		}
		spec.Auth = codesource.AuthSSH
	}
	return spec, nil
}

// Remote parses the stored remote back into its parts.
func (s CodeSource) Remote() (codesource.GitURL, error) {
	if s.Kind != "git" {
		return codesource.GitURL{}, errors.New("not a git source")
	}
	return codesource.ParseGitURL(s.URL)
}

const codeSourceCols = `id, task_id, name, kind, url, host, auth, ref, credential_id, full_history, status, error, error_code, created_at, updated_at`

func scanCodeSource(row interface{ Scan(...any) error }) (CodeSource, error) {
	var s CodeSource
	err := row.Scan(&s.ID, &s.TaskID, &s.Name, &s.Kind, &s.URL, &s.Host, &s.Auth, &s.Ref, &s.CredentialID, &s.FullHistory, &s.Status, &s.Error, &s.ErrorCode, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

// InsertCodeSources stores a task's git sources. Every credential is checked
// to exist and to belong to the host its source names, and two sources may
// not share a checkout directory, all before the first row is written.
func (d *DB) InsertCodeSources(ctx context.Context, taskID int64, specs []CodeSourceSpec) ([]CodeSource, error) {
	if len(specs) > MaxCodeSources {
		return nil, fmt.Errorf("at most %d code sources may be declared", MaxCodeSources)
	}
	seen := map[string]bool{}
	for _, spec := range specs {
		if seen[spec.Name] {
			return nil, ErrCodeSourceNameTaken
		}
		seen[spec.Name] = true
		if spec.CredentialID > 0 {
			host, err := d.GitCredentialHost(ctx, spec.CredentialID)
			if err != nil {
				return nil, err
			}
			if host != spec.Host {
				return nil, fmt.Errorf("%w (source %s is on %s, the credential on %s)", ErrTaskCredentialHost, spec.Name, spec.Host, host)
			}
		}
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	out := make([]CodeSource, 0, len(specs))
	for _, spec := range specs {
		s, err := scanCodeSource(tx.QueryRowContext(ctx, `
			INSERT INTO task_code_sources (task_id, name, kind, url, host, auth, ref, credential_id, full_history, status)
			VALUES ($1,$2,'git',$3,$4,$5,$6,NULLIF($7,0),$8,'pending')
			RETURNING `+codeSourceCols,
			taskID, spec.Name, spec.URL, spec.Host, spec.Auth, spec.Ref, spec.CredentialID, spec.FullHistory))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrCodeSourceNameTaken
		}
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, tx.Commit()
}

// AttachUploadCodeSource stores an uploaded archive as a source of a task
// or, when the task already has an upload under that name, makes the new
// archive the one its next fetch unpacks. The archive itself is already in
// the task directory, waiting to be unpacked; originalName is the name it
// was uploaded under. A Git source's name cannot be taken.
func (d *DB) AttachUploadCodeSource(ctx context.Context, taskID int64, name, originalName string) (CodeSource, error) {
	return d.attachUploadCodeSource(ctx, taskID, name, originalName, false)
}

// ClaimUploadCodeSource is AttachUploadCodeSource for an archive uploaded to
// a task that exists, with the unpack claimed in the same statement: until
// it is recorded, no other fetch of the source starts, so the archive stored
// next is the one that gets unpacked. An upload whose unpack is running is
// not replaced (ErrCodeSourceAlreadyBusy); an abandoned claim may be taken.
func (d *DB) ClaimUploadCodeSource(ctx context.Context, taskID int64, name, originalName string) (CodeSource, error) {
	return d.attachUploadCodeSource(ctx, taskID, name, originalName, true)
}

func (d *DB) attachUploadCodeSource(ctx context.Context, taskID int64, name, originalName string, claim bool) (CodeSource, error) {
	if err := codesource.CheckDirName(name); err != nil {
		return CodeSource{}, fmt.Errorf("code source name: %w", err)
	}
	var count int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM task_code_sources WHERE task_id=$1 AND name <> $2`, taskID, name).Scan(&count); err != nil {
		return CodeSource{}, err
	}
	if count >= MaxCodeSources {
		return CodeSource{}, fmt.Errorf("at most %d code sources may be declared", MaxCodeSources)
	}
	status, set, where := CodeSourcePending, `url = EXCLUDED.url, updated_at = now()`, `kind = 'upload'`
	if claim {
		status = CodeSourceFetching
		set = `url = EXCLUDED.url, status = 'fetching', error = '', error_code = '', updated_at = now()`
		where += ` AND (task_code_sources.status <> 'fetching' OR task_code_sources.updated_at < now() - ` + claimStaleAfter + `)`
	}
	s, err := scanCodeSource(d.QueryRowContext(ctx, `
		INSERT INTO task_code_sources (task_id, name, kind, url, status)
		VALUES ($1,$2,'upload',$3,$4)
		ON CONFLICT (task_id, name) DO UPDATE SET `+set+` WHERE task_code_sources.`+where+`
		RETURNING `+codeSourceCols, taskID, name, originalName, status))
	if err == nil {
		return s, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CodeSource{}, err
	}
	if !claim {
		// The condition left the row as it was: a Git source has this name.
		return CodeSource{}, ErrCodeSourceNameTaken
	}
	// The condition left the row as it was: a Git source has this name, or
	// the upload's unpack is running.
	var kind string
	err = d.QueryRowContext(ctx, `SELECT kind FROM task_code_sources WHERE task_id=$1 AND name=$2`, taskID, name).Scan(&kind)
	switch {
	case err == nil && kind == "upload":
		return CodeSource{}, ErrCodeSourceAlreadyBusy
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return CodeSource{}, err
	}
	return CodeSource{}, ErrCodeSourceNameTaken
}

// ListCodeSources returns a task's sources with their revisions, oldest first.
func (d *DB) ListCodeSources(ctx context.Context, taskID int64) ([]CodeSource, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+codeSourceCols+` FROM task_code_sources WHERE task_id=$1 ORDER BY id`, taskID)
	if err != nil {
		return nil, err
	}
	out := []CodeSource{}
	for rows.Next() {
		s, err := scanCodeSource(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(out) == 0 {
		return out, nil
	}
	revs, err := d.ListCodeSourceRevisions(ctx, taskID, 0)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Revisions = revs[out[i].ID]
	}
	return out, nil
}

// CodeSource returns one source of a task with its revisions.
func (d *DB) CodeSource(ctx context.Context, taskID, id int64) (CodeSource, error) {
	s, err := scanCodeSource(d.QueryRowContext(ctx, `SELECT `+codeSourceCols+` FROM task_code_sources WHERE id=$1 AND task_id=$2`, id, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return CodeSource{}, ErrCodeSourceNotFound
	}
	if err != nil {
		return CodeSource{}, err
	}
	revs, err := d.ListCodeSourceRevisions(ctx, taskID, id)
	s.Revisions = revs[id]
	return s, err
}

// CodeSourceEgress is the egress grant of a task's git sources: the names of
// their hosts, and the single-address CIDRs of the ones written as addresses.
// The proxy's domain list carries names only, so an address is granted as a
// CIDR. An uploaded archive grants nothing.
func (d *DB) CodeSourceEgress(ctx context.Context, taskID int64) (domains, cidrs []string, err error) {
	rows, err := d.QueryContext(ctx, `SELECT DISTINCT host FROM task_code_sources WHERE task_id=$1 AND kind='git' AND host <> '' ORDER BY host`, taskID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var host string
		if err := rows.Scan(&host); err != nil {
			return nil, nil, err
		}
		if cidr := codesource.HostCIDR(host); cidr != "" {
			cidrs = append(cidrs, cidr)
		} else {
			domains = append(domains, host)
		}
	}
	return domains, cidrs, rows.Err()
}

// Thin wrappers on ExplorationStore: the ToolSet already holds the task's
// exploration store, so the agent tools that describe code sources need no
// extra wiring.

func (s *ExplorationStore) ListCodeSources(taskID int64) ([]CodeSource, error) {
	return s.db.ListCodeSources(context.Background(), taskID)
}

func (s *ExplorationStore) CodeSource(taskID, id int64) (CodeSource, error) {
	return s.db.CodeSource(context.Background(), taskID, id)
}
