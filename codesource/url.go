// Package codesource turns an operator-declared git repository into a checkout
// in a task workspace, and into the egress grant that fetch needs.
//
// The fetch is platform-owned: the panel builds the command and hands the
// private key, if there is one, to that one process on its stdin. No agent
// tool call carries a key, and the commit the checkout was pinned to is
// recorded with the revision, so a finding names the code it was found in and
// a later fetch of the same source can be compared against it.
package codesource

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Transport is how a remote is reached.
type Transport string

const (
	TransportSSH   Transport = "ssh"
	TransportHTTPS Transport = "https"
	// TransportHTTP is a plain-HTTP remote: accepted for intranet servers that
	// offer nothing else. Everything it delivers can be altered on the way.
	TransportHTTP Transport = "http"
)

// GitURL is a normalized git remote.
type GitURL struct {
	Transport Transport
	// Host is a lower-case host name or an IP literal, without brackets.
	Host string
	// Port is the explicit port or the transport default.
	Port int
	// Username is the SSH account; empty for the HTTP transports.
	Username string
	// Path is "group/repo": no leading slash and no ".git".
	Path string
	// Absolute is true for an ssh:// URL, whose path is absolute on the
	// server. The user@host:path form takes one relative to the account's
	// home directory (gitolite, GitLab), so Remote keeps the form it was
	// given in instead of rewriting one into the other.
	Absolute bool
}

// Limits of a source as declared and as stored.
const (
	MaxURLBytes       = 2048
	MaxRepoPathBytes  = 512
	MaxRefBytes       = 200
	MaxNameBytes      = 64
	MaxPrivateKeySize = 16 << 10
	MaxNoteBytes      = 2000
)

// DefaultsDirName is the checkout directory when the repository name is not
// a usable directory name.
const DefaultsDirName = "repo"

var (
	ErrPassphraseRequired = errors.New("the private key is passphrase-protected: enter its passphrase")
	ErrCommitAsRef        = errors.New("a commit id cannot be the ref of a source: name a branch or a tag; the commit is recorded with every revision")
)

var scpLikeRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.-]{0,63})@(\[[0-9a-fA-F:.]+\]|[^:/@]+):(.+)$`)
var scpPortRe = regexp.MustCompile(`^[0-9]{1,5}/`)
var addressLabelRe = regexp.MustCompile(`^(0x[0-9a-f]+|[0-9]+)$`)
var schemeRe = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`)
var shaLikeRe = regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`)
var dirNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var dirNameKeepRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
var sshUserRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

// Remote is the URL handed to git.
func (u GitURL) Remote() string {
	switch u.Transport {
	case TransportSSH:
		if !u.Absolute {
			return u.Username + "@" + u.Host + ":" + u.Path
		}
		if u.Port == 22 {
			return "ssh://" + u.Username + "@" + hostLiteral(u.Host) + "/" + u.Path
		}
		return fmt.Sprintf("ssh://%s@%s:%d/%s", u.Username, hostLiteral(u.Host), u.Port, u.Path)
	case TransportHTTP:
		if u.Port == 80 {
			return "http://" + hostLiteral(u.Host) + "/" + u.Path
		}
		return fmt.Sprintf("http://%s:%d/%s", hostLiteral(u.Host), u.Port, u.Path)
	default:
		if u.Port == 443 {
			return "https://" + hostLiteral(u.Host) + "/" + u.Path
		}
		return fmt.Sprintf("https://%s:%d/%s", hostLiteral(u.Host), u.Port, u.Path)
	}
}

// String is the remote, so a GitURL never prints as a struct.
func (u GitURL) String() string { return u.Remote() }

// hostLiteral puts an IPv6 literal back into the bracketed URL form.
func hostLiteral(host string) string {
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is6() {
		return "[" + host + "]"
	}
	return host
}

// DirName returns the checkout directory: the last path element when it is a
// safe directory name, else a reduced form of it, else DefaultsDirName.
func (u GitURL) DirName() string {
	elem := u.Path
	if i := strings.LastIndexByte(elem, '/'); i >= 0 {
		elem = elem[i+1:]
	}
	elem = dirNameKeepRe.ReplaceAllString(elem, "-")
	elem = strings.Trim(elem, "-.")
	if !dirNameRe.MatchString(elem) {
		return DefaultsDirName
	}
	return elem
}

// ParseGitURL validates and normalizes an SSH, HTTPS or HTTP git URL.
//
// Accepted forms: git@host:group/repo.git, ssh://git@host:port/group/repo.git
// (also git+ssh://), https://host/group/repo.git and http://host/group/repo.git.
// Anything that git could read locally, pipe through a helper, or reach without
// authentication is refused: file://, ext::, git:// and bare paths. An HTTP URL
// with a user name or password is refused too, because the URL is stored,
// logged and written into the checkout's config.
func ParseGitURL(raw string) (GitURL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return GitURL{}, errors.New("the repository URL is required")
	}
	if len(raw) > MaxURLBytes {
		return GitURL{}, fmt.Errorf("the repository URL is longer than %d bytes", MaxURLBytes)
	}
	if strings.HasPrefix(strings.ToLower(raw), "ext::") {
		return GitURL{}, errors.New("ext:: transports are not allowed")
	}
	if i := strings.IndexFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\\' || r == '"' || r == '\''
	}); i >= 0 {
		return GitURL{}, errors.New("the repository URL contains a whitespace, control, backslash or quote character")
	}
	lower := strings.ToLower(raw)
	if m := schemeRe.FindString(lower); m != "" {
		scheme := strings.TrimSuffix(m, "://")
		switch scheme {
		case "ssh", "git+ssh":
			return parseSchemeURL(TransportSSH, raw)
		case "https":
			return parseSchemeURL(TransportHTTPS, raw)
		case "http":
			return parseSchemeURL(TransportHTTP, raw)
		case "git":
			return GitURL{}, errors.New("git:// is not accepted: it has no authentication; use ssh:// or https://")
		case "file":
			return GitURL{}, errors.New("a local path is not a code source: use git@host:group/repo.git or https://host/group/repo.git")
		default:
			return GitURL{}, fmt.Errorf("unsupported repository URL scheme %q: use git@host:group/repo.git, ssh:// or https://", scheme)
		}
	}
	m := scpLikeRe.FindStringSubmatch(raw)
	if m == nil {
		return GitURL{}, errors.New("not a git URL: expected git@host:group/repo.git, ssh://git@host/group/repo.git or https://host/group/repo.git")
	}
	host, err := NormalizeHost(m[2])
	if err != nil {
		return GitURL{}, fmt.Errorf("repository host: %w", err)
	}
	if ip, perr := netip.ParseAddr(host); perr == nil && ip.Is6() {
		return GitURL{}, errors.New("an IPv6 literal needs the ssh://[address]/group/repo.git form")
	}
	if scpPortRe.MatchString(m[3]) {
		return GitURL{}, errors.New("the user@host:path form cannot carry a port: use ssh://git@host:port/group/repo.git")
	}
	if strings.HasPrefix(m[3], "/") {
		return GitURL{}, errors.New("the user@host:path form takes a path relative to the account's home directory; for an absolute path use ssh://git@host/srv/git/repo.git")
	}
	path, err := normalizeRepoPath(m[3])
	if err != nil {
		return GitURL{}, err
	}
	return GitURL{Transport: TransportSSH, Host: host, Port: 22, Username: m[1], Path: path}, nil
}

// parseSchemeURL parses the scheme:// forms.
func parseSchemeURL(transport Transport, raw string) (GitURL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return GitURL{}, errors.New("the repository URL cannot be parsed")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return GitURL{}, errors.New("the repository URL must not carry a query or a fragment")
	}
	if transport != TransportSSH && u.User != nil {
		return GitURL{}, errors.New("a user name or password in an HTTP(S) repository URL is not supported: use an SSH URL with a managed key")
	}
	host, err := NormalizeHost(u.Hostname())
	if err != nil {
		return GitURL{}, fmt.Errorf("repository host: %w", err)
	}
	port := defaultPort(transport)
	if p := u.Port(); p != "" {
		port, err = strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return GitURL{}, fmt.Errorf("repository port %q is not a port number", p)
		}
	}
	path, err := normalizeRepoPath(u.Path)
	if err != nil {
		return GitURL{}, err
	}
	out := GitURL{Transport: transport, Host: host, Port: port, Path: path, Absolute: transport == TransportSSH}
	if transport == TransportSSH {
		if u.User == nil || u.User.Username() == "" {
			return GitURL{}, errors.New("an ssh:// repository URL needs the account, as in ssh://git@host/group/repo.git")
		}
		if _, hasPassword := u.User.Password(); hasPassword {
			return GitURL{}, errors.New("a password in an SSH repository URL is not supported: use a managed key")
		}
		username := u.User.Username()
		if !sshUserRe.MatchString(username) {
			return GitURL{}, fmt.Errorf("SSH account %q is not a valid user name", username)
		}
		out.Username = username
	}
	return out, nil
}

func defaultPort(transport Transport) int {
	switch transport {
	case TransportSSH:
		return 22
	case TransportHTTP:
		return 80
	}
	return 443
}

func (u GitURL) EgressCIDR() string { return HostCIDR(u.Host) }

// NormalizeHost lower-cases a host name, or returns the canonical form of an
// IP literal. Only names that are safe as an SSH command-line host, a
// known_hosts key and an egress grant are accepted: letters, digits, hyphens
// and underscores in dot-separated labels.
func NormalizeHost(raw string) (string, error) {
	h := strings.Trim(strings.TrimSpace(raw), "[]")
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return "", errors.New("the host is required")
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		return ip.Unmap().String(), nil
	}
	h = strings.ToLower(h)
	if len(h) > 253 {
		return "", errors.New("the host name is too long")
	}
	// Labels that are all numeric or hexadecimal, such as 127.1 or
	// 0x7f.0.0.1, are not a name: ParseAddr rejected them above and a C
	// resolver or SSH client may still read them as an address.
	addressLike := true
	for _, label := range strings.Split(h, ".") {
		if !addressLabelRe.MatchString(label) {
			addressLike = false
		}
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("host %q is not a valid host name", raw)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return "", fmt.Errorf("host %q is not a valid host name", raw)
			}
		}
	}
	if addressLike {
		return "", fmt.Errorf("host %q looks like an address but is not in canonical form", raw)
	}
	return h, nil
}

// normalizeRepoPath strips the slashes and ".git" a URL may carry and keeps
// only paths that cannot walk out of the checkout directory or start with an
// option character.
func normalizeRepoPath(p string) (string, error) {
	p = strings.Trim(p, "/")
	if strings.HasSuffix(strings.ToLower(p), ".git") {
		p = p[:len(p)-4]
	}
	if p == "" {
		return "", errors.New("the repository path is required")
	}
	if len(p) > MaxRepoPathBytes {
		return "", fmt.Errorf("the repository path is longer than %d bytes", MaxRepoPathBytes)
	}
	if strings.Contains(p, "//") || strings.Contains(p, "/./") || strings.Contains(p, "/../") ||
		strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") ||
		strings.HasSuffix(p, "/.") || strings.HasSuffix(p, "/..") || p == "." || p == ".." {
		return "", errors.New("the repository path must not contain . or .. segments")
	}
	if p[0] == '-' || p[0] == '.' || p[0] == '+' || p[0] == '@' {
		return "", errors.New("the repository path must start with a letter or a digit")
	}
	for _, r := range p {
		if !isRepoPathRune(r) {
			return "", fmt.Errorf("the repository path contains a character that is not allowed (%q)", r)
		}
	}
	return p, nil
}

func isRepoPathRune(r rune) bool {
	switch r {
	case '.', '_', '-', '/', '+', '@':
		return true
	}
	if r > unicode.MaxASCII {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// CheckDirName validates a checkout directory name an operator chose.
func CheckDirName(name string) error {
	if !dirNameRe.MatchString(name) {
		return fmt.Errorf("name %q is not usable as a directory name: letters, digits, dot, underscore and hyphen, starting with a letter or digit, at most %d characters", name, MaxNameBytes)
	}
	if strings.EqualFold(name, ".git") || strings.Contains(name, "/") {
		return fmt.Errorf("name %q is reserved", name)
	}
	return nil
}

// NormalizeRef validates the branch or tag a source tracks. Empty means the
// remote's default branch. It follows git's own rules for reference names and
// adds two of its own: nothing that an option could mistake for itself, and
// no commit id (the tip of a branch moves; a fixed commit has no revision to
// re-check).
func NormalizeRef(raw string) (string, error) {
	ref := strings.TrimSpace(raw)
	if ref == "" {
		return "", nil
	}
	if shaLikeRe.MatchString(ref) {
		return "", ErrCommitAsRef
	}
	if len(ref) > MaxRefBytes {
		return "", fmt.Errorf("the ref is longer than %d bytes", MaxRefBytes)
	}
	bad := "the ref is not a valid branch or tag name"
	if ref[0] == '-' || ref[0] == '/' || ref[0] == '.' || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".") ||
		strings.HasSuffix(ref, ".lock") || strings.Contains(ref, "..") || strings.Contains(ref, "//") ||
		strings.Contains(ref, "/.") || strings.Contains(ref, "@{") || ref == "@" {
		return "", fmt.Errorf("%s: %q", bad, ref)
	}
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c < 0x20 || c == 0x7f || c == ' ' || c == '~' || c == '^' || c == ':' || c == '?' || c == '*' || c == '[' || c == '\\' {
			return "", fmt.Errorf("%s: %q", bad, ref)
		}
	}
	if !utf8.ValidString(ref) {
		return "", fmt.Errorf("%s: %q", bad, ref)
	}
	return ref, nil
}

// NormalizeSSHUser validates the account of an SSH remote.
func NormalizeSSHUser(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "git", nil
	}
	if !sshUserRe.MatchString(u) {
		return "", fmt.Errorf("SSH account %q is not a valid user name", raw)
	}
	return u, nil
}

// HostCIDR is the single-address CIDR of a host written as an IP literal, ""
// for a name. The egress proxy's domain list carries names, so an address is
// granted as a CIDR.
func HostCIDR(host string) string {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	return netip.PrefixFrom(ip, ip.BitLen()).String()
}
