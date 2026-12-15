//go:build linux

package isolation

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Autumn-27/artex/internal/agent"
	"github.com/Autumn-27/artex/internal/runtime/isolation/isolationtest"
)

// PrepareExecPrivilege and ensureRunDir, for a task with a main agent and a worker
// and for a chat session.
func TestRunDirLayoutAsRoot(t *testing.T) {
	f := newRootFixture(t)
	task := filepath.Join(f.Data, "tasks", "1")
	mainDir := f.Work
	worker := agent.EnsureRunDir(f.Data, 1, 7)
	session := agent.EnsureSessionDir(f.Data, "conv-3")
	if mainDir != filepath.Join(task, "main") || worker != filepath.Join(task, "i7") || session != filepath.Join(f.Data, "sessions", "conv-3") {
		t.Fatalf("run directories: main %s, worker %s, session %s", mainDir, worker, session)
	}
	check := func() {
		t.Helper()
		for _, dir := range []string{filepath.Join(f.Data, "tasks"), filepath.Join(f.Data, "sessions"), task} {
			isolationtest.CheckDir(t, dir, 0, isolationtest.ParentDirMode)
		}
		for _, dir := range []string{mainDir, worker, session} {
			isolationtest.CheckDir(t, dir, DefaultExecGID, isolationtest.LeafDirMode)
		}
	}
	check()
	// A later run of the same agents finds the directories and leaves them so.
	agent.EnsureRunDir(f.Data, 1, 0)
	agent.EnsureRunDir(f.Data, 1, 7)
	agent.EnsureSessionDir(f.Data, "conv-3")
	check()
	// What the server creates in a leaf keeps the executor group and is group-writable.
	uploads := filepath.Join(mainDir, "uploads")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(uploads, "report.txt")
	if err := os.WriteFile(file, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	isolationtest.CheckDir(t, uploads, DefaultExecGID, 0o755|os.ModeSetgid)
	fi, err := os.Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st := fi.Sys().(*syscall.Stat_t); st.Gid != DefaultExecGID || fi.Mode().Perm() != 0o664 {
		t.Errorf("%s: %v gid %d, want 0664 with gid %d", file, fi.Mode(), st.Gid, DefaultExecGID)
	}
}

// A data directory written before this layout: the task directory was the main
// agent's working directory and was shared with the executor group. The start-up
// pass takes the task directory back, shares its run directories and shares the
// files of the task directory where they are. A symlink planted where a run
// directory goes is refused and its target is not changed.
func TestRunDirLayoutOnExistingTreeAsRoot(t *testing.T) {
	f := newRootFixture(t)
	gid := int(DefaultExecGID)
	task := filepath.Join(f.Data, "tasks", "2")
	oldWorker := filepath.Join(task, "i4")
	nested := filepath.Join(oldWorker, "recon")
	for _, dir := range []string{task, oldWorker, nested} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// The old state of the task directory: group-shared and setgid.
	if err := os.Chown(task, 0, gid); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(task, 0o775|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(task, "notes.txt")
	workerFile := filepath.Join(nested, "hosts.txt")
	for _, file := range []string{oldFile, workerFile} {
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(file, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	trap := filepath.Join(f.Data, "trap")
	if err := os.Mkdir(trap, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(trap, filepath.Join(task, "main")); err != nil {
		t.Fatal(err)
	}
	stat := func(path string) (os.FileMode, uint32) {
		t.Helper()
		fi, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode(), fi.Sys().(*syscall.Stat_t).Gid
	}

	if err := PrepareExecPrivilege(&f.priv, f.Data, "", ""); err != nil {
		t.Fatal(err)
	}
	isolationtest.CheckDir(t, task, 0, isolationtest.ParentDirMode)
	isolationtest.CheckDir(t, oldWorker, DefaultExecGID, isolationtest.LeafDirMode)
	isolationtest.CheckDir(t, nested, DefaultExecGID, 0o770|os.ModeSetgid)
	// The file of the task directory is not moved and is shared like the worker's.
	for _, file := range []string{workerFile, oldFile} {
		if mode, g := stat(file); mode.Perm() != 0o660 || g != DefaultExecGID {
			t.Errorf("%s: %v gid %d, want 0660 with gid %d", file, mode, g, DefaultExecGID)
		}
	}
	// The planted link is still a link; creating the main run directory through it
	// fails, and the directory it points to keeps its owner and mode.
	agent.EnsureRunDir(f.Data, 2, 0)
	if mode, _ := stat(filepath.Join(task, "main")); mode&os.ModeSymlink == 0 {
		t.Errorf("tasks/2/main is %v, want the planted symlink left in place", mode)
	}
	if err := MakeRunDir(f.Data, filepath.Join(task, "main"), gid); err == nil {
		t.Error("MakeRunDir accepted a run directory that is a symlink")
	}
	isolationtest.CheckDir(t, trap, 0, 0o700)
	if entries, err := os.ReadDir(trap); err != nil || len(entries) != 0 {
		t.Errorf("the symlink target holds %v (%v), want it empty", entries, err)
	}
}
