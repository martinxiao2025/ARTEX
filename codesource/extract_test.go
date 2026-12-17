package codesource

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// extractSpace is a task workspace as the worker sees it, with the uploaded
// archive beside the sources directory.
func extractSpace(t *testing.T) (Options, Args, string) {
	t.Helper()
	root := t.TempDir()
	return Options{DestRoot: filepath.Join(root, "sources")}, Args{Dest: filepath.Join(root, "sources", "shop")}, filepath.Join(root, "shop.zip")
}

type zipEntry struct {
	name string
	body string
	dir  bool
	link string // a symlink whose target this is
	mode os.FileMode
}

func writeZip(t *testing.T, path string, entries []zipEntry) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		switch {
		case e.dir:
			hdr.Name += "/"
			hdr.SetMode(os.ModeDir | 0o755)
			if _, err := zw.CreateHeader(hdr); err != nil {
				t.Fatal(err)
			}
		case e.link != "":
			hdr.SetMode(os.ModeSymlink | 0o777)
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(e.link))
		default:
			mode := e.mode
			if mode == 0 {
				mode = 0o644
			}
			hdr.SetMode(mode)
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(e.body))
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTarGz(t *testing.T, path string, entries []zipEntry, linkNames map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		switch {
		case e.dir:
			if err := tw.WriteHeader(&tar.Header{Name: e.name + "/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
				t.Fatal(err)
			}
		case e.link != "":
			if err := tw.WriteHeader(&tar.Header{Name: e.name, Typeflag: tar.TypeSymlink, Linkname: e.link, Mode: 0o777}); err != nil {
				t.Fatal(err)
			}
		default:
			mode := int64(0o644)
			if e.mode&0o111 != 0 {
				mode = 0o755
			}
			if err := tw.WriteHeader(&tar.Header{Name: e.name, Typeflag: tar.TypeReg, Mode: mode, Size: int64(len(e.body))}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestArchiveExt(t *testing.T) {
	for in, want := range map[string]string{
		"shop.zip": ".zip", "SHOP.ZIP": ".zip", "a/b/app.TAR.GZ": ".tar.gz", "release.tgz": ".tgz", "code.tar": ".tar",
		"C:\\Users\\x\\proj.zip": ".zip", "notes.gz": "", "app.rar": "", "": "", "archive.zipx": "",
	} {
		if got := ArchiveExt(in); got != want {
			t.Errorf("ArchiveExt(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestExtractZipAndTar: an upload becomes a checkout like a fetch does, the
// wrapper directory of an export is dropped, and the next upload is a new
// revision that says what changed (or that nothing did).
func TestExtractZipAndTar(t *testing.T) {
	opt, args, archive := extractSpace(t)
	ctx := context.Background()
	// A GitHub-style export: everything inside one directory, beside a
	// resource fork macOS would add.
	writeZip(t, archive, []zipEntry{
		{name: "shop-main/", dir: true},
		{name: "shop-main/src/", dir: true},
		{name: "shop-main/README.md", body: "hello\n"},
		{name: "shop-main/src/app.py", body: "print(1)\n", mode: 0o755},
		{name: "__MACOSX/._shop-main", body: "junk"},
		{name: "__MACOSX/", dir: true},
	})
	res, err := Extract(ctx, archive, args, opt)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if res.FileCount != 2 || res.SizeBytes != int64(len("hello\n")+len("print(1)\n")) || res.ChangedFiles != -1 || res.Commit != "" || res.Upload != "shop.zip" || res.Unchanged {
		t.Errorf("result = %+v", res)
	}
	tree := readTree(t, args.Dest)
	if tree["README.md"] != "hello\n" || tree["src/app.py"] != "print(1)\n" {
		t.Errorf("checkout = %v", tree)
	}
	if _, err := os.Stat(filepath.Join(args.Dest, "shop-main")); !os.IsNotExist(err) {
		t.Error("the export's wrapper directory was kept")
	}

	// The same code again: revision 2 is not a new one.
	args.PrevRev, args.PrevCommit = 1, ""
	res, err = Extract(ctx, archive, args, opt)
	if err != nil || !res.Unchanged || res.ChangedFiles != 0 {
		t.Fatalf("an identical upload: %+v, %v", res, err)
	}

	// A fixed upload, as a tarball (with a link inside the checkout, where
	// links can be made): the old tree stays beside the new one and the
	// result names what changed.
	tgz := filepath.Join(filepath.Dir(archive), "fix.tgz")
	fixed := []zipEntry{
		{name: "src/", dir: true},
		{name: "README.md", body: "hello\n"},
		{name: "src/app.py", body: "print(2)\n", mode: 0o755},
	}
	if canSymlink() {
		fixed = append(fixed, zipEntry{name: "docs", link: "src"})
	}
	writeTarGz(t, tgz, fixed, nil)
	res, err = Extract(ctx, tgz, args, opt)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if res.ChangedFiles != 1 || strings.Join(res.ChangedPaths, ",") != "src/app.py" || res.PrevPath != "shop.rev1" || res.Unchanged {
		t.Errorf("a fixed upload: %+v", res)
	}
	if prev := readTree(t, filepath.Join(opt.DestRoot, "shop.rev1")); prev["src/app.py"] != "print(1)\n" {
		t.Errorf("the previous checkout = %v", prev)
	}
	if cur := readTree(t, args.Dest); cur["src/app.py"] != "print(2)\n" || cur["README.md"] != "hello\n" {
		t.Errorf("the checkout = %v", cur)
	}
	if canSymlink() {
		if info, err := os.Lstat(filepath.Join(args.Dest, "docs")); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("the link inside the checkout was not kept: %v", err)
		}
	}
}

// canSymlink reports whether this test process may make a symbolic link:
// on Windows it takes a privilege a plain user lacks.
func canSymlink() bool {
	if runtime.GOOS == "windows" {
		return false
	}
	dir, err := os.MkdirTemp("", "artex-link-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	err = os.Symlink(filepath.Join(dir, "target"), filepath.Join(dir, "link"))
	return err == nil
}

// TestExtractRefusesWhatLeavesTheCheckout: nothing from an archive may land
// outside the checkout, and an archive that tries leaves no checkout behind.
func TestExtractRefusesWhatLeavesTheCheckout(t *testing.T) {
	opt, args, archive := extractSpace(t)
	root := filepath.Dir(opt.DestRoot)
	outside := filepath.Join(root, "outside.txt")
	cases := map[string][]zipEntry{
		"parent":     {{name: "../outside.txt", body: "x"}},
		"absolute":   {{name: "/tmp/outside.txt", body: "x"}},
		"backslash":  {{name: "..\\outside.txt", body: "x"}},
		"not a file": {{name: "dev", mode: os.ModeDevice | os.ModeCharDevice | 0o600}},
	}
	if canSymlink() {
		cases["link up"] = []zipEntry{{name: "leak", link: "../../"}}
		cases["link absolute"] = []zipEntry{{name: "leak", link: "/etc/passwd"}}
		cases["write via link"] = []zipEntry{{name: "dir", link: "../"}, {name: "dir/outside.txt", body: "x"}}
		cases["root dir is link"] = []zipEntry{{name: "a/b", link: "../.."}, {name: "a/b/c", body: "x"}}
	}
	for name, entries := range cases {
		writeZip(t, archive, entries)
		var fe *FetchError
		if _, err := Extract(context.Background(), archive, args, opt); !errors.As(err, &fe) || fe.Code != "upload" {
			t.Errorf("%s: err = %v, want a FetchError with code upload", name, err)
		}
		if _, err := os.Stat(outside); !os.IsNotExist(err) {
			t.Errorf("%s: the archive wrote outside the checkout", name)
		}
		if _, err := os.Stat(args.Dest); !os.IsNotExist(err) {
			t.Errorf("%s: a refused archive left a checkout behind", name)
		}
	}
	// The tar path is checked the same way.
	tgz := filepath.Join(filepath.Dir(archive), "bad.tar.gz")
	writeTarGz(t, tgz, []zipEntry{{name: "../../outside.txt", body: "x"}}, nil)
	if _, err := Extract(context.Background(), tgz, args, opt); err == nil {
		t.Error("a tar entry through .. was accepted")
	}
	var fe *FetchError
	_ = os.WriteFile(filepath.Join(filepath.Dir(archive), "x.rar"), []byte("not an archive"), 0o644)
	if _, err := Extract(context.Background(), filepath.Join(filepath.Dir(archive), "x.rar"), args, opt); !errors.As(err, &fe) || fe.Code != "upload" {
		t.Errorf("another archive type: %v", err)
	}
	if _, err := Extract(context.Background(), filepath.Join(filepath.Dir(archive), "missing.zip"), args, opt); !errors.As(err, &fe) || fe.Code != "not_found" {
		t.Errorf("a missing archive: %v", err)
	}
	if _, err := Extract(context.Background(), archive, Args{Dest: filepath.Join(filepath.Dir(opt.DestRoot), "elsewhere", "shop")}, opt); !errors.As(err, &fe) || fe.Code != "args" {
		t.Errorf("a destination outside the sources directory: %v", err)
	}
}

// TestSafeEntryAndBudget are the two checks the unpack rests on.
func TestSafeEntryAndBudget(t *testing.T) {
	for _, bad := range []string{"", "/abs", "..", "../x", "a/../../b", "a\x00b"} {
		if _, err := safeEntry(bad); err == nil {
			t.Errorf("safeEntry(%q) was accepted", bad)
		}
	}
	for _, ok := range []string{"a", "a/b.txt", "./a", "a\\b.txt", "a/./b"} {
		if p, err := safeEntry(ok); err != nil || p == "" || p == ".." || strings.HasPrefix(p, "../") {
			t.Errorf("safeEntry(%q) = %q, %v", ok, p, err)
		}
	}
	if err := safeLinkTarget("a/b", "c"); err != nil {
		t.Errorf("a link inside: %v", err)
	}
	if err := safeLinkTarget("a/b", "../../x"); err == nil {
		t.Error("a link through .. was accepted")
	}
	b := &extractBudget{}
	for i := 0; i < MaxExtractFiles; i++ {
		if err := b.file("f"); err != nil {
			t.Fatalf("file %d: %v", i, err)
		}
	}
	if err := b.file("one more"); err == nil {
		t.Error("the file count is not bounded")
	}
}

func TestUnwrapSingleDir(t *testing.T) {
	tree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tree, "only", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "only", "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := unwrapSingleDir(tree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tree, "README")); err != nil {
		t.Errorf("the wrapper directory was not unwrapped: %v", err)
	}
	// Files beside the directory: nothing moves.
	tree = t.TempDir()
	_ = os.MkdirAll(filepath.Join(tree, "dir"), 0o755)
	_ = os.WriteFile(filepath.Join(tree, "top.txt"), []byte("x"), 0o644)
	if err := unwrapSingleDir(tree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tree, "dir")); err != nil {
		t.Errorf("a directory beside files was unwrapped: %v", err)
	}
}
