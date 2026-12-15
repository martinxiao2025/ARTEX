//go:build !unix

package isolation

import (
	"errors"
	"os"
	"os/exec"
)

// Without unix credentials the privilege drop cannot be applied. ResolveExecPrivilege
// never enables it here, so these stubs only keep the package compiling; the
// functions that would act on an enabled drop return an error to fail closed.

var errExecUnsupported = errors.New("agent process isolation is not supported on this platform")

func execPrivilegeSupported() bool { return false }

func serverIsRoot() bool { return false }

// ApplyExecCredential does nothing: there is no credential to apply.
func ApplyExecCredential(c *exec.Cmd, p ExecPrivilege) {}

// AgentProcessEnv returns the server's environment unchanged.
func AgentProcessEnv(p ExecPrivilege) []string { return os.Environ() }

// WithExecKeep returns env unchanged.
func WithExecKeep(p ExecPrivilege, env map[string]string) map[string]string { return env }

// PrepareExecScript does nothing: scripts need no ownership here.
func PrepareExecScript(p ExecPrivilege, path string) error { return nil }

// ShareRestoredTaskDir does nothing: directories are not shared here.
func ShareRestoredTaskDir(p ExecPrivilege, taskDir string) error { return nil }

// ShareRestoredSpillDir does nothing: directories are not shared here.
func ShareRestoredSpillDir(p ExecPrivilege, dir string) error { return nil }

// PrepareExecPrivilege fails when a drop is enabled; a disabled one does nothing.
func PrepareExecPrivilege(p *ExecPrivilege, dataDir, keyDir, configPath string) error {
	if p.Enabled {
		return errExecUnsupported
	}
	return nil
}

// InstallBashShim fails when a drop is enabled; a disabled one does nothing.
func InstallBashShim(p ExecPrivilege) error {
	if p.Enabled {
		return errExecUnsupported
	}
	return nil
}

// RunExecShimIfRequested does nothing: no shim is ever installed on this platform.
func RunExecShimIfRequested(argv []string) {}
