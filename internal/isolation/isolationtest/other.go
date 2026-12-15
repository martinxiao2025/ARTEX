//go:build !unix

package isolationtest

// The fixtures need unix credentials and /proc; there is nothing to provide on
// other platforms.
