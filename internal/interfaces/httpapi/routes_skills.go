package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerSkillsRoutes registers the skills routes on mux.
func (s *Server) registerSkillsRoutes(mux *apiMux) {
	s.handle(mux, "GET /api/skill-gaps", perm.Authenticated, s.skillGaps)
	// Skill CRUD (filesystem)
	s.handle(mux, "GET /api/skills", perm.Authenticated, s.fsListSkills)
	s.handle(mux, "POST /api/skills", perm.Authenticated, s.fsCreateSkill)
	s.handle(mux, "POST /api/skills/upload", perm.Authenticated, s.fsUploadSkill)
	s.handle(mux, "DELETE /api/skills/{name}", perm.Authenticated, s.fsDeleteSkill)
	s.handle(mux, "GET /api/skills/missing", perm.Authenticated, s.fsMissingSkills)   // names of skills that were invoked but do not exist
	s.handle(mux, "GET /api/skills/{name}/usage", perm.Authenticated, s.fsSkillUsage) // recent invocations of one skill
	s.handle(mux, "PUT /api/skills/{name}/meta", perm.Authenticated, s.fsUpdateSkillMeta)
	s.handle(mux, "POST /api/skills/{name}/dirs", perm.Authenticated, s.fsCreateDir)
	s.handle(mux, "GET /api/skills/{name}/files", perm.Authenticated, s.fsListFiles)
	// {file...} captures path segments including slashes (e.g. scripts/extract.py)
	s.handle(mux, "GET /api/skills/{name}/files/{file...}", perm.Authenticated, s.fsReadFile)
	s.handle(mux, "PUT /api/skills/{name}/files/{file...}", perm.Authenticated, s.fsWriteFile)
	s.handle(mux, "DELETE /api/skills/{name}/files/{file...}", perm.Authenticated, s.fsDeletePath)
}
