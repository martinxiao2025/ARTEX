//go:build linux

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Autumn-27/artex/internal/runtime/isolation"
	actool "github.com/Autumn-27/norma/tool"
)

// A custom script tool runs through execPython, which applies the credential.
func TestExecutorCustomToolAsRoot(t *testing.T) {
	f := newExecRootFixture(t)
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("python3 is needed for the custom-tool path: %v", err)
	}
	code := `import os, subprocess
print(subprocess.run(["sh", "-c", os.environ["PROBE"]], capture_output=True, text=True).stdout)`
	out, err := execPython(context.Background(), py, "probe", code, nil, f.Work, []string{"PROBE=" + f.Probe()}, 30*time.Second, f.priv)
	if err != nil {
		t.Fatal(err)
	}
	f.Check(t, "custom tool", out)
}

// The script of a custom tool is written to the root-owned script directory, not
// under the run directory: the agent turned <run dir>/.tools into a symlink to a
// root-only directory, and nothing may be written through it. The script runs as
// the executor, which can read it and cannot change the directory it is in.
func TestExecPythonScriptDirAsRoot(t *testing.T) {
	f := newExecRootFixture(t)
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("python3 is needed for the custom-tool path: %v", err)
	}
	dataDir := filepath.Dir(f.Secret)
	dir := f.priv.ScriptDir
	if dir != filepath.Join(dataDir, isolation.ExecScriptDir) {
		t.Fatalf("script directory = %q, want %s under the data directory", dir, isolation.ExecScriptDir)
	}
	checkDir := func() {
		t.Helper()
		fi, err := os.Lstat(dir)
		if err != nil {
			t.Fatal(err)
		}
		st := fi.Sys().(*syscall.Stat_t)
		if !fi.IsDir() || st.Uid != 0 || st.Gid != isolation.DefaultExecGID || fi.Mode().Perm() != 0o750 || fi.Mode()&os.ModeSetgid != 0 {
			t.Fatalf("script directory: mode %v uid %d gid %d, want a directory 0750 root:%d", fi.Mode(), st.Uid, st.Gid, isolation.DefaultExecGID)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatalf("script directory holds %v (%v), want it empty", entries, err)
		}
	}
	checkDir()

	trap := filepath.Join(dataDir, "trap")
	if err := os.Mkdir(trap, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(trap, filepath.Join(f.Work, ".tools")); err != nil {
		t.Fatal(err)
	}

	code := `import errno, os
d = os.path.dirname(os.path.abspath(__file__))
print("uid=%d gid=%d" % (os.getuid(), os.getgid()))
print("script_dir=" + d)
st = os.stat(__file__)
print("script=%o uid=%d gid=%d" % (st.st_mode & 0o777, st.st_uid, st.st_gid))
def attempt(name, fn):
    try:
        fn()
        print(name + "=done")
    except OSError as e:
        print(name + "=" + errno.errorcode.get(e.errno, str(e.errno)))
attempt("create", lambda: open(os.path.join(d, "planted.py"), "w").close())
attempt("symlink", lambda: os.symlink("/etc/passwd", os.path.join(d, "planted-link")))
attempt("mkdir", lambda: os.mkdir(os.path.join(d, "planted-dir")))
attempt("rename", lambda: os.rename(__file__, __file__ + ".moved"))
attempt("unlink", lambda: os.unlink(__file__))
attempt("write", lambda: open(__file__, "a").close())
attempt("chmod", lambda: os.chmod(d, 0o777))
`
	out, err := execPython(context.Background(), py, "probe", code, nil, f.Work, nil, 30*time.Second, f.priv)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("script probe output:\n%s", out)
	for _, want := range []string{
		fmt.Sprintf("uid=%d gid=%d\n", isolation.DefaultExecUID, isolation.DefaultExecGID),
		"script_dir=" + dir + "\n",
		fmt.Sprintf("script=640 uid=0 gid=%d\n", isolation.DefaultExecGID),
		"create=EACCES\n", "symlink=EACCES\n", "mkdir=EACCES\n", "rename=EACCES\n", "unlink=EACCES\n", "write=EACCES\n",
		"chmod=EPERM\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in the probe output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "[exit:") || strings.Contains(out, "=done") {
		t.Errorf("the script failed or changed its directory:\n%s", out)
	}
	// The script is removed, and nothing went through the planted symlink or to the
	// run directory.
	checkDir()
	if entries, err := os.ReadDir(trap); err != nil || len(entries) != 0 {
		t.Fatalf("the symlinked .tools target holds %v (%v), want it empty", entries, err)
	}
	if fi, err := os.Lstat(filepath.Join(f.Work, ".tools")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".tools in the run directory changed: %v %v", fi, err)
	}
}

// envNames returns the variable names of an `env` listing.
func envNames(out string) map[string]string {
	m := map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k != "" && !strings.ContainsAny(k, " \t") {
			m[k] = v
		}
	}
	return m
}

// checkExecutorEnv asserts what crosses to an executor process: no variable
// outside the allowlist (the canary and a secret name set in the server), the
// executor's HOME, and the extra names wanted.
func checkExecutorEnv(t *testing.T, path, out, home string, want ...string) {
	t.Helper()
	got := envNames(out)
	for k := range got {
		if !isolation.ExecutorEnvAllowed(k) && !strings.HasPrefix(k, "TOOL_") && k != "PWD" && k != "SHLVL" && k != "_" && k != "OLDPWD" && !slicesContains(want, k) {
			t.Errorf("%s: %s crossed to the executor", path, k)
		}
	}
	for _, k := range []string{"ARTEX_ISOLATION_CANARY", "OPENAI_API_KEY", isolation.EnvExecKeep} {
		if _, ok := got[k]; ok {
			t.Errorf("%s: %s reached the executor", path, k)
		}
	}
	if got["HOME"] != home {
		t.Errorf("%s: HOME=%q, want %q", path, got["HOME"], home)
	}
	for _, k := range append([]string{"PATH"}, want...) {
		if _, ok := got[k]; !ok {
			t.Errorf("%s: %s missing from the executor environment:\n%s", path, k, out)
		}
	}
}

func slicesContains(s []string, v string) bool {
	return slices.Contains(s, v)
}

// Each executor path starts its process with the allowlisted environment: a
// variable of the server outside the allowlist does not cross, whatever its name;
// what the caller passes on purpose (Bash env, custom-tool parameters, the
// configured env of an MCP server) does. A nested shell keeps what the agent set.
func TestExecutorEnvAllowlistAsRoot(t *testing.T) {
	f := newExecRootFixture(t)
	t.Setenv("ARTEX_ISOLATION_CANARY", "canary-value")
	t.Setenv("OPENAI_API_KEY", "sk-canary")
	if err := isolation.InstallBashShim(f.priv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.SplitList(os.Getenv("PATH"))[0]) })

	// Bash (Norma: exec.Command("bash") with the server env and the agent's BashEnv).
	in, _ := json.Marshal(map[string]string{"command": "env; echo NESTED=$(AGENT_SET=1 bash -c 'echo $AGENT_SET')"})
	res, err := actool.NewBash().Call(context.Background(), in, &actool.ToolContext{WorkingDir: f.Work, Env: []string{"HTTP_PROXY=http://127.0.0.1:9"}})
	if err != nil {
		t.Fatal(err)
	}
	out := res.Flatten()
	checkExecutorEnv(t, "bash shim", out, f.Home, "HTTP_PROXY", "PAGER", "NESTED")
	if !strings.Contains(out, "NESTED=1") {
		t.Errorf("a nested shell lost the variable the agent set:\n%s", out)
	}

	// Custom tool.
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("python3 is needed for the custom-tool path: %v", err)
	}
	out, err = execPython(context.Background(), py, "probe", `import os
for k, v in os.environ.items():
    print(k + "=" + v)`, map[string]any{"x": "1"}, f.Work, []string{"HTTP_PROXY=http://127.0.0.1:9"}, 30*time.Second, f.priv)
	if err != nil {
		t.Fatal(err)
	}
	checkExecutorEnv(t, "custom tool", out, f.Home, "HTTP_PROXY", "TOOL_X")

	// MCP stdio: mcp.NewStdioClient sets the server env plus the configured one.
	command, args, err := isolation.ExecDropCommand(f.priv, "env", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(command, args...)
	c.Dir = f.Work
	c.Env = os.Environ()
	for k, v := range isolation.WithExecKeep(f.priv, map[string]string{"MCP_TOKEN": "configured"}) {
		c.Env = append(c.Env, k+"="+v)
	}
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	checkExecutorEnv(t, "mcp stdio", string(b), f.Home, "MCP_TOKEN")
	if envNames(string(b))["MCP_TOKEN"] != "configured" {
		t.Errorf("mcp stdio: the configured MCP_TOKEN did not cross:\n%s", b)
	}
}
