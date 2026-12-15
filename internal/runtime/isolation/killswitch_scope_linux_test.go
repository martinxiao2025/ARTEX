//go:build linux

package isolation

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Autumn-27/artex/internal/runtime/isolation/isolationtest"
)

// TestSelectTaskProcsKeepsOtherTasks checks the task scoping of the local kill
// switch on a fixed process table: every task runs as the executor uid, and
// pausing task 1 must select task 1's processes only, never task 10's, a
// process the server did not start, or a shared process such as the browser.
func TestSelectTaskProcsKeepsOtherTasks(t *testing.T) {
	exe := []int{10001, 10001, 10001, 10001}
	root := []int{0, 0, 0, 0}
	procs := []procEntry{
		{pid: 100, ppid: 1, pgrp: 100, stat: "S", uids: root, cwd: "/data"}, // the server
		{pid: 200, ppid: 100, pgrp: 200, stat: "S", uids: exe, cwd: "/data/tasks/1/main"},
		{pid: 201, ppid: 200, pgrp: 200, stat: "S", uids: exe, cwd: "/tmp"},                // task 1 child that left the directory
		{pid: 202, ppid: 100, pgrp: 202, stat: "S", uids: exe, cwd: "/", task: "1"},        // task 1 daemon: setsid, reparented, cd /
		{pid: 203, ppid: 200, pgrp: 200, stat: "Z", uids: exe, cwd: "/data/tasks/1/main"},  // zombie
		{pid: 204, ppid: 100, pgrp: 204, stat: "S", uids: root, cwd: "/data/tasks/1/main"}, // server identity
		{pid: 300, ppid: 100, pgrp: 300, stat: "S", uids: exe, cwd: "/data/tasks/10/main"},
		{pid: 301, ppid: 300, pgrp: 300, stat: "S", uids: exe, cwd: "/data/tasks/1/i4"},               // task 10 child inside task 1's directory
		{pid: 302, ppid: 100, pgrp: 200, stat: "S", uids: exe, cwd: "/data/tasks/10/i2", task: "10"},  // task 10 process in task 1's group
		{pid: 303, ppid: 100, pgrp: 303, stat: "S", uids: exe, cwd: "/data/tasks/1/main", task: "10"}, // task 10 daemon inside task 1's directory
		{pid: 400, ppid: 1, pgrp: 400, stat: "S", uids: exe, cwd: "/data/tasks/1/main"},               // not started by the server
		{pid: 401, ppid: 1, pgrp: 401, stat: "S", uids: exe, cwd: "/tmp"},
		{pid: 500, ppid: 100, pgrp: 500, stat: "S", uids: exe, cwd: "/data"}, // shared browser
	}
	priv := ExecPrivilege{Enabled: true, UID: 10001, GID: 10001}
	cases := []struct {
		name       string
		taskDir    string
		priv       ExecPrivilege
		pids, grps []int
	}{
		{"task1_executor", "/data/tasks/1", priv, []int{200, 201, 202}, []int{202}},
		{"task1_server_identity", "/data/tasks/1", ExecPrivilege{}, []int{200, 201, 202, 204}, []int{202, 204}},
		{"task10_executor", "/data/tasks/10", priv, []int{300, 301, 302, 303}, []int{300, 303}},
		{"no_task_dir", "", priv, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pids, grps := selectTaskProcs(procs, 100, 100, tc.taskDir, tc.priv)
			slices.Sort(pids)
			slices.Sort(grps)
			if !slices.Equal(pids, tc.pids) || !slices.Equal(grps, tc.grps) {
				t.Fatalf("selectTaskProcs(%q) = pids %v groups %v, want pids %v groups %v", tc.taskDir, pids, grps, tc.pids, tc.grps)
			}
		})
	}
}

// TestFindLocalTaskPIDsSelectsOnlyItsTask runs real processes for two tasks and
// a neutral process and checks that the scan for task 1 finds all of task 1's
// processes and none of the others, with the privilege drop off and on.
func TestFindLocalTaskPIDsSelectsOnlyItsTask(t *testing.T) {
	for _, tc := range []struct {
		name string
		priv func(t *testing.T) ExecPrivilege
	}{
		{"server_identity", func(*testing.T) ExecPrivilege { return ExecPrivilege{} }},
		{"executor_uid", func(t *testing.T) ExecPrivilege {
			if os.Getuid() == 0 {
				t.Skip("needs a non-root uid to stand for the executor uid; TestSelectTaskProcsKeepsOtherTasks covers the uid filter")
			}
			return ExecPrivilege{Enabled: true, UID: uint32(os.Getuid()), GID: uint32(os.Getgid())}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			priv := tc.priv(t)
			EnableLocalKillSubreaper() // as the engine does: escaped daemons stay our descendants
			f := isolationtest.StartScopeFixture(t)
			got := FindLocalTaskPIDs(filepath.Join(f.DataDir, "tasks", "1"), priv)
			for _, pid := range f.Own {
				if !slices.Contains(got, pid) {
					t.Errorf("task 1 process %d not selected (selected %v)", pid, got)
				}
			}
			for _, pid := range f.Others {
				if slices.Contains(got, pid) {
					t.Errorf("process %d of another task or of no task selected for task 1 (selected %v)", pid, got)
				}
			}
		})
	}
}
