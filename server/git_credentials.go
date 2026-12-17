package server

// Git credentials and SSH host keys: the deploy keys a task's Git code
// sources authenticate with (GET/POST /api/git-credentials, PUT/DELETE
// /api/git-credentials/{id}) and the host keys pinned for the Git servers
// they are fetched from (GET/PUT/DELETE /api/git-host-keys).
//
// A private key is written once and never read back: the API view carries
// the public half and the fingerprint, which is what a Git server's
// administrator needs to register the key.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/db"
)

// gitCredentialDTO is a deploy key as the API returns it: no private half.
type gitCredentialDTO struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Host        string  `json:"host"`
	Username    string  `json:"username"`
	PublicKey   string  `json:"public_key"`
	Fingerprint string  `json:"fingerprint"`
	Note        string  `json:"note"`
	CreatedBy   string  `json:"created_by,omitempty"`
	InUse       int64   `json:"in_use"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	LastUsedAt  *string `json:"last_used_at,omitempty"`
}

func newGitCredentialDTO(c db.GitCredential, inUse int64) gitCredentialDTO {
	dto := gitCredentialDTO{
		ID: c.ID, Name: c.Name, Host: c.Host, Username: c.Username, PublicKey: c.PublicKey, Fingerprint: c.Fingerprint,
		Note: c.Note, CreatedBy: c.CreatedBy, InUse: inUse,
		CreatedAt: rfc3339(c.CreatedAt), UpdatedAt: rfc3339(c.UpdatedAt),
	}
	if c.LastUsedAt != nil {
		at := rfc3339(*c.LastUsedAt)
		dto.LastUsedAt = &at
	}
	return dto
}

// listGitCredentials serves GET /api/git-credentials, with ?host= narrowing
// the list to the keys that may fetch from that host.
func (s *Server) listGitCredentials(w http.ResponseWriter, r *http.Request) {
	pg := s.m.PG()
	list, err := pg.ListGitCredentials(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	host := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("host")))
	out := make([]gitCredentialDTO, 0, len(list))
	for _, c := range list {
		if host != "" && c.Host != host {
			continue
		}
		inUse, err := pg.GitCredentialUseCount(r.Context(), c.ID)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		out = append(out, newGitCredentialDTO(c, inUse))
	}
	writeJSON(w, 200, out)
}

// gitCredentialReq is the body of a create and of an update. An update
// leaves a field out to keep the stored one; the private key is among them,
// so a rename never has to resend it.
type gitCredentialReq struct {
	Name       string  `json:"name"`
	Host       string  `json:"host"`
	Username   *string `json:"username,omitempty"`
	PrivateKey *string `json:"private_key,omitempty"`
	Passphrase *string `json:"passphrase,omitempty"`
	Note       *string `json:"note,omitempty"`
}

// createGitCredential serves POST /api/git-credentials.
func (s *Server) createGitCredential(w http.ResponseWriter, r *http.Request) {
	var req gitCredentialReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	if req.PrivateKey == nil || strings.TrimSpace(*req.PrivateKey) == "" {
		writeErr(w, 400, "private_key is required")
		return
	}
	username := "git"
	if req.Username != nil {
		username = *req.Username
	}
	note := ""
	if req.Note != nil {
		note = *req.Note
	}
	passphrase := ""
	if req.Passphrase != nil {
		passphrase = *req.Passphrase
	}
	c, err := s.m.PG().CreateGitCredential(r.Context(), db.GitCredentialInput{
		Name: req.Name, Host: req.Host, Username: username,
		PrivateKey: *req.PrivateKey, Passphrase: passphrase, Note: note,
		CreatedBy: s.approver(r),
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, newGitCredentialDTO(c, 0))
}

// updateGitCredential serves PUT /api/git-credentials/{id}.
func (s *Server) updateGitCredential(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid credential id")
		return
	}
	var req gitCredentialReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	name, host := req.Name, req.Host
	c, err := s.m.PG().UpdateGitCredential(r.Context(), id, db.GitCredentialPatch{
		Name: &name, Host: &host, Username: req.Username,
		PrivateKey: req.PrivateKey, Passphrase: req.Passphrase, Note: req.Note,
	})
	if errors.Is(err, db.ErrGitCredentialNotFound) {
		writeErr(w, 404, "git credential not found")
		return
	}
	if err != nil {
		// Only a key that is in use cannot take the change; anything else
		// is the request's fault.
		if errors.Is(err, db.ErrGitCredentialInUse) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	inUse, _ := s.m.PG().GitCredentialUseCount(r.Context(), c.ID)
	writeJSON(w, 200, newGitCredentialDTO(c, inUse))
}

// deleteGitCredential serves DELETE /api/git-credentials/{id}. A key a task
// still uses stays: removing it would leave that task unable to re-fetch.
func (s *Server) deleteGitCredential(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid credential id")
		return
	}
	if err := s.m.PG().DeleteGitCredential(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrGitCredentialNotFound) {
			writeErr(w, 404, "git credential not found")
			return
		}
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

// listGitHostKeys serves GET /api/git-host-keys.
func (s *Server) listGitHostKeys(w http.ResponseWriter, r *http.Request) {
	list, err := s.m.PG().GitHostKeys(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, k := range list {
		out = append(out, map[string]any{
			"host": k.Host, "port": k.Port, "keys": k.Keys, "set_by": k.SetBy, "updated_at": rfc3339(k.UpdatedAt),
		})
	}
	writeJSON(w, 200, out)
}

// setGitHostKey serves PUT /api/git-host-keys with {host, port, keys}: the
// operator replaces what a first fetch accepted (set_by "auto") with the key
// the Git server's administrator published.
func (s *Server) setGitHostKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		Keys string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	host, err := codesource.NormalizeHost(req.Host)
	if err != nil {
		writeErr(w, 400, "invalid host: "+err.Error())
		return
	}
	if req.Port == 0 {
		req.Port = 22
	}
	if req.Port < 1 || req.Port > 65535 {
		writeErr(w, 400, "port must be between 1 and 65535")
		return
	}
	keys, err := db.NormalizeKnownHosts(req.Keys)
	if err != nil {
		writeErr(w, 400, "invalid host key: "+err.Error())
		return
	}
	if err := s.m.PG().SetGitHostKey(r.Context(), host, req.Port, keys, s.approver(r)); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"host": host, "port": req.Port, "keys": keys, "set_by": s.approver(r)})
}

// deleteGitHostKey serves DELETE /api/git-host-keys?host=H&port=P. The next
// fetch of that host accepts whatever key it presents then and pins it.
func (s *Server) deleteGitHostKey(w http.ResponseWriter, r *http.Request) {
	host, err := codesource.NormalizeHost(r.URL.Query().Get("host"))
	if err != nil {
		writeErr(w, 400, "invalid host: "+err.Error())
		return
	}
	port := atoiDefault(r.URL.Query().Get("port"), 22)
	if port < 1 || port > 65535 {
		writeErr(w, 400, "port must be between 1 and 65535")
		return
	}
	if err := s.m.PG().DeleteGitHostKey(r.Context(), host, port); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
}
