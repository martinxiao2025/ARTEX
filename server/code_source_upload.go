package server

// The upload fallback of code sources: code that has no Git host the
// platform can reach comes as an archive the operator uploads. The panel
// stores it in the task directory, which is the worker's /workspace, and the
// sandbox helper unpacks it the way it fetches a repository: inside the
// sandbox, into a checkout that appears whole or not at all, beside the
// revision it replaces. The panel never opens the archive itself.
//
// An archive is uploaded for a task that exists (uploadTaskCodeSource), or
// with the task while it is being created: that request is multipart, its
// JSON in a "payload" part and each archive a file.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/db"
)

const (
	// codeSourceUploadLimit bounds the body of a code source upload: the
	// archive at most codesource.MaxUploadBytes, plus the multipart envelope.
	codeSourceUploadLimit = codesource.MaxUploadBytes + chatUploadMultipartOverhead
	// uploadFormMemory is what ParseMultipartForm may keep in memory.
	uploadFormMemory = 32 << 20
	// createPayloadField is the multipart part that carries the request of a
	// task creation as JSON; the archives of that task are file parts.
	createPayloadField = "payload"
)

// Why an uploaded archive is refused.
var (
	errCodeSourceNotArchive = errors.New("the code source must be a .zip, a .tar, a .tar.gz or a .tgz archive")
	errCodeSourceTooLarge   = errors.New("the archive exceeds the 256 MiB upload limit")
)

// codeSourceUpload is an uploaded archive on its way to becoming a code
// source: the request's file, and the name of the checkout.
type codeSourceUpload struct {
	name         string
	originalName string
	ext          string
	file         *multipart.FileHeader
}

// uploadFileName is an archive's name as the browser sent it, without any
// directory.
func uploadFileName(raw string) string {
	return path.Base(filepath.ToSlash(raw))
}

// codeSourceUploadOf checks an uploaded archive and names its checkout: the
// name given, else the archive's name without its extension.
func codeSourceUploadOf(given string, hdr *multipart.FileHeader) (codeSourceUpload, error) {
	originalName := uploadFileName(hdr.Filename)
	ext := codesource.ArchiveExt(originalName)
	if ext == "" {
		return codeSourceUpload{}, errCodeSourceNotArchive
	}
	if hdr.Size > codesource.MaxUploadBytes {
		return codeSourceUpload{}, errCodeSourceTooLarge
	}
	name := strings.TrimSpace(given)
	if name == "" {
		// The archive's name without its extension, in the case it was
		// uploaded with (the extension was matched case-insensitively).
		if stem, ok := strings.CutSuffix(strings.ToLower(originalName), ext); ok {
			name = originalName[:len(stem)]
		}
	}
	return codeSourceUpload{name: name, originalName: originalName, ext: ext, file: hdr}, codesource.CheckDirName(name)
}

// codeSourceUploadStatus is how a refused archive is answered.
func codeSourceUploadStatus(err error) int {
	if errors.Is(err, errCodeSourceTooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

// readCreateTaskMultipart reads a task creation that carries uploaded
// archives: a multipart body with the request as JSON in a "payload" part and
// each archive as a file, which the task's sources name by file name
// (codeSourceReq.Upload). The whole request is read before any of it is
// looked at, so a malformed one creates nothing.
func readCreateTaskMultipart(w http.ResponseWriter, r *http.Request) (req createTaskReq, files []*multipart.FileHeader, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBodyBytes)
	if err := r.ParseMultipartForm(uploadFormMemory); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, "the request exceeds the 512 MiB limit of a task with uploaded archives")
			return req, nil, false
		}
		writeErr(w, 400, "failed to parse the request: "+err.Error())
		return req, nil, false
	}
	defer r.MultipartForm.RemoveAll()
	if err := json.Unmarshal([]byte(r.FormValue(createPayloadField)), &req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return req, nil, false
	}
	for _, field := range r.MultipartForm.File {
		files = append(files, field...)
	}
	return req, files, true
}

// uploadCodeSourceOf is the source of a task creation that names one of the
// request's archives. The name returned is the checkout's.
func uploadCodeSourceOf(src codeSourceReq, files []*multipart.FileHeader) (codeSourceUpload, string, error) {
	var hdr *multipart.FileHeader
	for _, f := range files {
		if uploadFileName(f.Filename) == uploadFileName(src.Upload) {
			hdr = f
			break
		}
	}
	if hdr == nil {
		return codeSourceUpload{}, "", fmt.Errorf("the archive %q is not part of the request", src.Upload)
	}
	up, err := codeSourceUploadOf(src.Name, hdr)
	return up, up.name, err
}

// uploadTaskCodeSource serves POST /api/tasks/{id}/code-sources/upload: one
// archive (multipart field "file": a .zip, a .tar, a .tar.gz or a .tgz) and
// an optional checkout name (field "name"; without it the archive's name
// without its extension). The archive becomes a code source of the task and
// is unpacked in the background, because a large one takes a while; a
// running task is paused for that and resumed once the checkout is in place.
//
// An upload under the name of an existing upload replaces its code: the
// unpack becomes that source's next revision and the earlier checkout is kept
// beside it, so a retest can compare the two. Its unpack is claimed before
// the archive is stored, so while one is running a second upload of that
// source is refused (409) instead of replacing the archive under it.
func (s *Server) uploadTaskCodeSource(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskCredentialTaskID(w, r)
	if !ok {
		return
	}
	t, _ := s.m.Task(r.PathValue("id"))
	if !s.engine.beginTaskOperation(t.ID) {
		writeErr(w, 409, "task is being deleted")
		return
	}
	defer s.engine.decInflight(t.ID)

	r.Body = http.MaxBytesReader(w, r.Body, codeSourceUploadLimit)
	if err := r.ParseMultipartForm(uploadFormMemory); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, errCodeSourceTooLarge.Error())
			return
		}
		writeErr(w, 400, "failed to parse the upload: "+err.Error())
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		writeErr(w, 400, "upload exactly one archive, in form field file")
		return
	}
	up, err := codeSourceUploadOf(r.FormValue("name"), files[0])
	if err != nil {
		writeErr(w, codeSourceUploadStatus(err), err.Error())
		return
	}

	// What cannot be is refused before anything of the task is touched: a
	// Git source owns the name, a fetch of this upload is running and reads
	// the archive this one would replace, or the task has all the sources it
	// may have.
	pg := s.m.PG()
	sources, err := pg.ListCodeSources(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// A name that differs from a source's only by case would be the same
	// directory on some file systems, so it counts as that source's name.
	known := false
	for _, src := range sources {
		if !strings.EqualFold(src.Name, up.name) {
			continue
		}
		switch {
		case src.Kind != "upload":
			writeErr(w, http.StatusConflict, "a git code source of this task has this name; give the upload another name")
			return
		case src.Name != up.name:
			writeErr(w, http.StatusConflict, "the code source "+src.Name+" has this name up to case; upload under exactly that name to replace its code")
			return
		case src.Status == db.CodeSourceFetching:
			writeErr(w, http.StatusConflict, "a fetch of this code source is already running")
			return
		}
		known = true
	}
	if !known && len(sources) >= db.MaxCodeSources {
		writeErr(w, 400, fmt.Sprintf("a task has at most %d code sources", db.MaxCodeSources))
		return
	}

	// A task that is running has agent processes in its workspace: pause it,
	// which kills them, before the archive is written there. A paused, queued
	// or finished task has none.
	held, resumes, err := s.holdTaskForFetch(t)
	if err != nil {
		writeErr(w, http.StatusConflict, "cannot pause the task for the upload: "+err.Error())
		return
	}
	// The archive becomes the source's and its unpack is claimed in one
	// statement, before the archive is stored: an upload whose unpack is
	// running keeps its archive, and a second one is refused. From here on
	// the claim is held, and must be recorded one way or the other.
	src, err := s.m.PG().ClaimUploadCodeSource(r.Context(), id, up.name, up.originalName)
	if err != nil {
		s.releaseTaskAfterFetch(t, held)
		switch {
		case errors.Is(err, db.ErrCodeSourceNameTaken):
			writeErr(w, http.StatusConflict, "a git code source of this task has this name; give the upload another name")
		case errors.Is(err, db.ErrCodeSourceAlreadyBusy):
			writeErr(w, http.StatusConflict, "a fetch of this code source is already running")
		default:
			writeErr(w, http.StatusInternalServerError, "the archive could not be stored: "+err.Error())
		}
		return
	}
	if err := s.storeCodeSourceArchive(id, up); err != nil {
		err = fmt.Errorf("the archive could not be stored: %w", err)
		if ferr := s.m.PG().FinishCodeSourceFetch(r.Context(), src.ID, nil, err.Error(), "upload"); ferr != nil {
			log.Printf("[code-source] task %d: record that the upload of %s was not stored: %v", id, src.Name, ferr)
		}
		s.reportCodeSourceFailure(t, src, err)
		s.releaseTaskAfterFetch(t, held)
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	go s.refetchCodeSource(t, src, held)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": src.ID, "name": src.Name, "status": db.CodeSourceFetching, "resumes_task": resumes,
	})
}

// storeCodeSourceArchive writes the uploaded archive where the worker's
// helper expects it, for the task's upload under its name.
func (s *Server) storeCodeSourceArchive(taskID int64, up codeSourceUpload) error {
	root, err := os.OpenRoot(s.m.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	rel := codeSourceArchiveRel(taskID, up.name, up.ext)
	if err := ensureRootRealDir(root, filepath.Dir(rel), 0o755); err != nil {
		return err
	}
	// What stands there is replaced, never written through: an agent of the
	// task could have left a link in its place. It goes first, and the new
	// file is created exclusively, so a link planted meanwhile fails the
	// write instead of redirecting it.
	if err := root.Remove(rel); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeRootUpload(root, rel, up.file)
}

// codeSourceArchiveRel is where the archive of an upload is stored on the
// panel's disk, relative to the data directory: the task directory is what
// the worker mounts as /workspace, so this is codesource.UploadArchivePath
// seen from the panel.
func codeSourceArchiveRel(taskID int64, name, ext string) string {
	return filepath.Join("tasks", strconv.FormatInt(taskID, 10),
		filepath.FromSlash(codesource.UploadDirName), name+ext)
}

// writeRootUpload copies one multipart file into root at rel, a new file.
func writeRootUpload(root *os.Root, rel string, hdr *multipart.FileHeader) error {
	src, err := hdr.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		_ = root.Remove(rel)
		return err
	}
	if err := out.Close(); err != nil {
		_ = root.Remove(rel)
		return err
	}
	return nil
}

// removeCodeSourceArchive removes the archive of an upload once its checkout
// is in place and recorded. It is the panel's file: the worker may not be
// allowed to remove it. One that is already gone is no error.
func (s *Server) removeCodeSourceArchive(taskID int64, src db.CodeSource) {
	ext := codesource.ArchiveExt(src.URL)
	if ext == "" {
		return
	}
	root, err := os.OpenRoot(s.m.dir)
	if err != nil {
		return
	}
	defer root.Close()
	rel := codeSourceArchiveRel(taskID, src.Name, ext)
	if err := root.Remove(rel); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("[code-source] task %d: remove the uploaded archive of %s: %v", taskID, src.Name, err)
	}
}
