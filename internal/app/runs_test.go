package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/simdata"
	"github.com/wowsims/forever-desktop/internal/sims"
	"github.com/wowsims/forever-desktop/internal/store"
)

const testKey = "Test/Hunter"

// An app on a game folder holding one level 60 hunter in the sv_weave build's gear and talents.
func testApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	var build *proto.IndividualSimSettings
	for _, b := range simdata.Builds(proto.Spec_SpecHunter) {
		if simdata.BuildID(b) == "sv_weave" {
			build = b.Settings
		}
	}
	trees, _ := simdata.Trees(proto.Class_ClassHunter)
	var talents []string
	for ti, tree := range strings.Split(build.Player.TalentsString, "-") {
		for i, c := range tree {
			if c > '0' {
				talents = append(talents, fmt.Sprintf("[%d] = %c,", trees[ti].Talents[i].DefinitionID, c))
			}
		}
	}
	sort.Strings(talents)
	var equipped []string
	for slot, it := range build.Player.Equipment.Items {
		if it.GetId() != 0 {
			equipped = append(equipped, fmt.Sprintf("[%d] = \"item:%d:%d:::::%d::60\",", character.InventorySlot(proto.ItemSlot(slot)), it.Id, it.Enchant, it.RandomSuffix))
		}
	}
	lua := fmt.Sprintf(`WoWSimsLinkDB = { ["characters"] = { [%q] = {
		["name"] = "Hunter", ["realm"] = "Test", ["class"] = "HUNTER", ["race"] = "Orc", ["faction"] = "Horde", ["level"] = 60,
		["updated"] = 1797374000, ["activeGroup"] = 1, ["groups"] = { { ["talents"] = { %s } } },
		["equipped"] = { %s }, ["bags"] = { { ["item"] = "item:22321::::::::60", ["count"] = 1 } }, ["bank"] = {},
	} }, ["format"] = 1 }`, testKey, strings.Join(talents, " "), strings.Join(equipped, " "))
	sv := filepath.Join(dir, "WTF", "Account", "T", "SavedVariables")
	if err := os.MkdirAll(sv, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sv, "WoWSimsLink.lua"), []byte(lua), 0o644); err != nil {
		t.Fatal(err)
	}
	st := store.Open(filepath.Join(dir, "state.json"))
	st.Update(func(d *store.Data) { d.WowDir = dir })
	a := New(st)
	a.watcher.SetDir(dir)
	if a.watcher.Character(testKey) == nil {
		t.Fatal("the export did not read")
	}
	return a
}

// The sources of one raid, which keeps a run short on CI's few cores.
func oneRaid(t *testing.T, a *App) []string {
	t.Helper()
	setup, err := a.DropsSetup(testKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range setup.Picks {
		if p.Label == "The Barrow Deeps" {
			return p.Keys
		}
	}
	t.Fatal("no The Barrow Deeps pick")
	return nil
}

func TestAutoSimSavesFreshResults(t *testing.T) {
	a := testApp(t)
	e, _ := a.export(testKey)
	// The background runs on the options the player last ran with.
	opts := &api.UpgradeOptions{Sources: oneRaid(t, a)}
	a.save(testKey, 1, func(s *store.Saved) { s.UpgradeOptions = opts })
	if err := a.autoSim(e); err != nil {
		t.Fatal(err)
	}
	saved, err := a.Saved(testKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]*api.RunInfo{"quick": saved.QuickRun, "upgrades": saved.UpgradesRun, "top gear": saved.TopGearRun} {
		if r == nil || !r.Auto || r.Stale != "" {
			t.Errorf("%s: %+v, want a fresh background run", name, r)
		}
	}
	if saved.Upgrades == nil || saved.TopGear == nil || saved.Quick == nil {
		t.Fatalf("missing results: %+v", saved)
	}
	t.Logf("upgrades best %+v, top gear %d sets", saved.Upgrades.BestDrop, saved.TopGear.Combinations)

	// Another fight leaves them as they are, marked stale.
	if err := a.SetFight(testKey, 1, "practice/boss5"); err != nil {
		t.Fatal(err)
	}
	saved, _ = a.Saved(testKey, 1)
	if saved.UpgradesRun.Stale != "fight" || saved.Fight != "practice/boss5" {
		t.Errorf("after a fight change: fight %s, stale %q", saved.Fight, saved.UpgradesRun.Stale)
	}
}

func TestPlayerRunStopsBackground(t *testing.T) {
	a := testApp(t)
	sources := oneRaid(t, a)
	done := make(chan error, 1)
	go func() {
		_, err := a.upgradeFinder(testKey, 1, sims.DefaultFight, api.UpgradeOptions{Sources: sources}, a.background, true)
		done <- err
	}()
	for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		a.mu.Lock()
		id := a.bg.id
		a.mu.Unlock()
		if id != "" {
			break
		}
		if time.Since(start) > time.Minute {
			t.Fatal("the background run never started")
		}
	}
	start := time.Now()
	if _, err := a.QuickSim(testKey, 1, sims.DefaultFight); err != nil {
		t.Fatal(err)
	}
	t.Logf("the player's Quick Sim was done %.1f s after the click", time.Since(start).Seconds())
	if err := <-done; !errors.Is(err, errAborted) {
		t.Errorf("the background run ended with %v, want errAborted", err)
	}
	if time.Since(start) > 15*time.Second {
		t.Errorf("the player's run waited %.0f s for the background one", time.Since(start).Seconds())
	}
	if atomic.LoadInt32(&a.manual) != 0 {
		t.Errorf("manual count %d after the run", a.manual)
	}
}
