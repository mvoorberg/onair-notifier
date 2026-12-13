// Package update asks the OnAir server for the latest release of the
// notifier, so the menu can offer a newer version. It never installs
// anything: the person downloads and installs it as they did the first time.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Release is a newer version and where to get it for this computer.
type Release struct {
	Version string
	URL     string // the download for this computer, from the server
}

// Check returns the latest release if it is newer than current and has a
// download for this computer, or nil. Development builds never ask: their
// version ("dev", or 0.0.0-dev.<sha> from a manual workflow run) isn't a release.
func Check(ctx context.Context, client *http.Client, base, current string) (*Release, error) {
	if _, ok := parse(current); !ok {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/download/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OnAir-Notifier/"+current+" ("+runtime.GOOS+")")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server answered %s", res.Status)
	}
	var latest struct {
		Version string `json:"version"`
		Files   map[string]struct {
			URL string `json:"url"`
		} `json:"files"`
	}
	if err := json.NewDecoder(res.Body).Decode(&latest); err != nil {
		return nil, fmt.Errorf("reading the latest release: %w", err)
	}
	if !Newer(latest.Version, current) {
		return nil, nil
	}
	file, ok := latest.Files[Platform()]
	if !ok || file.URL == "" {
		return nil, nil // no build for this computer in that release
	}
	return &Release{Version: latest.Version, URL: file.URL}, nil
}

// Platform is this computer's download, as the server names them: mac,
// windows, deb-<arch> for the .deb install (in /usr), else linux-<arch>.
func Platform() string {
	switch runtime.GOOS {
	case "darwin":
		return "mac"
	case "windows":
		return "windows"
	}
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
	}
	if err == nil && strings.HasPrefix(exe, "/usr/") {
		return "deb-" + runtime.GOARCH
	}
	return "linux-" + runtime.GOARCH
}

// Newer reports whether version a is a later release than b. Both must be
// plain releases (1.2.3); anything else is never newer.
func Newer(a, b string) bool {
	va, okA := parse(a)
	vb, okB := parse(b)
	if !okA || !okB {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// parse reads "1.2.3" (a leading v is allowed). Pre-releases such as
// 0.0.0-dev.abc1234 don't count.
func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
