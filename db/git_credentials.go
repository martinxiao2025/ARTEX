package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Autumn-27/artex/codesource"
)

// GitCredential is a deploy key for one git host (migration 0040).
//
// The private key and its passphrase are sealed at rest and are opened only
// for the one fetch that uses them: they go to the worker's artex-git-fetch on
// its stdin and never enter agent context, a log line or an API response.
// This is deliberately not a task_credentials row, whose password is rendered
// into the worker's prompt every round.
type GitCredential struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Host        string     `json:"host"`
	Username    string     `json:"username"`
	PublicKey   string     `json:"public_key"`
	Fingerprint string     `json:"fingerprint"`
	Note        string     `json:"note,omitempty"`
	CreatedBy   string     `json:"created_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

// GitCredentialInput is what an operator sends to register a key.
type GitCredentialInput struct {
	Name       string
	Host       string
	Username   string
	PrivateKey string
	Passphrase string
	Note       string
	CreatedBy  string
}

// GitCredentialPatch is the optional part of an update: a nil field keeps
// what is stored. A new private key starts without a passphrase unless the
// patch carries one.
type GitCredentialPatch struct {
	Name       *string
	Host       *string
	Username   *string
	PrivateKey *string
	Passphrase *string
	Note       *string
}

// GitCredentialSecret is a credential opened for one fetch. It exists only in
// the memory of the call that builds the fetch and is never persisted or
// serialized.
type GitCredentialSecret struct {
	GitCredential
	PrivateKey string
	Passphrase string
}

var (
	ErrGitCredentialNotFound  = errors.New("git credential not found")
	ErrGitCredentialNameTaken = errors.New("a git credential with this name already exists")
	ErrGitCredentialInUse     = errors.New("git credential is used by a code source")
	ErrGitCredentialHost      = errors.New("the git credential belongs to another host")
)

var controlCharRe = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)

// Normalize validates a credential and derives its public half. A passphrase
// for a key that needs none is dropped, so nothing useless is sealed.
func (in GitCredentialInput) Normalize() (GitCredentialInput, codesource.PublicKey, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.Note = strings.TrimSpace(in.Note)
	in.CreatedBy = strings.TrimSpace(in.CreatedBy)
	if in.Name == "" {
		return in, codesource.PublicKey{}, errors.New("the credential name is required")
	}
	if len([]rune(in.Name)) > 128 || controlCharRe.MatchString(in.Name) {
		return in, codesource.PublicKey{}, errors.New("the credential name is longer than 128 characters or contains a control character")
	}
	host, err := codesource.NormalizeHost(in.Host)
	if err != nil {
		return in, codesource.PublicKey{}, fmt.Errorf("credential host: %w", err)
	}
	in.Host = host
	if in.Username, err = codesource.NormalizeSSHUser(in.Username); err != nil {
		return in, codesource.PublicKey{}, err
	}
	if len([]rune(in.Note)) > codesource.MaxNoteBytes || controlCharRe.MatchString(in.Note) {
		return in, codesource.PublicKey{}, fmt.Errorf("the note is longer than %d characters or contains a control character", codesource.MaxNoteBytes)
	}
	if len(in.Passphrase) > 1024 || strings.ContainsRune(in.Passphrase, '\x00') {
		return in, codesource.PublicKey{}, errors.New("the passphrase is longer than 1024 bytes or contains a NUL character")
	}
	pub, err := codesource.ParseSSHKey(in.PrivateKey, in.Passphrase)
	if err != nil {
		return in, codesource.PublicKey{}, err
	}
	if !codesource.NeedsPassphrase(in.PrivateKey) {
		in.Passphrase = ""
	}
	return in, pub, nil
}

const gitCredentialCols = `id, name, host, username, public_key, fingerprint, note, created_by, created_at, updated_at, last_used_at`

func scanGitCredential(row interface{ Scan(...any) error }) (GitCredential, error) {
	var c GitCredential
	err := row.Scan(&c.ID, &c.Name, &c.Host, &c.Username, &c.PublicKey, &c.Fingerprint, &c.Note, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.LastUsedAt)
	return c, err
}

func gitCredentialUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_git_credentials_name_lower"
}

// CreateGitCredential validates and registers a credential, sealing its key.
func (d *DB) CreateGitCredential(ctx context.Context, in GitCredentialInput) (GitCredential, error) {
	in, pub, err := in.Normalize()
	if err != nil {
		return GitCredential{}, err
	}
	key, err := sealSecret(colGitKey, in.PrivateKey)
	if err != nil {
		return GitCredential{}, err
	}
	pass, err := sealSecret(colGitPassphrase, in.Passphrase)
	if err != nil {
		return GitCredential{}, err
	}
	c, err := scanGitCredential(d.QueryRowContext(ctx, `
		INSERT INTO git_credentials (name, host, username, private_key, passphrase, public_key, fingerprint, note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING `+gitCredentialCols,
		in.Name, in.Host, in.Username, key, pass, pub.Line, pub.Fingerprint, in.Note, in.CreatedBy))
	if gitCredentialUnique(err) {
		return GitCredential{}, ErrGitCredentialNameTaken
	}
	return c, err
}

// UpdateGitCredential replaces the fields the patch names. A nil field keeps
// what is stored, including the sealed key and passphrase.
func (d *DB) UpdateGitCredential(ctx context.Context, id int64, patch GitCredentialPatch) (GitCredential, error) {
	var stored GitCredential
	var key, pass string
	err := d.QueryRowContext(ctx, `SELECT `+gitCredentialCols+`, private_key, passphrase FROM git_credentials WHERE id=$1`, id).
		Scan(&stored.ID, &stored.Name, &stored.Host, &stored.Username, &stored.PublicKey, &stored.Fingerprint, &stored.Note, &stored.CreatedBy, &stored.CreatedAt, &stored.UpdatedAt, &stored.LastUsedAt, &key, &pass)
	if errors.Is(err, sql.ErrNoRows) {
		return GitCredential{}, ErrGitCredentialNotFound
	}
	if err != nil {
		return GitCredential{}, err
	}
	if key, err = openSecret(colGitKey, key); err != nil {
		return GitCredential{}, err
	}
	if pass, err = openSecret(colGitPassphrase, pass); err != nil {
		return GitCredential{}, err
	}
	in := GitCredentialInput{Name: stored.Name, Host: stored.Host, Username: stored.Username, PrivateKey: key, Passphrase: pass, Note: stored.Note, CreatedBy: stored.CreatedBy}
	if patch.Name != nil {
		in.Name = *patch.Name
	}
	if patch.Host != nil {
		in.Host = *patch.Host
	}
	if patch.Username != nil {
		in.Username = *patch.Username
	}
	if patch.Note != nil {
		in.Note = *patch.Note
	}
	if patch.PrivateKey != nil {
		in.PrivateKey, in.Passphrase = *patch.PrivateKey, ""
	}
	if patch.Passphrase != nil {
		in.Passphrase = *patch.Passphrase
	}
	in, pub, err := in.Normalize()
	if err != nil {
		return GitCredential{}, err
	}
	// The host is the credential's reach: a source names the credential, not
	// the host, so a task that uses this key must not wake up against another
	// server. A key for another host is a new credential.
	if in.Host != stored.Host {
		used, err := d.GitCredentialUseCount(ctx, id)
		if err != nil {
			return GitCredential{}, err
		}
		if used > 0 {
			return GitCredential{}, fmt.Errorf("%w: its host cannot change while %d code source(s) or project(s) use it; register a new credential", ErrGitCredentialInUse, used)
		}
	}
	sealedKey, err := sealSecret(colGitKey, in.PrivateKey)
	if err != nil {
		return GitCredential{}, err
	}
	sealedPass, err := sealSecret(colGitPassphrase, in.Passphrase)
	if err != nil {
		return GitCredential{}, err
	}
	c, err := scanGitCredential(d.QueryRowContext(ctx, `
		UPDATE git_credentials
		SET name=$2, host=$3, username=$4, private_key=$5, passphrase=$6, public_key=$7, fingerprint=$8, note=$9, updated_at=now()
		WHERE id=$1
		RETURNING `+gitCredentialCols,
		id, in.Name, in.Host, in.Username, sealedKey, sealedPass, pub.Line, pub.Fingerprint, in.Note))
	if gitCredentialUnique(err) {
		return GitCredential{}, ErrGitCredentialNameTaken
	}
	return c, err
}

// ListGitCredentials returns every credential, oldest first, without their keys.
func (d *DB) ListGitCredentials(ctx context.Context) ([]GitCredential, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+gitCredentialCols+` FROM git_credentials ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitCredential{}
	for rows.Next() {
		c, err := scanGitCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GitCredential returns one credential without its key.
func (d *DB) GitCredential(ctx context.Context, id int64) (GitCredential, error) {
	c, err := scanGitCredential(d.QueryRowContext(ctx, `SELECT `+gitCredentialCols+` FROM git_credentials WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return GitCredential{}, ErrGitCredentialNotFound
	}
	return c, err
}

// OpenGitCredential unseals a credential for one fetch of a source on host.
// The host check is made here, where the key is, and not only where the
// source is declared: a key is handed out for its own host or not at all.
func (d *DB) OpenGitCredential(ctx context.Context, id int64, host string) (GitCredentialSecret, error) {
	var s GitCredentialSecret
	var key, pass string
	c := &s.GitCredential
	err := d.QueryRowContext(ctx, `SELECT `+gitCredentialCols+`, private_key, passphrase FROM git_credentials WHERE id=$1`, id).
		Scan(&c.ID, &c.Name, &c.Host, &c.Username, &c.PublicKey, &c.Fingerprint, &c.Note, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.LastUsedAt, &key, &pass)
	if errors.Is(err, sql.ErrNoRows) {
		return GitCredentialSecret{}, ErrGitCredentialNotFound
	}
	if err != nil {
		return GitCredentialSecret{}, err
	}
	if c.Host != host {
		return GitCredentialSecret{}, fmt.Errorf("%w (registered for %s, asked for %s)", ErrGitCredentialHost, c.Host, host)
	}
	if s.PrivateKey, err = openSecret(colGitKey, key); err != nil {
		return GitCredentialSecret{}, err
	}
	s.Passphrase, err = openSecret(colGitPassphrase, pass)
	return s, err
}

// GitCredentialUseCount is how many code sources and projects fetch with a
// credential. A project names its key in resources.repo_credential_id; the id
// is compared as text because the column is JSON.
func (d *DB) GitCredentialUseCount(ctx context.Context, id int64) (int64, error) {
	var sources, projects int64
	err := d.QueryRowContext(ctx, `SELECT
	(SELECT count(*) FROM task_code_sources WHERE credential_id=$1),
	(SELECT count(*) FROM projects WHERE resources->>'repo_credential_id' = $2::text)`,
		id, strconv.FormatInt(id, 10)).Scan(&sources, &projects)
	return sources + projects, err
}

// DeleteGitCredential removes a credential no code source and no project uses.
func (d *DB) DeleteGitCredential(ctx context.Context, id int64) error {
	tag, err := d.ExecContext(ctx, `DELETE FROM git_credentials WHERE id=$1
	  AND NOT EXISTS (SELECT 1 FROM task_code_sources WHERE credential_id=$1)
	  AND NOT EXISTS (SELECT 1 FROM projects WHERE resources->>'repo_credential_id' = $2::text)`,
		id, strconv.FormatInt(id, 10))
	if err != nil {
		return err
	}
	if n, _ := tag.RowsAffected(); n == 0 {
		if _, err := d.GitCredential(ctx, id); err != nil {
			return err
		}
		return ErrGitCredentialInUse
	}
	return nil
}

// TouchGitCredential records that a credential was used by a fetch.
func (d *DB) TouchGitCredential(ctx context.Context, id int64) error {
	_, err := d.ExecContext(ctx, `UPDATE git_credentials SET last_used_at=now() WHERE id=$1`, id)
	return err
}

// GitHostKey is the SSH host key pinned for a git host and port.
type GitHostKey struct {
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Keys      string    `json:"keys"`
	SetBy     string    `json:"set_by,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

var ErrGitHostKeyInvalid = errors.New("the host key is not a known_hosts line")

// NormalizeKnownHosts validates known_hosts lines and returns them with one
// trailing newline. Only the forms ssh-keyscan writes are accepted: a host
// pattern, a key type and base64 key, and nothing that opens an option.
func NormalizeKnownHosts(raw string) (string, error) {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(out) >= 16 || controlCharRe.MatchString(line) || strings.ContainsAny(line, "\\\"'`$") {
			return "", ErrGitHostKeyInvalid
		}
		fields := strings.Fields(line)
		hostField := fields[0]
		// A host pattern, not a marker (@cert-authority) or a hashed entry.
		hostPattern := strings.ContainsAny(hostField, ".:[],*?") || hostField == "localhost"
		if len(fields) < 3 || len(fields) > 4 || strings.HasPrefix(hostField, "@") || strings.HasPrefix(hostField, "|") || !hostPattern {
			return "", ErrGitHostKeyInvalid
		}
		if !knownHostsKeyTypeRe.MatchString(fields[1]) {
			return "", ErrGitHostKeyInvalid
		}
		out = append(out, strings.Join(fields[:3], " "))
	}
	if len(out) == 0 {
		return "", ErrGitHostKeyInvalid
	}
	return strings.Join(out, "\n") + "\n", nil
}

var knownHostsKeyTypeRe = regexp.MustCompile(`^(ssh-(ed25519|dss|rsa)|ecdsa-sha2-nistp(256|384|521)|sk-(ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com)$`)

// GitHostKeys returns every pinned host key.
func (d *DB) GitHostKeys(ctx context.Context) ([]GitHostKey, error) {
	rows, err := d.QueryContext(ctx, `SELECT host, port, keys, set_by, updated_at FROM git_host_keys ORDER BY host, port`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GitHostKey{}
	for rows.Next() {
		var k GitHostKey
		if err := rows.Scan(&k.Host, &k.Port, &k.Keys, &k.SetBy, &k.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// GitHostKey returns the pinned key of one host and port, "" when none is.
func (d *DB) GitHostKey(ctx context.Context, host string, port int) (string, error) {
	var keys string
	err := d.QueryRowContext(ctx, `SELECT keys FROM git_host_keys WHERE host=$1 AND port=$2`, host, port).Scan(&keys)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return keys, err
}

// SetGitHostKey pins the key of a host and port.
func (d *DB) SetGitHostKey(ctx context.Context, host string, port int, keys, setBy string) error {
	_, err := d.ExecContext(ctx, `
		INSERT INTO git_host_keys (host, port, keys, set_by)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (host, port) DO UPDATE SET keys=EXCLUDED.keys, set_by=EXCLUDED.set_by, updated_at=now()`,
		host, port, keys, setBy)
	return err
}

// DeleteGitHostKey forgets the pinned key of a host and port: the next fetch
// takes the key the server shows then and pins it again.
func (d *DB) DeleteGitHostKey(ctx context.Context, host string, port int) error {
	_, err := d.ExecContext(ctx, `DELETE FROM git_host_keys WHERE host=$1 AND port=$2`, host, port)
	return err
}

// GitCredentialHost is the host a credential is registered for. It is the
// check a source is stored against; the key itself stays sealed.
func (d *DB) GitCredentialHost(ctx context.Context, id int64) (string, error) {
	var host string
	err := d.QueryRowContext(ctx, `SELECT host FROM git_credentials WHERE id=$1`, id).Scan(&host)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTaskCredentialMissing
	}
	return host, err
}
