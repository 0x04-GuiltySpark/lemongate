package adapter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const releaseCheckInterval = 3 * time.Hour

var stableVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type releaseStatus struct {
	Version         string `json:"version"`
	LatestVersion   string `json:"latest_version,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
}

// Requests share a bounded check across all browser sessions. No background
// process, forwarded credential or mutable upstream URL is needed.
type releaseChecker struct {
	mu      sync.Mutex
	client  *http.Client
	checked time.Time
	cached  releaseStatus
}

func newReleaseChecker(version string) *releaseChecker {
	if version == "" {
		version = "dev"
	}
	return &releaseChecker{
		client: &http.Client{
			Transport: http.DefaultTransport.(*http.Transport).Clone(),
			Timeout:   5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		cached: releaseStatus{Version: version},
	}
}

func (c *releaseChecker) status(ctx context.Context) releaseStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.checked.IsZero() && time.Since(c.checked) < releaseCheckInterval {
		return c.cached
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/0x04-GuiltySpark/lemongate/releases/latest", nil)
	if err != nil {
		return c.cached
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("User-Agent", "LemonGate-release-check")
	response, err := c.client.Do(r)
	var latest string
	if err == nil {
		defer response.Body.Close()
		if response.StatusCode == http.StatusOK {
			body, e := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
			var release struct {
				Tag        string `json:"tag_name"`
				Draft      bool   `json:"draft"`
				Prerelease bool   `json:"prerelease"`
			}
			if e == nil && len(body) <= 64<<10 && json.Unmarshal(body, &release) == nil && !release.Draft && !release.Prerelease {
				if _, ok := versionParts(release.Tag); ok {
					latest = release.Tag
				}
			}
		}
	}
	// A closing tab must not suppress a subsequent session's initial check.
	if ctx.Err() != nil {
		return c.cached
	}
	c.checked = time.Now()
	if latest != "" {
		c.cached.LatestVersion = latest
		c.cached.UpdateAvailable = newerVersion(latest, c.cached.Version)
	}
	// Failed checks retain the last good result and retry after the interval.
	return c.cached
}

func versionParts(version string) ([3]uint64, bool) {
	var parts [3]uint64
	if !stableVersion.MatchString(version) {
		return parts, false
	}
	for i, part := range strings.Split(version[1:], ".") {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return parts, false
		}
		parts[i] = n
	}
	return parts, true
}

func newerVersion(latest, running string) bool {
	a, aOK := versionParts(latest)
	b, bOK := versionParts(running)
	if !aOK || !bOK {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
