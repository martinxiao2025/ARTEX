// Package layering fixes the dependency direction between the packages of the
// module, the way docs/architecture/ARCHITECTURE.md section 2 describes it. It reads the
// import graph of each platform the project builds for straight from the
// source files, so an import that breaks the layering fails here instead of
// in a review.
package layering

import (
	"errors"
	"go/build"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/internal/testsupport/testrepo"
)

const module = "github.com/Autumn-27/artex"

// targets are the platforms whose files are checked: a file built for Linux
// only has no effect on the graph of a Windows host unless GOOS says otherwise.
var targets = []string{"windows", "linux"}

// pkg is one directory holding Go files. imports are the module imports of the
// files that build for the target, goFiles how many of them there are.
type pkg struct {
	path    string   // relative to the module root
	imports []string // relative to the module
	goFiles int
}

// leaves import nothing else from the module.
var leaves = []string{
	"internal/data/archivestore",
	"internal/platform/config",
	"internal/runtime/dnslog",
	"internal/data/evidence/exportverify",
	"internal/integrations/ghidra",
	"internal/agent/knowledge",
	"internal/llm/llmpolicy",
	"internal/llm/llmpool",
	"internal/runtime/managementnet",
	"internal/integrations/mcphttp",
	"internal/contract/notification",
	"internal/contract/sidequestion",
	"internal/traffic/hookvm",
	"internal/traffic/rewrite",
	"internal/integrations/vedascatalog",
	"internal/interfaces/webui",
}

// allowed are the only module imports of the packages whose place in the
// layering fixes what they may depend on: the persistence layer takes
// contracts only, and the gates and the sandbox never look up into the
// services that use them.
var allowed = map[string][]string{
	"internal/data/db":               {"internal/platform/config", "internal/llm/llmpolicy", "internal/contract/notification", "internal/contract/sidequestion"},
	"internal/security/intercept":    {"internal/platform/config", "internal/data/db", "internal/runtime/sandbox"},
	"internal/security/guard":        {"internal/security/intercept"},
	"internal/security/egress":       {"internal/security/intercept"},
	"internal/runtime/sharedbrowser": {"internal/runtime/isolation"},
	"internal/runtime/sandbox":       {"internal/runtime/managementnet"},
	"internal/messaging/notify":      {"internal/runtime/managementnet", "internal/contract/notification"},
	// internal/runtime/isolation is a leaf on Windows. On Unix it also wires its
	// privileged directory makers and the file tool identity into the agent,
	// and reuses the file-confinement helpers that live in the traffic package.
	// Inverting both is an open refactor: it changes privilege code that only
	// its root tests on Linux can exercise.
	"internal/runtime/isolation": {"internal/agent", "internal/traffic"},
}

// testSupport is imported by tests only, never by the non-test files of a package.
var testSupport = []string{
	"internal/runtime/dnslog/dnslogtest",
	"internal/runtime/isolation/isolationtest",
	"internal/testsupport/testfs",
	"internal/testsupport/testnet",
	"internal/testsupport/testrepo",
}

// httpLayer is the top of the graph: only the commands assemble it.
const httpLayer = "internal/interfaces/httpapi"

// graph returns every directory of the module holding a Go file, with the
// module imports of the files that build for goos. Reading the files with
// go/build costs a fraction of a `go list` pass per package.
func graph(t *testing.T, goos string) map[string]pkg {
	t.Helper()
	root := testrepo.Root(t)
	ctxt := build.Default
	ctxt.GOOS = goos
	ctxt.CgoEnabled = false
	pkgs := make(map[string]pkg)
	err := filepath.WalkDir(root, func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if dir != root {
			switch d.Name() {
			case "node_modules", ".git", ".next", "testdata", "dist", "out":
				return filepath.SkipDir
			}
		}
		goFiles, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			return err
		}
		if len(goFiles) == 0 {
			return nil
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		imported, err := ctxt.ImportDir(dir, 0)
		var noGo *build.NoGoError
		if err != nil && !errors.As(err, &noGo) {
			return err
		}
		p := pkg{path: rel}
		if imported != nil {
			p.goFiles = len(imported.GoFiles)
			p.imports = moduleImports(imported.Imports)
		}
		pkgs[rel] = p
		return nil
	})
	if err != nil {
		t.Fatalf("reading %s: %v", root, err)
	}
	if len(pkgs) < 2 {
		t.Fatalf("found %d Go packages under %s; is the module root right?", len(pkgs), root)
	}
	return pkgs
}

// forEachGraph calls check with the import graph of one target platform.
func forEachGraph(t *testing.T, check func(goos string, pkgs map[string]pkg)) {
	t.Helper()
	for _, goos := range targets {
		goos := goos
		t.Run(goos, func(t *testing.T) {
			check(goos, graph(t, goos))
		})
	}
}

// moduleImports keeps the imports of the module and makes them relative to it.
func moduleImports(paths []string) []string {
	var out []string
	for _, ip := range paths {
		if strings.HasPrefix(ip, module+"/") {
			out = append(out, strings.TrimPrefix(ip, module+"/"))
		}
	}
	sort.Strings(out)
	return out
}

func TestPackagesLiveUnderCmdOrInternal(t *testing.T) {
	forEachGraph(t, func(goos string, pkgs map[string]pkg) {
		for path, p := range pkgs {
			switch {
			case strings.HasPrefix(path, "cmd/"), strings.HasPrefix(path, "internal/"):
				// The application layout: commands and private packages.
			case path == "hardening" && p.goFiles == 0:
				// The optional intercept rules, checked by tests only.
			default:
				t.Errorf("%s is outside cmd/ and internal/", path)
			}
		}
	})
}

func TestLeavesStayLeaves(t *testing.T) {
	forEachGraph(t, func(goos string, pkgs map[string]pkg) {
		for _, path := range leaves {
			p, ok := pkgs[path]
			if !ok {
				t.Errorf("%s is in the leaf list but is no longer a package; update the list", path)
				continue
			}
			if len(p.imports) > 0 {
				t.Errorf("%s must stay a leaf, but imports %s", path, strings.Join(p.imports, ", "))
			}
		}
	})
}

func TestFixedDependencies(t *testing.T) {
	forEachGraph(t, func(goos string, pkgs map[string]pkg) {
		for path, want := range allowed {
			p, ok := pkgs[path]
			if !ok {
				t.Errorf("%s is in the allowed list but is no longer a package; update the list", path)
				continue
			}
			permitted := make(map[string]bool)
			for _, dep := range want {
				permitted[dep] = true
			}
			for _, dep := range p.imports {
				if !permitted[dep] {
					t.Errorf("%s imports %s; it may import only %s", path, dep, strings.Join(want, ", "))
				}
			}
		}
	})
}

func TestHTTPLayerIsAssembledByCommandsOnly(t *testing.T) {
	forEachGraph(t, func(goos string, pkgs map[string]pkg) {
		for path, p := range pkgs {
			if strings.HasPrefix(path, "cmd/") || path == httpLayer || path == httpLayer+"/perm" {
				continue
			}
			for _, dep := range p.imports {
				if dep == httpLayer {
					t.Errorf("%s imports %s; only cmd/ assembles the HTTP layer", path, httpLayer)
				}
			}
		}
	})
}

func TestTestSupportIsNotProductionCode(t *testing.T) {
	forEachGraph(t, func(goos string, pkgs map[string]pkg) {
		for path, p := range pkgs {
			for _, dep := range p.imports {
				for _, support := range testSupport {
					if dep == support {
						t.Errorf("%s imports %s outside a test file", path, support)
					}
				}
			}
		}
	})
}
