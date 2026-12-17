package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Autumn-27/artex/codesource"
)

// useTestUploadSpace points an extract at an upload directory and a sources
// directory of this test's own: the worker's are under /workspace.
func useTestUploadSpace(t *testing.T) (uploads, sources string) {
	t.Helper()
	root := t.TempDir()
	uploads = filepath.Join(root, "uploads", "code-sources")
	sources = filepath.Join(root, "sources")
	for _, d := range []string{uploads, filepath.Join(root, "home")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prev := optionsForRun
	optionsForRun = func() codesource.Options {
		return codesource.Options{DestRoot: sources, UploadRoot: uploads, WorkBase: filepath.Join(root, "home")}
	}
	t.Cleanup(func() { optionsForRun = prev })
	return uploads, sources
}

// testArchiveZip is a zip of the files named.
func testArchiveZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestExtractUnpacksAnUpload: "extract" turns an archive the panel put in
// place into a checkout and reports it by the archive's name; the archive
// itself is the panel's to remove. An archive from anywhere else, a checkout
// outside the sources directory and a missing archive are failures the
// result line names.
func TestExtractUnpacksAnUpload(t *testing.T) {
	uploads, sources := useTestUploadSpace(t)
	archive := filepath.Join(uploads, "shop.zip")
	files := map[string]string{"README.md": "hello\n", "src/app.py": "print(1)\n"}
	if err := os.WriteFile(archive, testArchiveZip(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(sources, "shop")
	run := func(args ...string) (codesource.Result, error, int, string) {
		var stdout, stderr bytes.Buffer
		code := extractCmd(context.Background(), args, &stdout, &stderr)
		res, err := codesource.ParseResult(stdout.String(), code, stderr.String())
		return res, err, code, stderr.String()
	}

	res, err, code, stderr := run("--archive", archive, "--dest", dest)
	if err != nil || code != 0 {
		t.Fatalf("extract: exit %d, %v\n%s", code, err, stderr)
	}
	if res.Upload != "shop.zip" || res.Commit != "" || res.FileCount != 2 || res.ChangedFiles != -1 || res.SizeBytes != int64(len("hello\n")+len("print(1)\n")) {
		t.Errorf("result = %+v", res)
	}
	for file, want := range files {
		if got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(file))); err != nil || string(got) != want {
			t.Errorf("checkout %s = %q, %v", file, got, err)
		}
	}
	if _, err := os.Stat(archive); err != nil {
		t.Errorf("extract removed the archive, which is the panel's to remove: %v", err)
	}

	// Failures: the result line names the cause, the exit says it failed.
	elsewhere := filepath.Join(filepath.Dir(filepath.Dir(uploads)), "elsewhere.zip")
	if err := os.WriteFile(elsewhere, testArchiveZip(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		args []string
		code string
	}{
		"another directory":  {[]string{"--archive", elsewhere, "--dest", dest}, "args"},
		"nested checkout":    {[]string{"--archive", archive, "--dest", filepath.Join(sources, "nested", "shop")}, "args"},
		"no such archive":    {[]string{"--archive", filepath.Join(uploads, "gone.zip"), "--dest", filepath.Join(sources, "gone")}, "not_found"},
		"not the checkout's": {[]string{"--archive", filepath.Join(uploads, "other.zip"), "--dest", dest}, "args"},
	} {
		var fe *codesource.FetchError
		if _, err, code, stderr = run(tc.args...); code != 1 || !errors.As(err, &fe) || fe.Code != tc.code {
			t.Errorf("%s: exit %d, err %v (stderr %s), want exit 1 and code %s", name, code, err, stderr, tc.code)
		}
	}
	if _, err, code, _ = run("--archive", archive, "--dest", dest, "extra"); code != 2 {
		t.Errorf("a positional argument: exit %d, want 2", code)
	}
}
