package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/updater"
)

// Set at build time: -ldflags "-X github.com/wowsims/forever-desktop/internal/app.Version=0.2.0
// -X github.com/wowsims/forever-desktop/internal/app.UpdateRepo=owner/repo". A build without UpdateRepo never checks.
// UpdateAPI is GitHub's API; a test build points it at a local server.
var (
	Version    = "0.0.0-dev"
	UpdateRepo = ""
	UpdateAPI  = "https://api.github.com"
)

type updates struct {
	mu       sync.Mutex
	checked  time.Time
	release  *updater.Release
	state    api.Update
	fetching bool
	archive  string // The verified download, once there is one.
}

var upd = &updates{}

func downloadsDir() string { return filepath.Join(os.TempDir(), "WoWSims-update") }

// Clears what the last update left and starts watching for new releases: at start, then every hour.
func startUpdates(a *App, stop <-chan struct{}) {
	if UpdateRepo == "" {
		return
	}
	updater.Cleanup(downloadsDir())
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			a.CheckUpdate()
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
}

// The newest release and how far its download is. Asks GitHub at most every 30 minutes; a newer release this copy
// can install is downloaded in the background and checked against its SHA256SUMS.
func (a *App) CheckUpdate() api.Update {
	upd.mu.Lock()
	defer upd.mu.Unlock()
	if UpdateRepo == "" {
		return api.Update{Current: Version}
	}
	if time.Since(upd.checked) > 30*time.Minute {
		upd.checked = time.Now()
		if rel, err := updater.Latest(UpdateAPI, UpdateRepo); err == nil {
			if upd.release == nil || rel.Version != upd.release.Version {
				upd.release, upd.archive = rel, ""
				upd.state = api.Update{Current: Version, Latest: rel.Version, URL: rel.URL, Notes: rel.Notes,
					Available: newer(rel.Version, Version), Installable: updater.Installable(rel)}
				if upd.state.Available {
					a.noteUpdateInGame(rel.Version)
				}
			}
		} else {
			log.Printf("update check: %v", err)
		}
	}
	upd.state.Current = Version
	if upd.state.Available && upd.state.Installable && upd.archive == "" && !upd.fetching {
		upd.fetching = true
		upd.state.Error = ""
		go a.fetchUpdate(upd.release)
	}
	return upd.state
}

func (a *App) fetchUpdate(rel *updater.Release) {
	archive, err := updater.Download(rel, downloadsDir(), func(done, total int64) {
		if total > 0 {
			upd.mu.Lock()
			upd.state.Progress = float64(done) / float64(total)
			upd.mu.Unlock()
		}
	})
	upd.mu.Lock()
	defer upd.mu.Unlock()
	upd.fetching = false
	if upd.release != rel {
		return
	}
	if err != nil {
		upd.state.Error = err.Error()
		upd.checked = time.Time{} // Try again on the next check.
		return
	}
	upd.archive = archive
	upd.state.Ready = true
	upd.state.Progress = 1
}

// Puts the downloaded version in place, starts it and quits.
func (a *App) InstallUpdate() (api.Update, error) {
	upd.mu.Lock()
	archive, state := upd.archive, upd.state
	upd.mu.Unlock()
	if archive == "" {
		return state, fmt.Errorf("no update is ready yet")
	}
	a.simMu.Lock() // No sim may be writing while the app goes away.
	if err := updater.Install(archive); err != nil {
		a.simMu.Unlock()
		return state, err
	}
	if err := updater.Relaunch(); err != nil {
		a.simMu.Unlock()
		return state, fmt.Errorf("the update is in place, but starting it failed: %w; start WoWSims again", err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond) // Lets the answer reach the UI first.
		os.Exit(0)
	}()
	return state, nil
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
