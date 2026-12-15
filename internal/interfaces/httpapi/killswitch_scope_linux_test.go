//go:build linux

package httpapi

import (
	"testing"
	"time"

	"github.com/Autumn-27/artex/internal/agent"
	"github.com/Autumn-27/artex/internal/runtime/isolation"
	"github.com/Autumn-27/artex/internal/runtime/isolation/isolationtest"
)

// TestEnginePauseAndDeleteKillOnlyTheirTask pauses (and, separately, starts the
// deletion of) task 1 through the engine and checks that task 1's processes die
// while task 10's processes and the neutral process keep running.
func TestEnginePauseAndDeleteKillOnlyTheirTask(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(e *Engine)
	}{
		{"pause", func(e *Engine) { e.Pause("1", agent.AbortPausedByUser) }},
		{"delete", func(e *Engine) { e.BeginDelete("1") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolation.EnableLocalKillSubreaper() // as the engine does: escaped daemons stay our descendants
			f := isolationtest.StartScopeFixture(t)
			e := NewEngine(nil)
			e.SetKillSwitchConfig(f.DataDir, isolation.ExecPrivilege{})
			tc.stop(e)
			isolationtest.AssertAllPIDsDeadWithin(t, f.Own, 5*time.Second)
			for _, pid := range f.Others {
				if !isolationtest.PidAlive(pid) {
					t.Errorf("process %d of another task or of no task was killed by the %s of task 1", pid, tc.name)
				}
			}
		})
	}
}
