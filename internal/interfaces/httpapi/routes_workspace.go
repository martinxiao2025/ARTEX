package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerWorkspaceRoutes registers the workspace routes on mux.
func (s *Server) registerWorkspaceRoutes(mux *apiMux) {
	// workspace file manager (over workDir)
	s.handle(mux, "GET /api/workspace/list", perm.Authenticated, s.wsList)
	s.handle(mux, "GET /api/workspace/read", perm.Authenticated, s.wsRead)
	s.handle(mux, "POST /api/workspace/write", perm.Authenticated, s.wsWrite)
	s.handle(mux, "POST /api/workspace/mkdir", perm.Authenticated, s.wsMkdir)
	s.handle(mux, "DELETE /api/workspace/delete", perm.Authenticated, s.wsDelete)
	s.handle(mux, "GET /api/workspace/download", perm.Authenticated, s.wsDownload)
	s.handle(mux, "POST /api/workspace/upload", perm.Authenticated, s.wsUpload)
}
