package adapter

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const admin = "admin-super-secret-value"
const native = "native-lemonade-secret"

func setup(t *testing.T, upstream http.HandlerFunc) (*Handler, string) {
	t.Helper()
	return setupAliases(t, upstream, nil)
}
func setupAliases(t *testing.T, upstream http.HandlerFunc, aliases []string) (*Handler, string) {
	t.Helper()
	s := httptest.NewServer(upstream)
	t.Cleanup(s.Close)
	d := t.TempDir()
	key := filepath.Join(d, "admin")
	os.WriteFile(key, []byte(admin), 0600)
	ca := filepath.Join(d, "root.crt")
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test root"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	b, _ := x509.CreateCertificate(rand.Reader, cert, cert, &priv.PublicKey, priv)
	os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b}), 0600)
	h, e := New(Config{Upstream: s.URL, Origin: "https://lemongate.test:8443", Aliases: aliases, AdminKeyFile: key, CAFile: ca})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(h.Close)
	return h, d
}
func request(h *Handler, method, p, mode, auth, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, p, nil)
	r.Host = strings.TrimPrefix(h.origin, "https://")
	if mode != "" {
		r.Header.Set("X-Lemongate-Mode", mode)
	}
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func protected(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+native {
		w.WriteHeader(401)
		return
	}
	io.WriteString(w, "native accepted")
}
func TestNativeKeyPassesWithoutGatewayIdentity(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(401)
			return
		}
		for _, k := range []string{"Cookie", "X-Auth-User", "X-Forwarded-For", "X-Lemongate-Mode"} {
			if r.Header.Get(k) != "" {
				t.Errorf("leaked %s", k)
			}
		}
		protected(w, r)
	})
	r := httptest.NewRequest("GET", "/v1/models", nil)
	r.Host = "lemongate.test:8443"
	r.Header.Set("X-Lemongate-Mode", "api")
	r.Header.Set("Authorization", "Bearer "+native)
	r.Header.Set("Cookie", "gateway=privileged")
	r.Header.Set("X-Auth-User", "admin")
	r.Header.Set("X-Forwarded-For", "spoofed")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "native accepted" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestMachineKeyFailuresAndNoBrowserFallback(t *testing.T) {
	h, _ := setup(t, protected)
	for _, tc := range []struct {
		mode, key string
		want      int
	}{{"api", "", 401}, {"api", "Basic secret", 401}, {"api", "Bearer invalid", 401}, {"browser", "Bearer invalid", 401}, {"", "Bearer " + native, 403}, {"bogus", "", 403}} {
		w := request(h, "GET", "/v1/models", tc.mode, tc.key, "")
		if w.Code != tc.want {
			t.Errorf("%+v: %d", tc, w.Code)
		}
	}
}
func TestMissingUpstreamAuthenticationFailsClosed(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "unguarded") })
	w := request(h, "GET", "/v1/models", "api", "Bearer "+native, "")
	if w.Code != 503 {
		t.Fatalf("%d", w.Code)
	}
}
func TestManagementIsBrowserOnly(t *testing.T) {
	h, _ := setup(t, protected)
	for _, p := range []string{"/internal/set", "/v1/pull", "/v1/load", "/v1/delete", "/v1/install", "/v1/jobs", "/v1/models/test/options", "/mcp", "/logs/stream", "/_lemongate/connect", "/_lemongate/ca.crt"} {
		for _, m := range []string{"GET", "POST", "DELETE"} {
			if w := request(h, m, p, "api", "Bearer "+native, ""); w.Code != 403 {
				t.Errorf("%s %s: %d", m, p, w.Code)
			}
		}
	}
}
func TestBrowserAdminAndOrigin(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+admin {
			t.Error("admin key not supplied")
		}
		if r.Header.Get("Cookie") != "" {
			t.Error("cookie leaked")
		}
		if r.URL.Query().Get("api_key") != "" {
			t.Error("query credential leaked")
		}
		io.WriteString(w, "admin accepted")
	})
	for _, tc := range []struct {
		method, origin string
		want           int
	}{{"POST", "", 403}, {"POST", "https://evil.test", 403}, {"GET", "https://evil.test", 403}, {"POST", "https://lemongate.test:8443", 200}, {"GET", "", 200}} {
		w := request(h, tc.method, "/internal/set?api_key=not-admin", "browser", "", tc.origin)
		if w.Code != tc.want {
			t.Errorf("%+v: %d", tc, w.Code)
		}
	}
}
func TestAmbiguousPathsAndQueryCredentials(t *testing.T) {
	h, _ := setup(t, protected)
	for _, p := range []string{"/api/v1/../internal/set", "/api/v1/%6dodels", "/api/v1//models", "/api/v1/models?api_key=secret", "/v1/../internal/set", "//v1/models", "/v1/models/", "/v1/%6dodels", "/v1/models%2F..%2Finternal", "/v1/%252e%252e/internal", "/v1/models?api_key=secret", "/v1/models?access_token=secret"} {
		w := request(h, "GET", p, "api", "Bearer "+native, "")
		if w.Code != 400 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}
func TestPublicCAOnlyAndConnectPage(t *testing.T) {
	h, d := setup(t, protected)
	for _, p := range []string{"/_lemongate/connect", "/_lemongate/ca.crt"} {
		w := request(h, "GET", p, "browser", "", "")
		if w.Code != 200 {
			t.Fatalf("%s: %d", p, w.Code)
		}
		if strings.Contains(w.Body.String(), admin) {
			t.Fatal("admin key exposed")
		}
		if p == "/_lemongate/ca.crt" {
			b, _ := pem.Decode(w.Body.Bytes())
			if b == nil || b.Type != "CERTIFICATE" {
				t.Fatal("not a certificate")
			}
		}
	}
	os.WriteFile(filepath.Join(d, "root.crt"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("not-public")}), 0600)
	if w := request(h, "GET", "/_lemongate/ca.crt", "browser", "", ""); w.Code != 503 {
		t.Fatalf("private key accepted: %d", w.Code)
	}
}
func TestConnectionMetadata(t *testing.T) {
	h, d := setup(t, protected)
	w := request(h, "GET", "/_lemongate/connection", "browser", "", "")
	b, err := os.ReadFile(filepath.Join(d, "root.crt"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(b)
	digest := sha256.Sum256(block.Bytes)
	want := strings.ReplaceAll(fmt.Sprintf("% X", digest), " ", ":")
	var metadata map[string]string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &metadata) != nil || len(metadata) != 1 || metadata["fingerprint"] != want {
		t.Fatalf("incorrect public metadata: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("metadata may be cached")
	}
	if got := request(h, "POST", "/_lemongate/connection", "browser", "", h.origin); got.Code != 405 {
		t.Fatal(got.Code)
	}
	if got := request(h, "GET", "/_lemongate/connection", "api", "Bearer "+native, ""); got.Code != 403 {
		t.Fatal(got.Code)
	}
	if err := os.WriteFile(filepath.Join(d, "root.crt"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("private")}), 0600); err != nil {
		t.Fatal(err)
	}
	if got := request(h, "GET", "/_lemongate/connection", "browser", "", ""); got.Code != 503 {
		t.Fatal(got.Code)
	}
}

func TestHeaderAmbiguityAndRedirects(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(401)
			return
		}
		if r.UserAgent() == "LemonGate upstream-auth-check" {
			w.WriteHeader(200)
			return
		}
		w.Header().Set("Set-Cookie", "gateway=stolen; Domain=lemongate.test")
		w.Header().Set("Location", "https://evil.test/")
		w.WriteHeader(302)
	})
	r := httptest.NewRequest("GET", "/v1/models", nil)
	r.Host = "lemongate.test:8443"
	r.Header.Set("X-Lemongate-Mode", "api")
	r.Header.Add("Authorization", "Bearer "+native)
	r.Header.Add("Authorization", "Bearer other")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	w = request(h, "GET", "/v1/models", "api", "Bearer "+native, "")
	if w.Code != 502 || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("redirect/cookie escaped %d", w.Code)
	}
}
func TestStreamingFlushAndCancellation(t *testing.T) {
	for _, prefix := range []string{"/v1/", "/api/v1/"} {
		t.Run(prefix, func(t *testing.T) {
			started := make(chan struct{})
			cancelled := make(chan struct{})
			h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") == "" {
					w.WriteHeader(401)
					return
				}
				if r.URL.Path == "/v1/models" {
					w.WriteHeader(200)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: first\n\n")
				w.(http.Flusher).Flush()
				close(started)
				<-r.Context().Done()
				close(cancelled)
			})
			s := httptest.NewServer(h)
			defer s.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, _ := http.NewRequestWithContext(ctx, "POST", s.URL+prefix+"chat/completions", strings.NewReader(`{}`))
			r.Host = "lemongate.test:8443"
			r.Header.Set("X-Lemongate-Mode", "api")
			r.Header.Set("Authorization", "Bearer "+native)
			res, e := http.DefaultClient.Do(r)
			if e != nil {
				t.Fatal(e)
			}
			defer res.Body.Close()
			buf := make([]byte, 13)
			if _, e := io.ReadFull(res.Body, buf); e != nil {
				t.Fatal(e)
			}
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("stream buffered")
			}
			cancel()
			select {
			case <-cancelled:
			case <-time.After(time.Second):
				t.Fatal("upstream not cancelled")
			}

		})
	}
}

func TestNativeRotationAndAdminRotation(t *testing.T) {
	current := native
	h, d := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+current {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(200)
	})
	if w := request(h, "GET", "/v1/models", "api", "Bearer "+native, ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	current = "new-native-key-value"
	if w := request(h, "GET", "/v1/models", "api", "Bearer "+native, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	os.WriteFile(filepath.Join(d, "admin"), []byte(""), 0600)
	if w := request(h, "POST", "/internal/set", "browser", "", "https://lemongate.test:8443"); w.Code != 503 {
		t.Fatal(w.Code)
	}
}
func TestInferenceManifest(t *testing.T) {
	for _, p := range []string{"/v1/chat/completions", "/v1/completions", "/v1/embeddings", "/v1/responses", "/v1/messages", "/v1/audio/transcriptions", "/v1/audio/speech", "/v1/images/generations", "/v1/images/edits", "/api/chat", "/api/generate", "/api/embed", "/api/embeddings", "/api/show"} {
		if !allowed("POST", p, false) || allowed("DELETE", p, false) {
			t.Error(p)
		}
	}
	if !allowed("GET", "/v1/realtime", true) || allowed("GET", "/logs/stream", true) {
		t.Error("WS policy")
	}
}

func TestWebSocketCredentialBoundary(t *testing.T) {
	for _, mode := range []string{"api", "browser"} {
		t.Run(mode, func(t *testing.T) {
			h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") == "" {
					w.WriteHeader(401)
					return
				}
				expected := "Bearer " + native
				if mode == "browser" {
					expected = "Bearer " + admin
				}
				if r.Header.Get("Authorization") != expected || r.Header.Get("Cookie") != "" {
					t.Error("wrong WS credential boundary")
				}
				if r.URL.Path == "/v1/models" {
					w.WriteHeader(200)
					return
				}
				c, rw, e := w.(http.Hijacker).Hijack()
				if e != nil {
					t.Error(e)
					return
				}
				defer c.Close()
				fmt.Fprint(rw, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
				rw.Flush()
				b := make([]byte, 4)
				if _, e := io.ReadFull(rw, b); e == nil {
					rw.Write(b)
					rw.Flush()
				}
			})
			s := httptest.NewServer(h)
			defer s.Close()
			c, e := net.DialTimeout("tcp", strings.TrimPrefix(s.URL, "http://"), time.Second)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			auth := ""
			if mode == "api" {
				auth = "Authorization: Bearer " + native + "\r\n"
			}
			fmt.Fprintf(c, "GET /v1/realtime HTTP/1.1\r\nHost: lemongate.test:8443\r\nX-Lemongate-Mode: %s\r\nOrigin: https://lemongate.test:8443\r\nCookie: gateway=secret\r\n%sConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n", mode, auth)
			reader := bufio.NewReader(c)
			res, e := http.ReadResponse(reader, nil)
			if e != nil {
				t.Fatal(e)
			}
			if res.StatusCode != 101 {
				t.Fatalf("upgrade status %d", res.StatusCode)
			}
			c.Write([]byte("echo"))
			b := make([]byte, 4)
			if _, e := io.ReadFull(reader, b); e != nil || string(b) != "echo" {
				t.Fatalf("tunnel: %q %v", b, e)
			}
		})
	}
}

func TestAliasesKeepBrowserAndMachineRequestsOnTheirOwnOrigin(t *testing.T) {
	const primary = "https://lemongate.test:8443"
	const alias = "https://192.0.2.10:9443"
	type forwarded struct{ host, origin, key, internalHeader string }
	seen := make(chan forwarded, 8)
	h, _ := setupAliases(t, func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Authorization")
		if key == "" {
			w.WriteHeader(401)
			return
		}
		if r.UserAgent() == "LemonGate upstream-auth-check" {
			w.WriteHeader(200)
			return
		}
		seen <- forwarded{r.Host, r.Header.Get("Origin"), key, r.Header.Get("X-Lemongate-Origin")}
		io.WriteString(w, "accepted")
	}, []string{alias})
	for _, selected := range []string{primary, alias} {
		t.Run(selected, func(t *testing.T) {
			for _, mode := range []string{"browser", "api"} {
				method, target, key := "POST", "/internal/set", ""
				expectedKey := "Bearer " + admin
				if mode == "api" {
					method, target, key = "GET", "/v1/models", "Bearer "+native
					expectedKey = key
				}
				r := httptest.NewRequest(method, target, nil)
				r.Host = strings.TrimPrefix(selected, "https://")
				r.Header.Set("X-Lemongate-Mode", mode)
				r.Header.Set("X-Lemongate-Origin", selected)
				r.Header.Set("Origin", selected)
				if key != "" {
					r.Header.Set("Authorization", key)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != 200 {
					t.Fatalf("%s: %d %s", mode, w.Code, w.Body.String())
				}
				got := <-seen
				if got.host != r.Host || got.origin != selected || got.key != expectedKey || got.internalHeader != "" {
					t.Fatalf("wrong forwarding boundary: %+v", got)
				}
			}
			r := httptest.NewRequest("GET", "/_lemongate/connect", nil)
			r.Host = strings.TrimPrefix(selected, "https://")
			r.Header.Set("X-Lemongate-Mode", "browser")
			r.Header.Set("X-Lemongate-Origin", selected)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), selected+"/v1") {
				t.Fatalf("connect page selected another origin: %d", w.Code)
			}
		})
	}
}

func TestAliasesRejectCrossOriginRequestsAndUntrustedSelection(t *testing.T) {
	const primary = "https://lemongate.test:8443"
	const alias = "https://192.0.2.10:9443"
	h, _ := setupAliases(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("rejected alias request reached upstream")
	}, []string{alias})
	for _, tc := range []struct {
		name, mode, method, host string
		selected, browser        []string
		websocket                bool
	}{
		{name: "missing selector", mode: "browser", method: "GET", host: "lemongate.test:8443"},
		{name: "duplicate selector", mode: "browser", method: "GET", host: "lemongate.test:8443", selected: []string{primary, primary}},
		{name: "unknown selector", mode: "browser", method: "GET", host: "evil.test", selected: []string{"https://evil.test"}},
		{name: "unknown host", mode: "browser", method: "GET", host: "evil.test", selected: []string{primary}},
		{name: "alias selector with primary host", mode: "browser", method: "GET", host: "lemongate.test:8443", selected: []string{alias}},
		{name: "primary selector with alias host", mode: "browser", method: "GET", host: "192.0.2.10:9443", selected: []string{primary}},
		{name: "cross alias post", mode: "browser", method: "POST", host: "192.0.2.10:9443", selected: []string{alias}, browser: []string{primary}},
		{name: "cross alias read", mode: "browser", method: "GET", host: "192.0.2.10:9443", selected: []string{alias}, browser: []string{primary}},
		{name: "cross alias websocket", mode: "browser", method: "GET", host: "192.0.2.10:9443", selected: []string{alias}, browser: []string{primary}, websocket: true},
		{name: "alias post without browser origin", mode: "browser", method: "POST", host: "192.0.2.10:9443", selected: []string{alias}},
		{name: "ambiguous browser origin", mode: "browser", method: "POST", host: "192.0.2.10:9443", selected: []string{alias}, browser: []string{alias, alias}},
		{name: "machine cross alias", mode: "api", method: "GET", host: "192.0.2.10:9443", selected: []string{alias}, browser: []string{primary}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "/v1/models", nil)
			r.Host = tc.host
			r.Header.Set("X-Lemongate-Mode", tc.mode)
			r.Header.Set("Authorization", "Bearer "+native)
			if tc.mode == "browser" {
				r.Header.Del("Authorization")
			}
			for _, value := range tc.selected {
				r.Header.Add("X-Lemongate-Origin", value)
			}
			for _, value := range tc.browser {
				r.Header.Add("Origin", value)
			}
			r.Header.Set("X-Forwarded-Host", "192.0.2.10:9443")
			r.Header.Set("Forwarded", "host=192.0.2.10:9443;proto=https")
			if tc.websocket {
				r.Header.Set("Upgrade", "websocket")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestSingleOriginRejectsAnUnknownHost(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("unknown Host reached upstream")
	})
	for _, selector := range []string{"", h.origin} {
		r := httptest.NewRequest("GET", "/_lemongate/health", nil)
		r.Host = "evil.test:8443"
		r.Header.Set("X-Lemongate-Mode", "browser")
		if selector != "" {
			r.Header.Set("X-Lemongate-Origin", selector)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("unknown Host accepted: %d", w.Code)
		}
	}
}

func TestAliasConfigurationRejectsDuplicatesAndInjection(t *testing.T) {
	h, _ := setup(t, protected)
	for _, aliases := range [][]string{
		{"https://LEMONGATE.test:8443"},
		{"https://192.0.2.10:9443", "https://192.0.2.10:9443"},
		{"https://192.0.2.10:9443\n{ admin :2019 }"},
		{"https://evil.test/path"},
		{"https://user:password@evil.test"},
		{"http://192.0.2.10:9443"},
	} {
		got, err := New(Config{Upstream: h.upstream.String(), Origin: h.origin, Aliases: aliases, AdminKeyFile: h.adminFile, CAFile: h.caFile})
		if err == nil {
			got.Close()
			t.Errorf("accepted aliases %q", aliases)
		}
	}
}

func TestAPIPrefixDiscoveryStatsAndCredentials(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			if r.URL.Path != "/v1/models" || r.UserAgent() != "LemonGate upstream-auth-check" {
				t.Errorf("unexpected auth probe %s", r.URL.Path)
			}
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+native {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path != "/v1/models" && r.URL.Path != "/v1/stats" && r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected upstream path %s", r.URL.Path)
		}
		if r.UserAgent() != "LemonGate upstream-auth-check" && r.URL.Query().Get("sample") != "1" {
			t.Error("query lost")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: accepted\n\n")
	})
	for _, prefix := range []string{"/v1/", "/api/v1/"} {
		for _, endpoint := range []string{"models", "stats", "chat/completions"} {
			method := "GET"
			if endpoint == "chat/completions" {
				method = "POST"
			}
			for _, tc := range []struct {
				key  string
				code int
			}{{"", 401}, {"Bearer wrong", 401}, {"Bearer " + native, 200}} {
				w := request(h, method, prefix+endpoint+"?sample=1", "api", tc.key, "")
				if w.Code != tc.code {
					t.Errorf("%s %s key valid=%t: got %d want %d", method, prefix+endpoint, tc.key == "Bearer "+native, w.Code, tc.code)
				}
				if tc.code == 200 && w.Body.String() != "data: accepted\n\n" {
					t.Error("response altered")
				}
			}
		}
		for _, path := range []string{"models/test/options", "load", "unload", "delete", "set_params"} {
			for _, method := range []string{"GET", "POST", "DELETE"} {
				if w := request(h, method, prefix+path, "api", "Bearer "+native, ""); w.Code != 403 {
					t.Errorf("management allowed: %s %s %d", method, prefix+path, w.Code)
				}
			}
		}
		if w := request(h, "POST", prefix+"stats", "api", "Bearer "+native, ""); w.Code != 403 {
			t.Error("stats write allowed")
		}
	}
}

func TestMetricsReadOnlyNativeCredentials(t *testing.T) {
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+native {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/v1/models" && r.UserAgent() == "LemonGate upstream-auth-check" {
			w.WriteHeader(200)
			return
		}
		if r.URL.Path != "/metrics" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if r.Method != "HEAD" {
			io.WriteString(w, "# TYPE lemonade_server_up gauge\nlemonade_server_up 1\n")
		}
	})
	for _, method := range []string{"GET", "HEAD"} {
		for _, tc := range []struct {
			key  string
			code int
		}{{"", 401}, {"Bearer wrong", 401}, {"Bearer " + native, 200}} {
			w := request(h, method, "/metrics", "api", tc.key, "")
			if w.Code != tc.code {
				t.Errorf("%s valid=%t: %d want%d", method, tc.key == "Bearer "+native, w.Code, tc.code)
			}
			if tc.code == 200 && method == "GET" && !strings.Contains(w.Body.String(), "lemonade_server_up 1") {
				t.Fatal("metrics response lost")
			}
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if w := request(h, method, "/metrics", "api", "Bearer "+native, ""); w.Code != 403 {
			t.Error("metrics mutation permitted")
		}
	}
}

func TestUnauthenticatedCertificateRouteIsNarrow(t *testing.T) {
	h, d := setup(t, func(w http.ResponseWriter, r *http.Request) { t.Error("public route reached upstream") })
	for _, auth := range []string{"", "Bearer invalid", "Bearer " + native} {
		w := request(h, "GET", "/_lemongate/ca.crt", "certificate", auth, "")
		block, rest := pem.Decode(w.Body.Bytes())
		if w.Code != 200 || block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
			t.Fatalf("invalid public certificate: %d", w.Code)
		}
	}
	for _, p := range []string{"/_lemongate/connection", "/_lemongate/connect", "/v1/models", "/internal/set", "/_lemongate/root.key"} {
		if w := request(h, "GET", p, "certificate", "", ""); w.Code != 403 {
			t.Fatalf("public mode escaped to %s: %d", p, w.Code)
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if w := request(h, method, "/_lemongate/ca.crt", "certificate", "", ""); w.Code != 405 {
			t.Fatal(w.Code)
		}
	}
	os.WriteFile(filepath.Join(d, "root.crt"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("secret")}), 0600)
	if w := request(h, "GET", "/_lemongate/ca.crt", "certificate", "", ""); w.Code != 503 {
		t.Fatal("private key served")
	}
}
