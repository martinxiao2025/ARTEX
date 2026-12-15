// Package isolationtest holds fixtures for tests of the isolation primitives:
// a root-owned data directory with the executor privilege prepared, assertions
// on directory ownership, and helpers that watch process trees. The tests of
// internal/runtime/isolation and of the HTTP layer share them.
//
// The package does not import internal/isolation: the tests of that package are
// in-package tests and can only import what does not depend on it. The privilege
// drop reaches a fixture as a callback (see Executor).
//
//go:build linux

package isolationtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Autumn-27/artex/internal/agent"
)

// Executor describes the privilege drop a RootFixture applies.
type Executor struct {
	// UID and GID are the identity agent processes run under.
	UID, GID uint32
	// HomeDir is the executor's home directory, under the data directory.
	HomeDir string
	// EnvNames are the environment variables Prepare sets process-wide; a
	// fixture restores them when the test ends.
	EnvNames []string
	// Prepare applies the drop under the data directory it is given. It is
	// called once the temporary and data directories are in place.
	Prepare func(dataDir string) error
}

// RootFixture is the deployment the executor paths are tested on: a root server
// with the executor drop prepared under a data directory, a 0600 root-only key
// in it, and the run directory of task 1's main agent. Each path (the Bash tool
// through the PATH shim, a custom tool through SysProcAttr.Credential, an MCP
// stdio command through the drop shim) runs the same probe (Probe) and must show
// the executor identity, no access to the key or to the server's /proc environ,
// and a writable HOME and cache (Check).
type RootFixture struct {
	UID, GID uint32
	// Tmp is a private world-writable sticky temp directory, like /tmp.
	Tmp string
	// Data is the data directory, root-owned and traversable, that Prepare ran on.
	Data string
	// Home is the executor's home directory under Data.
	Home string
	// Secret is a 0600 root-only file under Data that the executor must not read.
	Secret string
	// Work is the run directory of task 1's main agent, created as the agent
	// creates it.
	Work string
}

// New creates a RootFixture for exec. The test is skipped without root.
func New(t *testing.T, exec Executor) *RootFixture {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	old := syscall.Umask(0o022)
	syscall.Umask(old)
	t.Cleanup(func() { syscall.Umask(old) })
	// The preparation and the Bash shim set these process-wide; restore them.
	for _, k := range append([]string{"PATH"}, exec.EnvNames...) {
		t.Setenv(k, os.Getenv(k))
	}
	// The preparation and Norma's Bash tool reach <temp>/norma. The temp directory
	// of the test is its own, world-writable and sticky like /tmp, so the host's
	// <temp>/norma is never read or written. It cannot be t.TempDir(): the executor
	// has to traverse it to reach the data directory below.
	tmp, err := os.MkdirTemp("", "artex-exec-tmp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	if err := os.Chmod(tmp, 0o777|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	// A data directory like /app/data: root-owned and traversable.
	dataDir, err := os.MkdirTemp("", "artex-exec-root-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dataDir) })
	if err := os.Chmod(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The preparation sets the agent's file tool identity and directory makers
	// process-wide.
	t.Cleanup(func() { agent.SetRunDirMaker(nil); agent.SetSpillDirMaker(nil, nil); agent.SetFileToolIdentity(nil) })
	if err := exec.Prepare(dataDir); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(dataDir, "root-only.key")
	if err := os.WriteFile(secret, []byte("root-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(secret); err != nil {
		t.Fatalf("root must read its own key: %v", err)
	}
	return &RootFixture{
		UID: exec.UID, GID: exec.GID,
		Tmp: tmp, Data: dataDir, Home: filepath.Join(dataDir, exec.HomeDir), Secret: secret,
		Work: agent.EnsureRunDir(dataDir, 1, 0),
	}
}

// Probe is the shell script each executor path runs: it reports its identity and
// whether it can read the root-only key and the server's environment, and writes
// into its cache directory.
func (f *RootFixture) Probe() string {
	return fmt.Sprintf(`echo "uid=$(id -u) gid=$(id -g) groups=$(id -G)"
if cat '%s' >/dev/null 2>&1; then echo secret=read; else echo secret=denied; fi
if cat /proc/%d/environ >/dev/null 2>&1; then echo environ=read; else echo environ=denied; fi
echo "home=$HOME cache=$XDG_CACHE_HOME"
if mkdir -p "$XDG_CACHE_HOME/probe" && echo ok > "$XDG_CACHE_HOME/probe/x"; then echo cache=written; else echo cache=failed; fi
`, f.Secret, os.Getpid())
}

// Check asserts that out, the output of Probe run as the executor through path,
// shows the executor identity, no read of the key or of the server environment,
// and a writable HOME and cache owned by the executor.
func (f *RootFixture) Check(t *testing.T, path, out string) {
	t.Helper()
	for _, want := range []string{
		fmt.Sprintf("uid=%d gid=%d groups=%d", f.UID, f.GID, f.GID),
		"secret=denied",
		"environ=denied",
		"home=" + f.Home + " cache=" + filepath.Join(f.Home, ".cache"),
		"cache=written",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%s: want %q in the probe output:\n%s", path, want, out)
		}
	}
	fi, err := os.Stat(filepath.Join(f.Home, ".cache", "probe", "x"))
	if err != nil {
		t.Fatalf("%s: cache file missing: %v", path, err)
	}
	if st := fi.Sys().(*syscall.Stat_t); st.Uid != f.UID {
		t.Errorf("%s: cache file owned by uid %d, want %d", path, st.Uid, f.UID)
	}
	t.Logf("%s probe output:\n%s", path, out)
}

// CheckDir asserts that path is a directory owned by root with the group gid and
// exactly mode (permission bits plus setuid, setgid and sticky).
func CheckDir(t *testing.T, path string, gid uint32, mode os.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Errorf("%s: %v", path, err)
		return
	}
	st := fi.Sys().(*syscall.Stat_t)
	got := fi.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
	if !fi.IsDir() || st.Uid != 0 || st.Gid != gid || got != mode {
		t.Errorf("%s: %v uid %d gid %d, want a directory %v root:%d", path, fi.Mode(), st.Uid, st.Gid, mode, gid)
		return
	}
	t.Logf("%s: %v uid %d gid %d", path, fi.Mode(), st.Uid, st.Gid)
}

// The run-directory layout: no agent working directory is an ancestor of
// another, every directory between the data directory and a run directory is
// root:root ParentDirMode, and only the run directory itself is shared with the
// executor group (LeafDirMode).
const (
	ParentDirMode = os.FileMode(0o755)
	LeafDirMode   = 0o775 | os.ModeSetgid
)
