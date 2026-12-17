package codesource

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Auth of a fetch.
const (
	AuthSSH  = "ssh"
	AuthNone = "none"
)

// SourcesDirName is the directory of a task workspace that holds its checkouts.
const SourcesDirName = "sources"

// WorkspaceRoot is the worker's mount point of the task directory.
const WorkspaceRoot = "/workspace"

// FetchBin is the worker-side helper that performs a fetch (cmd/artex-git-fetch).
const FetchBin = "/usr/local/bin/artex-git-fetch"

// UploadDirName is the directory of a task workspace where the panel puts an
// uploaded archive: the helper unpacks it into the sources directory.
const UploadDirName = "uploads/code-sources"

// UploadDir is UploadDirName inside the worker.
func UploadDir() string { return WorkspaceRoot + "/" + UploadDirName }

// UploadArchivePath is where an uploaded archive waits inside the worker:
// named after the checkout it becomes, with the type the operator's file
// name says (a .zip, a .tar, a .tar.gz or a .tgz); "" for any other name.
func UploadArchivePath(name, originalName string) string {
	ext := ArchiveExt(originalName)
	if ext == "" {
		return ""
	}
	return UploadDir() + "/" + name + ext
}

// Limits of one fetch.
const (
	DefaultFetchTimeout = 10 * time.Minute
	MaxFetchTimeout     = time.Hour
	// MaxStdinBytes bounds the framed stdin payload (key, passphrase, known_hosts).
	MaxStdinBytes = 64 << 10
	// MaxChangedPaths is how many changed paths a result lists.
	MaxChangedPaths = 200
)

// Secrets are what one fetch reads from its stdin. They never appear in the
// command line, the environment or the task workspace.
type Secrets struct {
	PrivateKey string
	Passphrase string
	// KnownHosts holds the pinned SSH host key lines; empty on first use.
	KnownHosts string
}

// Frame is the stdin payload: each field as "<decimal length>\n<bytes>", in
// the order the helper reads them.
func (s Secrets) Frame() []byte {
	var b bytes.Buffer
	for _, field := range []string{s.PrivateKey, s.Passphrase, s.KnownHosts} {
		b.WriteString(strconv.Itoa(len(field)))
		b.WriteByte('\n')
		b.WriteString(field)
	}
	return b.Bytes()
}

// Unframe reads back what Frame wrote.
func Unframe(payload []byte) (Secrets, error) {
	r := bytes.NewReader(payload)
	s, err := ReadSecrets(r)
	if err != nil {
		return Secrets{}, err
	}
	if rest := payload[len(payload)-r.Len():]; len(bytes.TrimSpace(rest)) != 0 {
		return Secrets{}, errors.New("trailing input")
	}
	return s, nil
}

// ReadSecrets reads what Frame wrote from a stream, one field at a time. It
// stops after the last field without waiting for the end of the input: a
// transport that hands the input over but never closes it must not leave a
// fetch hanging. The fields are bounded by MaxStdinBytes in total, so a
// garbled stream cannot make it allocate without limit.
func ReadSecrets(r io.Reader) (Secrets, error) {
	var s Secrets
	total := 0
	for _, field := range []*string{&s.PrivateKey, &s.Passphrase, &s.KnownHosts} {
		n, err := readFrameLength(r)
		if err != nil {
			return Secrets{}, err
		}
		total += n
		if total > MaxStdinBytes {
			return Secrets{}, errors.New("malformed input")
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(r, buf); err != nil {
			return Secrets{}, errors.New("truncated input")
		}
		*field = string(buf)
	}
	return s, nil
}

// readFrameLength reads "<decimal length>\n": at most eight digits, so the
// length of a field is bounded before anything is allocated for it.
func readFrameLength(r io.Reader) (int, error) {
	var digits []byte
	for {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, errors.New("malformed input")
		}
		if b[0] == '\n' {
			break
		}
		digits = append(digits, b[0])
		if len(digits) > 8 {
			return 0, errors.New("malformed input")
		}
	}
	n, err := strconv.Atoi(string(digits))
	if err != nil || n < 0 {
		return 0, errors.New("malformed input")
	}
	return n, nil
}

// Args are the non-secret parameters of a fetch.
type Args struct {
	// Dest is the absolute path of the checkout, under /workspace/sources.
	Dest string
	// URL is the normalized remote.
	URL string
	// Ref is "" for the remote's default branch.
	Ref  string
	Auth string // AuthSSH or AuthNone
	// SSHUser and SSHPort complete an SSH remote.
	SSHUser     string
	SSHPort     int
	FullHistory bool
	// PrevRev is the revision number of the checkout Dest replaces (0: none)
	// and PrevCommit its commit. The previous checkout is kept next to the
	// new one and the result reports what changed.
	PrevRev    int
	PrevCommit string
}

// History of a clone.
const (
	historyShallow = "shallow"
	historyFull    = "full"
)

// Argv is the command the panel runs in the worker.
func (a Args) Argv() []string {
	history := historyShallow
	if a.FullHistory {
		history = historyFull
	}
	argv := []string{FetchBin, "run",
		"--dest", a.Dest,
		"--url", a.URL,
		"--auth", a.Auth,
		"--ssh-user", a.SSHUser,
		"--ssh-port", strconv.Itoa(a.SSHPort),
		"--history", history,
		"--prev-rev", strconv.Itoa(a.PrevRev),
		"--prev-commit", a.PrevCommit,
	}
	if a.Ref != "" {
		argv = append(argv, "--ref", a.Ref)
	}
	return argv
}

// CheckoutDir is where a source's current revision lives in the worker.
func CheckoutDir(name string) string {
	return WorkspaceRoot + "/" + SourcesDirName + "/" + name
}

// PreviousDirName is the directory the checkout of revision rev is kept in
// once a later revision replaces it.
func PreviousDirName(name string, rev int) string {
	return fmt.Sprintf("%s.rev%d", name, rev)
}

// Result is what the helper reports: one line on stdout,
// "ARTEX_SOURCE_RESULT " and this as JSON.
type Result struct {
	Commit     string `json:"commit"`
	Ref        string `json:"ref"`
	CommitDate string `json:"commit_date"`
	// HostKey is the known_hosts content after the fetch: the pinned lines,
	// or what ssh accepted on first use.
	HostKey   string `json:"host_key"`
	FileCount int64  `json:"file_count"`
	SizeBytes int64  `json:"size_bytes"`
	// ChangedFiles is -1 when there was no previous checkout to compare with.
	ChangedFiles int      `json:"changed_files"`
	ChangedPaths []string `json:"changed_paths,omitempty"`
	// PrevPath is the directory name the previous checkout was kept in, ""
	// when there is none.
	PrevPath string `json:"prev_path,omitempty"`
	// Unchanged is true when the previous checkout already is this commit.
	Unchanged bool `json:"unchanged,omitempty"`
	// Upload is the file name of the uploaded archive an extract unpacked,
	// which has no commit. A Git fetch reports none.
	Upload string `json:"upload,omitempty"`
	// Error and Code are set when the fetch failed; Code is Classify's verdict.
	Error string `json:"error,omitempty"`
	Code  string `json:"code,omitempty"`
}

const resultMarker = "ARTEX_SOURCE_RESULT "

// ErrNoResult is a fetch that produced no result line: the helper did not run.
var ErrNoResult = errors.New("the fetch produced no result")

// FetchError is a failed fetch as the helper reported it. Message carries the
// helper's own explanation and, for a failed git command, the end of its
// output. Code names the cause, for a hint the UI can translate.
type FetchError struct {
	Message string
	Code    string
}

func (e *FetchError) Error() string { return e.Message }

// ResultLine is how a Result is written to stdout.
func (r Result) ResultLine() string {
	raw, _ := json.Marshal(r)
	return resultMarker + string(raw)
}

// ParseResult reads the result line of a finished fetch. Stdout is the
// helper's, exit code its own; stderr is passed only to classify a failure.
func ParseResult(stdout string, exitCode int, stderr string) (Result, error) {
	var res Result
	found := false
	for _, line := range strings.Split(stdout, "\n") {
		if payload, ok := strings.CutPrefix(strings.TrimSpace(line), resultMarker); ok {
			if json.Unmarshal([]byte(payload), &res) == nil {
				found = true
			}
		}
	}
	if !found {
		return Result{}, ErrNoResult
	}
	if res.Error != "" {
		return Result{}, &FetchError{Message: res.Error, Code: resultOrClassify(res, stderr)}
	}
	if exitCode != 0 {
		return Result{}, &FetchError{Message: "the fetch exited with status " + strconv.Itoa(exitCode), Code: Classify(stderr)}
	}
	// A result identifies its checkout: by a commit, or by the archive it
	// came from. One that names neither is not a result.
	if res.Commit == "" && res.Upload == "" {
		return Result{}, ErrNoResult
	}
	return res, nil
}

func resultOrClassify(res Result, stderr string) string {
	if res.Code != "" && res.Code != "fetch" {
		return res.Code
	}
	return Classify(res.Error + "\n" + stderr)
}

// Failure codes and the output patterns that identify them. The first match
// wins, so a specific one comes before a general one.
var failureCodes = []struct {
	code    string
	pattern *regexp.Regexp
}{
	{"host_key", regexp.MustCompile(`(?i)REMOTE HOST IDENTIFICATION HAS CHANGED|host key verification failed|host key for .* has changed`)},
	{"proxy", regexp.MustCompile(`(?i)proxy refused SOCKS5|SOCKS5 CONNECT refused|Connection refused by the proxy`)},
	{"worker_image", regexp.MustCompile(`(?i)predates code sources|executable file not found in \$PATH|artex-git-fetch: .*(not found|No such file|Permission denied)`)},
	{"auth", regexp.MustCompile(`(?i)Permission denied|Authentication failed|could not read Username|terminal prompts disabled|incorrect passphrase`)},
	{"not_found", regexp.MustCompile(`(?i)repository .* does not exist|(repository|project|repo)[^\n]{0,120}(not found|could not be found|does not exist)|page not found`)},
	{"ref", regexp.MustCompile(`(?i)Remote branch .* not found|couldn't find remote ref|Could not find remote branch|reference not found|not a ref`)},
	{"egress", regexp.MustCompile(`egress denied: (domain|IP) .* is not in task scope`)},
	{"egress_private", regexp.MustCompile(`egress denied: ".*" resolved only to disallowed/private/non-public address`)},
	{"egress_management", regexp.MustCompile(`egress denied: protected management network`)},
	{"egress_dns", regexp.MustCompile(`TARGET_RESOLVE_FAILED|no such host|Name or service not known|Temporary failure in name resolution`)},
	{"unreachable", regexp.MustCompile(`(?i)Connection timed out|Connection closed by|Connection reset|Could not read from remote repository|Failed to connect to .* port|Network is unreachable|unable to access|egress proxy could not connect`)},
}

// Classify names why a fetch failed from its output. "fetch" when nothing matched.
func Classify(output string) string {
	for _, c := range failureCodes {
		if c.pattern.MatchString(output) {
			return c.code
		}
	}
	return "fetch"
}
