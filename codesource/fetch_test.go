package codesource

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSecretsFrameRoundTrip(t *testing.T) {
	cases := []Secrets{
		{},
		{PrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----\n", Passphrase: "", KnownHosts: "git.example.com ssh-ed25519 AAAAC3Nz\n"},
		{PrivateKey: "key\nwith\nnewlines\n", Passphrase: "p@ss \"quoted\" \\ word", KnownHosts: "[git.example.com]:2222 ssh-rsa AAAAB3\n"},
	}
	for _, want := range cases {
		frame := want.Frame()
		got, err := Unframe(frame)
		if err != nil {
			t.Fatalf("Unframe: %v", err)
		}
		if got != want {
			t.Errorf("round trip = %+v, want %+v", got, want)
		}
	}
	// A field containing a newline of its own cannot be confused with the
	// next length prefix: lengths come first and the bytes are taken whole.
	s := Secrets{PrivateKey: "12\n34", Passphrase: "x", KnownHosts: ""}
	if got, err := Unframe(s.Frame()); err != nil || got != s {
		t.Errorf("round trip with an embedded newline = %+v, %v", got, err)
	}
}

func TestUnframeRefusesMalformedPayloads(t *testing.T) {
	bad := [][]byte{
		nil,
		[]byte("abc\nkey"),
		[]byte("-1\n"),
		[]byte("99999999\nshort"),
		[]byte("3\nkey5\npass"), // truncated second field
		[]byte("0\n\n0\n\ntrailing"),
		[]byte("123456789\n"),
	}
	for _, payload := range bad {
		if _, err := Unframe(payload); err == nil {
			t.Errorf("Unframe(%q) was accepted", payload)
		}
	}
}

// TestReadSecretsDoesNotWaitForEOF: a transport may hand the input over
// without ever closing it, so the read ends with the last field.
func TestReadSecretsDoesNotWaitForEOF(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	go func() {
		_, _ = pw.Write(Secrets{PrivateKey: "key\n\n", Passphrase: "", KnownHosts: "git.example.com ssh-ed25519 AAAA\n"}.Frame())
		// The writer stays open: there is no EOF.
	}()
	type read struct {
		s   Secrets
		err error
	}
	done := make(chan read, 1)
	go func() {
		s, err := ReadSecrets(pr)
		done <- read{s, err}
	}()
	select {
	case got := <-done:
		if got.err != nil || got.s.PrivateKey != "key\n\n" || got.s.KnownHosts != "git.example.com ssh-ed25519 AAAA\n" {
			t.Errorf("ReadSecrets = %+v, %v", got.s, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadSecrets waited for the end of its input")
	}
	// A length beyond the bound is refused before anything is read for it.
	if _, err := ReadSecrets(strings.NewReader("99999999\n")); err == nil || err.Error() != "malformed input" {
		t.Errorf("an oversized field: err = %v", err)
	}
	if _, err := ReadSecrets(strings.NewReader("5\nkey")); err == nil || err.Error() != "truncated input" {
		t.Errorf("a truncated field: err = %v", err)
	}
}

func TestArgsArgv(t *testing.T) {
	base := Args{Dest: "/workspace/sources/shop", URL: "git@gitlab.corp.example:team/shop.git", Auth: AuthSSH, SSHUser: "git", SSHPort: 22}
	want := []string{FetchBin, "run", "--dest", "/workspace/sources/shop", "--url", "git@gitlab.corp.example:team/shop.git",
		"--auth", "ssh", "--ssh-user", "git", "--ssh-port", "22", "--history", "shallow", "--prev-rev", "0", "--prev-commit", ""}
	if got := base.Argv(); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("Argv = %q, want %q", got, want)
	}
	withRef := base
	withRef.Ref, withRef.FullHistory, withRef.PrevRev, withRef.PrevCommit = "release/1.2", true, 3, "0123456789abcdef0123456789abcdef01234567"
	got := strings.Join(withRef.Argv(), " ")
	for _, part := range []string{"--ref release/1.2", "--history full", "--prev-rev 3", "--prev-commit 0123456789abcdef0123456789abcdef01234567"} {
		if !strings.Contains(got, part) {
			t.Errorf("Argv %q is missing %q", got, part)
		}
	}
	if strings.Contains(strings.Join(base.Argv(), " "), "--ref") {
		t.Error("an empty ref is not passed")
	}
}

func TestCheckoutPaths(t *testing.T) {
	if got := CheckoutDir("shop"); got != "/workspace/sources/shop" {
		t.Errorf("CheckoutDir = %q", got)
	}
	if got := PreviousDirName("shop", 2); got != "shop.rev2" {
		t.Errorf("PreviousDirName = %q", got)
	}
}

func TestParseResult(t *testing.T) {
	res := Result{Commit: "0123456789abcdef0123456789abcdef01234567", Ref: "main", CommitDate: "2026-12-16T10:00:00+08:00",
		HostKey: "git.example.com ssh-ed25519 AAAA\n", FileCount: 12, SizeBytes: 3400, ChangedFiles: 2,
		ChangedPaths: []string{"a/b.txt", "c.txt"}, PrevPath: "shop.rev1"}
	got, err := ParseResult("noise\n"+res.ResultLine()+"\n", 0, "")
	if err != nil {
		t.Fatalf("ParseResult: %v", err)
	}
	if !reflect.DeepEqual(got, res) {
		t.Errorf("ParseResult = %+v, want %+v", got, res)
	}
	// The last result line wins, whatever came before it.
	first := Result{Commit: "ffffffffffffffffffffffffffffffffffffffff", ChangedFiles: -1}
	got, err = ParseResult(first.ResultLine()+"\n"+res.ResultLine(), 0, "")
	if err != nil || got.Commit != res.Commit {
		t.Errorf("last result line: %+v, %v", got, err)
	}
	// Defaults of a first revision.
	got, err = ParseResult((Result{Commit: first.Commit, ChangedFiles: -1}).ResultLine(), 0, "")
	if err != nil || got.ChangedFiles != -1 || got.Unchanged || got.PrevPath != "" {
		t.Errorf("first revision defaults: %+v, %v", got, err)
	}
	// An upload names no commit, only the archive it came from.
	got, err = ParseResult((Result{Upload: "shop.zip", FileCount: 2, SizeBytes: 20, ChangedFiles: -1}).ResultLine(), 0, "")
	if err != nil || got.Upload != "shop.zip" || got.Commit != "" || got.FileCount != 2 {
		t.Errorf("an upload result: %+v, %v", got, err)
	}
}

func TestParseResultFailures(t *testing.T) {
	if _, err := ParseResult("", 0, ""); !errors.Is(err, ErrNoResult) {
		t.Errorf("no output: err = %v, want ErrNoResult", err)
	}
	if _, err := ParseResult("ARTEX_SOURCE_RESULT not json", 0, ""); !errors.Is(err, ErrNoResult) {
		t.Errorf("a result line that is not JSON: err = %v, want ErrNoResult", err)
	}
	if _, err := ParseResult((Result{}).ResultLine(), 0, ""); !errors.Is(err, ErrNoResult) {
		t.Errorf("a result without a commit: err = %v, want ErrNoResult", err)
	}

	var ferr *FetchError
	_, err := ParseResult((Result{Error: "git clone failed: Permission denied"}).ResultLine(), 1, "")
	if !errors.As(err, &ferr) || ferr.Code != "auth" {
		t.Errorf("a reported failure: err = %v, want a FetchError with code auth", err)
	}
	_, err = ParseResult((Result{Error: "x", Code: "host_key"}).ResultLine(), 1, "")
	if !errors.As(err, &ferr) || ferr.Code != "host_key" {
		t.Errorf("the helper's own code is kept: err = %v", err)
	}
	_, err = ParseResult((Result{Commit: "0123456789abcdef0123456789abcdef01234567"}).ResultLine(), 2, "egress denied: domain \"git.example.com\" is not in task scope")
	if !errors.As(err, &ferr) || ferr.Code != "egress" {
		t.Errorf("a non-zero exit with no error field: err = %v, want a FetchError with code egress", err)
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.\ngit@gitlab.com: Permission denied (publickey).": "auth",
		"ERROR: The repository 'https://github.com/org/nope' was not found.":                                                   "not_found",
		"fatal: remote branch: nope\nfatal: Remote branch nope not found in upstream origin":                                   "ref",
		"fetch: egress denied: domain \"github.com\" is not in task scope (approve target in Task Scope)":                      "egress",
		"fetch: egress denied: IP 10.1.2.3 is not in task scope CIDRs":                                                         "egress",
		"fetch: egress denied: \"gitlab.corp.example\" resolved only to disallowed/private/non-public address 10.1.2.3":        "egress_private",
		"fetch: egress denied: protected management network; task scope cannot allow this destination":                         "egress_management",
		"fetch: TARGET_RESOLVE_FAILED: \"git.example.com\" is in task scope but dns lookup failed (no such host)":              "egress_dns",
		"ssh: connect to host git port 22: Connection timed out":                                                               "unreachable",
		"fatal: unable to access 'https://git.example.com/a/b.git/': Failed to connect to git.example.com port 443 after 30 s": "unreachable",
		"artex-git-fetch: this worker image predates code sources: rebuild it":                                                 "worker_image",
		"artex-git-fetch: artex-git-connect: proxy refused SOCKS5 no-auth method":                                              "proxy",
		"cannot create a private work directory: mkdir: no space left on device":                                               "fetch",
		"": "fetch",
	}
	for output, want := range cases {
		if got := Classify(output); got != want {
			t.Errorf("Classify(%q) = %q, want %q", output, got, want)
		}
	}
}

func TestClassifyHostKeyChangeWinsOverAuth(t *testing.T) {
	out := "@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\nHost key verification failed.\nfatal: Could not read from remote repository.\ngit@git.example.com: Permission denied (publickey)."
	if got := Classify(out); got != "host_key" {
		t.Errorf("Classify = %q, want host_key", got)
	}
}
