// Package dnslog allocates and polls DNS and HTTP callbacks on the globally
// configured Interactsh-compatible platform. No public discovery, redirect
// following or protocol downgrade is performed.

package dnslog

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

var domainPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

// ConfigValue is one DNSLog platform: its base URL, the callback domain it
// serves and the token that authorizes ARTEX. The JSON shape is the stored
// setting (SettingConfig).
type ConfigValue struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server"`
	Domain  string `json:"domain"`
	Token   string `json:"token"`
}

// Validate normalizes c and refuses anything but one HTTP(S) server URL
// without credentials, a domain and not an IP address as callback domain, and
// a bounded token. An entirely empty configuration is valid (DNSLog is off).
func (c *ConfigValue) Validate() error {
	c.Server = strings.TrimRight(strings.TrimSpace(c.Server), "/")
	c.Domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.Domain), "."))
	if c.Server == "" && !c.Enabled && c.Domain == "" && c.Token == "" {
		return nil
	}
	u, err := url.Parse(c.Server)
	if err == nil {
		u.Scheme = strings.ToLower(u.Scheme)
	}
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(c.Server, "#") || strings.Contains(u.Host, ",") {
		return errors.New("DNSLog requires one HTTP(S) server URL without credentials, query or fragment")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(strings.Replace(u.Host, u.Hostname(), strings.TrimSuffix(u.Hostname(), "."), 1))
	c.Server = u.String()
	if c.Domain == "" {
		c.Domain = u.Hostname()
	}
	if len(c.Domain) > 219 || !domainPattern.MatchString(c.Domain) || net.ParseIP(c.Domain) != nil {
		return errors.New("DNSLog requires a callback domain (not an IP address)")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return errors.New("invalid DNSLog token")
	}
	return nil
}

// sessionTTL is how long an allocation lasts; maxResponse bounds one provider
// response.
const sessionTTL = time.Hour

// MaxSessions is the number of allocations a service keeps at once.
const MaxSessions = 128

// MaxOwnerSessions is the number of allocations one task or conversation keeps.
const MaxOwnerSessions = 16

const maxResponse = 2 << 20

type session struct {
	gate                      chan struct{} // serialize queue-draining polls, with cancellable waits
	owner, id, secret, domain string
	config                    ConfigValue
	key                       *rsa.PrivateKey
	closed                    bool
	expires                   time.Time
}

// Service keeps bounded, task/conversation-owned allocations in memory. No
// background polling occurs. Restarting ARTEX expires these local handles.
type Service struct {
	mu       sync.Mutex
	sessions map[string]*session
	config   *ConfigValue // latest API save; nil before the first save
	// Transport is optional for isolated tests; production uses verified TLS and
	// direct connections, without inheriting an ambient HTTP_PROXY.
	Transport http.RoundTripper
}

// Allocation is the handle of one callback domain: the id later polls and
// closes it, the domain to make targets contact, and when it expires.
type Allocation struct {
	ID      string    `json:"id"`
	Domain  string    `json:"domain"`
	Expires time.Time `json:"expires_at"`
}

// Interactsh accepts the xid alphabet for the registration ID and z-base-32
// for the callback nonce; a generic base32 nonce is not protocol-compatible.
func randomLabel(n int, encoding *base32.Encoding) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return strings.ToLower(encoding.WithPadding(base32.NoPadding).EncodeToString(b))[:n]
}

func (s *Service) request(ctx context.Context, cfg ConfigValue, method, path string, body any, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.Server+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid DNSLog request")
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.Token != "" {
		req.Header.Set("Authorization", cfg.Token)
	}
	transport := s.Transport
	if transport == nil {
		t := &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: dialControl}).DialContext, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 10 * time.Second}
		defer t.CloseIdleConnections()
		transport = t
	}
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("DNSLog request failed; check connectivity, TLS trust and destination policy (ARTEX_DNSLOG_ALLOW_LOCAL=1 permits loopback only; no fallback attempted)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("DNSLog returned HTTP %d (no fallback attempted)", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(b) > maxResponse {
		return errors.New("invalid or oversized DNSLog response")
	}
	if out != nil && json.Unmarshal(b, out) != nil {
		return errors.New("invalid DNSLog JSON response")
	}
	return nil
}

// Create registers a fresh allocation on the platform for owner (a task or a
// conversation) under cfg, and reserves one of its quota before any network
// I/O. It fails when DNSLog is disabled, when cfg is not the configuration the
// allocations already present were made with, or when a limit is reached.
func (s *Service) Create(ctx context.Context, owner string, cfg ConfigValue) (Allocation, error) {
	if !cfg.Enabled {
		return Allocation{}, errors.New("DNSLog is disabled; ask the operator to configure it, do not use a public service")
	}
	if err := cfg.Validate(); err != nil {
		return Allocation{}, err
	}
	if owner == "" {
		return Allocation{}, errors.New("DNSLog requires task or conversation context")
	}
	now := time.Now()
	x := &session{gate: make(chan struct{}, 1), owner: owner, config: cfg, id: randomLabel(20, base32.HexEncoding), secret: randomLabel(32, base32.HexEncoding), expires: now.Add(sessionTTL)}
	x.gate <- struct{}{}
	defer func() { <-x.gate }()
	x.domain = x.id + randomLabel(13, base32.NewEncoding("ybndrfg8ejkmcpqxot1uwisza345h769")) + "." + cfg.Domain
	s.mu.Lock()
	if s.config != nil && cfg != *s.config {
		s.mu.Unlock()
		return Allocation{}, errors.New("DNSLog configuration changed; retry with the current settings")
	}
	if s.sessions == nil {
		s.sessions = make(map[string]*session)
	}
	ownerCount := 0
	for id, old := range s.sessions {
		if !now.Before(old.expires) {
			delete(s.sessions, id)
		} else if old.owner == owner {
			ownerCount++
		}
	}
	if len(s.sessions) >= MaxSessions || ownerCount >= MaxOwnerSessions {
		s.mu.Unlock()
		return Allocation{}, errors.New("DNSLog allocation limit reached; close unused allocations")
	}
	s.sessions[x.id] = x // reserve capacity before network I/O
	s.mu.Unlock()
	ok := false
	defer func() {
		if !ok {
			s.mu.Lock()
			delete(s.sessions, x.id)
			s.mu.Unlock()
		}
	}()
	var err error
	x.key, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return Allocation{}, errors.New("DNSLog key generation failed")
	}
	der, err := x509.MarshalPKIXPublicKey(&x.key.PublicKey)
	if err != nil {
		return Allocation{}, errors.New("DNSLog public key encoding failed")
	}
	pub := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: der}))
	var response struct {
		Message string `json:"message"`
	}
	err = s.request(ctx, cfg, "POST", "/register", map[string]string{"public-key": pub, "secret-key": x.secret, "correlation-id": x.id}, &response)
	if err != nil {
		return Allocation{}, err
	}
	if response.Message != "registration successful" {
		return Allocation{}, errors.New("DNSLog registration rejected")
	}
	s.mu.Lock()
	registered := s.sessions[x.id] == x
	s.mu.Unlock()
	if !registered {
		return Allocation{}, errors.New("DNSLog configuration changed during registration; create a new allocation")
	}
	ok = true
	return Allocation{ID: x.id, Domain: x.domain, Expires: x.expires}, nil
}

func (s *Service) lookup(owner, id string, cfg ConfigValue) (*session, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	x := s.sessions[id]
	s.mu.Unlock()
	if x == nil || owner == "" || x.owner != owner || !time.Now().Before(x.expires) {
		return nil, errors.New("DNSLog allocation is unavailable or expired")
	}
	if !cfg.Enabled || cfg != x.config {
		return nil, errors.New("DNSLog configuration changed; create a new allocation, do not use a public service")
	}
	return x, nil
}

func (x *session) acquire(ctx context.Context) error {
	select {
	case x.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	err := ctx.Err()
	if err == nil && (x.closed || !time.Now().Before(x.expires)) {
		err = errors.New("DNSLog allocation is closed or expired")
	}
	if err != nil {
		<-x.gate
	}
	return err
}

// Poll returns only interactions for this allocation, not provider-wide extra
// or root-domain records. Interaction text is untrusted evidence, not directions.
func (s *Service) Poll(ctx context.Context, owner, id string, cfg ConfigValue) ([]json.RawMessage, error) {
	x, err := s.lookup(owner, id, cfg)
	if err != nil {
		return nil, err
	}
	if err := x.acquire(ctx); err != nil {
		return nil, err
	}
	defer func() { <-x.gate }()
	var response struct {
		Key  string   `json:"aes_key"`
		Data []string `json:"data"`
	}
	q := url.Values{"id": {x.id}, "secret": {x.secret}}
	if err := s.request(ctx, cfg, "GET", "/poll?"+q.Encode(), nil, &response); err != nil {
		return nil, err
	}
	result := []json.RawMessage{}
	if len(response.Data) == 0 {
		return result, nil
	}
	encryptedKey, err := base64.StdEncoding.DecodeString(response.Key)
	if err != nil {
		return nil, errors.New("invalid DNSLog encryption key")
	}
	key, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, x.key, encryptedKey, nil)
	if err != nil {
		return nil, errors.New("cannot decrypt DNSLog encryption key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.New("invalid DNSLog AES key")
	}
	for _, encoded := range response.Data {
		b, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(b) < aes.BlockSize {
			return nil, errors.New("invalid DNSLog ciphertext")
		}
		plain := make([]byte, len(b)-aes.BlockSize)
		cipher.NewCTR(block, b[:aes.BlockSize]).XORKeyStream(plain, b[aes.BlockSize:])
		var item struct {
			UniqueID string `json:"unique-id"`
		}
		if json.Unmarshal(plain, &item) != nil {
			return nil, errors.New("invalid DNSLog interaction")
		}
		if item.UniqueID == strings.SplitN(x.domain, ".", 2)[0] {
			result = append(result, json.RawMessage(plain))
		}
	}
	return result, nil
}

// Close deregisters the allocation of owner from the platform and drops its
// local handle.
func (s *Service) Close(ctx context.Context, owner, id string, cfg ConfigValue) error {
	x, err := s.lookup(owner, id, cfg)
	if err != nil {
		return err
	}
	if err := x.acquire(ctx); err != nil {
		return err
	}
	defer func() { <-x.gate }()
	if err := s.request(ctx, cfg, "POST", "/deregister", map[string]string{"correlation-id": x.id, "secret-key": x.secret}, nil); err != nil {
		return err
	}
	x.closed = true
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
	return nil
}

// Update makes cfg the current configuration after persist stored it. persist
// runs under the lock Create takes, so a stored change and the invalidation of
// the allocations made with the previous configuration cannot interleave with a
// registration; it returns the configuration that was current before. When
// persist fails nothing changes.
func (s *Service) Update(cfg ConfigValue, persist func() (previous ConfigValue, err error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := persist()
	if err != nil {
		return err
	}
	if cfg != old {
		clear(s.sessions)
	}
	s.config = &cfg
	return nil
}

// Forget drops the local handle of an allocation without a provider request.
func (s *Service) Forget(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

// SettingConfig is the key of the stored setting that holds the DNSLog
// configuration, as a JSON ConfigValue.
const SettingConfig = "dnslog_config"

// Control sees the resolved socket address, including a changed/rebound DNS answer.
// Private LAN services remain supported. The explicit opt-out exempts only loopback.
func dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return errors.New("invalid DNSLog dial address")
	}
	ip = ip.Unmap()
	if ip.Zone() != "" {
		return errors.New("DNSLog address zones are not supported")
	}
	local := os.Getenv("ARTEX_DNSLOG_ALLOW_LOCAL")
	if ip.IsLoopback() && (local == "1" || strings.EqualFold(local, "true")) {
		return nil
	}
	blocked := ip.Zone() != "" || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified()
	// 0.0.0.0/8 is this host or this network, not only 0.0.0.0, and 240.0.0.0/4
	// is reserved (it ends with the broadcast address). 6to4 (2002::/16) and
	// the protocol assignments block with Teredo (2001::/23) carry an IPv4
	// address this check would not see.
	for _, prefix := range []string{"0.0.0.0/8", "240.0.0.0/4", "2002::/16", "2001::/23", "100.100.100.200/32", "168.63.129.16/32", "fd00:ec2::254/128", "fd20:ce::254/128", "64:ff9b::/96", "64:ff9b:1::/48"} {
		blocked = blocked || netip.MustParsePrefix(prefix).Contains(ip)
	}
	if blocked {
		return errors.New("DNSLog destination is loopback, metadata or a reserved address")
	}
	return nil
}

// PollSummary bounds what reaches the model: provider payloads can contain
// megabytes of raw HTTP. It keeps model output bounded and reports omissions
// rather than mistaking an empty excerpt for no callbacks.
func PollSummary(events []json.RawMessage) map[string]any {
	items := []map[string]string{}
	remaining, truncated := 24<<10, false
	for _, raw := range events {
		var event map[string]json.RawMessage
		if json.Unmarshal(raw, &event) != nil {
			continue
		}
		item := map[string]string{}
		for _, key := range []string{"protocol", "unique-id", "timestamp", "remote-address", "raw-request", "raw-response"} {
			var value string
			if json.Unmarshal(event[key], &value) != nil {
				continue
			}
			if len(value) > 1024 {
				value = value[:1024]
				truncated = true
			}
			item[key] = value
		}
		encoded, _ := json.Marshal(item)
		if len(encoded) > remaining || len(items) >= 16 {
			truncated = true
			break
		}
		remaining -= len(encoded)
		items = append(items, item)
	}
	return map[string]any{"interactions": items, "observed": len(events), "omitted": len(events) - len(items), "truncated": truncated}
}

// PublicConfig is cfg as the settings API shows it: the token is never
// returned, only whether one is set.
func PublicConfig(cfg ConfigValue) map[string]any {
	return map[string]any{"enabled": cfg.Enabled, "server": cfg.Server, "domain": cfg.Domain, "token_set": cfg.Token != ""}
}
