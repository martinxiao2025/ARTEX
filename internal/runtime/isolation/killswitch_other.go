//go:build !unix

package isolation

// EnableLocalKillSubreaper does nothing: the subreaper setting is Unix-only.
func EnableLocalKillSubreaper() {}

// KillLocalTaskProcesses does nothing: there is no local process tree to kill on
// this platform, and no error is reported for it.
func KillLocalTaskProcesses(_ string, _ ExecPrivilege) error { return nil }
