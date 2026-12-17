package adapter

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
)

//go:embed session/menu.js
var sessionScript []byte

//go:embed session/console.js
var consoleScript []byte

//go:embed session/connect.js
var connectionScript []byte

//go:embed session/menu.css
var sessionStyles []byte

// A change to any UI asset invalidates the complete browser module graph.
var sessionAssetVersion = assetVersion(sessionScript, sessionStyles, consoleScript, connectionScript)

func assetVersion(assets ...[]byte) string {
	h := sha256.New()
	for _, data := range assets {
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func sessionAssetURL(name string) string {
	return "/_lemongate/" + name + "?v=" + sessionAssetVersion
}

type browserContextKey struct{}

var documentHeadStart = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)

func browserDocument(r *http.Request) bool {
	if r.Context().Value(browserContextKey{}) != true || r.Method != http.MethodGet || isWebSocket(r) || r.Header.Get("Range") != "" {
		return false
	}
	for _, prefix := range []string{"/v1/", "/v0/", "/api/", "/internal/", "/mcp", "/logs/", "/spans/", "/metrics", "/_lemongate/"} {
		if strings.HasPrefix(r.URL.Path, prefix) {
			return false
		}
	}
	dest := r.Header.Get("Sec-Fetch-Dest")
	return dest == "document" || dest == "iframe" || (dest == "" && strings.Contains(r.Header.Get("Accept"), "text/html"))
}

func serveSessionAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	data, contentType := sessionScript, "text/javascript; charset=utf-8"
	if r.URL.Path == "/_lemongate/session.css" {
		data, contentType = sessionStyles, "text/css; charset=utf-8"
	} else if r.URL.Path == "/_lemongate/console.js" {
		data = consoleScript
	} else if r.URL.Path == "/_lemongate/connect.js" {
		data = connectionScript
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		w.Write(data)
	}
}

type sessionBody struct {
	io.Reader
	io.Closer
}

func injectSessionMenu(r *http.Response) error {
	if !browserDocument(r.Request) || r.StatusCode != http.StatusOK || r.Header.Get("Content-Disposition") != "" || r.Header.Get("Content-Encoding") != "" || len(r.Trailer) != 0 {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/html" {
		return nil
	}
	// Find the opening head within a bounded prefix. Native Lemonade embeds
	// large inline styles, so waiting for </head> can exceed the prefix limit.
	// The deferred script runs after parsing, while the rest stays streamed.
	var prefix []byte
	chunk := make([]byte, 512)
	for len(prefix) < 64*1024 {
		n, err := r.Body.Read(chunk)
		prefix = append(prefix, chunk[:n]...)
		if err != nil && err != io.EOF {
			return err
		}
		if location := documentHeadStart.FindIndex(prefix); location != nil {
			i := location[1]
			markup := []byte(`<script defer src="` + sessionAssetURL("session.js") + `"></script>`)
			injected := make([]byte, 0, len(prefix)+len(markup))
			injected = append(injected, prefix[:i]...)
			injected = append(injected, markup...)
			injected = append(injected, prefix[i:]...)
			r.Body = sessionBody{Reader: io.MultiReader(bytes.NewReader(injected), r.Body), Closer: r.Body}
			r.ContentLength = -1
			for _, header := range []string{"Content-Length", "ETag", "Last-Modified", "Content-MD5", "Digest", "Content-Digest", "Repr-Digest", "Accept-Ranges"} {
				r.Header.Del(header)
			}
			r.Header.Set("Cache-Control", "no-store")
			return nil
		}
		if err == io.EOF {
			break
		}
	}
	r.Body = sessionBody{Reader: io.MultiReader(bytes.NewReader(prefix), r.Body), Closer: r.Body}
	return nil
}
