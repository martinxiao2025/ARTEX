package db

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/codesource"
	"golang.org/x/crypto/ssh"
)

// testGitKey is an OpenSSH private key as an operator's ssh-keygen writes it.
func testGitKey(t *testing.T, passphrase string) string {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(key, "test")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "test", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

func TestGitCredentialInputNormalize(t *testing.T) {
	key := testGitKey(t, "")
	in, pub, err := GitCredentialInput{Name: "  GitLab deploy  ", Host: "GitLab.Corp.Example.", PrivateKey: key, Passphrase: "not needed", Note: " read-only "}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if in.Name != "GitLab deploy" || in.Host != "gitlab.corp.example" || in.Username != "git" || in.Note != "read-only" {
		t.Errorf("normalized input = %+v", in)
	}
	// A passphrase for a key that needs none is not kept.
	if in.Passphrase != "" {
		t.Errorf("an unused passphrase was kept: %q", in.Passphrase)
	}
	if !strings.HasPrefix(pub.Line, "ssh-ed25519 ") || !strings.HasPrefix(pub.Fingerprint, "SHA256:") || len(pub.Fingerprint) != len("SHA256:")+43 {
		t.Errorf("public half = %+v", pub)
	}
	want, _ := codesource.ParseSSHKey(key, "")
	if pub != want {
		t.Errorf("public half = %+v, want what codesource derives: %+v", pub, want)
	}

	encrypted := testGitKey(t, "s3cret")
	if _, _, err := (GitCredentialInput{Name: "k", Host: "git.example.com", PrivateKey: encrypted}).Normalize(); !errors.Is(err, codesource.ErrPassphraseRequired) {
		t.Errorf("an encrypted key without a passphrase: err = %v", err)
	}
	in, _, err = GitCredentialInput{Name: "k", Host: "git.example.com", PrivateKey: encrypted, Passphrase: "s3cret"}.Normalize()
	if err != nil || in.Passphrase != "s3cret" {
		t.Errorf("an encrypted key with its passphrase: %+v, %v", in, err)
	}
}

func TestGitCredentialInputNormalizeRefuses(t *testing.T) {
	key := testGitKey(t, "")
	base := GitCredentialInput{Name: "k", Host: "git.example.com", PrivateKey: key}
	cases := map[string]func(in *GitCredentialInput){
		"no name":             func(in *GitCredentialInput) { in.Name = " " },
		"control in name":     func(in *GitCredentialInput) { in.Name = "a\x00b" },
		"name too long":       func(in *GitCredentialInput) { in.Name = strings.Repeat("n", 129) },
		"no host":             func(in *GitCredentialInput) { in.Host = "" },
		"host with a space":   func(in *GitCredentialInput) { in.Host = "git example.com" },
		"host with a path":    func(in *GitCredentialInput) { in.Host = "git.example.com/repo" },
		"non-canonical addr":  func(in *GitCredentialInput) { in.Host = "127.1" },
		"account with space":  func(in *GitCredentialInput) { in.Username = "git user" },
		"account option":      func(in *GitCredentialInput) { in.Username = "-oProxyCommand=x" },
		"note too long":       func(in *GitCredentialInput) { in.Note = strings.Repeat("n", codesource.MaxNoteBytes+1) },
		"no key":              func(in *GitCredentialInput) { in.PrivateKey = "" },
		"key is not a key":    func(in *GitCredentialInput) { in.PrivateKey = "hello" },
		"passphrase with NUL": func(in *GitCredentialInput) { in.Passphrase = "a\x00b" },
	}
	for name, mutate := range cases {
		in := base
		mutate(&in)
		if _, _, err := in.Normalize(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestNormalizeKnownHosts(t *testing.T) {
	got, err := NormalizeKnownHosts("# comment\r\n\r\ngitlab.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample comment\r\n[git.example.com]:2222 ecdsa-sha2-nistp256 AAAAE2VjZHNh\n")
	if err != nil {
		t.Fatalf("NormalizeKnownHosts: %v", err)
	}
	want := "gitlab.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample\n[git.example.com]:2222 ecdsa-sha2-nistp256 AAAAE2VjZHNh\n"
	if got != want {
		t.Errorf("NormalizeKnownHosts = %q, want %q", got, want)
	}
	bad := []string{
		"", "   ", "# only a comment",
		"gitlab.example.com",                             // no key
		"@cert-authority *.example.com ssh-ed25519 AAAA", // a marker
		"|1|abcdef ssh-ed25519 AAAA",                     // hashed
		"gitlab.example.com password AAAA",               // not a key type
		"plainhost ssh-ed25519 AAAA",                     // neither dotted nor bracketed
		"gitlab.example.com ssh-ed25519 AAA\nroot",       // text after the key
		"gitlab.example.com ssh-ed25519 AAA\\nZZZZ",      // an escape
		"gitlab.example.com ssh-ed25519 AAA;rm -rf /",
		"gitlab.example.com ssh-ed25519 AAA\x00",
		"*.example.com,gitlab.org ssh-rsa AAAAB3NzaC1yc2E\n" + strings.Repeat("h1.example.com ssh-ed25519 AAAA\n", 16),
	}
	for _, raw := range bad {
		if _, err := NormalizeKnownHosts(raw); !errors.Is(err, ErrGitHostKeyInvalid) {
			t.Errorf("NormalizeKnownHosts(%q) = %v, want ErrGitHostKeyInvalid", raw, err)
		}
	}
}

// TestGitCredentialStore is PostgreSQL-backed and skips itself without a
// database: the key is sealed at rest, the API view never carries it, and a
// key is opened only for its own host.
func TestGitCredentialStore(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	// The suite shares one key: a value sealed here stays readable by the
	// tests that come after.
	t.Setenv(secretKeyEnv, base64.StdEncoding.EncodeToString(testSecretKey))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := testGitKey(t, "")
	otherKey := testGitKey(t, "")

	c, err := d.CreateGitCredential(ctx, GitCredentialInput{Name: "gitlab deploy", Host: "gitlab.corp.example", PrivateKey: key, Note: "read-only", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteGitCredential(ctx, c.ID) })
	if c.ID == 0 || c.Username != "git" || !strings.HasPrefix(c.Fingerprint, "SHA256:") || !strings.HasPrefix(c.PublicKey, "ssh-ed25519 ") {
		t.Fatalf("created = %+v", c)
	}

	// At rest the key is sealed under its own column.
	var stored string
	if err := d.QueryRow(`SELECT private_key FROM git_credentials WHERE id=$1`, c.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "enc:v1:") || strings.Contains(stored, "PRIVATE KEY") {
		t.Errorf("the private key is not sealed at rest: %q", stored)
	}

	if _, err := d.CreateGitCredential(ctx, GitCredentialInput{Name: "GITLAB DEPLOY", Host: "gitlab.corp.example", PrivateKey: otherKey}); !errors.Is(err, ErrGitCredentialNameTaken) {
		t.Errorf("a duplicate name: err = %v, want ErrGitCredentialNameTaken", err)
	}

	list, err := d.ListGitCredentials(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found *GitCredential
	for i := range list {
		if list[i].ID == c.ID {
			found = &list[i]
		}
	}
	if found == nil {
		t.Fatalf("credential %d is not listed", c.ID)
	}
	raw, err := json.Marshal(*found)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE KEY") {
		t.Errorf("the API view carries the private key: %s", raw)
	}

	// Opened for its host, refused for another.
	opened, err := d.OpenGitCredential(ctx, c.ID, "gitlab.corp.example")
	if err != nil || opened.PrivateKey != key || opened.Passphrase != "" {
		t.Fatalf("OpenGitCredential = %+v, %v", opened, err)
	}
	if _, err := d.OpenGitCredential(ctx, c.ID, "github.com"); !errors.Is(err, ErrGitCredentialHost) {
		t.Errorf("opened for another host: err = %v, want ErrGitCredentialHost", err)
	}
	if _, err := d.OpenGitCredential(ctx, c.ID+999999, "gitlab.corp.example"); !errors.Is(err, ErrGitCredentialNotFound) {
		t.Errorf("unknown credential: err = %v, want ErrGitCredentialNotFound", err)
	}

	// An update that names no key keeps the sealed one, and a passphrase
	// rounds trip only when the key needs it.
	name := "gitlab deploy (renamed)"
	updated, err := d.UpdateGitCredential(ctx, c.ID, GitCredentialPatch{Name: &name})
	if err != nil || updated.Name != name || updated.Host != "gitlab.corp.example" || updated.Fingerprint != c.Fingerprint {
		t.Fatalf("UpdateGitCredential = %+v, %v", updated, err)
	}
	encrypted := testGitKey(t, "s3cret")

	updated, err = d.UpdateGitCredential(ctx, c.ID, GitCredentialPatch{PrivateKey: &encrypted, Passphrase: ptrString("s3cret")})
	if err != nil {
		t.Fatal(err)
	}
	opened, err = d.OpenGitCredential(ctx, c.ID, "gitlab.corp.example")
	if err != nil || opened.PrivateKey != encrypted || opened.Passphrase != "s3cret" {
		t.Fatalf("after a new encrypted key: %+v, %v", opened, err)
	}
	if err := d.TouchGitCredential(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.GitCredential(ctx, c.ID); got.LastUsedAt == nil {
		t.Error("TouchGitCredential did not record a use")
	}

	if _, err := d.UpdateGitCredential(ctx, c.ID, GitCredentialPatch{Name: ptrString("x"), PrivateKey: ptrString("not a key")}); err == nil {
		t.Error("an invalid new key was accepted")
	}
	if _, err := d.UpdateGitCredential(ctx, c.ID+999999, GitCredentialPatch{Name: ptrString("x")}); !errors.Is(err, ErrGitCredentialNotFound) {
		t.Errorf("updating an unknown credential: err = %v, want ErrGitCredentialNotFound", err)
	}

	if err := d.DeleteGitCredential(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.GitCredential(ctx, c.ID); !errors.Is(err, ErrGitCredentialNotFound) {
		t.Errorf("after delete: err = %v, want ErrGitCredentialNotFound", err)
	}
	if err := d.DeleteGitCredential(ctx, c.ID); !errors.Is(err, ErrGitCredentialNotFound) {
		t.Errorf("deleting twice: err = %v, want ErrGitCredentialNotFound", err)
	}
}

func ptrString(s string) *string { return &s }

func TestGitHostKeysStore(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()
	const host = "git-host-key-test.invalid"
	t.Cleanup(func() { d.DeleteGitHostKey(ctx, host, 22) })

	if keys, err := d.GitHostKey(ctx, host, 22); err != nil || keys != "" {
		t.Fatalf("no pinned key: %q, %v", keys, err)
	}
	line := host + " ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample\n"
	if err := d.SetGitHostKey(ctx, host, 22, line, "auto"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetGitHostKey(ctx, host, 22, line+"# replaced\n", "alice"); err != nil {
		t.Fatal(err)
	}
	keys, err := d.GitHostKey(ctx, host, 22)
	if err != nil || keys != line+"# replaced\n" {
		t.Fatalf("pinned key = %q, %v", keys, err)
	}
	list, err := d.GitHostKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var seen *GitHostKey
	for i := range list {
		if list[i].Host == host {
			seen = &list[i]
		}
	}
	if seen == nil || seen.SetBy != "alice" || seen.Port != 22 {
		t.Fatalf("listed = %+v", seen)
	}
	if err := d.DeleteGitHostKey(ctx, host, 22); err != nil {
		t.Fatal(err)
	}
	if keys, _ := d.GitHostKey(ctx, host, 22); keys != "" {
		t.Errorf("the key survived its deletion: %q", keys)
	}
	// Deleting what was never pinned is not an error.
	if err := d.DeleteGitHostKey(ctx, host, 22); err != nil {
		t.Errorf("deleting an absent key: %v", err)
	}
}
