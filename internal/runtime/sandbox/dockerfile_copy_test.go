package sandbox

import (
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/internal/testsupport/testrepo"
)

// The Go build stages of the sandbox images copy only the directories their
// binaries need. The runner, worker and egress-proxy builds are named targets
// of the root Dockerfile (Dockerfile.mcp-rea is the standalone optional MCP
// example). When internal/runtime/sandbox/ or a command starts importing another
// package of this module, that directory must be copied into that target's
// build stage too, or `go build` fails in the image with "no required module
// provides package" while every local build and test still passes.
func TestSandboxDockerfilesCopyEveryModulePackageTheyBuild(t *testing.T) {
	const module = "github.com/Autumn-27/artex"
	cases := []struct {
		dockerfile string
		target     string
		roots      []string
	}{
		{"Dockerfile", "runner-build", []string{"cmd/artex-runner"}},
		{"Dockerfile", "egress-build", []string{"cmd/artex-egress-proxy"}},
		{"Dockerfile", "worker-build", []string{"cmd/artex-exec-wrap", "cmd/artex-nmap"}},
		{"Dockerfile.mcp-rea", "build", []string{"cmd/artex-mcp-bridge", "cmd/artex-exec-wrap"}},
	}
	for _, tc := range cases {
		t.Run(tc.dockerfile+":"+tc.target, func(t *testing.T) {
			copied := dockerfileCopySources(t, testrepo.Path(t, tc.dockerfile), tc.target)
			seen := map[string]bool{}
			queue := append([]string(nil), tc.roots...)
			for len(queue) > 0 {
				dir := queue[0]
				queue = queue[1:]
				if seen[dir] {
					continue
				}
				seen[dir] = true
				if !copiedDir(copied, dir) {
					t.Errorf("%s target %s builds %s but does not COPY it into its build stage", tc.dockerfile, tc.target, dir)
				}
				queue = append(queue, moduleImports(t, filepath.FromSlash(testrepo.Path(t, strings.Split(dir, "/")...)), module)...)
			}
		})
	}
}

// dockerfileCopySources returns the module-relative source directories of the
// build-context COPY lines (COPY --from=... copies from another stage) in the
// named target stage and its FROM ancestors. One file now holds several build
// stages separated by FROM lines, so a whole-file scan would credit a target
// with directories another target's build stage copies.
func dockerfileCopySources(t *testing.T, file, target string) []string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	type stage struct {
		parent string
		copied []string
	}
	stages := map[string]*stage{}
	var current *stage
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.EqualFold(fields[0], "FROM") {
			args := fields[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "--") {
				args = args[1:]
			}
			var name string
			if len(args) >= 3 && strings.EqualFold(args[1], "AS") {
				name = strings.ToLower(args[2])
			}
			parent := ""
			if len(args) > 0 {
				parent = strings.ToLower(args[0])
			}
			current = &stage{parent: parent}
			if name != "" {
				stages[name] = current
			}
			continue
		}
		if current == nil || len(fields) < 3 || !strings.EqualFold(fields[0], "COPY") {
			continue
		}
		args := fields[1:]
		fromStage := false
		for len(args) > 0 && strings.HasPrefix(args[0], "--") {
			if strings.HasPrefix(args[0], "--from=") {
				fromStage = true
			}
			args = args[1:]
		}
		if fromStage || len(args) < 2 {
			continue
		}
		for _, src := range args[:len(args)-1] {
			current.copied = append(current.copied, path.Clean(strings.TrimPrefix(src, "./")))
		}
	}
	start, ok := stages[strings.ToLower(target)]
	if !ok {
		t.Fatalf("%s has no stage %q", file, target)
	}
	var out []string
	for s := start; s != nil; s = stages[s.parent] {
		out = append(out, s.copied...)
	}
	return out
}

func copiedDir(copied []string, dir string) bool {
	for _, src := range copied {
		if src == "." || src == dir || strings.HasPrefix(dir, src+"/") {
			return true
		}
	}
	return false
}

// moduleImports returns the module-relative directories imported by the
// non-test Go files in dir, whatever their build constraints.
func moduleImports(t *testing.T, dir, module string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no Go files in %s", dir)
	}
	var out []string
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		for _, imp := range parsed.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: import %s: %v", f, imp.Path.Value, err)
			}
			if rel, ok := strings.CutPrefix(p, module+"/"); ok {
				out = append(out, rel)
			}
		}
	}
	return out
}
