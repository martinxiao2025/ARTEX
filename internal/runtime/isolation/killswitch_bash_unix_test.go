//go:build unix

package isolation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Autumn-27/artex/internal/runtime/isolation/isolationtest"
	actool "github.com/Autumn-27/norma/tool"
)

// TestKillSwitchDirectBashProcessTree runs without PostgreSQL to verify that
// cancelling a running Norma Bash tool call (both sh -c 'sleep 300' and a
// local curl | bash fixture) terminates the entire process tree in <= 5s.
func TestKillSwitchDirectBashProcessTree(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	cases := []struct {
		name      string
		buildCmd  func(t *testing.T, pidFile string) string
		wantCount int
	}{
		{
			name: "sh_sleep_300",
			buildCmd: func(_ *testing.T, pidFile string) string {
				return fmt.Sprintf(`sh -c 'echo $$ >> %q; sleep 300 & echo $! >> %q; wait'`, pidFile, pidFile)
			},
			wantCount: 2,
		},
		{
			name: "curl_pipe_bash",
			buildCmd: func(t *testing.T, pidFile string) string {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/plain")
					fmt.Fprintf(w, "echo $$ >> %q\nsleep 300 &\necho $! >> %q\nwait\n", pidFile, pidFile)
				}))
				t.Cleanup(srv.Close)
				return fmt.Sprintf(`curl -fsSL %q | bash`, srv.URL)
			},
			wantCount: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			pidFile := filepath.Join(workDir, "pids.txt")
			cmdStr := tc.buildCmd(t, pidFile)

			tm, err := actool.NewManager("killswitch-" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			defer tm.Cleanup()
			bashTool := actool.NewBash()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			rawInput, _ := json.Marshal(map[string]any{"command": cmdStr, "timeout_ms": 60000})
			done := make(chan struct{})
			go func() {
				defer close(done)
				_, _ = bashTool.Call(ctx, rawInput, &actool.ToolContext{
					WorkingDir: workDir,
					Tasks:      tm,
				})
			}()

			pids := isolationtest.WaitForPIDs(t, pidFile, tc.wantCount, 5*time.Second)
			cancel()
			elapsed := isolationtest.AssertAllPIDsDeadWithin(t, pids, 5*time.Second)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Bash tool goroutine did not exit within 5s after cancellation")
			}
			t.Logf("%s: process tree %v killed in %s", tc.name, pids, elapsed)
		})
	}
}
