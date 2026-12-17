package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Autumn-27/artex/codesource"
	"github.com/jackc/pgx/v5/pgconn"
)

// A project is one system an operator tests: a site, an app, a service. It
// carries the resources work on that system needs (where the code is, where
// the system is deployed, where it runs in production). A project belongs to
// a company; company scope and egress are untouched by it, and nothing in a
// project's resources is a grant: an address becomes scope only through the
// operator-approved path every other scope entry takes (migration 0043).

var (
	ErrProjectInvalid        = errors.New("invalid project")
	ErrProjectNameConflict   = errors.New("project name already exists")
	ErrProjectNotFound       = errors.New("project not found")
	ErrProjectCredentialHost = errors.New("the deploy key is registered for another git host than the repository")
)

const (
	MaxProjectNameRunes        = 120
	MaxProjectDescriptionRunes = 4000
	MaxProjectCreatedByRunes   = 128
	// MaxProjectTextRunes bounds the free-text resource fields (owner, contact).
	MaxProjectTextRunes = 200
	// MaxProjectAddresses bounds each address list, so one project cannot turn
	// into an unbounded scope proposal at task creation.
	MaxProjectAddresses    = 32
	MaxProjectAddressBytes = 2048
)

// ProjectResources is the fixed catalog of what a project exposes to its tasks.
// The keys are the JSON contract with the API and the web client; a task
// category names the keys it expects a project to carry. Addresses are stored
// normalized (see NormalizeTargetAddress) and never empty strings.
type ProjectResources struct {
	// RepoURL is a Git remote (git@host:group/repo, ssh://, https://, http://).
	RepoURL string `json:"repo_url"`
	// RepoRef is the branch or tag to audit; "" is the remote's default.
	RepoRef string `json:"repo_ref"`
	// RepoCredentialID is the deploy key of an SSH repository; 0 for none.
	RepoCredentialID int64 `json:"repo_credential_id"`
	// DeployURLs are the test and deployment addresses.
	DeployURLs []string `json:"deploy_urls"`
	// ProdURLs are the production addresses. They are recorded for the
	// operator and are never proposed as scope by default.
	ProdURLs    []string `json:"prod_urls"`
	PackageName string   `json:"package_name"`
	Owner       string   `json:"owner"`
	Contact     string   `json:"contact"`
}

// ProjectResourceKeys lists the keys of ProjectResources in form order. It is
// the fixed vocabulary of a task category's resource_fields: what a category
// may ask a project to carry.
var ProjectResourceKeys = []string{
	"repo_url", "repo_ref", "repo_credential_id", "deploy_urls", "prod_urls", "package_name", "owner", "contact",
}

// Has reports whether the project carries a resource of the catalog. An unknown
// key counts as missing: a requirement that names nothing can never be met.
func (r ProjectResources) Has(key string) bool {
	switch key {
	case "repo_url":
		return r.RepoURL != ""
	case "repo_ref":
		return r.RepoRef != ""
	case "repo_credential_id":
		return r.RepoCredentialID != 0
	case "deploy_urls":
		return len(r.DeployURLs) > 0
	case "prod_urls":
		return len(r.ProdURLs) > 0
	case "package_name":
		return r.PackageName != ""
	case "owner":
		return r.Owner != ""
	case "contact":
		return r.Contact != ""
	}
	return false
}

// Missing returns, in the order they were listed, the catalog keys of a list of
// required resources that this project does not carry.
func (r ProjectResources) Missing(keys []string) []string {
	var missing []string
	for _, key := range keys {
		if !r.Has(key) {
			missing = append(missing, key)
		}
	}
	return missing
}

// ProjectFindingCounts is the findings of one project, bucketed by severity:
// what the project's tasks recorded, kept after those tasks are deleted.
type ProjectFindingCounts struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
}

// Project is a row of the projects table.
type Project struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	NKey        string           `json:"-"`
	CompanyID   *int64           `json:"company_id"`
	CompanyName string           `json:"company_name,omitempty"`
	Description string           `json:"description"`
	Resources   ProjectResources `json:"resources"`
	// Findings is nil for a project without any finding; reads fill it in.
	Findings  *ProjectFindingCounts `json:"findings,omitempty"`
	CreatedBy string                `json:"created_by,omitempty"`
	CreatedAt time.Time             `json:"created_at"`
	UpdatedAt time.Time             `json:"updated_at"`
}

// ProjectInput is the create payload after normalization.
type ProjectInput struct {
	Name        string
	CompanyID   *int64
	Description string
	Resources   ProjectResources
	CreatedBy   string
}

// ProjectPatch changes only the fields flagged as set: Name and Description
// are non-nil when supplied, CompanyID and Resources carry explicit Set flags
// so a nil company or an empty object can be written.
type ProjectPatch struct {
	Name         *string
	CompanyID    *int64
	SetCompany   bool
	Description  *string
	Resources    ProjectResources
	SetResources bool
}

var hostLabelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// validHostName accepts an IP literal or a dotted host name of valid labels.
func validHostName(host string) bool {
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if !hostLabelRe.MatchString(label) {
			return false
		}
	}
	return true
}

// NormalizeTargetAddress validates one address of a project: an http or https
// URL, or a bare host[:port][/path]. It returns the address with its scheme and
// host in lower case and without a fragment. User information, other schemes
// and anything that is not a host are refused: the address is shown back to
// the operator as a scope proposal, so it must name exactly one target.
func NormalizeTargetAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the address is empty")
	}
	if len(raw) > MaxProjectAddressBytes {
		return "", fmt.Errorf("the address is longer than %d bytes", MaxProjectAddressBytes)
	}
	// A backslash is a path separator to some clients and a plain character to
	// others; refuse it rather than store an address two tools read differently.
	if strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' }) >= 0 {
		return "", errors.New("the address contains a whitespace, control or backslash character")
	}
	bare := !strings.Contains(raw, "://")
	parsed := raw
	if bare {
		// host:port reads as scheme:opaque without the leading slashes.
		parsed = "//" + raw
	}
	u, err := url.Parse(parsed)
	if err != nil {
		return "", errors.New("the address is not a URL or a host name")
	}
	if !bare && u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("only http and https addresses are accepted")
	}
	if u.User != nil {
		return "", errors.New("the address must not carry a user name or password")
	}
	host := strings.ToLower(u.Hostname())
	if !validHostName(host) {
		return "", errors.New("the address has no valid host")
	}
	addressHost := host
	if strings.Contains(host, ":") {
		addressHost = "[" + host + "]"
	}
	if port := u.Port(); port != "" {
		addressHost = net.JoinHostPort(host, port)
	}
	path := u.EscapedPath()
	query := ""
	if u.RawQuery != "" {
		query = "?" + u.RawQuery
	}
	if bare {
		// A bare address carries no root slash ("host", not "host/"), unless a
		// query needs it to keep host and path apart ("host/?v=2").
		if path == "/" && query == "" {
			path = ""
		}
		return addressHost + path + query, nil
	}
	address := u.Scheme + "://" + addressHost
	if path == "" {
		address += "/"
	} else {
		address += path
	}
	return address + query, nil
}

func normalizeProjectAddresses(raw []string, field string) ([]string, error) {
	if len(raw) > MaxProjectAddresses {
		return nil, fmt.Errorf("%w: %s names more than %d addresses", ErrProjectInvalid, field, MaxProjectAddresses)
	}
	out := []string{}
	seen := map[string]bool{}
	for i, item := range raw {
		if strings.TrimSpace(item) == "" {
			continue
		}
		address, err := NormalizeTargetAddress(item)
		if err != nil {
			return nil, fmt.Errorf("%w: %s[%d]: %s", ErrProjectInvalid, field, i, err)
		}
		if seen[address] {
			continue
		}
		seen[address] = true
		out = append(out, address)
	}
	return out, nil
}

func normalizeProjectText(field, value string) (string, error) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > MaxProjectTextRunes {
		return "", fmt.Errorf("%w: %s is longer than %d characters", ErrProjectInvalid, field, MaxProjectTextRunes)
	}
	// Line breaks are fine in a contact; any other control character is not.
	if strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) >= 0 {
		return "", fmt.Errorf("%w: %s contains a control character", ErrProjectInvalid, field)
	}
	return value, nil
}

// Normalize validates a resource catalog and returns it in its stored form.
func (r ProjectResources) Normalize() (ProjectResources, error) {
	out := ProjectResources{DeployURLs: []string{}, ProdURLs: []string{}}
	r.RepoURL = strings.TrimSpace(r.RepoURL)
	if r.RepoURL != "" {
		u, err := codesource.ParseGitURL(r.RepoURL)
		if err != nil {
			return out, fmt.Errorf("%w: repository: %s", ErrProjectInvalid, err)
		}
		out.RepoURL = u.Remote()
	}
	if ref := strings.TrimSpace(r.RepoRef); ref != "" {
		normalized, err := codesource.NormalizeRef(ref)
		if err != nil {
			return out, fmt.Errorf("%w: repository ref: %s", ErrProjectInvalid, err)
		}
		out.RepoRef = normalized
	}
	if r.RepoCredentialID < 0 {
		return out, fmt.Errorf("%w: repo_credential_id is not a valid id", ErrProjectInvalid)
	}
	out.RepoCredentialID = r.RepoCredentialID
	if out.RepoCredentialID > 0 && out.RepoURL == "" {
		return out, fmt.Errorf("%w: a deploy key needs a repository", ErrProjectInvalid)
	}
	var err error
	if out.DeployURLs, err = normalizeProjectAddresses(r.DeployURLs, "deploy_urls"); err != nil {
		return out, err
	}
	if out.ProdURLs, err = normalizeProjectAddresses(r.ProdURLs, "prod_urls"); err != nil {
		return out, err
	}
	if pkg := strings.TrimSpace(r.PackageName); pkg != "" {
		normalized, err := NormalizeAndroidPackage(pkg)
		if err != nil {
			return out, fmt.Errorf("%w: package name: %s", ErrProjectInvalid, err)
		}
		out.PackageName = normalized
	}
	if out.Owner, err = normalizeProjectText("owner", r.Owner); err != nil {
		return out, err
	}
	if out.Contact, err = normalizeProjectText("contact", r.Contact); err != nil {
		return out, err
	}
	return out, nil
}

func normalizeProjectName(name string) (string, string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch {
	case name == "":
		return "", "", fmt.Errorf("%w: name is required", ErrProjectInvalid)
	case utf8.RuneCountInString(name) > MaxProjectNameRunes:
		return "", "", fmt.Errorf("%w: name exceeds %d characters", ErrProjectInvalid, MaxProjectNameRunes)
	}
	return name, strings.ToLower(name), nil
}

func normalizeProjectDescription(description string) (string, error) {
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > MaxProjectDescriptionRunes {
		return "", fmt.Errorf("%w: description exceeds %d characters", ErrProjectInvalid, MaxProjectDescriptionRunes)
	}
	return description, nil
}

const projectCols = `project.id, project.name, project.nkey, project.company_id, COALESCE(company.name, ''),
       project.description, project.resources, project.created_by, project.created_at, project.updated_at`

// projectJoin resolves the company name of whichever row set is aliased
// `project`: the table, or the RETURNING rows of a write (aliased the same way,
// so the column list reads identically).
const projectJoin = ` LEFT JOIN companies company ON company.id = project.company_id`

const projectFrom = ` FROM projects project` + projectJoin

func scanProject(row interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var resources []byte
	if err := row.Scan(&p.ID, &p.Name, &p.NKey, &p.CompanyID, &p.CompanyName, &p.Description, &resources,
		&p.CreatedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return p, err
	}
	p.Resources = ProjectResources{DeployURLs: []string{}, ProdURLs: []string{}}
	if len(resources) > 0 {
		if err := json.Unmarshal(resources, &p.Resources); err != nil {
			return p, fmt.Errorf("project %d resources: %w", p.ID, err)
		}
		if p.Resources.DeployURLs == nil {
			p.Resources.DeployURLs = []string{}
		}
		if p.Resources.ProdURLs == nil {
			p.Resources.ProdURLs = []string{}
		}
	}
	return p, nil
}

// checkProjectCredential makes sure the deploy key a project names exists and
// is registered for the host of the project's repository: a key is handed out
// for its own host or not at all (see OpenGitCredential), so a key on another
// host would make every task created from this project fail its first fetch.
func (d *DB) checkProjectCredential(ctx context.Context, resources ProjectResources) error {
	if resources.RepoCredentialID <= 0 || resources.RepoURL == "" {
		return nil
	}
	host, err := codesource.ParseGitURL(resources.RepoURL)
	if err != nil {
		return fmt.Errorf("%w: repository: %s", ErrProjectInvalid, err)
	}
	keyHost, err := d.GitCredentialHost(ctx, resources.RepoCredentialID)
	if errors.Is(err, ErrTaskCredentialMissing) {
		return fmt.Errorf("%w: the deploy key does not exist", ErrProjectInvalid)
	}
	if err != nil {
		return err
	}
	if keyHost != host.Host {
		return fmt.Errorf("%w (the repository is on %s, the key on %s)", ErrProjectCredentialHost, host.Host, keyHost)
	}
	return nil
}

// CreateProject validates and registers a project. A name that differs from an
// existing one only in case or spacing is a conflict.
func (d *DB) CreateProject(ctx context.Context, in ProjectInput) (*Project, error) {
	name, nkey, err := normalizeProjectName(in.Name)
	if err != nil {
		return nil, err
	}
	description, err := normalizeProjectDescription(in.Description)
	if err != nil {
		return nil, err
	}
	resources, err := in.Resources.Normalize()
	if err != nil {
		return nil, err
	}
	if err := d.checkProjectCredential(ctx, resources); err != nil {
		return nil, err
	}
	if in.CompanyID != nil && *in.CompanyID <= 0 {
		return nil, fmt.Errorf("%w: company id must be positive", ErrProjectInvalid)
	}
	createdBy := strings.TrimSpace(in.CreatedBy)
	if utf8.RuneCountInString(createdBy) > MaxProjectCreatedByRunes {
		return nil, fmt.Errorf("%w: created_by exceeds %d characters", ErrProjectInvalid, MaxProjectCreatedByRunes)
	}
	resourcesJSON, err := json.Marshal(resources)
	if err != nil {
		return nil, err
	}
	project, err := scanProject(d.QueryRowContext(ctx, `
WITH inserted AS (
    INSERT INTO projects(name, nkey, company_id, description, resources, created_by)
    VALUES ($1,$2,$3,$4,$5::jsonb,$6)
    ON CONFLICT (nkey) DO NOTHING
    RETURNING *
)
SELECT `+projectCols+` FROM inserted project`+projectJoin,
		name, nkey, in.CompanyID, description, string(resourcesJSON), createdBy))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProjectNameConflict
	}
	if projectForeignKeyViolation(err) {
		return nil, fmt.Errorf("%w: the linked company does not exist", ErrProjectInvalid)
	}
	if err != nil {
		return nil, err
	}
	return &project, nil
}

// ListProjects returns every project, or the projects of one company when
// companyID is positive, ordered by name.
func (d *DB) ListProjects(ctx context.Context, companyID int64) ([]*Project, error) {
	rows, err := d.QueryContext(ctx, `SELECT `+projectCols+projectFrom+`
WHERE $1::bigint = 0 OR project.company_id = $1::bigint
ORDER BY project.name, project.id`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Project{}
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, &project)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, d.attachProjectFindingCounts(ctx, out)
}

// attachProjectFindingCounts fills every project's finding counts with one
// grouped read. A project without a finding keeps nil.
func (d *DB) attachProjectFindingCounts(ctx context.Context, projects []*Project) error {
	if len(projects) == 0 {
		return nil
	}
	rows, err := d.QueryContext(ctx, `SELECT f.project_id, COUNT(*),
	COUNT(*) FILTER (WHERE f.severity = 'critical'),
	COUNT(*) FILTER (WHERE f.severity = 'high'),
	COUNT(*) FILTER (WHERE f.severity = 'medium'),
	COUNT(*) FILTER (WHERE f.severity = 'low')
	FROM findings f WHERE f.project_id IS NOT NULL GROUP BY f.project_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[int64]ProjectFindingCounts, len(projects))
	for rows.Next() {
		var id int64
		var counts ProjectFindingCounts
		if err := rows.Scan(&id, &counts.Total, &counts.Critical, &counts.High, &counts.Medium, &counts.Low); err != nil {
			return err
		}
		byID[id] = counts
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, project := range projects {
		if counts, ok := byID[project.ID]; ok {
			project.Findings = &counts
		}
	}
	return nil
}

// GetProject returns nil when the id does not exist.
func (d *DB) GetProject(ctx context.Context, id int64) (*Project, error) {
	project, err := scanProject(d.QueryRowContext(ctx, `SELECT `+projectCols+projectFrom+` WHERE project.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := d.attachProjectFindingCounts(ctx, []*Project{&project}); err != nil {
		return nil, err
	}
	return &project, nil
}

func projectUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func projectForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// PatchProject atomically changes only the supplied fields. Keeping the merge
// in one UPDATE prevents concurrent disjoint PATCH requests from losing each
// other's changes.
func (d *DB) PatchProject(ctx context.Context, id int64, patch ProjectPatch) (*Project, error) {
	if patch.Name == nil && !patch.SetCompany && patch.Description == nil && !patch.SetResources {
		return nil, fmt.Errorf("%w: no fields supplied", ErrProjectInvalid)
	}
	var nkey *string
	if patch.Name != nil {
		name, key, err := normalizeProjectName(*patch.Name)
		if err != nil {
			return nil, err
		}
		patch.Name, nkey = &name, &key
	}
	if patch.Description != nil {
		description, err := normalizeProjectDescription(*patch.Description)
		if err != nil {
			return nil, err
		}
		patch.Description = &description
	}
	if patch.SetCompany && patch.CompanyID != nil && *patch.CompanyID <= 0 {
		return nil, fmt.Errorf("%w: company id must be positive", ErrProjectInvalid)
	}
	resources, resourcesJSON := ProjectResources{DeployURLs: []string{}, ProdURLs: []string{}}, []byte("{}")
	if patch.SetResources {
		normalized, err := patch.Resources.Normalize()
		if err != nil {
			return nil, err
		}
		resources = normalized
		if err := d.checkProjectCredential(ctx, resources); err != nil {
			return nil, err
		}
		if resourcesJSON, err = json.Marshal(resources); err != nil {
			return nil, err
		}
	}
	project, err := scanProject(d.QueryRowContext(ctx, `
WITH updated AS (
    UPDATE projects SET
        name        = CASE WHEN $2::boolean THEN $3::text ELSE name END,
        nkey        = CASE WHEN $2::boolean THEN $4::text ELSE nkey END,
        company_id  = CASE WHEN $5::boolean THEN $6::bigint ELSE company_id END,
        description = CASE WHEN $7::boolean THEN $8::text ELSE description END,
        resources   = CASE WHEN $9::boolean THEN $10::jsonb ELSE resources END
    WHERE id=$1
    RETURNING *
)
SELECT `+projectCols+` FROM updated project`+projectJoin,
		id,
		patch.Name != nil, patch.Name, nkey,
		patch.SetCompany, patch.CompanyID,
		patch.Description != nil, patch.Description,
		patch.SetResources, string(resourcesJSON)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProjectNotFound
	}
	if projectUniqueViolation(err) {
		return nil, ErrProjectNameConflict
	}
	if projectForeignKeyViolation(err) {
		return nil, fmt.Errorf("%w: the linked company does not exist", ErrProjectInvalid)
	}
	if err != nil {
		return nil, err
	}
	return &project, nil
}

// DeleteProject removes a project and reports whether it existed. A project
// takes its recorded resources with it and nothing else.
func (d *DB) DeleteProject(ctx context.Context, id int64) (bool, error) {
	result, err := d.ExecContext(ctx, `DELETE FROM projects WHERE id=$1`, id)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}
