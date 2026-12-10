// oidc_fixture is a disposable, loopback-only test identity provider. It must
// never be used as a real identity service: every identity is synthetic.
package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func main() {
	dir := flag.String("dir", "", "private fixture directory")
	flag.Parse()
	if *dir == "" {
		log.Fatal("dir required")
	}
	if e := run(*dir); e != nil {
		log.Fatal(e)
	}
}
func run(dir string) error {
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		return e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 100))
	if e != nil {
		return e
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "LemonGate synthetic OIDC"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if e != nil {
		return e
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if e = os.WriteFile(filepath.Join(dir, "issuer-ca.crt"), certPEM, 0600); e != nil {
		return e
	}
	cert, e := tls.X509KeyPair(certPEM, keyPEM)
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer listener.Close()
	issuer := "https://" + listener.Addr().String()
	encode := base64.RawURLEncoding.EncodeToString
	type grant struct{ Nonce, Subject string }
	var mu sync.Mutex
	codes := map[string]grant{}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/jwks", "response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}, "scopes_supported": []string{"openid", "email", "profile"}})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "fixture", "use": "sig", "alg": "RS256", "n": encode(key.N.Bytes()), "e": "AQAB"}}})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		destination, e := url.Parse(q.Get("redirect_uri"))
		if e != nil || destination.Scheme != "https" || destination.Hostname() != "127.0.0.1" {
			http.Error(w, "bad fixture redirect", 400)
			return
		}
		subject, e := os.ReadFile(filepath.Join(dir, "subject"))
		if e != nil {
			http.Error(w, "missing fixture identity", 500)
			return
		}
		raw := make([]byte, 24)
		rand.Read(raw)
		code := encode(raw)
		mu.Lock()
		codes[code] = grant{q.Get("nonce"), strings.TrimSpace(string(subject))}
		mu.Unlock()
		out := destination.Query()
		out.Set("code", code)
		out.Set("state", q.Get("state"))
		destination.RawQuery = out.Encode()
		http.Redirect(w, r, destination.String(), 302)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		if e := r.ParseForm(); e != nil {
			http.Error(w, "bad fixture token request", 400)
			return
		}
		mu.Lock()
		g, ok := codes[r.Form.Get("code")]
		delete(codes, r.Form.Get("code"))
		mu.Unlock()
		if !ok {
			http.Error(w, "invalid fixture code", 400)
			return
		}
		now := time.Now().Unix()
		claims := map[string]any{"iss": issuer, "sub": g.Subject, "aud": "lemongate-fixture", "iat": now, "nbf": now - 5, "exp": now + 300, "nonce": g.Nonce, "email": "owner@example.test", "email_verified": false, "origin": "local", "name": "Synthetic user", "roles": []string{"authp/admin", "lemongate/admin"}, "groups": []string{"authp/admin"}}
		b, _ := json.Marshal(claims)
		headerJSON, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "fixture", "typ": "JWT"})
		header := encode(headerJSON)
		unsigned := header + "." + encode(b)
		hash := sha256.Sum256([]byte(unsigned))
		signature, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
		if e != nil {
			http.Error(w, "fixture signing failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "opaque-fixture-token", "token_type": "Bearer", "expires_in": 300, "id_token": unsigned + "." + encode(signature)})
	})
	ready, _ := json.Marshal(map[string]string{"issuer": issuer})
	if e = os.WriteFile(filepath.Join(dir, "fixture.json"), ready, 0600); e != nil {
		return e
	}
	server := http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	return fmt.Errorf("fixture server: %w", server.Serve(tls.NewListener(listener, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})))
}
