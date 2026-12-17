package codesource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestCopyTree: a checkout copied for another sandbox holds its files with
// their executable bit, no Git metadata, and only the links that stay inside
// the tree; the copy is the reader's own, and nothing of it reaches back.
func TestCopyTree(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "checkout"), filepath.Join(root, "retest", "sources", "shop")
	write := func(rel, body string, perm os.FileMode) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), perm); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "hello\n", 0o644)
	write("src/app.py", "print(1)\n", 0o755)
	// Git metadata is not code: a retest reads the working tree only.
	write(".git/HEAD", "ref: refs/heads/main\n", 0o644)
	write(".git/objects/pack/pack.pack", "pack", 0o644)
	write("vendor/lib/.git/config", "x", 0o644)
	links := false
	if canSymlink() {
		links = true
		for name, target := range map[string]string{"docs": "src", "leak": "/etc/passwd", "up": "../../"} {
			if err := os.Symlink(target, filepath.Join(src, name)); err != nil {
				t.Fatal(err)
			}
		}
	}

	summary, err := CopyTree(context.Background(), src, dst)
	if err != nil {
		t.Fatalf("CopyTree: %v", err)
	}
	if summary.Files != 2 || summary.Bytes != int64(len("hello\n")+len("print(1)\n")) {
		t.Errorf("summary = %+v", summary)
	}
	wantSkipped := 0
	if links {
		wantSkipped = 2
	}
	if summary.Skipped != wantSkipped {
		t.Errorf("skipped %d, want %d", summary.Skipped, wantSkipped)
	}
	tree := readTree(t, dst)
	if tree["README.md"] != "hello\n" || tree["src/app.py"] != "print(1)\n" || len(tree) != 2 {
		t.Errorf("the copy = %v", tree)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(filepath.Join(dst, "src", "app.py")); err != nil || info.Mode().Perm()&0o111 == 0 {
			t.Errorf("the executable bit was not kept: %v, %v", info, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); !os.IsNotExist(err) {
		t.Errorf("Git metadata was copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "vendor", "lib", ".git", "config")); !os.IsNotExist(err) {
		t.Errorf("Git metadata below a directory was copied: %v", err)
	}
	if links {
		if target, err := os.Readlink(filepath.Join(dst, "docs")); err != nil || target != "src" {
			t.Errorf("the link inside the tree: %q, %v", target, err)
		}
		for _, name := range []string{"leak", "up"} {
			if _, err := os.Lstat(filepath.Join(dst, name)); !os.IsNotExist(err) {
				t.Errorf("the link %s, which points outside the tree, was copied: %v", name, err)
			}
		}
	}

	// The copy is the reader's own: what happens to the original afterwards
	// does not reach it, and nothing staged is left beside it.
	if err := os.WriteFile(filepath.Join(src, "README.md"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if tree := readTree(t, dst); tree["README.md"] != "hello\n" {
		t.Errorf("a write to the original reached the copy: %v", tree)
	}
	entries, err := os.ReadDir(filepath.Dir(dst))
	if err != nil || len(entries) != 1 {
		t.Errorf("beside the copy: %v, %v", entries, err)
	}

	// A second copy replaces the first with the tree as it stands now.
	write("src/new.py", "print(2)\n", 0o644)
	if _, err := CopyTree(context.Background(), src, dst); err != nil {
		t.Fatalf("CopyTree again: %v", err)
	}
	if tree := readTree(t, dst); tree["src/new.py"] != "print(2)\n" || tree["README.md"] != "changed\n" {
		t.Errorf("the second copy = %v", tree)
	}

	// Interrupted, it leaves no copy behind.
	write("src/a.py", "a\n", 0o644)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = CopyTree(canceled, src, filepath.Join(root, "retest", "sources", "other"))
	var fe *FetchError
	if !errors.As(err, &fe) || fe.Code != "canceled" {
		t.Errorf("a canceled copy: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "retest", "sources", "other")); !os.IsNotExist(err) {
		t.Errorf("a canceled copy left a checkout behind: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "no-such-checkout")); err == nil {
		t.Fatal("the fixture changed")
	}
	if _, err := CopyTree(context.Background(), filepath.Join(root, "no-such-checkout"), filepath.Join(root, "x")); err == nil {
		t.Error("copying a checkout that is not there succeeded")
	}
}
