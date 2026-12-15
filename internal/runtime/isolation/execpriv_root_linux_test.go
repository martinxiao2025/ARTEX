//go:build linux

package isolation

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/internal/agent"
	actool "github.com/Autumn-27/norma/tool"
)

// Norma's Bash tool runs exec.Command("bash"): the PATH shim drops and execs bash.
func TestExecutorBashShimAsRoot(t *testing.T) {
	f := newRootFixture(t)
	if err := InstallBashShim(f.priv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.SplitList(os.Getenv("PATH"))[0]) })
	in, _ := json.Marshal(map[string]string{"command": f.Probe()})
	res, err := actool.NewBash().Call(context.Background(), in, &actool.ToolContext{WorkingDir: f.Work})
	if err != nil {
		t.Fatal(err)
	}
	f.Check(t, "bash shim", res.Flatten())
}

// An MCP stdio command is started as `<server> __artex-exec-drop uid gid -- cmd`;
// mcp.NewStdioClient runs it with exec.Command and the server environment.
func TestExecutorMCPStdioAsRoot(t *testing.T) {
	f := newRootFixture(t)
	command, args, err := ExecDropCommand(f.priv, "sh", []string{"-c", f.Probe()})
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(command, args...)
	c.Dir = f.Work
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	f.Check(t, "mcp stdio", string(out))
}

// PrepareExecPrivilege gives the agent's file tools the executor identity: through
// it, a root-only file is refused by the kernel.
func TestPrepareExecPrivilegeSetsFileToolIdentityAsRoot(t *testing.T) {
	f := newRootFixture(t)
	var readErr error
	if err := agent.RunAsFileToolIdentity(func() { _, readErr = os.ReadFile(f.Secret) }); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(readErr, fs.ErrPermission) {
		t.Fatalf("read of a root-only file with the file tool identity: %v, want permission denied", readErr)
	}
	if _, err := os.ReadFile(f.Secret); err != nil {
		t.Fatalf("the server itself must still read the file: %v", err)
	}
}

// ApplyExecCredential sets the credential and the executor's HOME; the later env
// entry wins in exec.Cmd. Runs without root: nothing is started.
func TestApplyExecCredentialSetsExecutorHome(t *testing.T) {
	t.Setenv(EnvExecHome, "/data/exec-home")
	c := exec.Command("true")
	c.Env = []string{"HOME=/root", "KEEP=1"}
	ApplyExecCredential(c, ExecPrivilege{Enabled: true, UID: 10001, GID: 10002})
	if cr := c.SysProcAttr.Credential; cr == nil || cr.Uid != 10001 || cr.Gid != 10002 {
		t.Fatalf("credential = %+v", c.SysProcAttr.Credential)
	}
	want := []string{"HOME=/root", "KEEP=1", "HOME=/data/exec-home", "XDG_CACHE_HOME=/data/exec-home/.cache"}
	if strings.Join(c.Env, "|") != strings.Join(want, "|") {
		t.Fatalf("env = %v, want %v", c.Env, want)
	}
	disabled := exec.Command("true")
	ApplyExecCredential(disabled, ExecPrivilege{})
	if disabled.SysProcAttr != nil || disabled.Env != nil {
		t.Fatal("a disabled privilege must leave the command unchanged")
	}
}
