package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// UpdateInfo reports the latest GitHub release compared with this build.
type UpdateInfo struct {
	UpdateAvailable bool   `json:"updateAvailable"`
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	ReleaseURL      string `json:"releaseUrl"`
	DownloadURL     string `json:"downloadUrl"`
	AssetName       string `json:"assetName"`
	Notes           string `json:"notes"`
	CheckedAt       string `json:"checkedAt"`
	Error           string `json:"error"`
}

// CheckForUpdates queries the public GitHub releases endpoint for the latest
// release. It only checks metadata; downloading and installing remains a user
// action in the browser.
func (rt *Runtime) CheckForUpdates() (UpdateInfo, error) {
	info := UpdateInfo{CurrentVersion: Version, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	reqCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://api.github.com/repos/Cyber24BD/Persona/releases/latest", nil)
	if err != nil {
		return info, errors.New("could not build the update request")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Persona/"+Version)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		info.Error = "Could not reach GitHub for updates"
		return info, errors.New(info.Error)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if resp.StatusCode != http.StatusOK {
		info.Error = fmt.Sprintf("Update check returned HTTP %d", resp.StatusCode)
		return info, errors.New(info.Error)
	}
	var release struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(raw, &release); err != nil {
		info.Error = "Update metadata is not valid JSON"
		return info, errors.New(info.Error)
	}
	latest := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	info.LatestVersion = latest
	if release.HTMLURL != "" && strings.HasPrefix(release.HTMLURL, "https://") {
		info.ReleaseURL = release.HTMLURL
	}
	if len(release.Body) > 4000 {
		info.Notes = release.Body[:4000] + "…"
	} else {
		info.Notes = release.Body
	}
	for _, asset := range release.Assets {
		if !strings.HasPrefix(asset.BrowserDownloadURL, "https://") {
			continue
		}
		if updateAssetMatches(asset.Name) {
			info.AssetName = asset.Name
			info.DownloadURL = asset.BrowserDownloadURL
			break
		}
	}
	if latest != "" && compareVersions(latest, Version) > 0 {
		info.UpdateAvailable = true
	}
	return info, nil
}

func updateAssetMatches(name string) bool {
	lower := strings.ToLower(name)
	switch runtime.GOOS {
	case "windows":
		return strings.HasSuffix(lower, ".exe")
	case "linux":
		return strings.HasSuffix(lower, ".appimage") || strings.HasSuffix(lower, ".deb")
	case "android":
		return strings.HasSuffix(lower, ".apk")
	default:
		return true
	}
}

// compareVersions compares dotted numeric versions and returns -1, 0 or 1.
func compareVersions(a, b string) int {
	pa := parseVersionParts(a)
	pb := parseVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func parseVersionParts(raw string) []int {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if i := strings.IndexAny(raw, "-+ "); i >= 0 {
		raw = raw[:i]
	}
	parts := strings.Split(raw, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}
