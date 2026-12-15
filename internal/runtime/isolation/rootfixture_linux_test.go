//go:build linux

package isolation

import (
	"testing"

	"github.com/Autumn-27/artex/internal/runtime/isolation/isolationtest"
)

// rootFixture is isolationtest.RootFixture with the executor privilege its data
// directory was prepared for.
type rootFixture struct {
	*isolationtest.RootFixture
	priv ExecPrivilege
}

// newRootFixture prepares the default executor drop under a fresh data
// directory. The test is skipped without root.
func newRootFixture(t *testing.T) *rootFixture {
	t.Helper()
	f := &rootFixture{}
	f.RootFixture = isolationtest.New(t, isolationtest.Executor{
		UID: DefaultExecUID, GID: DefaultExecGID, HomeDir: ExecHomeDir,
		EnvNames: []string{EnvExecBash, EnvExecUID, EnvExecGID, EnvExecHome},
		Prepare: func(dataDir string) error {
			priv, err := ResolveExecPrivilege(DefaultExecUID, DefaultExecGID, true)
			if err != nil {
				return err
			}
			f.priv = priv
			return PrepareExecPrivilege(&f.priv, dataDir, "", "")
		},
	})
	return f
}
