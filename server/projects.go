package server

// Projects: the systems an operator tests, and the resources their tasks need
// (GET/POST /api/projects, GET/PATCH/DELETE /api/projects/{id}).
//
// A project is context, never a grant. Its addresses are recorded for the
// operator who creates a task from it; nothing here writes scope, egress or a
// target pin. The deploy key a project names is only referenced, and only when
// it is registered for the repository's own host (db.checkProjectCredential),
// so a project cannot make a key fetch from a host it was not registered for.

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Autumn-27/artex/db"
)

// maxProjectRequestBytes bounds a create or patch body: 4000 characters of
// description and 64 addresses of 2 KiB each fit with room to spare.
const maxProjectRequestBytes = 256 << 10

// projectRequest is the body of a create and of a patch. A patch writes only
// the keys it carries. company_id arrives raw because an explicit null clears
// the company while an omitted key keeps it; resources is replaced whole when
// present ({} empties it, a null counts as absent).
type projectRequest struct {
	Name        *string              `json:"name"`
	CompanyID   json.RawMessage      `json:"company_id"`
	Description *string              `json:"description"`
	Resources   *db.ProjectResources `json:"resources"`
}

func decodeProjectRequest(w http.ResponseWriter, r *http.Request) (*projectRequest, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxProjectRequestBytes)
	var request projectRequest
	if err := decode(w, r, &request); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeErr(w, http.StatusBadRequest, err.Error())
		}
		return nil, false
	}
	return &request, true
}

// optionalIDField reads a nullable id field. present is false when the key was
// omitted; a null gives a nil id and present true, which clears the field. ok
// is false when the key carried something that is not a positive id (a 400 has
// been written).
func optionalIDField(w http.ResponseWriter, raw json.RawMessage, field string) (id *int64, present, ok bool) {
	if len(raw) == 0 {
		return nil, false, true
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, true, true
	}
	var parsed int64
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid "+field)
		return nil, false, false
	}
	return &parsed, true, true
}

func projectPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, http.StatusBadRequest, "bad project id")
		return 0, false
	}
	return id, true
}

func writeProjectError(w http.ResponseWriter, err error) {
	switch {
	// The reason is the request's fault and names the field to fix, so it is
	// passed on as written. It never carries a key: only the key's id and host
	// are compared.
	case errors.Is(err, db.ErrProjectInvalid), errors.Is(err, db.ErrProjectCredentialHost):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrProjectNameConflict):
		writeErr(w, http.StatusConflict, "project name already exists")
	case errors.Is(err, db.ErrProjectNotFound):
		writeErr(w, http.StatusNotFound, "project not found")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

// listProjects serves GET /api/projects, with ?company_id=N narrowing the list
// to the projects of that company.
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var companyID int64
	if raw := r.URL.Query().Get("company_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, http.StatusBadRequest, "bad company id")
			return
		}
		companyID = id
	}
	projects, err := pg.ListProjects(r.Context(), companyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

// createProject serves POST /api/projects.
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	request, ok := decodeProjectRequest(w, r)
	if !ok {
		return
	}
	companyID, _, ok := optionalIDField(w, request.CompanyID, "company_id")
	if !ok {
		return
	}
	input := db.ProjectInput{
		CompanyID: companyID,
		Resources: db.ProjectResources{DeployURLs: []string{}, ProdURLs: []string{}},
		CreatedBy: s.approver(r),
	}
	if request.Name != nil {
		input.Name = *request.Name
	}
	if request.Description != nil {
		input.Description = *request.Description
	}
	if request.Resources != nil {
		input.Resources = *request.Resources
	}
	project, err := pg.CreateProject(r.Context(), input)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

// getProject serves GET /api/projects/{id}.
func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	project, err := pg.GetProject(r.Context(), id)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	if project == nil {
		writeErr(w, http.StatusNotFound, "project not found")
		return
	}
	writeJSON(w, http.StatusOK, project)
}

// patchProject serves PATCH /api/projects/{id}. Only the keys the body carries
// are written; a body without any is refused rather than answered with a
// no-op 200, so a client that lost its payload notices.
func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	request, ok := decodeProjectRequest(w, r)
	if !ok {
		return
	}
	companyID, companyPresent, ok := optionalIDField(w, request.CompanyID, "company_id")
	if !ok {
		return
	}
	patch := db.ProjectPatch{
		Name:         request.Name,
		CompanyID:    companyID,
		SetCompany:   companyPresent,
		Description:  request.Description,
		Resources:    db.ProjectResources{DeployURLs: []string{}, ProdURLs: []string{}},
		SetResources: request.Resources != nil,
	}
	if request.Resources != nil {
		patch.Resources = *request.Resources
	}
	// Through the manager, so the live task DTOs that reference the project
	// pick up its new name.
	project, err := s.m.UpdateProject(r.Context(), id, patch)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, project)
}

// deleteProject serves DELETE /api/projects/{id}. A project takes its recorded
// resources with it and nothing else: its tasks stay, unlinked.
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	deleted, err := s.m.DeleteProject(r.Context(), id)
	if err != nil {
		writeProjectError(w, err)
		return
	}
	if !deleted {
		writeErr(w, http.StatusNotFound, "project not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}
