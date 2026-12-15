package httpapi

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Autumn-27/artex/internal/agent"
	"github.com/Autumn-27/artex/internal/security/intercept"
)

const maxModelRedirects = 5

// LLMPrivateEndpointsEnv is an opt-in comma-separated allow-list of exact
// host:port entries (for example "127.0.0.1:11434,host.docker.internal:11434")
// that POST /api/llm/models may contact on loopback or private addresses.
// Unset or empty enforces the strict public-only policy.
const LLMPrivateEndpointsEnv = "ARTEX_LLM_PRIVATE_ENDPOINTS"

type modelURLRefusalError struct {
	msg string
}

func (e *modelURLRefusalError) Error() string { return e.msg }

func normalizeModelHost(host string) (kind, normalized string, ok bool) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", "", false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return intercept.TargetIP, addr.Unmap().WithZone("").String(), true
	}
	t, ok := intercept.NormalizeTarget(host)
	if !ok || t.Kind == intercept.TargetCIDR || t.Host == "" {
		return "", "", false
	}
	return t.Kind, t.Host, true
}

func urlEffectivePort(u *url.URL) (int, bool) {
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return 0, false
		}
		return n, true
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return 80, true
	case "https":
		return 443, true
	default:
		return 0, false
	}
}

func parsePrivateModelEndpoints(raw string) map[string]bool {
	out := map[string]bool{}
	for entry := range strings.SplitSeq(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		host, portStr, err := net.SplitHostPort(entry)
		if err != nil {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		_, normHost, ok := normalizeModelHost(host)
		if !ok {
			continue
		}
		out[net.JoinHostPort(normHost, strconv.Itoa(port))] = true
	}
	return out
}

func sameRedirectHost(a, b *url.URL) bool {
	ha := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a.Hostname())), ".")
	hb := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(b.Hostname())), ".")
	return ha != "" && ha == hb
}

// modelEmbeddedIPv4 returns the IPv4 address a NAT64 or 6to4 address embeds.
func modelEmbeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	b := addr.As16()
	switch {
	case modelNAT64Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte(b[12:16])), true
	case model6to4Prefix.Contains(addr):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	}
	return netip.Addr{}, false
}

func prefixesContain(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) isBlockedModelAddr(addr netip.Addr, allowPrivate bool) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap().WithZone("")
	if v4, ok := modelEmbeddedIPv4(addr); ok {
		addr = v4
	}
	if s != nil && s.allowLoopbackModels && addr.IsLoopback() {
		return false
	}
	shared := prefixesContain(modelSharedPrefixes, addr)
	if !intercept.IsNonPublicAddr(addr) && !shared && !prefixesContain(modelReservedPrefixes, addr) {
		return false
	}
	if allowPrivate {
		// Allow-listed self-hosted endpoints may resolve to loopback, RFC1918 /
		// unique-local private addresses, or the shared ranges above, but never
		// link-local, unspecified, multicast, reserved, or instance-metadata
		// addresses (such as 169.254.169.254, 100.100.100.200 or fd00:ec2::254).
		if addr.IsLoopback() {
			return false
		}
		if (addr.IsPrivate() || shared) && intercept.ValidateExemptionHost(addr.String()) == nil {
			return false
		}
	}
	return true
}

func (s *Server) lookupModelIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if s != nil && s.modelLookupIP != nil {
		return s.modelLookupIP(ctx, host)
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

type modelURLGuard struct {
	s                *Server
	privateEndpoints map[string]bool
	mu               sync.Mutex
	allowedDialAddrs map[string]bool
}

func newModelURLGuard(s *Server) *modelURLGuard {
	return &modelURLGuard{
		s:                s,
		privateEndpoints: parsePrivateModelEndpoints(os.Getenv(LLMPrivateEndpointsEnv)),
	}
}

func (g *modelURLGuard) allowDialAddr(addr netip.Addr, port int) {
	if !addr.IsValid() || port < 1 || port > 65535 {
		return
	}
	key := net.JoinHostPort(addr.Unmap().WithZone("").String(), strconv.Itoa(port))
	g.mu.Lock()
	if g.allowedDialAddrs == nil {
		g.allowedDialAddrs = map[string]bool{}
	}
	g.allowedDialAddrs[key] = true
	g.mu.Unlock()
}

func (g *modelURLGuard) isAllowedDialAddr(addr netip.Addr, port string) bool {
	key := net.JoinHostPort(addr.Unmap().WithZone("").String(), port)
	g.mu.Lock()
	ok := g.allowedDialAddrs[key]
	g.mu.Unlock()
	return ok
}

func (g *modelURLGuard) blockDial(_, address string, _ syscall.RawConn) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return &modelURLRefusalError{msg: "target address is not allowed"}
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return &modelURLRefusalError{msg: "target address is not allowed"}
	}
	allowPrivate := g.isAllowedDialAddr(addr, port)
	if g.s.isBlockedModelAddr(addr, allowPrivate) {
		return &modelURLRefusalError{msg: "target address is not allowed"}
	}
	return nil
}

// validateURL validates a base_url candidate, proxy URL, or redirect target for
// POST /api/llm/models. Only http and https URLs are permitted; hosts must
// resolve strictly to public addresses unless their exact host:port is listed
// in ARTEX_LLM_PRIVATE_ENDPOINTS. Errors never include resolved IP addresses.
func (g *modelURLGuard) validateURL(ctx context.Context, rawURL, role string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("invalid %s URL", role)}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL must use http or https", role)}
	}
	if u.Opaque != "" {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("invalid %s URL", role)}
	}
	port, ok := urlEffectivePort(u)
	if !ok {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("invalid %s URL", role)}
	}
	kind, normHost, ok := normalizeModelHost(u.Hostname())
	if !ok {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("invalid %s URL host", role)}
	}
	hostPort := net.JoinHostPort(normHost, strconv.Itoa(port))
	allowPrivate := g.privateEndpoints[hostPort]

	if kind == intercept.TargetIP {
		addr, err := netip.ParseAddr(normHost)
		if err != nil || g.s.isBlockedModelAddr(addr, allowPrivate) {
			return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL host is not allowed", role)}
		}
		if allowPrivate {
			g.allowDialAddr(addr, port)
		}
		return u, nil
	}
	if !allowPrivate && !(g.s != nil && g.s.allowLoopbackModels) && (normHost == "localhost" || strings.HasSuffix(normHost, ".localhost")) {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL host is not allowed", role)}
	}
	addrs, err := g.s.lookupModelIPs(ctx, normHost)
	if err != nil || len(addrs) == 0 {
		return nil, &modelURLRefusalError{msg: fmt.Sprintf("failed to resolve %s host", role)}
	}
	for _, addr := range addrs {
		if g.s.isBlockedModelAddr(addr, allowPrivate) {
			return nil, &modelURLRefusalError{msg: fmt.Sprintf("%s URL host is not allowed", role)}
		}
	}
	if allowPrivate {
		for _, addr := range addrs {
			g.allowDialAddr(addr, port)
		}
	}
	return u, nil
}

// allowDefaultOllama lets the guard dial the exact host:port of the built-in
// Ollama default. That URL is code-owned, not caller input: caller-supplied
// URLs are not relaxed.
func (g *modelURLGuard) allowDefaultOllama() {
	if du, err := url.Parse(agent.DefaultOllamaBaseURL); err == nil {
		if addr, err := netip.ParseAddr(du.Hostname()); err == nil {
			if port, ok := urlEffectivePort(du); ok {
				g.allowDialAddr(addr, port)
			}
		}
	}
}

// CheckRedirect is the CheckRedirect of a client dialing through the guard:
// each redirect target is validated like the original URL. With an HTTP proxy
// the proxy fetches the target itself, so the dial guard alone would not see it.
func (g *modelURLGuard) CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxModelRedirects {
		return &modelURLRefusalError{msg: "too many redirects"}
	}
	if len(via) > 0 {
		prev := via[len(via)-1].URL
		prevScheme := strings.ToLower(prev.Scheme)
		nextScheme := strings.ToLower(req.URL.Scheme)
		if nextScheme != prevScheme {
			if !(prevScheme == "http" && nextScheme == "https" && sameRedirectHost(prev, req.URL)) {
				return &modelURLRefusalError{msg: "redirect scheme change is not allowed"}
			}
		}
	}
	if _, err := g.validateURL(req.Context(), req.URL.String(), "redirect"); err != nil {
		return err
	}
	return nil
}

func (p sameOriginModelRedirects) CheckRedirect(req *http.Request, via []*http.Request) error {
	if origin := via[0].URL; !strings.EqualFold(req.URL.Scheme, origin.Scheme) || !strings.EqualFold(req.URL.Host, origin.Host) {
		return http.ErrUseLastResponse
	}
	return p.guard.CheckRedirect(req, via)
}

// modelTransport returns a transport that dials through the guard (every
// connection, to the target or to the proxy, is checked on the address it
// connects to), never reads the *_PROXY environment, and uses proxyURL when
// non-nil. Shared by POST /api/llm/models and POST /api/llm/test.
func (s *Server) modelTransport(guard *modelURLGuard, proxyURL *url.URL) *http.Transport {
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.Proxy = nil
	if proxyURL != nil {
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	if s.modelRootCAs != nil {
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{}
		} else {
			transport.TLSClientConfig = transport.TLSClientConfig.Clone()
		}
		transport.TLSClientConfig.RootCAs = s.modelRootCAs
	}
	dialCtx := (&net.Dialer{Timeout: 10 * time.Second, Control: guard.blockDial}).DialContext
	if s.modelDialContext != nil {
		dialCtx = s.modelDialContext
	}
	transport.DialContext = dialCtx
	return transport
}

// isDefaultOllama reports whether cfg is an Ollama config on the built-in
// default URL, which an empty base URL becomes. That URL is code-owned.
func isDefaultOllama(cfg agent.Config) bool {
	base := strings.TrimSpace(cfg.BaseURL)
	return cfg.Format == agent.FormatOllama && (base == "" || base == agent.DefaultOllamaBaseURL)
}

// checkModelRoute applies the connection test's checks to the endpoint and
// proxy of a model config that is about to be saved: both must pass the model
// URL guard, except the built-in Ollama default.
func (s *Server) checkModelRoute(ctx context.Context, cfg agent.Config) error {
	guard := newModelURLGuard(s)
	if p := strings.TrimSpace(cfg.Proxy); p != "" {
		if _, err := guard.validateURL(ctx, p, "proxy"); err != nil {
			return err
		}
	}
	if isDefaultOllama(cfg) || strings.TrimSpace(cfg.BaseURL) == "" {
		return nil
	}
	_, err := guard.validateURL(ctx, cfg.BaseURL, "endpoint")
	return err
}

// guardModelConfig returns cfg with an HTTP client that goes through the model
// URL guard like the connection test's: the proxy and each request URL are
// validated before the request is sent, every connection is checked on the
// address it dials (a name that later resolves to a refused address is still
// refused), and a redirect is validated and must stay on the configured origin.
// Every completion provider the server builds uses it, so a stored profile the
// guard refuses gets no request, and no key, at run time.
func (s *Server) guardModelConfig(cfg agent.Config) agent.Config {
	guard := newModelURLGuard(s)
	checkURL := true
	if isDefaultOllama(cfg) {
		guard.allowDefaultOllama()
		checkURL = false
	}
	proxy := strings.TrimSpace(cfg.Proxy)
	var proxyURL *url.URL
	if u, err := url.Parse(proxy); proxy != "" && err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		proxyURL = u
	}
	cfg.HTTPTransport = &guardedModelTransport{guard: guard, base: s.modelTransport(guard, proxyURL), proxy: proxy, checkURL: checkURL}
	cfg.RedirectPolicy = sameOriginModelRedirects{guard: guard}
	return cfg
}

// guardedModelTransport validates the proxy and the request URL with the guard
// before each request (a refused proxy, SOCKS5 included, refuses every request).
type guardedModelTransport struct {
	guard    *modelURLGuard
	base     *http.Transport
	proxy    string
	checkURL bool
}

func (t *guardedModelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	refuse := func(err error) (*http.Response, error) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	if t.proxy != "" {
		if _, err := t.guard.validateURL(req.Context(), t.proxy, "proxy"); err != nil {
			return refuse(err)
		}
	}
	if t.checkURL {
		if _, err := t.guard.validateURL(req.Context(), req.URL.String(), "endpoint"); err != nil {
			return refuse(err)
		}
	}
	return t.base.RoundTrip(req)
}

// sameOriginModelRedirects keeps the model client's own rule, a hop that
// leaves the configured origin is returned as the final response so the
// credentials are not replayed there, and validates the others with the guard.
type sameOriginModelRedirects struct{ guard *modelURLGuard }

// Ranges that are not public Internet addresses and that
// intercept.IsNonPublicAddr does not cover. The shared ones are in use on
// private networks (overlay networks, fake-IP resolvers), so an allow-listed
// endpoint may sit there; the reserved ones are never a model endpoint.
var (
	modelSharedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT (RFC 6598)
		netip.MustParsePrefix("198.18.0.0/15"), // benchmarking (RFC 2544)
	}
	modelReservedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("192.0.0.0/24"), // IETF protocol assignments (RFC 6890)
		netip.MustParsePrefix("240.0.0.0/4"),  // reserved, and the limited broadcast address
	}
	// IPv6 prefixes whose addresses reach the IPv4 host they embed. A DNS64
	// resolver answers with NAT64 addresses for every IPv4-only name, so the
	// prefixes are not blocked as a whole: the embedded address is judged.
	modelNAT64Prefix = netip.MustParsePrefix("64:ff9b::/96") // the low 32 bits name an IPv4 host
	model6to4Prefix  = netip.MustParsePrefix("2002::/16")    // bits 16 to 47 name an IPv4 host
)
