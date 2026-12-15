// Package isolation holds the process-level security of the panel: the
// privilege drop every agent-spawned process runs under (ExecPrivilege), the
// startup self-test that proves the executor cannot reach the server's secrets,
// the key and data directory lockdown, the sealed per-execution environment, the
// kill switch for a task's processes, and the path confinement the file tools
// and the skill loader resolve through.
//
// Everything here is fail-closed and independent of the HTTP layer and of the
// task engine: the package imports neither, so a change to a handler or to the
// Engine cannot weaken it. cmd/artex calls the startup sequence (ResolveExecPrivilege,
// PrepareExecPrivilege, InstallBashShim, LockDown*, IsolationSelfTest,
// EnforceIsolation) in that order; internal/interfaces/httpapi keeps only the options that
// record the outcome on the server.
package isolation
