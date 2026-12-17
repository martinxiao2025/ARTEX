package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/codesource"
)

// useTestOptions points a run at a sources directory of this test's own: the
// worker's is /workspace/sources, which only exists in a task worker.
func useTestOptions(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	sources := filepath.Join(root, "sources")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	prev := optionsForRun
	optionsForRun = func() codesource.Options {
		return codesource.Options{DestRoot: sources, WorkBase: home}
	}
	t.Cleanup(func() { optionsForRun = prev })
	return sources
}

// localRepo builds a one-commit repository and returns it as a file:// URL.
func localRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	base := t.TempDir()
	dir, home := filepath.Join(base, "remote"), filepath.Join(base, "home")
	for _, d := range []string{dir, home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_SYSTEM=" + os.DevNull,
			"PATH=" + os.Getenv("PATH"), "HOME=" + home}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "first")
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

// TestRunWritesAResultLineAndNothingOfItsInput: one result line the panel
// parses, a code that says how it went, and none of the secret anywhere.
func TestRunWritesAResultLineAndNothingOfItsInput(t *testing.T) {
	sources := useTestOptions(t)
	secret := codesource.Secrets{PrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n", Passphrase: "s3cret-pass", KnownHosts: "git.example.com ssh-ed25519 AAAA\n"}
	run := func(args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := runCmd(context.Background(), args, bytes.NewReader(secret.Frame()), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	dest := filepath.Join(sources, "repo")
	code, out, errs := run("--dest", dest, "--url", localRepo(t), "--auth", codesource.AuthNone)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	res, err := codesource.ParseResult(out, code, errs)
	if err != nil || res.Commit == "" || res.FileCount != 1 {
		t.Fatalf("result = %+v, %v\nstdout %q\nstderr %q", res, err, out, errs)
	}
	for _, text := range []string{out, errs} {
		if strings.Contains(text, "secret") || strings.Contains(text, "s3cret") {
			t.Errorf("the output carries the input: %q", text)
		}
	}

	// A repository that cannot be fetched: exit 1, and the line names why.
	code, out, errs = run("--dest", dest, "--url", "file:///nowhere/at/all/repo.git")
	if code != 1 {
		t.Fatalf("a failed fetch exited %d", code)
	}
	_, err = codesource.ParseResult(out, code, errs)
	var fe *codesource.FetchError
	if !errors.As(err, &fe) || fe.Message == "" || fe.Code == "" {
		t.Errorf("a failed fetch reports %v (stdout %q)", err, out)
	}
	// The failed fetch left the earlier checkout in place and nothing else:
	// no staging directory beside it.
	entries, err := os.ReadDir(sources)
	if err != nil || len(entries) != 1 || entries[0].Name() != "repo" {
		t.Errorf("after a failed fetch %s holds %v (%v), want only the earlier checkout", sources, names(entries), err)
	}

	// An input that is not one, and arguments out of contract, fail the same way.
	var stdout, stderr bytes.Buffer
	if code := runCmd(context.Background(), []string{"--dest", dest, "--url", "git@github.com:a/b.git"}, strings.NewReader("garbage"), &stdout, &stderr); code != 1 {
		t.Errorf("a garbled input exited %d", code)
	} else if _, err := codesource.ParseResult(stdout.String(), code, stderr.String()); !errors.As(err, &fe) || fe.Code != "args" {
		t.Errorf("a garbled input reports %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCmd(context.Background(), []string{"--url", "x"}, strings.NewReader(""), &stdout, &stderr); code != 1 {
		t.Errorf("a run without --dest exited %d, want 1 (a refused contract)", code)
	} else if _, err := codesource.ParseResult(stdout.String(), code, stderr.String()); !errors.As(err, &fe) || fe.Code != "args" {
		t.Errorf("a run without --dest reports %v", err)
	}
	stdout.Reset()
	if code := runCmd(context.Background(), []string{"--dest", dest, "--url", "x", "extra"}, strings.NewReader(""), &stdout, io.Discard); code != 2 || stdout.Len() != 0 {
		t.Errorf("a positional argument: exit %d, stdout %q", code, stdout.String())
	}
	if code := runCmd(context.Background(), []string{"--dest", dest, "--url"}, strings.NewReader(""), io.Discard, io.Discard); code != 2 {
		t.Errorf("a malformed flag line exited %d", code)
	}
}

func names(entries []os.DirEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// socksTarget is what a fake proxy was asked to connect to.
type socksTarget struct {
	host string
	port uint16
	atyp byte
}

// fakeSocks5 answers one SOCKS5 CONNECT with reply, then echoes what it reads
// until the client closes its write side, answers "bye" and closes. It
// reports the destination it was asked for.
func fakeSocks5(t *testing.T, reply byte) (addr string, target chan socksTarget) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	target = make(chan socksTarget, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		br := bufio.NewReader(c)
		hello := make([]byte, 3)
		if _, err := io.ReadFull(br, hello); err != nil || hello[0] != 5 {
			return
		}
		if _, err := c.Write([]byte{5, 0}); err != nil {
			return
		}
		hdr := make([]byte, 4)
		if _, err := io.ReadFull(br, hdr); err != nil {
			return
		}
		tgt := socksTarget{atyp: hdr[3]}
		switch hdr[3] {
		case 1:
			b := make([]byte, 4)
			if _, err := io.ReadFull(br, b); err != nil {
				return
			}
			tgt.host = net.IP(b).String()
		case 4:
			b := make([]byte, 16)
			if _, err := io.ReadFull(br, b); err != nil {
				return
			}
			tgt.host = net.IP(b).String()
		case 3:
			l, err := br.ReadByte()
			if err != nil {
				return
			}
			b := make([]byte, int(l))
			if _, err := io.ReadFull(br, b); err != nil {
				return
			}
			tgt.host = string(b)
		default:
			return
		}
		pb := make([]byte, 2)
		if _, err := io.ReadFull(br, pb); err != nil {
			return
		}
		tgt.port = binary.BigEndian.Uint16(pb)
		target <- tgt
		if _, err := c.Write([]byte{5, reply, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil || reply != 0 {
			return
		}
		buf := make([]byte, 4096)
		for {
			n, err := br.Read(buf)
			if _, werr := c.Write(buf[:n]); werr != nil {
				return
			}
			if err != nil {
				_, _ = c.Write([]byte("bye"))
				return
			}
		}
	}()
	return ln.Addr().String(), target
}

// TestConnectRelaysThroughTheEgressProxy: connect is ssh's ProxyCommand. The
// Git host's name goes to the proxy, which resolves it (the worker cannot),
// and both directions are relayed, each ending where its source ends.
func TestConnectRelaysThroughTheEgressProxy(t *testing.T) {
	for _, tc := range []struct {
		name, host, wantHost string
		atyp                 byte
	}{
		{"name", "gitlab.corp.example", "gitlab.corp.example", 3},
		{"address", "10.1.2.3", "10.1.2.3", 1},
		{"v6 address", "::1", "::1", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proxy, target := fakeSocks5(t, 0)
			getenv := func(string) string { return "socks5h://" + proxy }
			inR, inW := io.Pipe()
			outR, outW := io.Pipe()
			var out bytes.Buffer
			outDone := make(chan struct{})
			done := make(chan int, 1)
			go func() {
				done <- connectCmd([]string{tc.host, "22"}, getenv, inR, outW, io.Discard)
			}()
			go func() {
				_, _ = io.Copy(&out, outR)
				close(outDone)
			}()
			go func() {
				_, _ = io.WriteString(inW, "hello ssh\n")
				_ = inW.Close() // ssh closed its side
			}()
			select {
			case code := <-done:
				if code != 0 {
					t.Fatalf("connect exited %d", code)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("connect did not return")
			}
			<-outDone
			got := <-target
			if got.host != tc.wantHost || got.port != 22 || got.atyp != tc.atyp {
				t.Errorf("the proxy was asked for %+v, want %s:22 as type %d", got, tc.wantHost, tc.atyp)
			}
			if out.String() != "hello ssh\nbye" {
				t.Errorf("relayed %q, want the echo and the server's farewell", out.String())
			}
		})
	}
}

// TestConnectReportsWhyTheProxyRefused: the reason reaches git's stderr in
// the form codesource.Classify names the reasons by.
func TestConnectReportsWhyTheProxyRefused(t *testing.T) {
	for _, tc := range []struct {
		name, host, want, code string
		reply                  byte
	}{
		{"out of scope", "git.example.com", "egress denied: domain git.example.com is not in task scope, or resolves to a private or protected address", "egress", 0x02},
		{"out of scope address", "10.1.2.3", "egress denied: IP 10.1.2.3 is not in task scope, or resolves to a private or protected address", "egress", 0x02},
		{"unresolvable", "git.example.com", "egress denied: TARGET_RESOLVE_FAILED, the egress proxy could not resolve git.example.com", "egress_dns", 0x04},
		{"upstream", "git.example.com", "egress proxy could not connect to git.example.com:22", "unreachable", 0x05},
		{"other reply", "git.example.com", "SOCKS5 CONNECT refused (reply 7)", "proxy", 0x07},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proxy, _ := fakeSocks5(t, tc.reply)
			var stderr bytes.Buffer
			if code := connectCmd([]string{tc.host, "22"}, func(string) string { return "socks5h://" + proxy }, strings.NewReader(""), io.Discard, &stderr); code != 1 {
				t.Fatalf("connect exited %d, want 1", code)
			}
			if msg := stderr.String(); !strings.Contains(msg, tc.want) {
				t.Errorf("connect said %q, want it to contain %q", msg, tc.want)
			} else if got := codesource.Classify(msg); got != tc.code {
				t.Errorf("Classify(%q) = %q, want %q", msg, got, tc.code)
			}
		})
	}

	// No proxy to go through, or one that is not SOCKS5: a proxy problem,
	// not an egress refusal.
	for _, env := range []map[string]string{{}, {"ALL_PROXY": "http://proxy:3128"}, {"all_proxy": "http://proxy:3128"}} {
		var stderr bytes.Buffer
		if code := connectCmd([]string{"git.example.com", "22"}, func(k string) string { return env[k] }, strings.NewReader(""), io.Discard, &stderr); code != 1 || !strings.Contains(strings.ToLower(stderr.String()), "socks5") {
			t.Errorf("with %v: exit %d, stderr %q", env, code, stderr.String())
		}
	}
	var stderr bytes.Buffer
	if code := connectCmd([]string{"git.example.com"}, func(string) string { return "" }, strings.NewReader(""), io.Discard, &stderr); code != 2 {
		t.Errorf("connect without a port exited %d, want 2", code)
	}
	stderr.Reset()
	if code := connectCmd([]string{"git.example.com", "70000"}, func(string) string { return "" }, strings.NewReader(""), io.Discard, &stderr); code != 2 {
		t.Errorf("connect with an invalid port exited %d, want 2", code)
	}
}
