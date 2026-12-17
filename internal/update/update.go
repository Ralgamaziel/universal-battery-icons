// Package update looks for a newer version of the app in the public releases
// repository and installs it over the running executable.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// The code is private; only the built executables are public.
	repo      = "Ralgamaziel/universal-battery-icons"
	assetName = "universal-battery-icons.exe"
	maxSize   = 100 << 20
)

// The addresses, replaced in the tests.
var (
	latestURL      = "https://api.github.com/repos/" + repo + "/releases/latest"
	downloadPrefix = "https://github.com/" + repo + "/releases/download/"
)

var client = &http.Client{Timeout: 5 * time.Minute}

// Release is a published version newer than the running one.
type Release struct {
	Version   string // "1.13.0"
	exeURL    string
	digestURL string
}

// Check returns the latest release if it is newer than current, or nil. A
// build without a version (go run, go build) is never updated.
func Check(ctx context.Context, current string) (*Release, error) {
	now, ok := parseVersion(current)
	if !ok {
		return nil, nil
	}
	body, err := get(ctx, latestURL, 1<<20)
	if err != nil {
		return nil, err
	}
	var latest struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &latest); err != nil {
		return nil, fmt.Errorf("read the latest release: %w", err)
	}
	version, ok := parseVersion(latest.Tag)
	if !ok || !newer(version, now) {
		return nil, nil
	}
	r := &Release{Version: strings.TrimPrefix(latest.Tag, "v")}
	for _, a := range latest.Assets {
		if !strings.HasPrefix(a.URL, downloadPrefix) {
			continue
		}
		switch a.Name {
		case assetName:
			r.exeURL = a.URL
		case assetName + ".sha256":
			r.digestURL = a.URL
		}
	}
	if r.exeURL == "" || r.digestURL == "" {
		return nil, fmt.Errorf("release %s lacks the executable or its checksum", latest.Tag)
	}
	return r, nil
}

// Install downloads the release, verifies its SHA-256 and puts it in place of
// exe. Windows does not let a running executable be overwritten but does let
// it be renamed: it stays next to the new one until CleanUp.
func Install(ctx context.Context, r *Release, exe string) error {
	digest, err := get(ctx, r.digestURL, 1<<10)
	if err != nil {
		return err
	}
	fields := strings.Fields(string(digest))
	if len(fields) == 0 {
		return errors.New("empty checksum file")
	}
	data, err := get(ctx, r.exeURL, maxSize)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), fields[0]) {
		return errors.New("the download does not match its SHA-256")
	}

	fresh, old := exe+".new", oldPath(exe)
	if err := os.WriteFile(fresh, data, 0o755); err != nil {
		return err
	}
	defer os.Remove(fresh) // gone already after a successful rename
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Still running, for instance a copy renamed by hand or by a
		// build: leave it and set this one aside under another name.
		old = fmt.Sprintf("%s.%d.old.exe", stem(exe), time.Now().UnixNano())
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(fresh, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	return nil
}

// CleanUp removes the executables replaced by updates. The last one may still
// be running for a moment, so it is retried for a while.
func CleanUp(exe string) {
	for range 10 {
		left := false
		for _, old := range replaced(exe) {
			if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
				left = true
			}
		}
		if !left {
			return
		}
		time.Sleep(time.Second)
	}
}

// replaced lists the executables that updates set aside next to exe.
func replaced(exe string) []string {
	numbered, _ := filepath.Glob(stem(exe) + ".*.old.exe") // fails only on odd folder names
	return append(numbered, oldPath(exe))
}

func stem(exe string) string { return strings.TrimSuffix(exe, filepath.Ext(exe)) }

func oldPath(exe string) string { return stem(exe) + ".old.exe" }

// get downloads url, refusing more than limit bytes.
func get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "universal-battery-icons")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("GET %s: more than %d bytes", url, limit)
	}
	return data, nil
}

// parseVersion reads "1.2.3" or "v1.2.3".
func parseVersion(s string) (v [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func newer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
