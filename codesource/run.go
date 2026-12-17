package codesource

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Options are what Run needs from its environment. The worker sets them once;
// tests replace the destination root and point git at a local repository.
type Options struct {
	// DestRoot is the directory Dest must be directly under.
	DestRoot string
	// WorkBase is where the private work directory is created. It must be a
	// tmpfs that allows executing the askpass helper; the worker's home is.
	// Empty is $HOME.
	WorkBase string
	// Git resolves on PATH when empty.
	Git string
	// ProxyCommand is the ssh ProxyCommand, as ProxyCommandFor writes it. The
	// worker has no route of its own; empty means a direct connection.
	ProxyCommand string
	// ExtraGitConfig is appended to every git invocation as -c options.
	ExtraGitConfig []string
	// Env is the environment commands inherit; empty is the current one.
	Env []string
	// UploadRoot is the directory of the worker an uploaded archive is read
	// from. When set, Extract accepts an archive only directly under it and
	// named after the checkout it becomes.
	UploadRoot string
}

// ProxyCommandFor is the ssh ProxyCommand of a fetch: the helper itself, at
// exe (the path it runs from), in its connect mode. The worker has no route
// of its own, so every connection of a fetch is one the task egress proxy
// checks and records. The path is quoted for the shell ssh runs the command
// through, which is also why /proc/self/exe cannot stand in for it: that is
// the shell, not the helper.
func ProxyCommandFor(exe string) string {
	return "'" + strings.ReplaceAll(exe, "'", `'\''`) + "' connect %h %p"
}

// WorkerOptions is Run and Extract in a task worker. The caller sets
// ProxyCommand.
func WorkerOptions() Options {
	return Options{DestRoot: WorkspaceRoot + "/" + SourcesDirName, UploadRoot: UploadDir()}
}

// maxErrorTail bounds the command output a FetchError quotes.
const maxErrorTail = 4000

// Run performs one fetch and returns its result. A failed fetch returns a
// *FetchError and leaves Dest as it found it: the new checkout is built in a
// staging directory and only moved into place once it is complete.
//
// Every revision is a fresh clone. A checkout under Dest is agent-writable, so
// its git configuration, hooks and attributes are never trusted to fetch
// again: the command-line configuration here is the whole configuration.
func Run(ctx context.Context, args Args, sec Secrets, opt Options) (Result, error) {
	if err := args.validate(opt); err != nil {
		return Result{}, &FetchError{Message: err.Error(), Code: "args"}
	}
	gitPath, err := lookPath(opt.Git, "git")
	if err != nil {
		return Result{}, &FetchError{Message: "git is not installed", Code: "tool"}
	}
	workBase := opt.WorkBase
	if workBase == "" {
		workBase = os.Getenv("HOME")
	}
	if workBase == "" {
		return Result{}, &FetchError{Message: "no home directory for the private work directory", Code: "tool"}
	}
	work, err := os.MkdirTemp(workBase, ".artex-source-")
	if err != nil {
		return Result{}, &FetchError{Message: "cannot create a private work directory: " + err.Error(), Code: "tool"}
	}
	defer os.RemoveAll(work)
	env, err := fetchEnv(opt, args, sec, work)
	if err != nil {
		return Result{}, err
	}
	git := &gitRunner{path: gitPath, env: env, config: opt.ExtraGitConfig, dir: work}

	parent := filepath.Dir(args.Dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Result{}, &FetchError{Message: "cannot create the sources directory: " + err.Error(), Code: "tool"}
	}
	fresh, err := os.MkdirTemp(parent, ".fetch-")
	if err != nil {
		return Result{}, &FetchError{Message: "cannot create a staging directory: " + err.Error(), Code: "tool"}
	}
	defer os.RemoveAll(fresh)
	tree := filepath.Join(fresh, "tree")

	clone := []string{"clone", "--quiet"}
	if !args.FullHistory {
		clone = append(clone, "--depth", "1")
	}
	if args.Ref != "" {
		clone = append(clone, "--branch", args.Ref)
	}
	clone = append(clone, "--", args.URL, tree)
	if out, err := git.run(ctx, clone...); err != nil {
		return Result{}, gitFailure(ctx, "git clone failed", out, err)
	}
	res, err := describe(ctx, git, tree)
	if err != nil {
		return Result{}, err
	}
	res.FileCount, res.SizeBytes = treeStats(tree)
	// The host keys after the clone: the pinned lines, or what ssh accepted
	// on first use. Read before the previous revision is compared with, so an
	// unchanged checkout reports them as well.
	if kh, err := os.ReadFile(filepath.Join(work, "known_hosts")); err == nil {
		res.HostKey = string(kh)
	}

	return putInPlace(args, tree, res)
}

// putInPlace moves a finished tree into Dest. When a previous revision is in
// place and the tree is the same code, nothing moves; otherwise the previous
// checkout is kept as <name>.rev<N> beside the new one and the result says
// what changed.
func putInPlace(args Args, tree string, res Result) (Result, error) {
	parent := filepath.Dir(args.Dest)
	if args.PrevRev > 0 && isDir(args.Dest) {
		if res.Commit != "" && res.Commit == args.PrevCommit {
			res.Unchanged, res.ChangedFiles = true, 0
			return res, nil
		}
		res.ChangedFiles, res.ChangedPaths = compareTrees(args.Dest, tree)
		// An upload has no commit: an identical tree is the same code.
		if res.Commit == "" && res.ChangedFiles == 0 {
			res.Unchanged = true
			return res, nil
		}
		keep := filepath.Join(parent, PreviousDirName(filepath.Base(args.Dest), args.PrevRev))
		if err := os.RemoveAll(keep); err != nil {
			return Result{}, toolFailure("cannot replace the kept previous checkout", err)
		}
		if err := removeOlderRevisions(parent, filepath.Base(args.Dest)); err != nil {
			return Result{}, err
		}
		if err := os.Rename(args.Dest, keep); err != nil {
			return Result{}, toolFailure("cannot keep the previous checkout", err)
		}
		res.PrevPath = filepath.Base(keep)
	} else if err := os.RemoveAll(args.Dest); err != nil {
		return Result{}, toolFailure("cannot replace the previous checkout", err)
	}
	if err := os.Rename(tree, args.Dest); err != nil {
		return Result{}, toolFailure("cannot move the checkout into place", err)
	}
	return res, nil
}

// validate checks what the panel already checked: the worker runs the same
// arguments any process could hand it.
func (a Args) validate(opt Options) error {
	if a.Auth != AuthSSH && a.Auth != AuthNone {
		return errors.New("unknown auth mode")
	}
	if err := validateDest(a.Dest, opt); err != nil {
		return err
	}
	if a.URL == "" || len(a.URL) > MaxURLBytes || strings.HasPrefix(a.URL, "-") {
		return errors.New("the repository URL is required")
	}
	if strings.IndexFunc(a.URL, func(r rune) bool { return r <= ' ' || r == '\\' || r == '"' || r == '\'' }) >= 0 {
		return errors.New("the repository URL contains a character that is not allowed")
	}
	if _, err := NormalizeRef(a.Ref); err != nil {
		return err
	}
	if a.SSHPort < 1 || a.SSHPort > 65535 {
		return errors.New("the SSH port must be between 1 and 65535")
	}
	if _, err := NormalizeSSHUser(a.SSHUser); err != nil {
		return err
	}
	if a.PrevRev < 0 {
		return errors.New("the previous revision cannot be negative")
	}
	if a.PrevCommit != "" && !shaLikeRe.MatchString(a.PrevCommit) {
		return errors.New("the previous commit is not a commit id")
	}
	return nil
}

// fetchEnv is the environment of the git and ssh processes: the worker's own
// (proxies, the recording CA) plus what keeps both from reading anything an
// agent could have written, prompting, or offering more than this one key.
func fetchEnv(opt Options, args Args, sec Secrets, work string) ([]string, error) {
	key := filepath.Join(work, "key")
	knownHosts := filepath.Join(work, "known_hosts")
	if err := os.WriteFile(knownHosts, []byte(sec.KnownHosts), 0o600); err != nil {
		return nil, toolFailure("cannot stage the host keys", err)
	}
	env := opt.Env
	if len(env) == 0 {
		env = os.Environ()
	}
	set := map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_CONFIG_GLOBAL":   "/dev/null",
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_OPTIONAL_LOCKS":  "0",
		"GIT_ASKPASS":         "/bin/false",
		"SSH_ASKPASS":         "/bin/false",
		// git runs from the private work directory and stops looking for an
		// enclosing repository at its parent, so a .git an agent planted in
		// the workspace or the home directory contributes no configuration.
		"GIT_CEILING_DIRECTORIES": filepath.Dir(work),
	}
	deleteKeys := []string{"GIT_SSH", "GIT_SSH_COMMAND", "GIT_PROXY_COMMAND", "GIT_CONFIG", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "SSH_ASKPASS_REQUIRE", "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CEILING_DIRECTORIES", "GIT_NAMESPACE", "GIT_CONFIG_SYSTEM"}
	if args.Auth == AuthSSH {
		if sec.PrivateKey == "" {
			return nil, &FetchError{Message: "no private key was supplied", Code: "args"}
		}
		if err := os.WriteFile(key, []byte(sec.PrivateKey), 0o600); err != nil {
			return nil, toolFailure("cannot stage the private key", err)
		}
		tokens := []string{"ssh", "-F", "/dev/null", "-i", key, "-p", strconv.Itoa(args.SSHPort),
			"-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none", "-o", "AddKeysToAgent=no",
			"-o", "BatchMode=no", "-o", "NumberOfPasswordPrompts=1", "-o", "PreferredAuthentications=publickey",
			"-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no",
			"-o", "UserKnownHostsFile=" + knownHosts, "-o", "GlobalKnownHostsFile=/dev/null",
			"-o", "UpdateHostKeys=no", "-o", "VerifyHostKeyDNS=no", "-o", "CheckHostIP=no", "-o", "HashKnownHosts=no",
			"-o", "PermitLocalCommand=no", "-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no", "-o", "ForwardX11=no",
			"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "GSSAPIAuthentication=no",
			"-o", "ConnectTimeout=30", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=4", "-o", "LogLevel=ERROR"}
		if strings.TrimSpace(sec.KnownHosts) != "" {
			tokens = append(tokens, "-o", "StrictHostKeyChecking=yes")
		} else {
			// First use of this host: take its key and report it, so the panel pins it.
			tokens = append(tokens, "-o", "StrictHostKeyChecking=accept-new")
		}
		if opt.ProxyCommand != "" {
			tokens = append(tokens, "-o", "ProxyCommand="+opt.ProxyCommand)
		}
		sshCommand, err := gitSshCommand(tokens)
		if err != nil {
			return nil, err
		}
		set["GIT_SSH_COMMAND"] = sshCommand
		if sec.Passphrase != "" {
			pass := filepath.Join(work, "passphrase")
			askpass := filepath.Join(work, "askpass")
			if err := os.WriteFile(pass, []byte(sec.Passphrase), 0o600); err != nil {
				return nil, toolFailure("cannot stage the passphrase", err)
			}
			if err := os.WriteFile(askpass, []byte("#!/bin/sh\nexec cat '"+pass+"'\n"), 0o700); err != nil {
				return nil, toolFailure("cannot stage the askpass helper", err)
			}
			set["SSH_ASKPASS"], set["SSH_ASKPASS_REQUIRE"] = askpass, "force"
		}
	}
	out := make([]string, 0, len(env)+len(set))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if _, overridden := set[name]; overridden || containsFold(deleteKeys, name) {
			continue
		}
		out = append(out, kv)
	}
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, name+"="+set[name])
	}
	return out, nil
}

// gitSshCommand is GIT_SSH_COMMAND from ssh's words. git splits that variable
// into words itself before ssh sees them, on whitespace outside quotes, so a
// word with whitespace in it, the ProxyCommand above all, is quoted for that
// split. The quotes the ProxyCommand needs inside, for the shell ssh runs it
// through, are its own.
func gitSshCommand(tokens []string) (string, error) {
	words := make([]string, len(tokens))
	for i, token := range tokens {
		if strings.Contains(token, `"`) {
			return "", &FetchError{Message: "an ssh option carries a double quote, which GIT_SSH_COMMAND cannot hold", Code: "args"}
		}
		words[i] = token
		if strings.ContainsAny(token, " \t\n") {
			words[i] = `"` + token + `"`
		}
	}
	return strings.Join(words, " "), nil
}

// gitRunner runs git with the fetch's configuration and environment, from the
// private work directory.
type gitRunner struct {
	path   string
	env    []string
	config []string
	dir    string
}

// command builds one git invocation. The hardening here is the whole
// configuration: no global or system file is read (fetchEnv), the command
// runs from outside any repository an agent can write, and the repository it
// operates on is the fresh clone, so these options cannot be overridden.
func (g *gitRunner) command(ctx context.Context, args ...string) *exec.Cmd {
	full := append([]string{"-c", "protocol.ext.allow=never", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "core.fsmonitor=false"}, g.config...)
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, g.path, full...)
	cmd.Env = g.env
	cmd.Dir = g.dir
	return cmd
}

// run executes one git command and returns the end of its output. A non-zero
// exit is returned with that output.
func (g *gitRunner) run(ctx context.Context, args ...string) (string, error) {
	cmd := g.command(ctx, args...)
	out := &tailBuffer{max: 32 << 10}
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run() // before the output is read: the command writes it
	return out.String(), err
}

// output executes one git command and returns its trimmed stdout.
func (g *gitRunner) output(ctx context.Context, args ...string) (string, error) {
	cmd := g.command(ctx, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

// oneLine is the end of a command's output on one line, for an error message.
func oneLine(s string, max int) string {
	if len(s) > max {
		s = s[len(s)-max:]
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\r", " ")), " ")
}

func toolFailure(what string, err error) error {
	return &FetchError{Message: what + ": " + err.Error(), Code: "tool"}
}

func gitFailure(ctx context.Context, what, out string, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return &FetchError{Message: what + ": cancelled", Code: "cancelled"}
	}
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return &FetchError{Message: what + ": timed out", Code: "timeout"}
	}
	msg := what
	if tail := oneLine(out, maxErrorTail); tail != "" {
		msg += ": " + tail
	}
	return &FetchError{Message: msg, Code: Classify(out)}
}

// describe reads what identifies the checkout: its commit and, for display,
// the ref it was taken from and the commit's date.
func describe(ctx context.Context, git *gitRunner, tree string) (Result, error) {
	commit, err := git.output(ctx, "-C", tree, "rev-parse", "HEAD")
	if err != nil || !shaLikeRe.MatchString(commit) {
		return Result{}, &FetchError{Message: "the checkout has no commit", Code: "fetch"}
	}
	res := Result{Commit: commit, ChangedFiles: -1}
	if v, err := git.output(ctx, "-C", tree, "log", "-1", "--format=%cI"); err == nil {
		res.CommitDate = v
	}
	if v, err := git.output(ctx, "-C", tree, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		res.Ref = v
	}
	return res, nil
}

// treeStats counts the files of a checkout and their bytes, git metadata aside.
func treeStats(root string) (files, size int64) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
		case d.Type().IsRegular():
			if info, err := d.Info(); err == nil {
				files++
				size += info.Size()
			}
		}
		return nil
	})
	return files, size
}

// indexTree maps every file of a checkout to a digest of its content, or its
// target when it is a symbolic link.
func indexTree(root string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir():
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
		case d.Type() == fs.ModeSymlink:
			if target, err := os.Readlink(path); err == nil {
				out[slashPath(root, path)] = "link " + target
			}
		case d.Type().IsRegular():
			if sum, err := fileDigest(path); err == nil {
				out[slashPath(root, path)] = sum
			}
		}
		return nil
	})
	return out
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func slashPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.Base(path)
	}
	return filepath.ToSlash(rel)
}

// compareTrees lists the paths that differ between two checkouts: added,
// removed and changed files alike. It compares working trees, not history, so
// it works for any two revisions a server still serves.
func compareTrees(old, current string) (count int, paths []string) {
	a, b := indexTree(old), indexTree(current)
	changed := make([]string, 0, len(a)+len(b))
	for rel, sum := range a {
		if other, ok := b[rel]; !ok || other != sum {
			changed = append(changed, rel)
		}
	}
	for rel := range b {
		if _, ok := a[rel]; !ok {
			changed = append(changed, rel)
		}
	}
	sort.Strings(changed)
	if len(changed) > MaxChangedPaths {
		return len(changed), append([]string(nil), changed[:MaxChangedPaths]...)
	}
	return len(changed), changed
}

// removeOlderRevisions drops the checkouts kept before the one being kept now.
func removeOlderRevisions(parent, name string) error {
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(name) + `\.rev[0-9]+$`)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return toolFailure("cannot list the sources directory", err)
	}
	for _, e := range entries {
		if pattern.MatchString(e.Name()) {
			if err := os.RemoveAll(filepath.Join(parent, e.Name())); err != nil {
				return toolFailure("cannot remove an older revision", err)
			}
		}
	}
	return nil
}

// isDir reports a real directory: a symbolic link planted at the path is not
// one, and is removed rather than kept as a previous revision.
func isDir(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.IsDir()
}

func lookPath(explicit, name string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	return exec.LookPath(name)
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}
