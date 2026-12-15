// Package testfs holds the file helpers that tests of more than one package
// share: creating files and directories with exact permission bits (the umask
// does not apply), asserting them, and creating symlinks.
package testfs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// MkdirMode creates dir and its parents, then sets the mode of dir exactly,
// whatever the umask.
func MkdirMode(t testing.TB, dir string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
}

// WriteMode writes a file holding "key" and sets its mode exactly, whatever
// the umask. Its parent directory is created 0755 when missing.
func WriteMode(t testing.TB, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("key"), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// WantMode fails the test unless path has exactly the permission bits want.
func WantMode(t testing.TB, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Fatalf("%s has mode %o, want %o", path, got, want)
	}
}

// MustSymlink creates a symlink at newname pointing to oldname. On Windows
// without symlink privileges it skips the test so the package still builds and
// tests cleanly there.
func MustSymlink(t testing.TB, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		if runtime.GOOS == "windows" && windowsSymlinkPrivilegeErr(err) {
			t.Skipf("skipping symlink test on Windows without symlink privileges: %v", err)
		}
		t.Fatalf("os.Symlink(%q, %q): %v", oldname, newname, err)
	}
}

func windowsSymlinkPrivilegeErr(err error) bool {
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && errno == 1314 { // ERROR_PRIVILEGE_NOT_HELD
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "privilege")
}
