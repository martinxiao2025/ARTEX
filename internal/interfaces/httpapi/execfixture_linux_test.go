//go:build linux

package httpapi

import (
	"testing"

	"github.com/Autumn-27/artex/internal/runtime/isolation"
	"github.com/Autumn-27/artex/internal/runtime/isolation/isolationtest"
)

// execRootFixture is isolationtest.RootFixture with the executor privilege its
// data directory was prepared for.
type execRootFixture struct {
	*isolationtest.RootFixture
	priv isolation.ExecPrivilege
}

// newExecRootFixture prepares the default executor drop under a fresh data
// directory. The test is skipped without root.
func newExecRootFixture(t *testing.T) *execRootFixture {
	t.Helper()
	f := &execRootFixture{}
	f.RootFixture = isolationtest.New(t, isolationtest.Executor{
		UID: isolation.DefaultExecUID, GID: isolation.DefaultExecGID, HomeDir: isolation.ExecHomeDir,
		EnvNames: []string{isolation.EnvExecBash, isolation.EnvExecUID, isolation.EnvExecGID, isolation.EnvExecHome},
		Prepare: func(dataDir string) error {
			priv, err := isolation.ResolveExecPrivilege(isolation.DefaultExecUID, isolation.DefaultExecGID, true)
			if err != nil {
				return err
			}
			f.priv = priv
			return isolation.PrepareExecPrivilege(&f.priv, dataDir, "", "")
		},
	})
	return f
}
