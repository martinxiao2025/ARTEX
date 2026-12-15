// Package dnslogtest provides a private Interactsh-compatible provider for the
// tests of packages that use internal/runtime/dnslog from outside, such as the HTTP
// layer. The tests of internal/runtime/dnslog itself need to inject faults into the
// protocol and keep their own fixture: they cannot import this package.
package dnslogtest

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Autumn-27/artex/internal/runtime/dnslog"
)

// Provider starts a provider that serves one test and returns the configuration
// that reaches it. The provider requires the token "private-token" on every
// request, registers one allocation, answers every poll with no interaction and
// accepts every deregistration. A request that does not follow the protocol
// fails the test.
func Provider(t *testing.T) dnslog.ConfigValue {
	t.Setenv("ARTEX_DNSLOG_ALLOW_LOCAL", "1") // the provider listens on loopback
	t.Helper()
	var mu sync.Mutex // the registration the polls and deregistrations must name
	var id, secret string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "private-token" {
			t.Error("missing auth token")
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/base/register":
			var req map[string]string
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("bad registration")
				return
			}
			id, secret = req["correlation-id"], req["secret-key"]
			if len(id) != 20 || len(secret) < 20 {
				t.Error("bad correlation or secret length")
			}
			b, err := base64.StdEncoding.DecodeString(req["public-key"])
			if err != nil {
				t.Error(err)
				return
			}
			block, _ := pem.Decode(b)
			if block == nil {
				t.Error("no public PEM")
				return
			}
			key, err := x509.ParsePKIXPublicKey(block.Bytes)
			if err != nil {
				t.Error(err)
				return
			}
			if _, ok := key.(*rsa.PublicKey); !ok {
				t.Error("the registered key is not RSA")
				return
			}
			fmt.Fprint(w, `{"message":"registration successful"}`)
		case "/base/poll":
			if r.URL.Query().Get("id") != id || r.URL.Query().Get("secret") != secret {
				t.Error("incorrect poll credentials")
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `{"data":[]}`)
		case "/base/deregister":
			var req map[string]string
			json.NewDecoder(r.Body).Decode(&req)
			if req["correlation-id"] != id || req["secret-key"] != secret {
				t.Error("incorrect deregistration credentials")
			}
			fmt.Fprint(w, `{"message":"success"}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return dnslog.ConfigValue{Enabled: true, Server: srv.URL + "/base", Domain: "callbacks.example", Token: "private-token"}
}
