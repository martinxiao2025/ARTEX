package sandbox

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// execStdinSecret stands in for a deploy key: text, newlines and bytes that
// would not survive a trip through argv or the environment.
var execStdinSecret = []byte("-----BEGIN OPENSSH PRIVATE KEY-----\n\x00\xffkey\r\n-----END OPENSSH PRIVATE KEY-----\n")

func TestValidateExecRequestBoundsStdin(t *testing.T) {
	req := ExecRequest{Argv: []string{"cat"}, Stdin: make([]byte, MaxStdinBytes)}
	if err := ValidateExecRequest(&req); err != nil {
		t.Fatalf("stdin at the limit: %v", err)
	}
	req.Stdin = make([]byte, MaxStdinBytes+1)
	if err := ValidateExecRequest(&req); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("stdin over the limit: err = %v, want ErrBadRequest", err)
	}
}

// TestRunnerExecCarriesStdinToTheBackend: the runner's HTTP API takes stdin
// in the request body and hands it to the backend whole; an oversized one is
// refused at the door, before any backend sees it.
func TestRunnerExecCarriesStdinToTheBackend(t *testing.T) {
	fb := newFakeBackend()
	rs, err := NewRunnerServer("runner-tok", "test-v1", fb)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()
	cl := NewClient(srv.URL, "runner-tok")
	ctx := context.Background()

	res, err := cl.Exec(ctx, "42", ExecRequest{Argv: []string{"cat"}, Stdin: execStdinSecret})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("exec with stdin = %+v, %v", res, err)
	}
	fb.mu.Lock()
	got := fb.lastExecReq.Stdin
	fb.mu.Unlock()
	if !bytes.Equal(got, execStdinSecret) {
		t.Errorf("the backend got %q, want the request's stdin", got)
	}

	fb.mu.Lock()
	fb.lastExecReq = ExecRequest{}
	fb.mu.Unlock()
	if _, err := cl.Exec(ctx, "42", ExecRequest{Argv: []string{"cat"}, Stdin: bytes.Repeat([]byte("s"), MaxStdinBytes+1)}); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("oversized stdin: err = %v, want ErrBadRequest", err)
	}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.lastExecReq.Argv) != 0 {
		t.Error("an oversized stdin reached the backend")
	}
}

// TestDockerExecWritesStdinOnTheHijackedConnection: an exec with stdin
// attaches the input, writes it once on the connection the daemon takes over,
// and reads the output from the same socket. Without stdin nothing changes.
func TestDockerExecWritesStdinOnTheHijackedConnection(t *testing.T) {
	f := &fakeDocker{execStdin: execStdinSecret}
	b := newFakeDockerBackend(t, f)
	tc := seedTask(b, "t1", "worker-1", "proxy-1", "artex-task-t1")
	tc.scopeHash = scopeFingerprint(nil, nil, nil)

	res, err := b.Exec(context.Background(), "t1", ExecRequest{Argv: []string{"cat"}, TimeoutMS: 1000, Stdin: execStdinSecret})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if res.ExitCode != 0 || res.Stdout != string(execStdinSecret) || res.Stderr != "" {
		t.Errorf("result = %+v, want the input echoed on stdout", res)
	}
	f.mu.Lock()
	got, attached, closed := f.execStdinGot, f.execCreate["AttachStdin"], f.execStdinClosed
	f.mu.Unlock()
	if !bytes.Equal(got, execStdinSecret) || attached != true || !closed {
		t.Errorf("the daemon got %q with AttachStdin=%v and its input closed=%v", got, attached, closed)
	}
	if tc.workerID != "worker-1" {
		t.Error("a successful exec removed the worker")
	}

	// A start that fails once the input was handed over removes the worker,
	// and the failure reports nothing of the input.
	failing := &fakeDocker{execStdin: execStdinSecret, execStartCode: http.StatusBadGateway}
	b = newFakeDockerBackend(t, failing)
	tc = seedTask(b, "t1", "worker-1", "proxy-1", "artex-task-t1")
	tc.scopeHash = scopeFingerprint(nil, nil, nil)
	if res, err := b.Exec(context.Background(), "t1", ExecRequest{Argv: []string{"cat"}, TimeoutMS: 1000, Stdin: execStdinSecret}); err == nil {
		t.Fatalf("a failed start returned %+v", res)
	} else if strings.Contains(err.Error(), string(execStdinSecret)) {
		t.Errorf("the error quotes the input: %v", err)
	}
	if tc.workerID != "" {
		t.Error("the worker survived a failed exec")
	}

	// No stdin: the pooled request path, and no input attached.
	plain := &fakeDocker{execStream: []byte{1, 0, 0, 0, 0, 0, 0, 2, 'o', 'k'}}
	b = newFakeDockerBackend(t, plain)
	tc = seedTask(b, "t1", "worker-1", "proxy-1", "artex-task-t1")
	tc.scopeHash = scopeFingerprint(nil, nil, nil)
	if res, err := b.Exec(context.Background(), "t1", ExecRequest{Argv: []string{"echo", "ok"}, TimeoutMS: 1000}); err != nil || res.Stdout != "ok" {
		t.Fatalf("exec without stdin = %+v, %v", res, err)
	}
	plain.mu.Lock()
	attached = plain.execCreate["AttachStdin"]
	plain.mu.Unlock()
	if attached != false {
		t.Errorf("AttachStdin = %v for an exec without stdin", attached)
	}
}

// TestKubeExecCarriesStdin: on Kubernetes the input travels as frames on the
// exec WebSocket's stdin channel, not in the URL an exec's argv and env live in.
func TestKubeExecCarriesStdin(t *testing.T) {
	f, srv := newFakeKubeAPI(t)
	b := newTestKubeBackend(t, f, srv)
	ctx := context.Background()
	f.execFn = func(_ string, argv []string) (string, string, int) {
		if strings.Contains(strings.Join(argv, "\x00"), "OPENSSH") {
			t.Error("the stdin ended up in argv")
		}
		return "hi\n", "", 0
	}

	req := execReq("cat")
	req.Stdin = execStdinSecret
	res, err := b.Exec(ctx, "Task_1", req)
	if err != nil || res.ExitCode != 0 || res.Stdout != "hi\n" {
		t.Fatalf("Exec = %+v, %v", res, err)
	}
	if got := f.lastExecStdin(); !bytes.Equal(got, execStdinSecret) {
		t.Errorf("the pod got %q, want the request's stdin", got)
	}
	// A large input is split over frames and arrives whole.
	big := bytes.Repeat(execStdinSecret, (64<<10)/len(execStdinSecret))
	req.Stdin = big
	if res, err := b.Exec(ctx, "Task_1", req); err != nil || res.ExitCode != 0 {
		t.Fatalf("Exec with a large stdin = %+v, %v", res, err)
	}
	if got := f.lastExecStdin(); !bytes.Equal(got, big) {
		t.Errorf("a %d byte stdin arrived as %d bytes", len(big), len(got))
	}
	// Without stdin the exec asks for none.
	if res, err := b.Exec(ctx, "Task_1", execReq("true")); err != nil || res.ExitCode != 0 {
		t.Fatalf("Exec without stdin = %+v, %v", res, err)
	}
	if got := f.lastExecStdin(); got != nil {
		t.Errorf("an exec without stdin sent %q", got)
	}
}
