//go:build unix

package isolationtest

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// ReadRecordedPIDs returns the distinct live-looking pids (above 1) that a
// process wrote to path, in the order it wrote them.
func ReadRecordedPIDs(path string) []int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var pids []int
	seen := map[int]bool{}
	for _, f := range strings.Fields(string(raw)) {
		p, err := strconv.Atoi(f)
		if err == nil && p > 1 && !seen[p] {
			seen[p] = true
			pids = append(pids, p)
		}
	}
	return pids
}

// PidAlive reports whether pid exists and is not a zombie.
func PidAlive(pid int) bool {
	if raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		s := string(raw)
		if rp := strings.LastIndexByte(s, ')'); rp >= 0 && rp+2 < len(s) {
			fields := strings.Fields(s[rp+2:])
			if len(fields) > 0 && (fields[0] == "Z" || fields[0] == "X") {
				return false
			}
		}
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// WaitForPIDs waits until path holds at least wantCount recorded pids and
// returns them; it fails the test after timeout.
func WaitForPIDs(t *testing.T, path string, wantCount int, timeout time.Duration) []int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		pids := ReadRecordedPIDs(path)
		if len(pids) >= wantCount {
			return pids
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d PIDs in %s (got %v)", wantCount, path, ReadRecordedPIDs(path))
	return nil
}

// AssertAllPIDsDeadWithin fails the test unless every pid is gone within limit;
// it returns how long that took and kills what survived.
func AssertAllPIDsDeadWithin(t *testing.T, pids []int, limit time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	deadline := start.Add(limit)
	for time.Now().Before(deadline) {
		alive := false
		for _, pid := range pids {
			if PidAlive(pid) {
				alive = true
				break
			}
		}
		if !alive {
			return time.Since(start)
		}
		time.Sleep(25 * time.Millisecond)
	}
	var survivors []int
	for _, pid := range pids {
		if PidAlive(pid) {
			survivors = append(survivors, pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	t.Fatalf("process tree survived pause past %s: surviving PIDs=%v (all=%v)", limit, survivors, pids)
	return time.Since(start)
}
