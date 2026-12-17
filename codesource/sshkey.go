package codesource

import (
	"encoding/pem"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

// PublicKey is the public half of a stored private key. It is what the API
// returns: the operator installs Line as the deploy key on the git server and
// checks Fingerprint against what the server shows.
type PublicKey struct {
	Line        string // the authorized_keys line, without the newline
	Fingerprint string // "SHA256:" and the unpadded base64 of the digest
}

// NormalizePrivateKey puts a pasted key in the form both this package and the
// SSH client read: LF line endings, no surrounding whitespace or byte-order
// mark, one trailing newline.
func NormalizePrivateKey(raw string) string {
	key := strings.ReplaceAll(raw, "\r\n", "\n")
	key = strings.ReplaceAll(key, "\r", "\n")
	key = strings.TrimLeftFunc(key, func(r rune) bool { return r == 0xFEFF })
	key = strings.TrimSpace(key)
	if key != "" {
		key += "\n"
	}
	return key
}

// ParseSSHKey reads an OpenSSH or PEM private key and derives its public half.
//
// A key that is not encrypted parses without a passphrase; one that is needs
// it (ErrPassphraseRequired when none was given). A passphrase for a key that
// does not need one is ignored, so the caller does not store it.
func ParseSSHKey(privateKey, passphrase string) (PublicKey, error) {
	key := NormalizePrivateKey(privateKey)
	if key == "" {
		return PublicKey{}, errors.New("the private key is required")
	}
	if len(key) > MaxPrivateKeySize {
		return PublicKey{}, fmt.Errorf("the private key is larger than %d bytes", MaxPrivateKeySize)
	}
	if block, _ := pem.Decode([]byte(key)); block == nil {
		return PublicKey{}, errors.New("the private key is not in OpenSSH or PEM format (a PuTTY .ppk file needs converting with puttygen)")
	}
	raw, err := ssh.ParseRawPrivateKey([]byte(key))
	var missing *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &missing):
		if passphrase == "" {
			return PublicKey{}, ErrPassphraseRequired
		}
		raw, err = ssh.ParseRawPrivateKeyWithPassphrase([]byte(key), []byte(passphrase))
		if err != nil {
			return PublicKey{}, errors.New("the private key cannot be decrypted: the passphrase is wrong")
		}
	case err != nil:
		return PublicKey{}, fmt.Errorf("the private key cannot be read: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return PublicKey{}, fmt.Errorf("the private key cannot be used: %w", err)
	}
	pub := signer.PublicKey()
	return PublicKey{
		Line:        strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))),
		Fingerprint: ssh.FingerprintSHA256(pub),
	}, nil
}

// NeedsPassphrase reports whether a private key decrypts only with one.
func NeedsPassphrase(privateKey string) bool {
	key := NormalizePrivateKey(privateKey)
	if key == "" {
		return false
	}
	_, err := ssh.ParseRawPrivateKey([]byte(key))
	var missing *ssh.PassphraseMissingError
	return errors.As(err, &missing)
}
