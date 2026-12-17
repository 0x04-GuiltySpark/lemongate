package adapter

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func documentRequest(h *Handler, path string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = "lemongate.test:8443"
	r.Header.Set("X-Lemongate-Mode", "browser")
	r.Header.Set("Accept", "text/html")
	return r
}

func TestBrowserDocumentGetsSessionMenuWithoutWeakeningCSP(t *testing.T) {
	const source = "<!doctype html><html><HEAD><title>İK · Lemonade</title></HEAD ><body>Models</body></html>"
	const policy = "default-src 'self'; script-src 'self'; style-src 'self'"
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") != "identity" || r.Header.Get("If-None-Match") != "" || r.Header.Get("Cookie") != "" {
			t.Error("document negotiation or identity boundary failed")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("ETag", `"original"`)
		w.Header().Set("Content-Security-Policy", policy)
		io.WriteString(w, source)
	})
	for _, path := range []string{"/", "/app/chat"} {
		r := documentRequest(h, path)
		r.Header.Set("If-None-Match", `"cached-before-upgrade"`)
		r.Header.Set("Cookie", "gateway=secret")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, `src="/_lemongate/session.js?v=`) || !strings.Contains(body, "İK · Lemonade") || strings.Index(body, "session.js") > strings.Index(body, "</HEAD >") {
			t.Fatalf("invalid injected document: %d %s", w.Code, body)
		}
		if w.Header().Get("Content-Security-Policy") != policy || w.Header().Get("ETag") != "" || w.Header().Get("Content-Length") != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("document security/cache headers incorrect")
		}
	}
}

func TestSessionMenuLeavesNonDocumentsUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name, path, contentType, disposition, encoding string
		status                                         int
	}{
		{"json", "/", "application/json", "", "", 200},
		{"api", "/v1/models", "text/html", "", "", 200},
		{"events", "/events", "text/event-stream", "", "", 200},
		{"download", "/export", "text/html", "attachment", "", 200},
		{"compressed", "/", "text/html", "", "gzip", 200},
		{"partial", "/", "text/html", "", "", 206},
		{"error", "/", "text/html", "", "", 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const body = "<html><head></head><body>original</body></html>"
			h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.Header().Set("Content-Disposition", tc.disposition)
				w.Header().Set("Content-Encoding", tc.encoding)
				w.Header().Set("ETag", `"retained"`)
				w.WriteHeader(tc.status)
				io.WriteString(w, body)
			})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, documentRequest(h, tc.path))
			if w.Code != tc.status || w.Body.String() != body || w.Header().Get("ETag") != `"retained"` {
				t.Fatalf("changed non-document response: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestBrowserDocumentHeadDoesNotBufferRemainingBody(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<html><head></head>")
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "<body>Later</body></html>")
	})
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "lemongate.test:8443"
		r.Header.Set("X-Lemongate-Mode", "browser")
		h.ServeHTTP(w, r)
	}))
	defer front.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, "GET", front.URL, nil)
	r.Header.Set("Accept", "text/html")
	response, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	got := make([]byte, len("<html><head>"))
	if _, err := io.ReadFull(response.Body, got); err != nil || string(got) != "<html><head>" {
		t.Fatalf("document waited for its remaining body: %q %v", got, err)
	}
}

func TestSessionAssetsRequireBrowserMode(t *testing.T) {
	h, _ := setup(t, protected)
	for _, path := range []string{"/_lemongate/session.js", "/_lemongate/session.css", "/_lemongate/console.js"} {
		if w := request(h, "GET", path, "api", "Bearer "+native, ""); w.Code != 403 {
			t.Fatal("API key reached session assets")
		}
		if w := request(h, "GET", path, "browser", "", ""); w.Code != 200 || w.Body.Len() == 0 {
			t.Fatal("browser session asset unavailable")
		}
		if w := request(h, "POST", path, "browser", "", h.origin); w.Code != 405 {
			t.Fatal("unsupported session asset method accepted")
		}
	}
}

func TestUnmatchedDocumentHeadPreservesCompleteBody(t *testing.T) {
	for _, source := range []string{
		"<html><body>No explicit head</body></html>",
		strings.Repeat(" ", 64*1024) + "<html><head></head><body>Late head</body></html>",
	} {
		r := httptest.NewRequest("GET", "https://lemongate.test/", nil)
		r = r.WithContext(context.WithValue(r.Context(), browserContextKey{}, true))
		r.Header.Set("Accept", "text/html")
		response := &http.Response{StatusCode: 200, Request: r, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(source))}
		if err := injectSessionMenu(response); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || string(got) != source {
			t.Fatal("unmatched or oversized head truncated the document", err)
		}
	}
}

func TestSessionMenuInjectedBeforeLargeInlineHead(t *testing.T) {
	// Native Lemonade embeds more than 100 KiB of critical CSS in its head.
	source := "<!doctype html><html><head><style>" + strings.Repeat(" ", 118*1024) + "</style></head><body>Chat</body></html>"
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, source)
	})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, documentRequest(h, "/"))
	body := w.Body.String()
	markup := `<script defer src="` + sessionAssetURL("session.js") + `"></script>`
	if w.Code != 200 || strings.Count(body, markup) != 1 || strings.Index(body, markup) > strings.Index(body, "<style>") {
		t.Fatal("session script missing before large inline styles")
	}
	if strings.Replace(body, markup, "", 1) != source {
		t.Fatal("injection altered the native document")
	}
}

func TestAssetVersionChangesWithAnyModuleOrStyle(t *testing.T) {
	assets := [][]byte{[]byte("menu"), []byte("styles"), []byte("console"), []byte("guide")}
	before := assetVersion(assets...)
	for i := range assets {
		changed := append([][]byte(nil), assets...)
		changed[i] = append(append([]byte(nil), changed[i]...), 'x')
		if assetVersion(changed...) == before {
			t.Fatalf("asset %d kept stale browser version", i)
		}
	}
	h, _ := setup(t, protected)
	for _, name := range []string{"session.js", "session.css", "console.js", "connect.js"} {
		w := request(h, "GET", sessionAssetURL(name), "browser", "", "")
		if w.Code != 200 || w.Body.Len() == 0 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("versioned asset failed: %s", name)
		}
		if got := request(h, "GET", sessionAssetURL(name), "api", "Bearer "+native, ""); got.Code != 403 {
			t.Fatalf("version query bypassed authentication: %s", name)
		}
	}
}
