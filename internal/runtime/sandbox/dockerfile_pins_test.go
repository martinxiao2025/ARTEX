package sandbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/internal/testsupport/testrepo"
)

// Every image the repository's Dockerfiles build from must be pinned by
// digest (tag@sha256:...), so a rebuild runs the reviewed base and not
// whatever the tag points to that day. The runner, worker and egress-proxy
// images are named targets of the root Dockerfile; Dockerfile.mcp-rea (the
// optional MCP example) and egress-guard/Dockerfile (own build context) are
// the only other Dockerfiles.
func TestDockerfileBaseImagesArePinnedByDigest(t *testing.T) {
	files, err := filepath.Glob(testrepo.Path(t, "Dockerfile*"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, testrepo.Path(t, "egress-guard", "Dockerfile"))
	for _, want := range []string{testrepo.Path(t, "Dockerfile"), testrepo.Path(t, "egress-guard", "Dockerfile")} {
		if _, err := os.Stat(want); err != nil {
			t.Fatalf("%s not found next to the module root: %v", want, err)
		}
	}
	digest := regexp.MustCompile(`^[^@\s]+:[^@\s]+@sha256:[0-9a-f]{64}$`)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		stages := map[string]bool{}
		froms := 0
		for i, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 || !strings.EqualFold(fields[0], "FROM") {
				continue
			}
			froms++
			args := fields[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "--") {
				args = args[1:]
			}
			if len(args) == 0 {
				t.Errorf("%s:%d: FROM without an image", f, i+1)
				continue
			}
			image := args[0]
			if !stages[strings.ToLower(image)] && image != "scratch" && !digest.MatchString(image) {
				t.Errorf("%s:%d: FROM %s is not pinned as tag@sha256:<digest>", f, i+1, image)
			}
			if len(args) >= 3 && strings.EqualFold(args[1], "AS") {
				stages[strings.ToLower(args[2])] = true
			}
		}
		if froms == 0 {
			t.Errorf("%s: no FROM line", f)
		}
	}
}

// The ffuf release and its SHA-256 checksums are declared once, in the shared
// pins ARG block at the top of the Dockerfile, and the release is downloaded
// and verified exactly once, in the ffuf stage. The tools stage (panel image)
// and the worker target then both COPY that one verified binary; before the
// runner/worker/egress merge the worker carried a second copy of the pins in
// its own Dockerfile and a cross-file test had to keep the two in sync.
func TestFfufPinDeclaredOnceAndSharedByToolsAndWorker(t *testing.T) {
	raw, err := os.ReadFile(testrepo.Path(t, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")

	sha256Re := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, key := range []string{"FFUF_VERSION", "FFUF_SHA256_AMD64", "FFUF_SHA256_ARM64"} {
		needle := "ARG " + key + "="
		if n := strings.Count(text, needle); n != 1 {
			t.Errorf("Dockerfile contains %q %d times, want exactly 1 (the shared pins block)", needle, n)
		}
		want := parseArgValue(text, key)
		if want == "" {
			t.Fatalf("Dockerfile missing ARG %s", key)
		}
		if strings.Contains(key, "SHA256") && !sha256Re.MatchString(want) {
			t.Errorf("Dockerfile %s = %q is not a 64-hex SHA-256 digest", key, want)
		}
	}
	if n := strings.Count(text, "ffuf/releases/download"); n != 1 {
		t.Errorf("ffuf release is downloaded %d times, want exactly once (the ffuf stage)", n)
	}
	for _, needle := range []string{
		"AS ffuf",
		"sha256sum",
		// tools stage (panel) and worker target share the verified binary:
		"COPY --from=ffuf /out/ffuf /out/ffuf",
		"COPY --from=ffuf /out/ffuf /usr/local/bin/ffuf",
		"FFUF_WORDLISTS_DIR=/opt/wordlists",
	} {
		if !strings.Contains(text, needle) {
			t.Errorf("Dockerfile missing expected %q", needle)
		}
	}
}

// parseArgValue returns the value of the `ARG <key>=<value>` declaration.
func parseArgValue(text, key string) string {
	prefix := "ARG " + key + "="
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
		}
	}
	return ""
}

// The Skill tool's base directory and ${SKILL_DIR} name the panel skill dir,
// and in sandbox mode the agent's Bash runs in the worker, so the worker target
// must ship skills at the panel path for skill scripts/ and references/ to
// resolve. Both the panel runtime and the worker target live in the Dockerfile.
func TestWorkerImageShipsSkillsAtPanelPath(t *testing.T) {
	read := func(f string) string {
		raw, err := os.ReadFile(testrepo.Path(t, f))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(raw), "\r\n", "\n")
	}
	if n := strings.Count(read("Dockerfile"), "\nCOPY skills/ /app/skills/\n"); n != 2 {
		t.Errorf("Dockerfile COPYs skills/ to /app/skills/ %d times, want 2 (panel runtime and worker target)", n)
	}
	if !strings.Contains(read("Dockerfile"), "\nRUN chmod -R a+rX /app/skills\n") {
		t.Error("Dockerfile does not make /app/skills readable by the worker user")
	}

	if _, err := os.Stat(testrepo.Path(t, "skills", "api-recon", "wordlists", "api.txt")); err != nil {
		t.Errorf("skills/api-recon/wordlists/api.txt is not in the repository: %v", err)
	}

	for _, line := range strings.Split(read(".dockerignore"), "\n") {
		switch strings.TrimSpace(line) {
		case "skills", "skills/", "/skills", "skills/**":
			t.Errorf(".dockerignore excludes skills/ from the build context: %q", line)
		}
	}
}
