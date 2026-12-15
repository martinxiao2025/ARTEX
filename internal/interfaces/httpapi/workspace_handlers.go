package httpapi

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/Autumn-27/artex/internal/runtime/isolation"
)

func (s *Server) fsListFiles(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validSkillName(name) {
		writeErr(w, 400, "invalid skill name")
		return
	}
	dirCP, err := isolation.ResolveSkillDir(s.skillDir, name)
	if err != nil {
		writeErr(w, 400, "invalid path")
		return
	}
	if !dirCP.Exists {
		writeErr(w, 404, "skill not found")
		return
	}
	fi, err := os.Stat(dirCP.RealPath)
	if err != nil || !fi.IsDir() {
		writeErr(w, 404, "skill not found")
		return
	}
	files, err := walkSkillFiles(dirCP.RealPath)
	if err != nil {
		writeErr(w, 500, isolation.SafeFSErr(err))
		return
	}
	if files == nil {
		files = []string{}
	}
	writeJSON(w, 200, map[string]any{"files": files})
}

func (s *Server) fsReadFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validSkillName(name) {
		writeErr(w, 400, "invalid skill name")
		return
	}
	file, errMsg := skillRelPath(r.PathValue("file"))
	if errMsg != "" {
		writeErr(w, 400, errMsg)
		return
	}
	skillExists, cp, err := isolation.ResolveSkillFile(s.skillDir, name, file)
	if err != nil {
		writeErr(w, 400, "invalid path")
		return
	}
	if !skillExists || !cp.Exists {
		writeErr(w, 404, "file not found")
		return
	}
	data, err := os.ReadFile(cp.RealPath)
	if os.IsNotExist(err) {
		writeErr(w, 404, "file not found")
		return
	}
	if err != nil {
		writeErr(w, 500, isolation.SafeFSErr(err))
		return
	}
	writeJSON(w, 200, map[string]any{"content": string(data), "file": file})
}

func (s *Server) fsWriteFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validSkillName(name) {
		writeErr(w, 400, "invalid skill name")
		return
	}
	file, errMsg := skillRelPath(r.PathValue("file"))
	if errMsg != "" {
		writeErr(w, 400, errMsg)
		return
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := decode(w, r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	skillExists, cp, err := isolation.ResolveSkillFile(s.skillDir, name, file)
	if err != nil {
		writeErr(w, 400, "invalid path")
		return
	}
	if !skillExists {
		writeErr(w, 404, "skill not found")
		return
	}
	if cp.RealPath == cp.RealRoot {
		writeErr(w, 400, "invalid path")
		return
	}
	// create parent subdirectory if needed (e.g. scripts/, references/, assets/)
	if err := os.MkdirAll(filepath.Dir(cp.RealPath), 0o755); err != nil {
		writeErr(w, 500, isolation.SafeFSErr(err))
		return
	}
	if err := os.WriteFile(cp.RealPath, []byte(body.Content), 0o644); err != nil {
		writeErr(w, 500, isolation.SafeFSErr(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) fsCreateDir(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validSkillName(name) {
		writeErr(w, 400, "invalid skill name")
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := decode(w, r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	dir, errMsg := skillRelPath(body.Path)
	if errMsg != "" {
		writeErr(w, 400, errMsg)
		return
	}
	skillExists, cp, err := isolation.ResolveSkillFile(s.skillDir, name, dir)
	if err != nil {
		writeErr(w, 400, "invalid path")
		return
	}
	if !skillExists {
		writeErr(w, 404, "skill not found")
		return
	}
	if cp.RealPath == cp.RealRoot {
		writeErr(w, 400, "invalid path")
		return
	}
	if err := os.MkdirAll(cp.RealPath, 0o755); err != nil {
		writeErr(w, 500, isolation.SafeFSErr(err))
		return
	}
	writeJSON(w, 201, map[string]any{"dir": dir})
}

func (s *Server) fsDeletePath(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validSkillName(name) {
		writeErr(w, 400, "invalid skill name")
		return
	}
	file, errMsg := skillRelPath(r.PathValue("file"))
	if errMsg != "" {
		writeErr(w, 400, errMsg)
		return
	}
	skillExists, cp, err := isolation.ResolveSkillFile(s.skillDir, name, file)
	if err != nil {
		writeErr(w, 400, "invalid path")
		return
	}
	if !skillExists || !cp.Exists {
		writeErr(w, 404, "not found")
		return
	}
	if cp.RealPath == cp.RealRoot {
		writeErr(w, 400, "invalid path")
		return
	}
	if err := os.RemoveAll(cp.EntryPath); err != nil {
		writeErr(w, 500, isolation.SafeFSErr(err))
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": file})
}
