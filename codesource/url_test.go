package codesource

import (
	"strings"
	"testing"
)

func sshURL(host, user, path string, absolute bool) GitURL {
	return GitURL{Transport: TransportSSH, Host: host, Port: 22, Username: user, Path: path, Absolute: absolute}
}

func TestParseGitURLNormalizesAcceptedForms(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want GitURL
	}{
		{"scp-like", "git@github.com:org/repo.git", sshURL("github.com", "git", "org/repo", false)},
		{"scp-like without .git", "git@gitlab.corp.example:group/sub/repo", sshURL("gitlab.corp.example", "git", "group/sub/repo", false)},
		{"scp-like keeps the case of the path", "git@github.com:Org/RepoName.git", sshURL("github.com", "git", "Org/RepoName", false)},
		{"scp-like with a trailing slash", "git@github.com:org/repo.git/", sshURL("github.com", "git", "org/repo", false)},
		{"ssh scheme is absolute", "ssh://git@github.com/org/repo.git", sshURL("github.com", "git", "org/repo", true)},
		{"git+ssh scheme", "git+ssh://git@git.example.com:2222/org/repo.git",
			GitURL{Transport: TransportSSH, Host: "git.example.com", Port: 2222, Username: "git", Path: "org/repo", Absolute: true}},
		{"ssh scheme with a port", "ssh://deploy@gitlab.example.com:29418/group/repo",
			GitURL{Transport: TransportSSH, Host: "gitlab.example.com", Port: 29418, Username: "deploy", Path: "group/repo", Absolute: true}},
		{"ssh scheme with an IPv6 literal", "ssh://git@[fd00::10]/group/repo.git", sshURL("fd00::10", "git", "group/repo", true)},
		{"https", "https://github.com/org/repo.git", GitURL{Transport: TransportHTTPS, Host: "github.com", Port: 443, Path: "org/repo"}},
		{"https with a port", "https://gitlab.corp.example:8443/group/repo.git", GitURL{Transport: TransportHTTPS, Host: "gitlab.corp.example", Port: 8443, Path: "group/repo"}},
		{"https without .git", "https://gitee.com/team/project", GitURL{Transport: TransportHTTPS, Host: "gitee.com", Port: 443, Path: "team/project"}},
		{"http for an intranet server", "http://git.corp.example/scm/r/repo.git", GitURL{Transport: TransportHTTP, Host: "git.corp.example", Port: 80, Path: "scm/r/repo"}},
		{"upper case is normalized", "SSH://Git@GitLab.Corp.Example.:22/Group/Repo.git", sshURL("gitlab.corp.example", "Git", "Group/Repo", true)},
		{"surrounding whitespace", "  git@github.com:org/repo.git\n", sshURL("github.com", "git", "org/repo", false)},
		{"ipv4 host", "git@10.1.2.3:group/repo.git", sshURL("10.1.2.3", "git", "group/repo", false)},
		{"underscore in a host label", "git@git_lab.corp.example:r.git", sshURL("git_lab.corp.example", "git", "r", false)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseGitURL(c.raw)
			if err != nil {
				t.Fatalf("ParseGitURL(%q): %v", c.raw, err)
			}
			if got != c.want {
				t.Fatalf("ParseGitURL(%q) = %+v, want %+v", c.raw, got, c.want)
			}
		})
	}
}

func TestGitURLRemoteKeepsTheServerPathSemantics(t *testing.T) {
	cases := map[string]string{
		"git@github.com:org/repo.git":                 "git@github.com:org/repo",
		"git@github.com:org/repo.git/":                "git@github.com:org/repo",
		"ssh://git@srv.example.com/srv/git/repo.git":  "ssh://git@srv.example.com/srv/git/repo",
		"ssh://git@git.example.com:2222/org/repo.git": "ssh://git@git.example.com:2222/org/repo",
		"ssh://git@[fd00::10]/group/repo.git":         "ssh://git@[fd00::10]/group/repo",
		"https://github.com/org/repo.git":             "https://github.com/org/repo",
		"https://gitlab.example.com:8443/g/r.git":     "https://gitlab.example.com:8443/g/r",
		"http://git.corp.example/scm/r/repo.git":      "http://git.corp.example/scm/r/repo",
	}
	for raw, want := range cases {
		got, err := ParseGitURL(raw)
		if err != nil {
			t.Fatalf("ParseGitURL(%q): %v", raw, err)
		}
		if got.Remote() != want || got.String() != want {
			t.Errorf("Remote(%q) = %q, want %q", raw, got.Remote(), want)
		}
	}
}

func TestParseGitURLRefusesWhatGitCouldTurnElsewhere(t *testing.T) {
	bad := map[string]string{
		"":                              "required",
		"   ":                           "required",
		"/srv/repos/app":                "not a git URL",
		"C:\\repos\\app":                "backslash",
		"file:///srv/repos/app.git":     "local path",
		"ext::sh -c curl evil.example":  "not allowed",
		"git://github.com/org/repo.git": "git://",
		"ftp://github.com/org/repo.git": "unsupported repository URL scheme",
		"https://user:token@github.com/org/repo.git":                                "user name or password",
		"https://x-access-token@github.com/org/repo.git":                            "user name or password",
		"ssh://git:password@github.com/org/repo.git":                                "password in an SSH",
		"ssh://github.com/org/repo.git":                                             "needs the account",
		"ssh://git@-oProxyCommand=touch@x/repo.git":                                 "user name",
		"git@-evil.example:org/repo.git":                                            "host",
		"git@github.com:org/repo?x=1":                                               "not allowed",
		"ssh://git@github.com/org/repo#frag":                                        "query or a fragment",
		"git@github.com:org/repo.git extra":                                         "whitespace",
		"git@github.com:org/repo\t.git":                                             "whitespace",
		"git@github.com:org/repo\".git":                                             "whitespace",
		"git@github.com:org/repo;rm -rf x":                                          "whitespace",
		"git@github.com:../org/repo.git":                                            ". or ..",
		"git@github.com:org/../../repo.git":                                         ". or ..",
		"git@github.com:org//repo.git":                                              ". or ..",
		"git@github.com:-oProxyCommand=x/repo":                                      "letter or a digit",
		"git@github.com:org/repo$(id).git":                                          "not allowed",
		"git@github.com:org/./repo.git":                                             ". or ..",
		"git@github.com:22/org/repo.git":                                            "cannot carry a port",
		"git@github.com:.git":                                                       "required",
		"git@github.com:/org/repo.git":                                              "relative to the account's home",
		"git@[::1]:org/repo.git":                                                    "IPv6",
		"ssh://git@github.com:0/org/repo.git":                                       "port",
		"ssh://git@github.com:70000/org/repo.git":                                   "port",
		"git@127.1:org/repo.git":                                                    "canonical",
		"git@0x7f.0.0.1:org/repo.git":                                               "canonical",
		"git@bad_host..example:org/repo.git":                                        "host",
		"git@-github.com:org/repo.git":                                              "host",
		"git@github.com/org/repo.git":                                               "not a git URL",
		"git@github.com./org/repo.git":                                              "not a git URL",
		"git@github.com:org/" + strings.Repeat("a", MaxRepoPathBytes) + "/repo.git": "longer than",
	}
	for raw, want := range bad {
		_, err := ParseGitURL(raw)
		if err == nil {
			t.Errorf("ParseGitURL(%q) was accepted", raw)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ParseGitURL(%q) = %q, want it to contain %q", raw, err.Error(), want)
		}
	}
}

func TestGitURLDirName(t *testing.T) {
	cases := map[string]string{
		"git@github.com:org/shop-front.git":   "shop-front",
		"git@github.com:org/shop_front":       "shop_front",
		"https://gitlab.com/g/sub/Repo.Name":  "Repo.Name",
		"git@github.com:org/-hidden-.git":     "hidden",
		"git@github.com:org/项目.git":           DefaultsDirName,
		"git@github.com:org/repo.git":         "repo",
		"ssh://git@srv.example.com/srv/x.git": "x",
	}
	for raw, want := range cases {
		u, err := ParseGitURL(raw)
		if err != nil {
			t.Fatalf("ParseGitURL(%q): %v", raw, err)
		}
		if got := u.DirName(); got != want {
			t.Errorf("DirName(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNormalizeRef(t *testing.T) {
	ok := map[string]string{"": "", "  ": "", "main": "main", "main ": "main", " main": "main", "release/2026.q1": "release/2026.q1", "v1.2.3": "v1.2.3", "feature/x(+)": "feature/x(+)"}
	for raw, want := range ok {
		got, err := NormalizeRef(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeRef(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	bad := []string{
		"-b", "--upload-pack=x", "/main", "main/", ".", "..", "main/..", "a//b", "a/./b", ".hidden", "main.", "x.lock", "a.lock",
		"a@{u", "@", "a b", "a~b", "a^b", "a:b", "a?b", "a*b", "a[b", "a\\b", "a\nb", "main\x00",
		strings.Repeat("a", MaxRefBytes+1),
	}
	for _, raw := range bad {
		if _, err := NormalizeRef(raw); err == nil {
			t.Errorf("NormalizeRef(%q) was accepted", raw)
		}
	}
	if _, err := NormalizeRef("0123456789abcdef0123456789abcdef01234567"); err != ErrCommitAsRef {
		t.Errorf("a commit id: err = %v, want ErrCommitAsRef", err)
	}
}

func TestCheckDirName(t *testing.T) {
	for _, name := range []string{"shop", "a", "x.y_z-1", "A1"} {
		if err := CheckDirName(name); err != nil {
			t.Errorf("CheckDirName(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", ".git", ".GIT", "a/b", "a\\b", "-x", ".x", "a b", "a;b", strings.Repeat("a", MaxNameBytes+1), "项目"} {
		if err := CheckDirName(name); err == nil {
			t.Errorf("CheckDirName(%q) was accepted", name)
		}
	}
}

func TestEgressCIDR(t *testing.T) {
	u, err := ParseGitURL("git@10.1.2.3:org/repo.git")
	if err != nil {
		t.Fatal(err)
	}
	if got := u.EgressCIDR(); got != "10.1.2.3/32" {
		t.Errorf("EgressCIDR = %q, want 10.1.2.3/32", got)
	}
	u, err = ParseGitURL("git@github.com:org/repo.git")
	if err != nil {
		t.Fatal(err)
	}
	if got := u.EgressCIDR(); got != "" {
		t.Errorf("a name has no CIDR, got %q", got)
	}
}

func TestNormalizeSSHUser(t *testing.T) {
	if got, err := NormalizeSSHUser(""); err != nil || got != "git" {
		t.Errorf("empty account = %q, %v; want git", got, err)
	}
	for _, bad := range []string{"-oProxyCommand=x", "a b", "a;b", "a@b", "a/b", strings.Repeat("a", 65)} {
		if _, err := NormalizeSSHUser(bad); err == nil {
			t.Errorf("NormalizeSSHUser(%q) was accepted", bad)
		}
	}
}
