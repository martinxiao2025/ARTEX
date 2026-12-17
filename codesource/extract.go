package codesource

// Uploaded archives: the fallback code source for code that has no Git host
// the platform can reach. The archive is unpacked inside the task sandbox by
// the same helper that fetches Git sources, with the same guarantees: the
// checkout appears whole or not at all, a previous revision stays beside the
// new one, and nothing from the archive lands outside the checkout.

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Limits of an uploaded archive and of what it may unpack to.
const (
	MaxUploadBytes  = 256 << 20
	MaxExtractFiles = 60000
	MaxExtractBytes = 2 << 30
	// maxLinkTarget bounds the link target stored in an archive entry.
	maxLinkTarget = 4096
)

// ErrBadArchive is an entry that would land outside the checkout or is of a
// kind the helper never writes; the message names the entry.
var errOutsideCheckout = errors.New("names a place outside the checkout")

// ArchiveExt is the extension of an archive the helper can unpack, lower
// case and with the dot: ".zip", ".tar", ".tar.gz" or ".tgz". Any other file
// name gives "". The longest match wins, so a .tar.gz is not a .gz.
func ArchiveExt(fileName string) string {
	name := strings.ToLower(path.Base(strings.ReplaceAll(fileName, "\\", "/")))
	for _, ext := range []string{".tar.gz", ".tgz", ".tar", ".zip"} {
		if strings.HasSuffix(name, ext) {
			return ext
		}
	}
	return ""
}

// validateDest is the contract of a checkout directory: an absolute, clean
// path directly under the configured sources directory, with a name that is
// never an option and never .git.
func validateDest(dest string, opt Options) error {
	// The worker's paths use forward slashes; a backslash in one is a path
	// trick, not a separator. On Windows, where it is the separator, the
	// clean-path comparison here is the whole check.
	if dest == "" || dest != filepath.Clean(dest) || !filepath.IsAbs(dest) ||
		(os.PathSeparator != '\\' && strings.Contains(dest, "\\")) {
		return errors.New("the checkout directory must be an absolute, clean path")
	}
	if opt.DestRoot == "" || filepath.Clean(opt.DestRoot) != opt.DestRoot {
		return errors.New("no sources directory configured")
	}
	rel, err := filepath.Rel(opt.DestRoot, dest)
	if err != nil || rel == "." || filepath.Base(rel) != rel {
		return errors.New("the checkout directory must be directly under the sources directory")
	}
	return CheckDirName(rel)
}

// validateUploadPath is the contract of an uploaded archive in the worker:
// an absolute, clean path directly under the upload directory, named after
// the checkout it becomes and with a type the helper unpacks.
func validateUploadPath(archive, dest, uploadRoot string) error {
	if archive == "" || archive != filepath.Clean(archive) || !filepath.IsAbs(archive) ||
		(os.PathSeparator != '\\' && strings.Contains(archive, "\\")) {
		return errors.New("the archive path must be an absolute, clean path")
	}
	if filepath.Dir(archive) != filepath.Clean(uploadRoot) {
		return errors.New("the archive must be directly under the upload directory")
	}
	base := filepath.Base(archive)
	ext := ArchiveExt(base)
	if ext == "" || strings.TrimSuffix(base, ext) != filepath.Base(dest) {
		return errors.New("the archive must be named after the checkout and be a .zip, .tar or .tar.gz")
	}
	return nil
}

// ExtractArgv is the command the panel runs in the worker for an uploaded
// archive at archive, a path inside the worker.
func (a Args) ExtractArgv(archive string) []string {
	return []string{FetchBin, "extract", "--archive", archive, "--dest", a.Dest,
		"--prev-rev", strconv.Itoa(a.PrevRev), "--prev-commit", a.PrevCommit}
}

// Extract unpacks an uploaded archive into args.Dest. The tree is unpacked
// into a staging directory and only moved into place once it is complete; a
// previous revision (args.PrevRev, args.PrevCommit, the commit empty for an
// upload) is kept beside it unless the two trees are identical. A zip, a tar
// or a gzipped tar is accepted, by the archive's extension. The archive
// itself is left where it is: the panel removes it once the revision is
// recorded, so one that could not be unpacked stays for another try.
func Extract(ctx context.Context, archive string, args Args, opt Options) (Result, error) {
	if err := validateDest(args.Dest, opt); err != nil {
		return Result{}, &FetchError{Message: err.Error(), Code: "args"}
	}
	if args.PrevRev < 0 {
		return Result{}, &FetchError{Message: "the previous revision cannot be negative", Code: "args"}
	}
	if opt.UploadRoot != "" {
		if err := validateUploadPath(archive, args.Dest, opt.UploadRoot); err != nil {
			return Result{}, &FetchError{Message: err.Error(), Code: "args"}
		}
	}
	info, err := os.Stat(archive)
	if err != nil {
		return Result{}, &FetchError{Message: "the uploaded archive is not in the task directory: " + err.Error(), Code: "not_found"}
	}
	if info.Size() > MaxUploadBytes {
		return Result{}, &FetchError{Message: fmt.Sprintf("the archive is larger than the %d MiB an upload may have", MaxUploadBytes>>20), Code: "upload"}
	}
	parent := filepath.Dir(args.Dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Result{}, &FetchError{Message: "cannot create the sources directory: " + err.Error(), Code: "tool"}
	}
	fresh, err := os.MkdirTemp(parent, ".fetch-")
	if err != nil {
		return Result{}, &FetchError{Message: "cannot create a staging directory: " + err.Error(), Code: "tool"}
	}
	defer os.RemoveAll(fresh)
	tree := filepath.Join(fresh, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		return Result{}, toolFailure("cannot create the checkout directory", err)
	}
	budget := &extractBudget{}
	switch ArchiveExt(archive) {
	case ".zip":
		err = unpackZip(archive, tree, budget)
	case ".tar":
		err = unpackTar(archive, tree, budget, false)
	case ".tar.gz", ".tgz":
		err = unpackTar(archive, tree, budget, true)
	default:
		err = errors.New("only a .zip, .tar or .tar.gz archive can be unpacked")
	}
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, &FetchError{Message: "the unpack was interrupted: " + ctx.Err().Error(), Code: "canceled"}
		}
		return Result{}, &FetchError{Message: "cannot unpack the archive: " + err.Error(), Code: "upload"}
	}
	// An export that wraps everything in one directory (a GitHub or GitLab
	// download) is that directory's content.
	if err := unwrapSingleDir(tree); err != nil {
		return Result{}, toolFailure("cannot lay out the checkout", err)
	}
	res := Result{ChangedFiles: -1, Upload: filepath.Base(archive)}
	res.FileCount, res.SizeBytes = treeStats(tree)
	return putInPlace(args, tree, res)
}

// extractBudget bounds what an archive unpacks to, whatever its entries claim.
type extractBudget struct {
	files int64
	bytes int64
}

func (b *extractBudget) file(name string) error {
	b.files++
	if b.files > MaxExtractFiles {
		return fmt.Errorf("%s: the archive holds more than %d files", name, MaxExtractFiles)
	}
	return nil
}

// dstWriter is a file under construction whose bytes count against the
// budget and stop the copy once it is spent.
type dstWriter struct {
	path   string
	perm   fs.FileMode
	budget *extractBudget
	name   string
	f      *os.File
}

func (w *dstWriter) Write(p []byte) (int, error) {
	if w.f == nil {
		f, err := os.OpenFile(w.path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, w.perm)
		if err != nil {
			return 0, err
		}
		w.f = f
	}
	if w.budget.bytes+int64(len(p)) > MaxExtractBytes {
		_ = w.close()
		return 0, fmt.Errorf("%s: the archive unpacks to more than %d bytes", w.name, MaxExtractBytes)
	}
	n, err := w.f.Write(p)
	w.budget.bytes += int64(n)
	return n, err
}

// close finishes a file dstWriter wrote, if it opened one.
func (w *dstWriter) close() error {
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// safeEntry is where an archive entry lands, relative to the checkout root.
// A name that leads outside it, absolute or through "..", is refused; a
// backslash is taken for the separator a Windows-made archive means by it,
// so it cannot smuggle a name past the check.
func safeEntry(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("%q %w", name, errOutsideCheckout)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%q %w", name, errOutsideCheckout)
	}
	return clean, nil
}

// safeLinkTarget refuses a link target that is absolute or leaves the
// checkout through "..": a link is only ever followed inside it.
func safeLinkTarget(entry, target string) error {
	if target == "" || strings.HasPrefix(target, "/") || strings.ContainsRune(target, 0) {
		return fmt.Errorf("link %s points outside the checkout (%q)", entry, target)
	}
	resolved := path.Clean(path.Join(path.Dir(entry), strings.ReplaceAll(target, "\\", "/")))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("link %s points outside the checkout (%q)", entry, target)
	}
	return nil
}

// skipEntry is an archive member that is not code: the resource forks macOS
// adds to a zip.
func skipEntry(name string) bool {
	return name == "__MACOSX" || strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(name, "\\__MACOSX\\") ||
		strings.HasPrefix(name, "./__MACOSX/") || name == "./__MACOSX"
}

func unpackZip(archive, root string, budget *extractBudget) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if skipEntry(f.Name) {
			continue
		}
		rel, err := safeEntry(f.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case mode&fs.ModeSymlink != 0:
			if err := budget.file(rel); err != nil {
				return err
			}
			link, err := zipLink(f)
			if err != nil {
				return err
			}
			if err := safeLinkTarget(rel, link); err != nil {
				return err
			}
			if err := makeLink(target, link); err != nil {
				return err
			}
		case mode.IsRegular():
			if err := budget.file(rel); err != nil {
				return err
			}
			perm := fs.FileMode(0o644)
			if mode.Perm()&0o111 != 0 {
				perm = 0o755
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = writeFileIn(root, target, rc, budget, rel, perm)
			_ = rc.Close()
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s is not a file, a directory or a link", f.Name)
		}
	}
	return nil
}

// zipLink reads a zip entry that is a link: its content is the target.
func zipLink(f *zip.File) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxLinkTarget))
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(data), "\x00\n"), nil
}

func unpackTar(archive, root string, budget *extractBudget, gzipped bool) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader = f
	if gzipped {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		r = gz
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if skipEntry(hdr.Name) {
			continue
		}
		rel, err := safeEntry(hdr.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := budget.file(rel); err != nil {
				return err
			}
			if err := safeLinkTarget(rel, hdr.Linkname); err != nil {
				return err
			}
			if err := makeLink(target, hdr.Linkname); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := budget.file(rel); err != nil {
				return err
			}
			perm := fs.FileMode(0o644)
			if hdr.FileInfo().Mode().Perm()&0o111 != 0 {
				perm = 0o755
			}
			if err := writeFileIn(root, target, tr, budget, rel, perm); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s is not a file, a directory or a link", hdr.Name)
		}
	}
}

// writeFileIn writes one archive member to target, under root. A member
// whose place is taken by a link is refused: writing through it could land
// anywhere, whatever the link was checked against when it was made.
func writeFileIn(root, target string, src io.Reader, budget *extractBudget, name string, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := refuseLinkedPath(root, target); err != nil {
		return fmt.Errorf("%s: %v", name, err)
	}
	w := &dstWriter{path: target, perm: perm, budget: budget, name: name}
	if _, err := io.Copy(w, src); err != nil {
		w.close()
		return err
	}
	if err := w.close(); err != nil {
		return err
	}
	// A member that is a directory elsewhere in the archive cannot also be a file.
	return nil
}

// refuseLinkedPath fails when target or a directory of its path under root
// is a symbolic link: an archive could make a path a link to a directory
// inside the checkout and then write through it, or replace a directory that
// later members write into.
func refuseLinkedPath(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return errors.New("outside the checkout")
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		last := i == len(parts)-1
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("%s is a link made by this archive", part)
		case !last && !info.IsDir():
			return fmt.Errorf("%s is not a directory", part)
		case last && info.IsDir():
			return fmt.Errorf("%s is a directory", part)
		}
	}
	return nil
}

// makeLink creates a relative link at target. What stands there, if anything,
// is removed first: a later member replaces an earlier one, as in the archive.
func makeLink(target, link string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(target); err == nil {
		if info.IsDir() && info.Mode()&fs.ModeSymlink == 0 {
			if err := os.RemoveAll(target); err != nil {
				return err
			}
		} else if err := os.Remove(target); err != nil {
			return err
		}
	}
	return os.Symlink(filepath.FromSlash(link), target)
}

// unwrapSingleDir moves the content of the checkout's only directory up one
// level, when the unpacked tree is exactly one directory (ignoring an empty
// root marker). A tree with files beside that directory, or nothing in it,
// stays as it is.
func unwrapSingleDir(tree string) error {
	entries, err := os.ReadDir(tree)
	if err != nil {
		return err
	}
	var dir string
	for _, e := range entries {
		if !e.IsDir() {
			return nil // a file beside the directory: this is the checkout
		}
		if dir != "" {
			return nil
		}
		dir = e.Name()
	}
	if dir == "" {
		return nil
	}
	inner := filepath.Join(tree, dir)
	inside, err := os.ReadDir(inner)
	if err != nil || len(inside) == 0 {
		return err // nothing to promote
	}
	wrap := filepath.Join(filepath.Dir(tree), "wrap")
	if err := os.Rename(tree, wrap); err != nil {
		return err
	}
	defer os.RemoveAll(wrap)
	if err := os.Mkdir(tree, 0o755); err != nil {
		return err
	}
	for _, e := range inside {
		if err := os.Rename(filepath.Join(wrap, dir, e.Name()), filepath.Join(tree, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
