package codesource

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// privateKeyPEM serializes a generated key the way an operator's ssh-keygen
// or puttygen export would.
func privateKeyPEM(t *testing.T, key any, passphrase string) string {
	t.Helper()
	var (
		block *pem.Block
		err   error
	)
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(key, "test deploy key")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "test deploy key", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

func TestParseSSHKeyDerivesThePublicHalf(t *testing.T) {
	_, ed25519Key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		pem  string
		kind string
	}{
		{"ed25519", privateKeyPEM(t, ed25519Key, ""), "ssh-ed25519 "},
		{"ecdsa", privateKeyPEM(t, ecdsaKey, ""), "ecdsa-sha2-nistp256 "},
		{"rsa", privateKeyPEM(t, rsaKey, ""), "ssh-rsa "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pub, err := ParseSSHKey(c.pem, "")
			if err != nil {
				t.Fatalf("ParseSSHKey: %v", err)
			}
			if !strings.HasPrefix(pub.Line, c.kind) {
				t.Errorf("public key line = %q", pub.Line)
			}
			if !strings.HasPrefix(pub.Fingerprint, "SHA256:") || len(pub.Fingerprint) < 20 {
				t.Errorf("fingerprint = %q", pub.Fingerprint)
			}
			if strings.ContainsAny(pub.Line+"\n"+pub.Fingerprint, "\r") {
				t.Error("the derived values carry a carriage return")
			}
		})
	}
}

func TestParseSSHKeyFingerprintMatchesTheAuthorizedKey(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ParseSSHKey(privateKeyPEM(t, key, ""), "")
	if err != nil {
		t.Fatal(err)
	}
	// What a git server shows for the installed deploy key is the fingerprint
	// of the authorized key it was given, computed by ssh-keygen -l.
	out, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub.Line))
	if err != nil {
		t.Fatal(err)
	}
	if got := ssh.FingerprintSHA256(out); got != pub.Fingerprint {
		t.Errorf("fingerprint of the public line = %q, reported %q", got, pub.Fingerprint)
	}
}

func TestNormalizePrivateKeyRepairsWhatPastingBreaks(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pemText := privateKeyPEM(t, key, "")
	want, err := ParseSSHKey(pemText, "")
	if err != nil {
		t.Fatal(err)
	}
	pasted := "\ufeff" + strings.ReplaceAll(pemText, "\n", "\r\n") + "  \n\n"
	got, err := ParseSSHKey(pasted, "")
	if err != nil {
		t.Fatalf("a key pasted from Windows with a byte-order mark: %v", err)
	}
	if got != want {
		t.Errorf("normalized key derives %+v, want %+v", got, want)
	}
	if n := NormalizePrivateKey(pasted); !strings.HasSuffix(n, "\n") || strings.Contains(n, "\r") || strings.HasPrefix(n, "\ufeff") {
		t.Errorf("NormalizePrivateKey = %q", n)
	}
	if NormalizePrivateKey("  \n") != "" {
		t.Error("an empty key normalizes to empty")
	}
}

func TestParseSSHKeyPassphrase(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := privateKeyPEM(t, key, "correct horse battery staple")

	if _, err := ParseSSHKey(encrypted, ""); !errors.Is(err, ErrPassphraseRequired) {
		t.Errorf("an encrypted key without a passphrase: err = %v, want ErrPassphraseRequired", err)
	}
	if _, err := ParseSSHKey(encrypted, "wrong"); err == nil {
		t.Error("a wrong passphrase was accepted")
	}
	got, err := ParseSSHKey(encrypted, "correct horse battery staple")
	if err != nil {
		t.Fatalf("the right passphrase: %v", err)
	}
	if want, _ := ParseSSHKey(privateKeyPEM(t, key, ""), ""); got != want {
		t.Errorf("the encrypted key derives %+v, want the public half of the same key %+v", got, want)
	}
}

func TestParseSSHKeyIgnoresAPassphraseForAnUnencryptedKey(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := ParseSSHKey(privateKeyPEM(t, key, ""), "")
	got, err := ParseSSHKey(privateKeyPEM(t, key, ""), "unused")
	if err != nil || got != want {
		t.Errorf("an unencrypted key with a passphrase = %+v, %v; want %+v", got, err, want)
	}
}

func TestParseSSHKeyRefusesWhatItCannotRead(t *testing.T) {
	cases := map[string]string{
		"":                                   "required",
		"   ":                                "required",
		"not a key at all":                   "not in OpenSSH or PEM format",
		"PuTTY-User-Key-File-3: ssh-ed25519": "not in OpenSSH or PEM format",
		"-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n": "cannot be read",
	}
	for raw, want := range cases {
		_, err := ParseSSHKey(raw, "")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseSSHKey(%q) = %v, want it to contain %q", raw, err, want)
		}
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("# padding\n", MaxPrivateKeySize/8) + privateKeyPEM(t, key, "")
	if _, err := ParseSSHKey(big, ""); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("an oversized key: err = %v", err)
	}
}
