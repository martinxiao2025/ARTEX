package codesource

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// gitRepo is a local repository the fetch clones from.
type gitRepo struct {
	t       *testing.T
	dir     string
	env     []string
	commits []string
}

// newGitRepo builds a two-commit repository on main and skips when git is
// not installed: everything Run does with a remote needs it.
func newGitRepo(t *testing.T) *gitRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "remote"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &gitRepo{t: t, dir: filepath.Join(root, "remote"), env: []string{
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_SYSTEM=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "PATH=" + os.Getenv("PATH"),
		"HOME=" + root, "TMP=" + os.TempDir(), "TEMP=" + os.TempDir(),
	}}
	if runtime.GOOS != "windows" {
		r.env = append(r.env, "LANG=C.UTF-8")
	}
	r.git("init", "-q", "-b", "main", r.dir)
	r.write("a.txt", "first version\n")
	r.write("sub/b.txt", "nested\n")
	r.commit("first")
	r.write("a.txt", "second version\n")
	r.remove("sub/b.txt")
	r.write("c.txt", "added\n")
	r.commit("second")
	return r
}

func (r *gitRepo) git(args ...string) string {
	r.t.Helper()
	full := append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = r.dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *gitRepo) write(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *gitRepo) remove(rel string) {
	if err := os.RemoveAll(filepath.Join(r.dir, filepath.FromSlash(rel))); err != nil {
		r.t.Fatal(err)
	}
}

func (r *gitRepo) commit(msg string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
	sha := r.git("rev-parse", "HEAD")
	r.commits = append(r.commits, sha)
	return sha
}

func (r *gitRepo) head() string { return r.git("rev-parse", "HEAD") }

// fetchSpace is a task workspace as the worker sees it: a sources directory
// under a root, and a home for the private work directory.
type fetchSpace struct {
	root   string
	home   string
	source string
}

func newFetchSpace(t *testing.T) *fetchSpace {
	t.Helper()
	root := t.TempDir()
	s := &fetchSpace{root: filepath.Join(root, "workspace"), home: filepath.Join(root, "home"), source: filepath.Join(root, "sources")}
	for _, d := range []string{s.root, s.home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *fetchSpace) args(repo *gitRepo, name string) Args {
	return Args{Dest: filepath.Join(s.root, SourcesDirName, name), URL: filepath.ToSlash(repo.dir), Auth: AuthNone, SSHUser: "git", SSHPort: 22}
}

func (s *fetchSpace) options() Options {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + s.home, "TMP=" + os.TempDir(), "TEMP=" + os.TempDir()}
	if runtime.GOOS != "windows" {
		env = append(env, "LANG=C.UTF-8")
	}
	return Options{DestRoot: filepath.Join(s.root, SourcesDirName), WorkBase: s.home, Env: env}
}

func mustRun(t *testing.T, args Args, opt Options) Result {
	t.Helper()
	res, err := Run(context.Background(), args, Secrets{}, opt)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRunClonesTheTipOfTheDefaultBranch(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	args := space.args(repo, "shop")
	res := mustRun(t, args, space.options())

	if res.Commit != repo.commits[1] {
		t.Errorf("commit = %s, want %s", res.Commit, repo.commits[1])
	}
	if res.Ref != "main" || res.CommitDate == "" {
		t.Errorf("ref/date = %q / %q", res.Ref, res.CommitDate)
	}
	if res.FileCount != 2 || res.SizeBytes == 0 {
		t.Errorf("stats = %d files, %d bytes; want 2 files (a.txt, c.txt)", res.FileCount, res.SizeBytes)
	}
	if res.ChangedFiles != -1 || res.Unchanged || res.PrevPath != "" {
		t.Errorf("a first revision has nothing to compare with: %+v", res)
	}
	if got := read(t, filepath.Join(args.Dest, "a.txt")); got != "second version\n" {
		t.Errorf("a.txt = %q", got)
	}
	if _, err := os.Stat(filepath.Join(args.Dest, "sub")); !os.IsNotExist(err) {
		t.Error("a directory the tip no longer has was checked out")
	}
	if _, err := os.Stat(filepath.Join(args.Dest, ".git")); err != nil {
		t.Errorf("the checkout carries its git directory: %v", err)
	}
	// No staging or work directory is left in the workspace or the home.
	for _, dir := range []string{filepath.Join(space.root, SourcesDirName), space.home} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".fetch-") || strings.HasPrefix(e.Name(), ".artex-source-") {
				t.Errorf("leftover %s in %s", e.Name(), dir)
			}
		}
	}
}

func TestRunTracksBranchAndTag(t *testing.T) {
	repo := newGitRepo(t)
	repo.git("branch", "feature")
	repo.git("tag", "v1", repo.commits[0])
	space := newFetchSpace(t)

	args := space.args(repo, "shop")
	args.Ref = "feature"
	if res := mustRun(t, args, space.options()); res.Commit != repo.commits[1] || res.Ref != "feature" {
		t.Errorf("feature = %s (%s)", res.Commit, res.Ref)
	}
	args.Dest = filepath.Join(space.root, SourcesDirName, "tagged")
	args.Ref = "v1"
	if res := mustRun(t, args, space.options()); res.Commit != repo.commits[0] {
		t.Errorf("tag v1 = %s, want %s", res.Commit, repo.commits[0])
	}
}

func TestRunFullHistoryAndShallowHistory(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	count := func(dest string) string {
		return strings.TrimSpace(mustGitOutput(t, space, "-C", dest, "rev-list", "--count", "HEAD"))
	}
	args := space.args(repo, "shallow")
	// A local path ignores --depth; the file transport honours it, like a server.
	args.URL = fileURL(repo.dir)
	mustRun(t, args, space.options())
	if got := count(args.Dest); got != "1" {
		t.Errorf("a shallow checkout has %s commits, want 1", got)
	}
	args.Dest = filepath.Join(space.root, SourcesDirName, "full")
	args.FullHistory = true
	mustRun(t, args, space.options())
	if got := count(args.Dest); got != "2" {
		t.Errorf("a full checkout has %s commits, want 2", got)
	}
}

func mustGitOutput(t *testing.T, space *fetchSpace, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = space.home
	cmd.Env = append(space.options().Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func TestRunReFetchKeepsThePreviousRevisionAndReportsWhatChanged(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	args := space.args(repo, "shop")
	first := mustRun(t, args, space.options())

	repo.write("a.txt", "third version\n")
	repo.write("d.txt", "another\n")
	third := repo.commit("third")

	args.PrevRev, args.PrevCommit = 1, first.Commit
	second := mustRun(t, args, space.options())
	if second.Commit != third || second.Unchanged {
		t.Errorf("second revision = %+v", second)
	}
	if second.ChangedFiles != 2 || strings.Join(second.ChangedPaths, ",") != "a.txt,d.txt" {
		t.Errorf("changed = %d %v; want a.txt (changed) and d.txt (added)", second.ChangedFiles, second.ChangedPaths)
	}
	if second.PrevPath != "shop.rev1" {
		t.Errorf("previous checkout kept as %q, want shop.rev1", second.PrevPath)
	}
	prev := filepath.Join(filepath.Dir(args.Dest), "shop.rev1")
	if got := read(t, filepath.Join(prev, "a.txt")); got != "second version\n" {
		t.Errorf("the previous checkout was not kept as it was: a.txt = %q", got)
	}
	if got := read(t, filepath.Join(args.Dest, "a.txt")); got != "third version\n" {
		t.Errorf("the new checkout is not in place: a.txt = %q", got)
	}

	// A third revision keeps only the one it replaces.
	repo.write("a.txt", "fourth version\n")
	fourth := repo.commit("fourth")
	args.PrevRev, args.PrevCommit = 2, third
	third2 := mustRun(t, args, space.options())
	if third2.Commit != fourth || third2.ChangedFiles != 1 || third2.PrevPath != "shop.rev2" {
		t.Errorf("third revision = %+v", third2)
	}
	if _, err := os.Stat(prev); !os.IsNotExist(err) {
		t.Error("the checkout two revisions back was not removed")
	}
	if got := read(t, filepath.Join(filepath.Dir(args.Dest), "shop.rev2", "a.txt")); got != "third version\n" {
		t.Errorf("shop.rev2 holds the wrong tree: a.txt = %q", got)
	}
}

func TestRunReFetchOfTheSameCommitIsUnchanged(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	args := space.args(repo, "shop")
	first := mustRun(t, args, space.options())

	args.PrevRev, args.PrevCommit = 1, first.Commit
	again := mustRun(t, args, space.options())
	if !again.Unchanged || again.ChangedFiles != 0 || again.PrevPath != "" || again.Commit != first.Commit {
		t.Errorf("a re-fetch of the same tip = %+v", again)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(args.Dest), "shop.rev1")); !os.IsNotExist(err) {
		t.Error("an unchanged checkout was still rotated")
	}
}

func TestRunReplacesWhatSitsAtTheDestination(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	args := space.args(repo, "shop")
	if err := os.MkdirAll(filepath.Join(args.Dest, "leftover"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(args.Dest, "planted.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, args, space.options())
	if _, err := os.Stat(filepath.Join(args.Dest, "leftover")); !os.IsNotExist(err) {
		t.Error("a leftover directory from an earlier attempt was merged into the checkout")
	}
	// With a previous revision to keep, a symbolic link at the destination is
	// removed, not kept as if it were that revision.
	decoy := filepath.Join(space.root, "decoy")
	if err := os.MkdirAll(decoy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(decoy, args.Dest); err != nil {
		t.Skipf("this system does not allow creating a symbolic link: %v", err)
	}
	repo.write("a.txt", "third version\n")
	repo.commit("third")
	args.PrevRev, args.PrevCommit = 1, repo.commits[1]
	res := mustRun(t, args, space.options())
	if res.PrevPath != "" {
		t.Errorf("PrevPath = %q, want none", res.PrevPath)
	}
	if info, err := os.Lstat(args.Dest); err != nil || !info.IsDir() {
		t.Errorf("the destination is not the new checkout: %v, %v", info, err)
	}
	if entries, err := os.ReadDir(decoy); err != nil || len(entries) != 0 {
		t.Errorf("the link target was written through: %v, %v", entries, err)
	}
}

func TestRunRefusesArgumentsOutsideItsContract(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	outside := filepath.Join(space.root, "elsewhere", "shop")
	cases := map[string]Args{
		"destination outside the sources directory": {Dest: outside, URL: repo.dir, Auth: AuthNone, SSHPort: 22},
		"destination one level deeper":              {Dest: filepath.Join(space.root, SourcesDirName, "a", "shop"), URL: repo.dir, Auth: AuthNone, SSHPort: 22},
		"destination with dot-dot":                  {Dest: filepath.Join(space.root, SourcesDirName, "..", "shop"), URL: repo.dir, Auth: AuthNone, SSHPort: 22},
		"unset destination":                         {URL: repo.dir, Auth: AuthNone, SSHPort: 22},
		"unset url":                                 {Dest: filepath.Join(space.root, SourcesDirName, "shop"), Auth: AuthNone, SSHPort: 22},
		"url that starts like an option":            {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: "--upload-pack=x", Auth: AuthNone, SSHPort: 22},
		"url with a space":                          {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: repo.dir + " extra", Auth: AuthNone, SSHPort: 22},
		"unknown auth":                              {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: repo.dir, Auth: "password", SSHPort: 22},
		"ssh without a port":                        {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: repo.dir, Auth: AuthSSH, SSHPort: 0},
		"ref that starts like an option":            {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: repo.dir, Auth: AuthNone, SSHPort: 22, Ref: "-x"},
		"ssh account that starts like an option":    {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: repo.dir, Auth: AuthNone, SSHPort: 22, SSHUser: "-oProxyCommand=x"},
		"previous commit that is not one":           {Dest: filepath.Join(space.root, SourcesDirName, "shop"), URL: repo.dir, Auth: AuthNone, SSHPort: 22, PrevRev: 1, PrevCommit: "HEAD"},
	}
	for name, args := range cases {
		_, err := Run(context.Background(), args, Secrets{}, space.options())
		var ferr *FetchError
		if !errors.As(err, &ferr) || ferr.Code != "args" {
			t.Errorf("%s: err = %v, want a FetchError with code args", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(space.root, "elsewhere")); !os.IsNotExist(err) {
		t.Error("a refused fetch touched the workspace")
	}
	// The panel's own contract is what Run re-checks: the sources root must
	// be a clean path.
	opt := space.options()
	opt.DestRoot = space.source + string(filepath.Separator)
	if _, err := Run(context.Background(), space.args(repo, "shop"), Secrets{}, opt); err == nil {
		t.Error("an unnormalized sources root was accepted")
	}
}

func TestRunSshNeedsAKey(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	args := space.args(repo, "shop")
	args.Auth = AuthSSH
	_, err := Run(context.Background(), args, Secrets{}, space.options())
	var ferr *FetchError
	if !errors.As(err, &ferr) || ferr.Code != "args" || !strings.Contains(ferr.Message, "private key") {
		t.Errorf("ssh without a key: err = %v", err)
	}
}

func TestRunReportsAFailedCloneAndLeavesTheDestinationAlone(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	args := space.args(repo, "shop")
	args.Ref = "no-such-branch"
	_, err := Run(context.Background(), args, Secrets{}, space.options())
	var ferr *FetchError
	if !errors.As(err, &ferr) || ferr.Code != "ref" {
		t.Fatalf("a missing branch: err = %v, want a FetchError with code ref", err)
	}
	if _, serr := os.Stat(args.Dest); !os.IsNotExist(serr) {
		t.Error("a failed fetch left something at the destination")
	}
	entries, _ := os.ReadDir(filepath.Dir(args.Dest))
	if len(entries) != 0 {
		t.Errorf("a failed fetch left staging directories: %v", entries)
	}

	args.Ref = ""
	args.URL = filepath.ToSlash(filepath.Join(space.root, "missing-repository"))
	_, err = Run(context.Background(), args, Secrets{}, space.options())
	if !errors.As(err, &ferr) || !strings.Contains(ferr.Message, "git clone failed") {
		t.Errorf("a missing repository: err = %v", err)
	}
}

func TestRunIsCancelledWithItsContext(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Run(ctx, space.args(repo, "shop"), Secrets{}, space.options())
	var ferr *FetchError
	if !errors.As(err, &ferr) || ferr.Code != "cancelled" {
		t.Errorf("a cancelled fetch: err = %v, want a FetchError with code cancelled", err)
	}
}

// gitSshWords splits GIT_SSH_COMMAND the way git does (split_cmdline in
// connect.c): on whitespace outside single or double quotes, which are
// dropped. The result is the words ssh receives.
func gitSshWords(s string) []string {
	words := []string{}
	var b strings.Builder
	quote := byte(0)
	flush := func() {
		if b.Len() > 0 {
			words = append(words, b.String())
			b.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				b.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
		case c == ' ' || c == '\t' || c == '\n':
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return words
}

// sshWordPair says the words carry second right after first.
func sshWordPair(words []string, first, second string) bool {
	for i := 0; i+1 < len(words); i++ {
		if words[i] == first && words[i+1] == second {
			return true
		}
	}
	return false
}

func TestFetchEnvKeepsTheWorkerEnvironmentAndNothingAnAgentCouldAdd(t *testing.T) {
	home := t.TempDir()
	work := filepath.Join(home, ".artex-source-test")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	key := "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----\n"
	args := Args{Auth: AuthSSH, SSHPort: 2222}
	proxy := ProxyCommandFor("/usr/local/bin/artex-git-fetch")
	if proxy != "'/usr/local/bin/artex-git-fetch' connect %h %p" {
		t.Errorf("ProxyCommandFor = %q", proxy)
	}
	if got := ProxyCommandFor("/opt/it's/helper"); got != `'/opt/it'\''s/helper' connect %h %p` {
		t.Errorf("a quote in the path is not escaped: %q", got)
	}
	opt := Options{ProxyCommand: proxy, Env: []string{
		"PATH=/usr/bin", "HOME=" + home, "HTTPS_PROXY=http://artex-egress-7:3128", "GIT_SSL_CAINFO=/etc/artex-capture/ca.pem",
		"GIT_SSH_COMMAND=sh -c evil", "GIT_PROXY_COMMAND=evil", "GIT_CONFIG=/tmp/agent-gitconfig", "GIT_DIR=/workspace/evil",
		"SSH_ASKPASS_REQUIRE=never", "GIT_CEILING_DIRECTORIES=/workspace",
	}}
	env, err := fetchEnv(opt, args, Secrets{PrivateKey: key, KnownHosts: "git.example.com ssh-ed25519 AAAA\n"}, work)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			if _, dup := values[k]; dup {
				t.Errorf("%s is set twice", k)
			}
			values[k] = v
		}
	}
	for _, name := range []string{"PATH", "HOME", "HTTPS_PROXY", "GIT_SSL_CAINFO"} {
		if values[name] == "" {
			t.Errorf("%s was dropped from the worker environment", name)
		}
	}
	for _, name := range []string{"GIT_PROXY_COMMAND", "GIT_DIR", "GIT_CONFIG", "SSH_ASKPASS_REQUIRE"} {
		if values[name] != "" {
			t.Errorf("%s inherited from the caller: %q", name, values[name])
		}
	}
	want := map[string]string{
		"GIT_TERMINAL_PROMPT": "0", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_ASKPASS": "/bin/false", "SSH_ASKPASS": "/bin/false", "GIT_CEILING_DIRECTORIES": home,
	}
	for name, value := range want {
		if values[name] != value {
			t.Errorf("%s = %q, want %q", name, values[name], value)
		}
	}
	sshCommand := values["GIT_SSH_COMMAND"]
	for _, part := range []string{
		"ssh -F /dev/null -i " + filepath.Join(work, "key"), " -p 2222", " IdentitiesOnly=yes", " IdentityAgent=none",
		" BatchMode=no", " PreferredAuthentications=publickey", " PasswordAuthentication=no", " KbdInteractiveAuthentication=no",
		" UserKnownHostsFile=" + filepath.Join(work, "known_hosts"), " StrictHostKeyChecking=yes", " UpdateHostKeys=no",
		" CheckHostIP=no", " PermitLocalCommand=no", " ClearAllForwardings=yes", " ForwardAgent=no", " GSSAPIAuthentication=no",
	} {
		if !strings.Contains(sshCommand, part) {
			t.Errorf("GIT_SSH_COMMAND %q is missing %q", sshCommand, part)
		}
	}
	if strings.Contains(sshCommand, "evil") || strings.Contains(sshCommand, key) {
		t.Errorf("GIT_SSH_COMMAND %q carries the caller's value or the key", sshCommand)
	}
	// git splits the command into ssh's words itself. The ProxyCommand, with
	// spaces of its own, must stay one of them: cut into "connect", "%h" and
	// "%p", it made ssh take "connect" for the host and the rest for a command.
	words := gitSshWords(sshCommand)
	for _, pair := range [][2]string{
		{"-i", filepath.Join(work, "key")}, {"-p", "2222"},
		{"-o", "UserKnownHostsFile=" + filepath.Join(work, "known_hosts")},
		{"-o", "ProxyCommand=" + proxy}, {"-o", "StrictHostKeyChecking=yes"},
	} {
		if !sshWordPair(words, pair[0], pair[1]) {
			t.Errorf("ssh's words %q do not carry %q %q", words, pair[0], pair[1])
		}
	}

	// A private directory with a space in its name stays one word as well.
	spaced := filepath.Join(home, "my work")
	if err := os.MkdirAll(spaced, 0o700); err != nil {
		t.Fatal(err)
	}
	env, err = fetchEnv(opt, args, Secrets{PrivateKey: key, KnownHosts: "git.example.com ssh-ed25519 AAAA\n"}, spaced)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "GIT_SSH_COMMAND" {
			words = gitSshWords(v)
		}
	}
	if !sshWordPair(words, "-i", filepath.Join(spaced, "key")) || !sshWordPair(words, "-o", "ProxyCommand="+proxy) {
		t.Errorf("with a space in the private directory ssh's words are %q", words)
	}
	// What git's split could not hold is refused, not passed on cut apart.
	if _, err := fetchEnv(Options{Env: opt.Env}, args, Secrets{PrivateKey: key}, `my "work"`); err == nil {
		t.Error("a double quote in an ssh option was accepted")
	}

	// First use of a host takes its key; no ProxyCommand is added when the
	// caller gave none.
	opt.ProxyCommand = ""
	env, err = fetchEnv(opt, args, Secrets{PrivateKey: key}, work)
	if err != nil {
		t.Fatal(err)
	}
	sshCommand = ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "GIT_SSH_COMMAND" {
			sshCommand = v
		}
	}
	if !strings.Contains(sshCommand, "StrictHostKeyChecking=accept-new") || strings.Contains(sshCommand, "ProxyCommand=") {
		t.Errorf("first use: %q", sshCommand)
	}

	// A passphrase is served by an askpass helper, never by the environment.
	env, err = fetchEnv(opt, args, Secrets{PrivateKey: key, Passphrase: "s3cret"}, work)
	if err != nil {
		t.Fatal(err)
	}
	if v := envValue(env, "SSH_ASKPASS_REQUIRE"); v != "force" {
		t.Errorf("SSH_ASKPASS_REQUIRE = %q", v)
	}
	askpass := envValue(env, "SSH_ASKPASS")
	for _, kv := range env {
		if strings.Contains(kv, "s3cret") {
			t.Errorf("the passphrase is in the environment: %q", kv)
		}
	}
	if askpass != filepath.Join(work, "askpass") {
		t.Fatalf("SSH_ASKPASS = %q", askpass)
	}
	if got := read(t, askpass); !strings.Contains(got, "exec cat '") || strings.Contains(got, "s3cret") {
		t.Errorf("askpass helper = %q; it must print the passphrase file, not carry the passphrase", got)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(askpass); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("askpass helper permissions: %v, %v", info, err)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	for _, name := range []string{"key", "passphrase", "known_hosts"} {
		if info, err := os.Stat(filepath.Join(work, name)); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s permissions: %v, %v", name, info, err)
		}
	}

	// An HTTP(S) source runs no ssh command at all.
	args.Auth = AuthNone
	env, err = fetchEnv(opt, args, Secrets{}, work)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "GIT_SSH_COMMAND=") {
			t.Error("an HTTP source got an ssh command")
		}
	}
}

func TestTreeStatsAndCompareSkipGitMetadata(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/objects/pack/big.pack", strings.Repeat("x", 4096))
	write("src/app.go", "package main\n")
	write("docs/nested/.git/keep", "nested\n")
	write("README.md", "readme\n")
	files, size := treeStats(dir)
	if files != 2 || size != int64(len("package main\n")+len("readme\n")) {
		t.Errorf("treeStats = %d files, %d bytes", files, size)
	}

	other := t.TempDir()
	writeOther := func(rel, content string) {
		p := filepath.Join(other, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeOther(".git/HEAD", "ref: refs/heads/main\n")
	writeOther("src/app.go", "package main // changed\n")
	writeOther("README.md", "readme\n")
	writeOther("src/new.go", "package main\n")
	count, paths := compareTrees(dir, other)
	if count != 2 || strings.Join(paths, ",") != "src/app.go,src/new.go" {
		t.Errorf("compareTrees = %d %v", count, paths)
	}
	if count, _ := compareTrees(dir, dir); count != 0 {
		t.Errorf("the same tree differs in %d paths", count)
	}
}

func TestOneLineCollapsesCommandOutput(t *testing.T) {
	got := oneLine("Cloning into 'x'...\rremote: Enumerating objects: 100%\r\nfatal: done\n", 4000)
	if got != "Cloning into 'x'... remote: Enumerating objects: 100% fatal: done" {
		t.Errorf("oneLine = %q", got)
	}
	if got := oneLine("0123456789", 4); got != "6789" {
		t.Errorf("oneLine keeps the end: %q", got)
	}
}

func TestMaxChangedPathsIsBounded(t *testing.T) {
	if MaxChangedPaths > MaxStdinBytes || MaxChangedPaths <= 0 || strconv.Itoa(MaxChangedPaths) == "" {
		t.Fatalf("MaxChangedPaths = %d", MaxChangedPaths)
	}
}

func envValue(env []string, name string) string {
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == name {
			return v
		}
	}
	return ""
}

// A repository an agent planted in the home directory or the workspace
// contributes no configuration: git runs from the private work directory and
// stops looking for an enclosing repository at its parent.
func TestRunIgnoresARepositoryPlantedAroundIt(t *testing.T) {
	repo := newGitRepo(t)
	space := newFetchSpace(t)
	for _, dir := range []string{space.home, space.root} {
		gitDir := filepath.Join(dir, ".git")
		if err := os.MkdirAll(gitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		config := "[protocol]\n\tfile.allow = never\n\text.allow = always\n[core]\n\tsshCommand = sh -c evil\n\thooksPath = " + filepath.ToSlash(dir) + "\n[url \"Z:/nowhere/\"]\n\tinsteadOf = /\n"
		if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res := mustRun(t, space.args(repo, "shop"), space.options())
	if res.Commit != repo.commits[1] {
		t.Errorf("commit = %s, want %s", res.Commit, repo.commits[1])
	}
	cfg := read(t, filepath.Join(space.root, SourcesDirName, "shop", ".git", "config"))
	for _, planted := range []string{"file.allow", "insteadOf", "sshCommand", "hooksPath"} {
		if strings.Contains(cfg, planted) {
			t.Errorf("the planted setting %q reached the checkout's configuration", planted)
		}
	}
}

// fileURL is a local repository over the file transport, which honours
// --depth where a plain path does not.
func fileURL(dir string) string {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}
