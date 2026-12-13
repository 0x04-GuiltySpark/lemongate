package adapter

import (
	"context"
	"crypto/sha256"
	"net/http"
	"sync"
	"time"
)

const (
	keyIdleLifetime         = 30 * time.Minute
	keyVerificationLifetime = 3 * time.Hour
	maxVerifiedKeys         = 1024
)

type verifiedKey struct {
	fingerprint [sha256.Size]byte
	verifiedAt  time.Time
	lastUsed    time.Time
}

type keyCache struct {
	mu      sync.Mutex
	entries map[[sha256.Size]byte]*verifiedKey
	// Serialise verification cycles, not inference. Waiters recheck the cache so
	// concurrent requests for the same key share one successful verification.
	verification chan struct{}
	now          func() time.Time
}

func newKeyCache() *keyCache {
	return &keyCache{entries: make(map[[sha256.Size]byte]*verifiedKey), verification: make(chan struct{}, 1), now: time.Now}
}

func (c *keyCache) lookup(fingerprint [sha256.Size]byte) *verifiedKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if entry := c.entries[fingerprint]; entry != nil {
		if now.Sub(entry.lastUsed) < keyIdleLifetime && now.Sub(entry.verifiedAt) < keyVerificationLifetime {
			return entry
		}
		delete(c.entries, fingerprint)
	}
	return nil
}

func (c *keyCache) admit(fingerprint [sha256.Size]byte) *verifiedKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	var oldest *verifiedKey
	for key, entry := range c.entries {
		if now.Sub(entry.lastUsed) >= keyIdleLifetime || now.Sub(entry.verifiedAt) >= keyVerificationLifetime {
			delete(c.entries, key)
		} else if oldest == nil || entry.lastUsed.Before(oldest.lastUsed) {
			oldest = entry
		}
	}
	if len(c.entries) >= maxVerifiedKeys {
		delete(c.entries, oldest.fingerprint)
	}
	entry := &verifiedKey{fingerprint: fingerprint, verifiedAt: now, lastUsed: now}
	c.entries[fingerprint] = entry
	return entry
}

func (c *keyCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

func (c *keyCache) response(entry *verifiedKey, status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if status == http.StatusUnauthorized {
		delete(c.entries, entry.fingerprint)
		return
	}
	// An older success must not refresh or resurrect an entry replaced by
	// revalidation, eviction or a concurrent native rejection.
	if c.entries[entry.fingerprint] != entry {
		return
	}
	if status >= 200 && status < 300 || status == http.StatusSwitchingProtocols || status == http.StatusNotModified {
		entry.lastUsed = c.now()
	}
}

type machineKeyContextKey struct{}

func (h *Handler) verifyMachineKey(ctx context.Context, key string) (*verifiedKey, int, string) {
	fingerprint := sha256.Sum256([]byte(key))
	if entry := h.keys.lookup(fingerprint); entry != nil {
		return entry, 0, ""
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case h.keys.verification <- struct{}{}:
		defer func() { <-h.keys.verification }()
	case <-ctx.Done():
		return nil, 503, "cannot verify upstream authentication"
	}
	if entry := h.keys.lookup(fingerprint); entry != nil {
		return entry, 0, ""
	}
	probeURL := *h.upstream
	probeURL.Path = "/v1/models"
	for _, credential := range []string{"", key} {
		probe, _ := http.NewRequestWithContext(ctx, "GET", probeURL.String(), nil)
		probe.Header.Set("User-Agent", "LemonGate upstream-auth-check")
		if credential != "" {
			probe.Header.Set("Authorization", "Bearer "+credential)
		}
		resp, err := h.client.Do(probe)
		if err != nil {
			return nil, 503, "cannot verify upstream authentication"
		}
		resp.Body.Close()
		if credential == "" {
			if resp.StatusCode != http.StatusUnauthorized {
				h.keys.invalidate()
				return nil, 503, "upstream must require a native API key"
			}
		} else if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, resp.StatusCode, "native API key verification rejected"
		} else if resp.StatusCode != http.StatusOK {
			return nil, 503, "cannot verify native API key"
		}
	}
	return h.keys.admit(fingerprint), 0, ""
}
