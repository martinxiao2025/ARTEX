// Command artex-git-fetch is the worker-side helper that puts a task's code
// source under /workspace/sources/<name>. The panel runs it in the task's
// worker with the repository, the revision and the name of the checkout as
// arguments, and the deploy key, its passphrase and the pinned host keys on
// standard input: the secret is in no argv, in no environment and in no
// output. It writes one "ARTEX_SOURCE_RESULT <json>" line to stdout, and
// exits 0, or 1 after a line whose result names the failure.
//
//	artex-git-fetch run --dest DIR --url URL [--ref REF] [--auth ssh|none]
//	    [--ssh-user USER] [--ssh-port PORT] [--history shallow|full]
//	    [--prev-rev N] [--prev-commit COMMIT]
//
// For an SSH remote, git's ssh reaches the Git host through this binary:
// "artex-git-fetch connect <host> <port>" is its ProxyCommand. The worker has
// no route of its own, so the connection is one SOCKS5 CONNECT through the
// task egress proxy (ALL_PROXY), which checks and records it like every other
// connection of the task.
//
// An uploaded archive is the source of a task that has no Git host to fetch
// from: the panel puts it under /workspace/uploads/code-sources and runs
//
//	artex-git-fetch extract --archive FILE --dest DIR [--prev-rev N]
//	    [--prev-commit COMMIT]
//
// which unpacks it into DIR with the guarantees of a fetch. The archive stays
// until the panel has recorded the revision and removes it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"time"

	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/sandbox"
)

// connectTimeout bounds reaching the proxy and its answer to the CONNECT.
const connectTimeout = 30 * time.Second

func main() {
	cmd, args := "", os.Args[1:]
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var code int
	switch cmd {
	case "run":
		code = runCmd(context.Background(), args, os.Stdin, os.Stdout, os.Stderr)
	case "extract":
		code = extractCmd(context.Background(), args, os.Stdout, os.Stderr)
	case "connect":
		code = connectCmd(args, os.Getenv, os.Stdin, os.Stdout, os.Stderr)
	default:
		fmt.Fprintln(os.Stderr, "usage: artex-git-fetch run --dest DIR --url URL [flags] | artex-git-fetch extract --archive FILE --dest DIR [flags] | artex-git-fetch connect <host> <port>")
		code = 2
	}
	os.Exit(code)
}

// extractCmd is "extract": an uploaded archive unpacked into the checkout
// directory. The archive stays where it is: the panel removes it once it has
// recorded the revision, so a failed unpack leaves it for another try.
func extractCmd(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		archive    = fs.String("archive", "", "the uploaded archive")
		dest       = fs.String("dest", "", "checkout directory")
		prevRev    = fs.Int("prev-rev", 0, "revision of the checkout this one replaces")
		prevCommit = fs.String("prev-commit", "", "commit of that checkout")
	)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "artex-git-fetch: extract takes no positional arguments")
		return 2
	}
	opt := optionsForRun()
	res, err := codesource.Extract(ctx, *archive, codesource.Args{Dest: *dest, PrevRev: *prevRev, PrevCommit: *prevCommit}, opt)
	if err != nil {
		var fe *codesource.FetchError
		if !errors.As(err, &fe) {
			fe = &codesource.FetchError{Message: err.Error(), Code: codesource.Classify(err.Error())}
		}
		return fail(stdout, stderr, fe)
	}
	fmt.Fprintln(stdout, res.ResultLine())
	return 0
}

// runCmd is "run": the parameters from args, the secrets from stdin, one
// result line on stdout.
func runCmd(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		dest       = fs.String("dest", "", "checkout directory")
		remote     = fs.String("url", "", "repository URL")
		ref        = fs.String("ref", "", "branch or tag; the remote's default branch when empty")
		auth       = fs.String("auth", codesource.AuthNone, "ssh or none")
		sshUser    = fs.String("ssh-user", "git", "SSH account")
		sshPort    = fs.Int("ssh-port", 22, "SSH port")
		history    = fs.String("history", "shallow", "shallow or full")
		prevRev    = fs.Int("prev-rev", 0, "revision of the checkout this one replaces")
		prevCommit = fs.String("prev-commit", "", "commit of that checkout")
	)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "artex-git-fetch: run takes no positional arguments")
		return 2
	}
	sec, err := codesource.ReadSecrets(stdin)
	if err != nil {
		return fail(stdout, stderr, &codesource.FetchError{Message: "cannot read the input: " + err.Error(), Code: "args"})
	}
	opt := optionsForRun()
	res, err := codesource.Run(ctx, codesource.Args{
		Dest: *dest, URL: *remote, Ref: *ref, Auth: *auth,
		SSHUser: *sshUser, SSHPort: *sshPort, FullHistory: *history == "full",
		PrevRev: *prevRev, PrevCommit: *prevCommit,
	}, sec, opt)
	if err != nil {
		var fe *codesource.FetchError
		if !errors.As(err, &fe) {
			fe = &codesource.FetchError{Message: err.Error(), Code: codesource.Classify(err.Error())}
		}
		return fail(stdout, stderr, fe)
	}
	fmt.Fprintln(stdout, res.ResultLine())
	return 0
}

// optionsForRun is what a run uses: the worker's sources directory and a
// ProxyCommand through this binary. A test replaces it to put the checkout
// somewhere else than the worker's /workspace.
var optionsForRun = func() codesource.Options {
	opt := codesource.WorkerOptions()
	opt.ProxyCommand = proxyCommand()
	return opt
}

// proxyCommand is how git's ssh reaches the Git host: this binary, at the
// path it runs from, in connect mode.
func proxyCommand() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = codesource.FetchBin
	}
	return codesource.ProxyCommandFor(exe)
}

// fail reports a failed fetch: the result line the panel parses on stdout, and
// the same for the operator on stderr. Neither carries any of the input.
func fail(stdout, stderr io.Writer, fe *codesource.FetchError) int {
	fmt.Fprintln(stdout, codesource.Result{Error: fe.Message, Code: fe.Code}.ResultLine())
	fmt.Fprintf(stderr, "artex-git-fetch: %s: %s\n", fe.Code, fe.Message)
	return 1
}

// connectCmd is "connect <host> <port>", the ssh ProxyCommand: it relays
// between ssh's standard input and output and one connection to the host
// through the task egress proxy.
func connectCmd(args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "artex-git-fetch: connect takes <host> <port>")
		return 2
	}
	host, portStr := args[0], args[1]
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		fmt.Fprintf(stderr, "artex-git-fetch: connect: invalid port %q\n", portStr)
		return 2
	}
	proxyEnv := getenv("ALL_PROXY")
	if proxyEnv == "" {
		proxyEnv = getenv("all_proxy")
	}
	proxyAddr, err := sandbox.ADBSOCKS5ProxyAddr(proxyEnv)
	if err != nil {
		fmt.Fprintf(stderr, "artex-git-fetch: connect: %v\n", err)
		return 1
	}
	up, err := sandbox.DialSOCKS5(proxyAddr, host, uint16(port), connectTimeout)
	if err != nil {
		fmt.Fprintf(stderr, "artex-git-fetch: connect: %s\n", connectError(err, host, port))
		return 1
	}
	defer up.Close()
	relay(stdin, stdout, up)
	return 0
}

// connectError says why the proxy did not grant the connection, in the words
// codesource.Classify tells the reasons apart by. Over SOCKS5 the proxy
// reports a scope refusal, a private address and a protected network alike.
func connectError(err error, host string, port int) string {
	var refused *sandbox.Socks5Refused
	if !errors.As(err, &refused) {
		return err.Error()
	}
	kind := "domain"
	if _, err := netip.ParseAddr(host); err == nil {
		kind = "IP"
	}
	switch refused.Reply {
	case 0x02:
		return fmt.Sprintf("egress denied: %s %s is not in task scope, or resolves to a private or protected address", kind, host)
	case 0x04:
		return fmt.Sprintf("egress denied: TARGET_RESOLVE_FAILED, the egress proxy could not resolve %s", host)
	case 0x05:
		return fmt.Sprintf("egress proxy could not connect to %s:%d", host, port)
	}
	return err.Error()
}

// relay copies both ways and returns once both sides have ended. Each side
// closes the write side of where it was copying as its source ends, so ssh
// and the Git host each see the end of the other's input. ssh's pipes are
// closed outright: a pipe has no write side to shut on its own.
func relay(stdin io.Reader, stdout io.Writer, up net.Conn) {
	done := make(chan struct{}, 2)
	copySide := func(dst io.Writer, src io.Reader, end func() error) {
		_, _ = io.Copy(dst, src)
		if end != nil {
			_ = end()
		}
		done <- struct{}{}
	}
	go copySide(up, stdin, closeWrite(up))
	if c, ok := stdout.(io.Closer); ok {
		copySide(stdout, up, c.Close)
	} else {
		copySide(stdout, up, nil)
	}
	<-done
}

func closeWrite(c net.Conn) func() error {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite
	}
	return nil
}
