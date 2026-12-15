package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wowsims/forever-desktop/internal/api"
)

// Set at build time: -ldflags "-X github.com/wowsims/forever-desktop/internal/app.Version=0.2.0
// -X github.com/wowsims/forever-desktop/internal/app.UpdateRepo=owner/repo". A build without UpdateRepo never checks.
var (
	Version    = "0.0.0-dev"
	UpdateRepo = ""
)

var (
	updateMu   sync.Mutex
	updateAt   time.Time
	updateLast api.Update
)

// Whether a newer release is out, asked of GitHub at most once an hour.
func (a *App) CheckUpdate() api.Update {
	updateMu.Lock()
	defer updateMu.Unlock()
	if UpdateRepo == "" || time.Since(updateAt) < time.Hour {
		return updateLast
	}
	updateAt = time.Now()
	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+UpdateRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WoWSims-Desktop")
	resp, err := client.Do(req)
	if err != nil {
		return updateLast
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return updateLast
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if json.NewDecoder(resp.Body).Decode(&rel) != nil {
		return updateLast
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	updateLast = api.Update{Current: Version, Latest: latest, URL: rel.HTMLURL, Notes: rel.Body, Available: newer(latest, Version)}
	return updateLast
}

// Whether version a is newer than b, both as major.minor.patch.
func newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var out [3]int
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-")
	for i, p := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}
