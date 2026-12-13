package adapter

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Use separate native verification and operation responses: a valid key can
// still receive an operation error, which must not extend its idle admission.
type cacheUpstream struct {
	anonymous          atomic.Int32
	positive           atomic.Int32
	operations         atomic.Int32
	open               atomic.Bool
	operationStatus    atomic.Int32
	verificationStatus atomic.Int32
}

func (u *cacheUpstream) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") == "" {
		u.anonymous.Add(1)
		if u.open.Load() {
			w.WriteHeader(200)
		} else {
			w.WriteHeader(401)
		}
		return
	}
	key := r.Header.Get("Authorization")
	if key != "Bearer "+native && key != "Bearer second-native-key" {
		w.WriteHeader(401)
		return
	}
	if r.UserAgent() == "LemonGate upstream-auth-check" {
		u.positive.Add(1)
		if status := u.verificationStatus.Load(); status != 0 {
			w.WriteHeader(int(status))
		} else {
			w.WriteHeader(200)
		}
		return
	}
	u.operations.Add(1)
	if status := u.operationStatus.Load(); status != 0 {
		w.WriteHeader(int(status))
	} else {
		w.WriteHeader(200)
	}
}

func cacheFixture(t *testing.T) (*Handler, *cacheUpstream, *atomic.Int64) {
	t.Helper()
	u := &cacheUpstream{}
	h, _ := setup(t, u.serve)
	clock := &atomic.Int64{}
	start := time.Now()
	h.keys.now = func() time.Time { return start.Add(time.Duration(clock.Load())) }
	return h, u, clock
}

func TestMultipleKeysAndSlidingIdleExpiry(t *testing.T) {
	h, u, clock := cacheFixture(t)
	call := func(key string, want int) {
		t.Helper()
		if w := request(h, "GET", "/api/v1/stats", "api", "Bearer "+key, ""); w.Code != want {
			t.Fatalf("status %d want %d", w.Code, want)
		}
	}
	call(native, 200)
	call("second-native-key", 200)
	call("unverified-key", 401)
	clock.Store(int64(20 * time.Minute))
	call(native, 200)
	clock.Store(int64(40 * time.Minute))
	call(native, 200)
	if u.anonymous.Load() != 3 || u.positive.Load() != 2 {
		t.Fatal("cache hit reverified or unknown key inherited admission")
	}
	call("second-native-key", 200)
	if u.anonymous.Load() != 4 {
		t.Fatal("independent idle expiry not applied")
	}
	clock.Store(int64(65 * time.Minute))
	u.operationStatus.Store(500)
	call(native, 500)
	clock.Store(int64(71 * time.Minute))
	u.operationStatus.Store(0)
	call(native, 200)
	if u.anonymous.Load() != 5 {
		t.Fatal("failed operation refreshed idle timeout")
	}
}

func TestForcedVerificationAndNativeRejectionEviction(t *testing.T) {
	h, u, clock := cacheFixture(t)
	for minute := 0; minute <= 180; minute += 20 {
		clock.Store(int64(time.Duration(minute) * time.Minute))
		if w := request(h, "GET", "/v1/models", "api", "Bearer "+native, ""); w.Code != 200 {
			t.Fatal(w.Code)
		}
		want := int32(1)
		if minute == 180 {
			want = 2
		}
		if u.anonymous.Load() != want {
			t.Fatalf("minute %d: got %d probes", minute, u.anonymous.Load())
		}
	}
	u.operationStatus.Store(401)
	if w := request(h, "GET", "/v1/stats", "api", "Bearer "+native, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	u.operationStatus.Store(0)
	if w := request(h, "GET", "/v1/stats", "api", "Bearer "+native, ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if u.anonymous.Load() != 3 {
		t.Fatal("native rejection did not evict fingerprint")
	}
}

func TestVerificationFailureCannotForwardOrTrustKeys(t *testing.T) {
	for _, status := range []int{401, 403, 302, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			h, u, _ := cacheFixture(t)
			u.verificationStatus.Store(int32(status))
			want := status
			if status != 401 && status != 403 {
				want = 503
			}
			if w := request(h, "POST", "/v1/chat/completions", "api", "Bearer "+native, ""); w.Code != want {
				t.Fatalf("status %d want %d", w.Code, want)
			}
			u.verificationStatus.Store(0)
			if w := request(h, "POST", "/v1/chat/completions", "api", "Bearer "+native, ""); w.Code != 200 {
				t.Fatal(w.Code)
			}
			if u.anonymous.Load() != 2 || u.operations.Load() != 1 {
				t.Fatal("failed verification cached or inference replayed")
			}
		})
	}
	h, u, _ := cacheFixture(t)
	request(h, "GET", "/v1/models", "api", "Bearer "+native, "")
	u.open.Store(true)
	if w := request(h, "GET", "/v1/models", "api", "Bearer new-key", ""); w.Code != 503 {
		t.Fatal(w.Code)
	}
	if w := request(h, "GET", "/v1/models", "api", "Bearer "+native, ""); w.Code != 503 {
		t.Fatal("open upstream did not invalidate other keys")
	}
	if u.operations.Load() != 1 {
		t.Fatal("request forwarded after open authentication detected")
	}
}

func TestConcurrentKeyVerificationAndWaiterCancellation(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	u := &cacheUpstream{}
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
		}
		u.serve(w, r)
	})
	var wg sync.WaitGroup
	results := make(chan int, 12)
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request(h, "POST", "/v1/chat/completions", "api", "Bearer "+native, "").Code
		}()
	}
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("GET", "/v1/models", nil).WithContext(ctx)
	r.Host = strings.TrimPrefix(h.origin, "https://")
	r.Header.Set("X-Lemongate-Mode", "api")
	r.Header.Set("Authorization", "Bearer another-key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	close(release)
	wg.Wait()
	close(results)
	if w.Code != 503 {
		t.Fatalf("cancelled verification: %d", w.Code)
	}
	for status := range results {
		if status != 200 {
			t.Fatal(status)
		}
	}
	if u.anonymous.Load() != 1 || u.positive.Load() != 1 || u.operations.Load() != 12 {
		t.Fatal("concurrent inference was duplicated or verification not shared")
	}
}

func TestLateSuccessCannotRestoreRejectedKey(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	u := &cacheUpstream{}
	h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/stats" {
			close(started)
			<-release
			w.WriteHeader(200)
			return
		}
		u.serve(w, r)
	})
	request(h, "GET", "/v1/models", "api", "Bearer "+native, "")
	done := make(chan int, 1)
	go func() { done <- request(h, "GET", "/v1/stats", "api", "Bearer "+native, "").Code }()
	<-started
	u.operationStatus.Store(401)
	if w := request(h, "GET", "/v1/models", "api", "Bearer "+native, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	close(release)
	if status := <-done; status != 200 {
		t.Fatal(status)
	}
	u.operationStatus.Store(0)
	request(h, "GET", "/v1/models", "api", "Bearer "+native, "")
	if u.anonymous.Load() != 2 {
		t.Fatal("late success resurrected rejected admission")
	}
}

func TestKeyCacheCapacityAndReplacementResponse(t *testing.T) {
	cache := newKeyCache()
	fingerprint := sha256.Sum256([]byte("first-key"))
	old := cache.admit(fingerprint)
	newer := cache.admit(fingerprint)
	lastUsed := newer.lastUsed
	cache.response(old, 200)
	if cache.lookup(fingerprint) != newer || newer.lastUsed != lastUsed {
		t.Fatal("old success refreshed replacement admission")
	}
	cache.response(old, 401)
	if cache.lookup(fingerprint) != nil {
		t.Fatal("native rejection retained fingerprint")
	}
	cache.admit(fingerprint)
	for i := 0; i < maxVerifiedKeys; i++ {
		cache.admit(sha256.Sum256([]byte(fmt.Sprint(i))))
	}
	if len(cache.entries) != maxVerifiedKeys || cache.lookup(fingerprint) != nil {
		t.Fatal("cache did not bound memory by evicting oldest entry")
	}
}

func TestCancelledVerificationDoesNotAdmitKey(t *testing.T) {
	for _, stage := range []string{"anonymous", "authenticated"} {
		t.Run(stage, func(t *testing.T) {
			started, stopped := make(chan struct{}), make(chan struct{})
			u := &cacheUpstream{}
			h, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
				block := r.Header.Get("Authorization") == ""
				if stage == "authenticated" {
					block = !block
				}
				if block {
					close(started)
					<-r.Context().Done()
					close(stopped)
					return
				}
				u.serve(w, r)
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := httptest.NewRequest("POST", "/v1/chat/completions", nil).WithContext(ctx)
			r.Host = strings.TrimPrefix(h.origin, "https://")
			r.Header.Set("X-Lemongate-Mode", "api")
			r.Header.Set("Authorization", "Bearer "+native)
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { h.ServeHTTP(w, r); close(done) }()
			<-started
			cancel()
			<-done
			<-stopped
			if w.Code != 503 || u.operations.Load() != 0 || len(h.keys.entries) != 0 {
				t.Fatal("cancelled verification admitted or forwarded request")
			}
		})
	}
}
