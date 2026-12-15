//go:build unix

package httpapi

import (
	"github.com/Autumn-27/artex/internal/testsupport/testfs"
	"os"
	"path/filepath"
	"testing"
)

// newManagerAnyDB starts a manager on dir and closes it. The data directories
// are settled before the database is opened, so the outcome does not depend on
// PostgreSQL.
func newManagerAnyDB(dir string) {
	if m, err := NewManager(dir, ""); err == nil {
		m.Close()
	}
}

// Starting the manager leaves no transcript or noa content readable by another
// uid: directories an earlier version left 0755 become 0700, their 0644 files
// 0600, a narrower file keeps its mode, and noa is created 0700.
func TestNewManagerKeepsTranscriptsAndNoaPrivate(t *testing.T) {
	dir := t.TempDir()
	tr := filepath.Join(dir, "transcripts")
	testfs.MkdirMode(t, filepath.Join(tr, "exp1-main"), 0o755)
	testfs.MkdirMode(t, tr, 0o755)
	testfs.WriteMode(t, filepath.Join(tr, "exp1-worker.jsonl"), 0o644)
	testfs.WriteMode(t, filepath.Join(tr, "exp1-main", "part.jsonl"), 0o644)
	testfs.WriteMode(t, filepath.Join(tr, "read-only.jsonl"), 0o400)

	newManagerAnyDB(dir)

	testfs.WantMode(t, tr, 0o700)
	testfs.WantMode(t, filepath.Join(tr, "exp1-main"), 0o700)
	testfs.WantMode(t, filepath.Join(tr, "exp1-worker.jsonl"), 0o600)
	testfs.WantMode(t, filepath.Join(tr, "exp1-main", "part.jsonl"), 0o600)
	testfs.WantMode(t, filepath.Join(tr, "read-only.jsonl"), 0o400)
	fi, err := os.Stat(filepath.Join(dir, "noa"))
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("noa: %v %v, want a 0700 directory", fi, err)
	}
}

// A transcripts or noa directory replaced by a symlink is not followed by the
// manager's start: the outside directory and its files keep their modes.
func TestNewManagerDoesNotFollowSymlinkedPrivateDirs(t *testing.T) {
	for _, name := range []string{"transcripts", "noa"} {
		t.Run(name, func(t *testing.T) {
			dir, outside := t.TempDir(), t.TempDir()
			testfs.MkdirMode(t, outside, 0o755)
			testfs.WriteMode(t, filepath.Join(outside, "f.jsonl"), 0o644)
			if err := os.Symlink(outside, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			newManagerAnyDB(dir)
			testfs.WantMode(t, outside, 0o755)
			testfs.WantMode(t, filepath.Join(outside, "f.jsonl"), 0o644)
		})
	}
}
