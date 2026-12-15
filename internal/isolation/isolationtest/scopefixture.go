//go:build linux

package isolationtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/Autumn-27/artex/internal/agent"
)

// ScopeFixture runs real processes for two tasks (1 and 10) and a neutral one
// under a data directory, as the engine's agent runs would: a command in the
// task's run directory, a shell that left it with its child, and a setsid daemon
// that left it after its parent exited. Own holds the pids of task 1, Others
// those of task 10 and of the neutral process, which stands for a process of the
// server that belongs to no task (the shared browser, a chat session). Every
// process is killed when the test ends.
type ScopeFixture struct {
	DataDir string
	Own     []int // task 1
	Others  []int // task 10 and the neutral process
}

// StartScopeFixture starts the processes of a ScopeFixture and fails the test
// when a daemon does not report its pid in time. A test of the kill switch
// enables the local subreaper first, as the engine does, so escaped daemons stay
// descendants of the test process.
func StartScopeFixture(t *testing.T) *ScopeFixture {
	t.Helper()
	f := &ScopeFixture{DataDir: t.TempDir()}
	dirA := filepath.Join(f.DataDir, "tasks", "1", "main")
	dirB := filepath.Join(f.DataDir, "tasks", "10", "main")
	neutral := t.TempDir()
	for _, d := range []string{dirA, dirB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var all []int
	t.Cleanup(func() {
		for _, pid := range all {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	start := func(dir, task, script string) int {
		cmd := exec.Command("sh", "-c", script)
		cmd.Dir = dir
		cmd.Env = os.Environ()
		if task != "" {
			cmd.Env = append(cmd.Env, agent.ExecTaskEnv+"="+task)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		all = append(all, cmd.Process.Pid)
		go func() { _ = cmd.Wait() }()
		return cmd.Process.Pid
	}
	// startDaemon runs script, which writes the pid of a background process to a
	// file and exits, and returns that pid.
	startDaemon := func(dir, task, script string) int {
		pidFile := filepath.Join(t.TempDir(), "pid")
		start(dir, task, fmt.Sprintf(script, pidFile))
		pid := WaitForPIDs(t, pidFile, 1, 5*time.Second)[0]
		all = append(all, pid)
		return pid
	}

	// Task 1: a command in its run directory, a shell that left it with its child,
	// and a setsid daemon that left it after its parent exited.
	f.Own = append(f.Own, start(dirA, "", "exec sleep 300"))
	pidFile := filepath.Join(t.TempDir(), "pid")
	f.Own = append(f.Own, start(dirA, "1", fmt.Sprintf("cd /; sleep 300 & echo $! > %q; wait", pidFile)))
	f.Own = append(f.Own, WaitForPIDs(t, pidFile, 1, 5*time.Second)[0])
	f.Own = append(f.Own, startDaemon(dirA, "1", "cd /; setsid sleep 300 </dev/null >/dev/null 2>&1 & echo $! > %q"))

	// Task 10: a command in its run directory, one that moved into task 1's run
	// directory, and a daemon there.
	f.Others = append(f.Others, start(dirB, "10", "exec sleep 300"))
	f.Others = append(f.Others, start(dirB, "10", fmt.Sprintf("cd %q; exec sleep 300", dirA)))
	f.Others = append(f.Others, startDaemon(dirB, "10", "cd "+strconv.Quote(dirA)+"; setsid sleep 300 </dev/null >/dev/null 2>&1 & echo $! > %q"))
	f.Others = append(f.Others, start(neutral, "", "exec sleep 300"))

	time.Sleep(100 * time.Millisecond) // let the shells reach their cd and exec
	return f
}
