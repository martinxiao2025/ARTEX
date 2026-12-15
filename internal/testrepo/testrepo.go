// Package testrepo locates the repository checkout from a test.
//
// Tests run with their package directory as the working directory, so a test
// that reads a repository asset (skills/, a Dockerfile, docker-compose.yml, a
// sibling package's testdata) would otherwise hard-code how many levels up the
// root is. That count changes whenever a package moves, and it did: Root walks
// up to the directory holding this module's go.mod instead.
package testrepo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const moduleLine = "module github.com/Autumn-27/artex"

// Root returns the absolute path of the repository root, the directory that
// holds this module's go.mod. It fails the test when no such directory exists
// above the working directory (a test binary run from outside the checkout).
func Root(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("testrepo: working directory: %v", err)
	}
	for {
		if isModuleRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("testrepo: no go.mod with %q found at or above %s", moduleLine, dir)
		}
		dir = parent
	}
}

// Path joins the repository root with elem, like filepath.Join.
func Path(t testing.TB, elem ...string) string {
	t.Helper()
	return filepath.Join(append([]string{Root(t)}, elem...)...)
}

func isModuleRoot(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(line) == moduleLine
		}
	}
	return false
}
