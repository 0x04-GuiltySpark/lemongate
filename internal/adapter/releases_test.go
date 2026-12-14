package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReleaseVersionComparison(t *testing.T) {
	for _, tc := range []struct {
		latest, running string
		want            bool
	}{
		{"v0.10.0", "v0.9.9", true}, {"v1.0.0", "v0.99.0", true},
		{"v0.9.1", "v0.9.0", true}, {"v0.9.0", "v0.9.0", false},
		{"v0.9.0", "v1.0.0", false}, {"v0.9.0", "dev", false},
		{"v0.10.0-rc.1", "v0.9.0", false}, {"v01.0.0", "v0.9.0", false},
		{"v999999999999999999999.0.0", "v0.9.0", false}, {"https://evil.test", "v0.9.0", false},
	} {
		if got := newerVersion(tc.latest, tc.running); got != tc.want {
			t.Errorf("newerVersion(%q, %q) = %v", tc.latest, tc.running, got)
		}
	}
}

func TestReleaseChecksShareCacheAndRefresh(t *testing.T) {
	c := newReleaseChecker("v0.9.0")
	defer c.client.CloseIdleConnections()
	var calls atomic.Int32
	c.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.String() != "https://api.github.com/repos/0x04-GuiltySpark/lemongate/releases/latest" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("release destination or credential boundary changed")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v0.10.0","html_url":"https://evil.test"}`)), Header: make(http.Header)}, nil
	})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			got := c.status(context.Background())
			if got.Version != "v0.9.0" || got.LatestVersion != "v0.10.0" || !got.UpdateAvailable {
				t.Errorf("incorrect release status: %+v", got)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("concurrent sessions repeated the GitHub check")
	}
	c.checked = time.Now().Add(-2 * time.Hour)
	c.status(context.Background())
	if calls.Load() != 1 {
		t.Fatal("cache expired before three hours")
	}
	c.checked = time.Now().Add(-3*time.Hour - time.Second)
	c.status(context.Background())
	if calls.Load() != 2 {
		t.Fatal("expired release status was not refreshed")
	}
}

func TestReleaseFailuresAreBoundedAndKeepVersion(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"rate limit", `{}`, 429}, {"redirect", `{}`, 302},
		{"malformed", `{`, 200}, {"oversized", strings.Repeat("x", 65537), 200},
		{"draft", `{"tag_name":"v1.0.0","draft":true}`, 200},
		{"prerelease", `{"tag_name":"v1.0.0","prerelease":true}`, 200},
		{"invalid tag", `{"tag_name":"v1.0.0/../../evil"}`, 200},
		{"trailing JSON", `{"tag_name":"v1.0.0"}{}`, 200},
		{"network failure", `{}`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newReleaseChecker("v0.9.0")
			calls := 0
			c.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.status == 0 {
					return nil, errors.New("network unavailable")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{"Location": {"https://evil.test"}}}, nil
			})
			for range 2 {
				got := c.status(context.Background())
				if got.Version != "v0.9.0" || got.UpdateAvailable || got.LatestVersion != "" {
					t.Fatalf("failure changed release status: %+v", got)
				}
			}
			if calls != 1 {
				t.Fatal("failed check retried before the interval or followed a redirect")
			}
		})
	}
	c := newReleaseChecker("v0.9.0")
	c.cached = releaseStatus{Version: "v0.9.0", LatestVersion: "v0.10.0", UpdateAvailable: true}
	c.client.Transport = releaseTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
	if got := c.status(context.Background()); !got.UpdateAvailable || got.LatestVersion != "v0.10.0" {
		t.Fatal("temporary outage lost the last verified update")
	}
}

func TestCancelledReleaseCheckDoesNotCacheFailure(t *testing.T) {
	c := newReleaseChecker("v0.9.0")
	c.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c.status(ctx)
	if !c.checked.IsZero() {
		t.Fatal("closed browser session suppressed later checks")
	}
}

func TestReleaseStatusRequiresBrowserAdministration(t *testing.T) {
	h, _ := setup(t, protected)
	h.releases.cached.Version = "v0.9.0"
	var calls int
	h.releases.client.Transport = releaseTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v0.10.0"}`)), Header: make(http.Header)}, nil
	})
	for _, tc := range []struct{ method, mode, auth, origin string }{
		{"GET", "api", "Bearer " + native, ""}, {"GET", "api", "", ""},
		{"GET", "", "", ""}, {"GET", "browser", "Bearer " + native, ""},
		{"GET", "browser", "", "https://evil.test"}, {"POST", "browser", "", h.origin},
	} {
		if w := request(h, tc.method, "/_lemongate/version", tc.mode, tc.auth, tc.origin); w.Code < 400 {
			t.Fatalf("untrusted release request accepted: %+v", tc)
		}
	}
	if calls != 0 {
		t.Fatal("untrusted request triggered outbound release check")
	}
	w := request(h, "GET", "/_lemongate/version", "browser", "", "")
	var got releaseStatus
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Version != "v0.9.0" || !got.UpdateAvailable || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("browser release status unavailable: %d %s", w.Code, w.Body.String())
	}
	if calls != 1 {
		t.Fatal("browser request did not check latest release")
	}
}
