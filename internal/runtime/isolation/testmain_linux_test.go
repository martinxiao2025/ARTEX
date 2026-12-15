//go:build linux

package isolation

import (
	"log"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	// Root exec tests start this test binary as the bash PATH shim, the MCP
	// privilege-drop command, and the isolation probe, matching cmd/artex.
	RunExecShimIfRequested(os.Args)
	allowExecutorToExecuteTestBinary()
	os.Exit(m.Run())
}

// `go test` links the binary under a 0700 temporary build directory. The drop
// executor must traverse that path when the self-test re-execs this binary.
// Only the current temporary binary and directories below the system temp root
// are widened; production binaries under /usr/local/bin already are traversable.
func allowExecutorToExecuteTestBinary() {
	if os.Geteuid() != 0 {
		return
	}
	self, err := filepath.EvalSymlinks(os.Args[0])
	if err != nil {
		self, err = os.Executable()
		if err != nil {
			log.Printf("resolve test binary for executor: %v", err)
			return
		}
	}
	if err := os.Chmod(self, 0o755); err != nil {
		log.Printf("make test binary executable by the executor: %v", err)
	}
	tempRoot, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		tempRoot = os.TempDir()
	}
	dir := filepath.Dir(self)
	for dir != tempRoot && dir != "/" && filepath.Dir(dir) != dir {
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			if err := os.Chmod(dir, 0o755); err != nil {
				log.Printf("make test build directory traversable: %v", err)
			}
		}
		dir = filepath.Dir(dir)
	}
}
