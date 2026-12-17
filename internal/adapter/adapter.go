// Package adapter enforces the boundary between native Lemonade API credentials
// and browser administration authorised by the front-end identity provider.
package adapter

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Streaming-Tech/lemongate/internal/origin"
)

type Config struct {
	Version      string
	Upstream     string
	Origin       string
	Aliases      []string
	AdminKeyFile string
	CAFile       string
}

type Handler struct {
	upstream  *url.URL
	origin    string
	origins   map[string]string
	adminFile string
	caFile    string
	client    *http.Client
	proxy     *httputil.ReverseProxy
	keys      *keyCache
	releases  *releaseChecker
}

func New(c Config) (*Handler, error) {
	upstream, err := url.Parse(c.Upstream)
	if err != nil || upstream.Host == "" || (upstream.Scheme != "http" && upstream.Scheme != "https") || upstream.User != nil || upstream.RawQuery != "" || upstream.Fragment != "" || (upstream.Path != "" && upstream.Path != "/") {
		return nil, errors.New("upstream must be an HTTP(S) origin without credentials or path")
	}
	primary, err := origin.Normalize(c.Origin)
	if err != nil {
		return nil, fmt.Errorf("public origin: %w", err)
	}
	origins := make(map[string]string, len(c.Aliases)+1)
	for _, raw := range append([]string{c.Origin}, c.Aliases...) {
		normalised, e := origin.Normalize(raw)
		if e != nil {
			return nil, fmt.Errorf("public origin: %w", e)
		}
		if _, exists := origins[normalised]; exists {
			return nil, errors.New("duplicate public origin")
		}
		u, _ := url.Parse(normalised)
		origins[normalised] = u.Host
	}
	if c.AdminKeyFile == "" || c.CAFile == "" {
		return nil, errors.New("admin key and CA file paths are required")
	}
	h := &Handler{upstream: upstream, origin: primary, origins: origins, adminFile: c.AdminKeyFile, caFile: c.CAFile, keys: newKeyCache()}
	if _, err := h.adminKey(); err != nil {
		return nil, err
	}
	h.releases = newReleaseChecker(c.Version)
	transport := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext, ForceAttemptHTTP2: true, MaxIdleConns: 32, MaxIdleConnsPerHost: 16, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 0, ExpectContinueTimeout: time.Second}
	h.client = &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	h.proxy = &httputil.ReverseProxy{Transport: transport, Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(upstream)
		selected := p.In.Context().Value(originContextKey{}).(string)
		p.Out.Host = h.origins[selected]
		// No caller identity or gateway cookies are part of Lemonade authentication.
		stripIdentity(p.Out.Header)
		if browserDocument(p.Out) {
			p.Out.Header.Set("Accept-Encoding", "identity")
			p.Out.Header.Del("If-None-Match")
			p.Out.Header.Del("If-Modified-Since")
		}
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, e error) {
		fail(w, http.StatusBadGateway, "upstream unavailable")
	}, ModifyResponse: func(r *http.Response) error {
		r.Header.Del("Set-Cookie")
		entry, machine := r.Request.Context().Value(machineKeyContextKey{}).(*verifiedKey)
		if machine && r.StatusCode == http.StatusUnauthorized {
			h.keys.response(entry, r.StatusCode)
		}
		if loc := r.Header.Get("Location"); loc != "" {
			u, e := url.Parse(loc)
			if e != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(loc, "//") {
				return errors.New("upstream redirect rejected")
			}
		}
		if machine && r.StatusCode != http.StatusUnauthorized {
			h.keys.response(entry, r.StatusCode)
		}
		return injectSessionMenu(r)
	}}
	return h, nil
}

type originContextKey struct{}

// selectedOrigin binds the proxy's fixed site origin to the request authority.
// Browser Origin is checked separately so two configured aliases cannot become
// a cross-origin privilege bypass. The Unix socket is the trusted proxy boundary.
func (h *Handler) selectedOrigin(r *http.Request) (string, bool) {
	selected := h.origin
	values := r.Header.Values("X-Lemongate-Origin")
	if len(values) == 0 {
		if len(h.origins) != 1 {
			return "", false
		}
	} else if len(values) != 1 {
		return "", false
	} else {
		selected = values[0]
	}
	if _, ok := h.origins[selected]; !ok {
		return "", false
	}
	hostOrigin, err := origin.Normalize("https://" + r.Host)
	if err != nil || hostOrigin != selected {
		return "", false
	}
	return selected, true
}

func (h *Handler) adminKey() (string, error) {
	b, err := os.ReadFile(h.adminFile)
	if err != nil {
		return "", errors.New("read admin key file")
	}
	key := strings.TrimSpace(string(b))
	if len(key) < 16 || strings.ContainsAny(key, "\r\n\x00\t ") {
		return "", errors.New("admin key must contain at least 16 non-whitespace characters")
	}
	return key, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !canonical(r.URL) {
		fail(w, 400, "non-canonical request path")
		return
	}
	selected, ok := h.selectedOrigin(r)
	if !ok {
		fail(w, 403, "untrusted request origin")
		return
	}
	if len(r.Header.Values("Origin")) > 1 {
		fail(w, 403, "ambiguous request origin")
		return
	}
	r = r.WithContext(context.WithValue(r.Context(), originContextKey{}, selected))
	mode := r.Header.Get("X-Lemongate-Mode")
	if len(r.Header.Values("X-Lemongate-Mode")) != 1 || (mode != "browser" && mode != "api" && mode != "certificate") {
		fail(w, 403, "untrusted request mode")
		return
	}
	if mode == "certificate" {
		// Only this fixed public certificate may bypass browser/API authentication.
		if r.URL.Path != "/_lemongate/ca.crt" {
			fail(w, http.StatusForbidden, "public certificate route only")
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		h.certificate(w)
		return
	}
	if mode == "api" {
		// Lemonade exposes the same inference API under both public prefixes.
		// Validate the original URL above before changing its routing path.
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			r = r.Clone(r.Context())
			r.URL.Path = strings.TrimPrefix(r.URL.Path, "/api")
		}
		h.machine(w, r)
		return
	}
	if len(r.Header.Values("Authorization")) != 0 {
		fail(w, 401, "explicit API credentials cannot use browser authentication")
		return
	}
	if r.Header.Get("Origin") != "" && r.Header.Get("Origin") != selected {
		fail(w, 403, "origin not allowed")
		return
	}
	if (unsafe(r.Method) || isWebSocket(r)) && r.Header.Get("Origin") != selected {
		fail(w, 403, "same-origin request required")
		return
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" {
		fail(w, 403, "cross-site request rejected")
		return
	}
	switch r.URL.Path {
	case "/_lemongate/connection":
		if r.Method != http.MethodGet {
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		_, fingerprint, err := h.root()
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "public CA certificate unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		json.NewEncoder(w).Encode(map[string]string{"fingerprint": fingerprint})
		return
	case "/_lemongate/version":
		if r.Method != http.MethodGet {
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		json.NewEncoder(w).Encode(h.releases.status(r.Context()))
		return
	case "/_lemongate/session.js", "/_lemongate/session.css", "/_lemongate/console.js", "/_lemongate/connect.js":
		serveSessionAsset(w, r)
		return
	case "/_lemongate/connect":
		if r.Method != "GET" {
			fail(w, 405, "method not allowed")
			return
		}
		h.connect(w, r)
		return
	case "/_lemongate/ca.crt":
		if r.Method != "GET" {
			fail(w, 405, "method not allowed")
			return
		}
		h.certificate(w)
		return
	case "/_lemongate/health":
		if r.Method != "GET" {
			fail(w, 405, "method not allowed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{\"status\":\"ok\"}\n")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/_lemongate/") {
		fail(w, 404, "not found")
		return
	}
	key, err := h.adminKey()
	if err != nil {
		fail(w, 503, "admin credentials unavailable")
		return
	}
	out := r.Clone(context.WithValue(r.Context(), browserContextKey{}, true))
	out.URL = cloneURL(r.URL)
	q, e := url.ParseQuery(out.URL.RawQuery)
	if e != nil {
		fail(w, 400, "invalid query")
		return
	}
	for k := range q {
		if credentialQuery(k) {
			q.Del(k)
		}
	}
	out.URL.RawQuery = q.Encode()
	out.Header.Set("Authorization", "Bearer "+key)
	cleanProtocols(out.Header)
	h.proxy.ServeHTTP(w, out)
}

func (h *Handler) machine(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") || strings.TrimSpace(strings.TrimPrefix(auth[0], "Bearer ")) == "" || strings.ContainsAny(strings.TrimPrefix(auth[0], "Bearer "), "\r\n\t ,") {
		fail(w, 401, "a native Lemonade Bearer key is required")
		return
	}
	if r.Header.Get("Origin") != "" && r.Header.Get("Origin") != r.Context().Value(originContextKey{}).(string) {
		fail(w, 403, "origin not allowed")
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, 400, "invalid query")
		return
	}
	for k := range q {
		if credentialQuery(k) {
			fail(w, 400, "use the Authorization header for API credentials")
			return
		}
	}
	if !allowed(r.Method, r.URL.Path, isWebSocket(r)) {
		fail(w, 403, "route requires browser administration")
		return
	}
	entry, status, message := h.verifyMachineKey(r.Context(), strings.TrimPrefix(auth[0], "Bearer "))
	if status != 0 {
		fail(w, status, message)
		return
	}
	out := r.Clone(context.WithValue(r.Context(), machineKeyContextKey{}, entry))
	out.URL = cloneURL(r.URL)
	cleanProtocols(out.Header)
	h.proxy.ServeHTTP(w, out)
}

func allowed(method, p string, ws bool) bool {
	if ws {
		return method == "GET" && p == "/v1/realtime"
	}
	if p == "/metrics" {
		return method == "GET" || method == "HEAD"
	}
	if method == "GET" {
		if p == "/v1/models" || p == "/v1/stats" || p == "/api/tags" || p == "/api/ps" || p == "/api/version" {
			return true
		}
		if strings.HasPrefix(p, "/v1/models/") {
			return strings.Count(strings.TrimPrefix(p, "/v1/models/"), "/") == 0 && len(p) > len("/v1/models/")
		}
		return false
	}
	if method != "POST" {
		return false
	}
	switch p {
	case "/v1/chat/completions", "/v1/completions", "/v1/embeddings", "/v1/responses", "/v1/messages", "/v1/audio/transcriptions", "/v1/audio/speech", "/v1/images/generations", "/v1/images/edits", "/api/chat", "/api/generate", "/api/embed", "/api/embeddings", "/api/show":
		return true
	}
	return false
}
func canonical(u *url.URL) bool {
	return u.RawPath == "" && !strings.ContainsAny(u.Path, "\\\x00%") && u.Path != "" && strings.HasPrefix(u.Path, "/") && path.Clean(u.Path) == u.Path && !strings.Contains(u.Path, "//")
}
func unsafe(method string) bool { return method != "GET" && method != "HEAD" && method != "OPTIONS" }
func isWebSocket(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}
func credentialQuery(k string) bool {
	switch strings.ToLower(k) {
	case "api_key", "apikey", "token", "access_token", "authorization":
		return true
	}
	return false
}
func cleanProtocols(h http.Header) {
	var safe []string
	for _, v := range h.Values("Sec-Websocket-Protocol") {
		for _, p := range strings.Split(v, ",") {
			p = strings.TrimSpace(p)
			if p == "realtime" {
				safe = append(safe, p)
			}
		}
	}
	h.Del("Sec-Websocket-Protocol")
	if len(safe) > 0 {
		h.Set("Sec-Websocket-Protocol", strings.Join(safe, ", "))
	}
}
func stripIdentity(h http.Header) {
	for k := range h {
		l := strings.ToLower(k)
		if l == "cookie" || l == "forwarded" || l == "x-real-ip" || strings.HasPrefix(l, "x-forwarded-") || strings.HasPrefix(l, "x-auth") || strings.HasPrefix(l, "x-user") || strings.HasPrefix(l, "x-lemongate-") || l == "remote-user" || l == "proxy-authorization" {
			h.Del(k)
		}
	}
}
func cloneURL(u *url.URL) *url.URL { v := *u; return &v }
func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": message})
}

func (h *Handler) root() ([]byte, string, error) {
	b, e := os.ReadFile(h.caFile)
	if e != nil {
		return nil, "", e
	}
	block, rest := pem.Decode(b)
	if block == nil || block.Type != "CERTIFICATE" || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, "", errors.New("invalid public root")
	}
	cert, e := x509.ParseCertificate(block.Bytes)
	if e != nil || !cert.IsCA {
		return nil, "", errors.New("invalid CA certificate")
	}
	sum := sha256.Sum256(cert.Raw)
	encoded := strings.ToUpper(hex.EncodeToString(sum[:]))
	var groups []string
	for i := 0; i < len(encoded); i += 2 {
		groups = append(groups, encoded[i:i+2])
	}
	return pem.EncodeToMemory(block), strings.Join(groups, ":"), nil
}
func (h *Handler) certificate(w http.ResponseWriter) {
	b, _, e := h.root()
	if e != nil {
		fail(w, 503, "public CA certificate unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="lemongate-root.crt"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}
func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	_, fingerprint, e := h.root()
	if e != nil {
		fail(w, 503, "public CA certificate unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	page.Execute(w, struct{ Origin, Fingerprint string }{r.Context().Value(originContextKey{}).(string), fingerprint})
}

var page = template.Must(template.New("connect").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Connect a harness · LemonGate</title><style>:root{color-scheme:light dark;font:16px/1.65 system-ui,sans-serif;background:light-dark(#faf9ef,#171a12);color:light-dark(#253022,#e8eddd)}body{max-width:820px;margin:5vh auto;padding:24px}a{color:light-dark(#436720,#d4e681)}h1{font-size:clamp(2rem,6vw,3.2rem);line-height:1.1;letter-spacing:-.04em}h2{font-size:1.2rem}section{background:light-dark(#fffef8,#22271b);border:1px solid light-dark(#dce1ce,#404731);border-radius:18px;padding:24px;margin:20px 0}pre,code{font-family:ui-monospace,monospace}pre{padding:16px;border-radius:9px;background:light-dark(#eef1e4,#15190f);overflow:auto;white-space:pre-wrap;word-break:break-all}small{opacity:.75}.download{display:inline-block;background:#d8e889;color:#23301c;padding:9px 18px;border-radius:9px;font-weight:650;text-decoration:none}nav{display:flex;gap:20px}.badge{letter-spacing:.12em;font-size:.8rem;font-weight:700}</style><nav><strong>LemonGate</strong><a href="/">Lemonade</a><a href="/auth/logout">Sign out</a></nav><p class="badge">YOUR MODELS. YOUR NETWORK.</p><h1>Connect a harness.</h1><p>Trust this server once, then use your native Lemonade API key. No second harness login or replacement key.</p><section><h2>1 · Trust your server</h2><p>Download the public CA certificate below, or open the green corner leaf → Connect a harness for the guided client setup. If your browser shows a certificate warning, verify the server’s identity over a trusted channel before entering credentials or installing its CA. Shell export is an optional fallback; see the <a href="https://streaming-tech.github.io/lemongate/docs/troubleshooting/#export-the-ca-over-ssh-fallback">SSH export guide</a>.</p><a class="download" href="/_lemongate/ca.crt">Download public CA certificate</a><p><small>SHA-256 fingerprint</small></p><pre>{{.Fingerprint}}</pre><p>The certificate is public. It grants no access to models. Never share a CA private key or disable TLS verification.</p></section><section><h2>2 · Configure your harness</h2><p>OpenAI-compatible base URL</p><pre>{{.Origin}}/v1</pre><p>Use your existing Lemonade key in the harness API-key setting. For a process that supports these CA environment variables:</p><pre># Node / Bun (verify your runtime's CA support)
export NODE_EXTRA_CA_CERTS="$PWD/lemongate-root.crt"
# Python clients using HTTPX
export SSL_CERT_FILE="$PWD/lemongate-root.crt"</pre><p>For system trust, review and run the command for your laptop (administrator access may be required). Browser trust can differ from your harness runtime.</p><pre># Fedora / RHEL
sudo cp lemongate-root.crt /etc/pki/ca-trust/source/anchors/
sudo update-ca-trust
# Debian / Ubuntu
sudo cp lemongate-root.crt /usr/local/share/ca-certificates/
sudo update-ca-certificates
# macOS
sudo security add-trusted-cert -d -r trustRoot \
  -k /Library/Keychains/System.keychain lemongate-root.crt
# Windows — elevated PowerShell
certutil -addstore Root .\lemongate-root.crt</pre><p></p></section><section><h2>3 · Check the connection</h2><p>Set <code>LEMONADE_API_KEY</code> privately in your shell, then list available models:</p><pre>curl --fail --cacert ./lemongate-root.crt \
  -H "Authorization: Bearer $LEMONADE_API_KEY" \
  '{{.Origin}}/v1/models'</pre><p>Inference and discovery are available to harnesses. Install, remove and configure models through your authenticated Lemonade browser session.</p></section><small>LemonGate protects the connection; Lemonade validates your API key.</small></html>`))

// Close releases idle transport connections during shutdown.
func (h *Handler) Close() {
	h.client.CloseIdleConnections()
	h.releases.client.CloseIdleConnections()
}

// Validate reports whether the configured upstream rejects an anonymous client.
func (h *Handler) Validate(ctx context.Context) error {
	u := *h.upstream
	u.Path = "/v1/models"
	r, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	resp, e := h.client.Do(r)
	if e != nil {
		return fmt.Errorf("check upstream authentication: %w", e)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		return errors.New("upstream does not require a native API key")
	}
	return nil
}
