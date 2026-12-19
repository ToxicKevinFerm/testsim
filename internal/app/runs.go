package app

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wowsims/forever/sim/core/simsignals"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/sims"
	"github.com/wowsims/forever-desktop/internal/store"
)

// The tools' runs. A run the player starts goes first: it stops a background run, which runs again later. Every
// result is saved per spec group with what it was simmed on, so it shows again after a restart and says when the
// character has changed since.

var errAborted = errors.New("stopped for a run the player started")

// The background state, under App.mu.
type bgState struct {
	active bool
	id     string // The bulk run's request id, for simsignals.AbortById.
}

// A way to run a tool: simming for the player's runs, background for the ones after an export.
type runner func(what string, f func(h *sims.Hooks) error) error

// Runs f as the one sim running now, ahead of any background run, with what it is shown in Status.
func (a *App) simming(what string, f func(h *sims.Hooks) error) error {
	atomic.AddInt32(&a.manual, 1)
	defer atomic.AddInt32(&a.manual, -1)
	a.mu.Lock()
	id := a.bg.id
	a.mu.Unlock()
	if id != "" {
		simsignals.AbortById(id)
	}
	a.simMu.Lock()
	defer a.simMu.Unlock()
	return a.runLocked(what, f, &sims.Hooks{Progress: a.setProgress})
}

// Runs f in the background: not while the player has a run waiting, and stopped when one comes.
func (a *App) background(what string, f func(h *sims.Hooks) error) error {
	if atomic.LoadInt32(&a.manual) > 0 {
		return errAborted
	}
	a.simMu.Lock()
	defer a.simMu.Unlock()
	if atomic.LoadInt32(&a.manual) > 0 {
		return errAborted
	}
	a.mu.Lock()
	a.bg = bgState{active: true}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.bg = bgState{}
		a.mu.Unlock()
	}()
	h := &sims.Hooks{Progress: a.setProgress, Started: func(id string) {
		a.mu.Lock()
		a.bg.id = id
		a.mu.Unlock()
		if atomic.LoadInt32(&a.manual) > 0 {
			simsignals.AbortById(id)
		}
	}}
	err := a.runLocked(what+" · in the background", f, h)
	if atomic.LoadInt32(&a.manual) > 0 {
		return errAborted
	}
	return err
}

func (a *App) runLocked(what string, f func(h *sims.Hooks) error, h *sims.Hooks) (err error) {
	a.setBusy(what)
	defer a.setBusy("")
	defer func() {
		if r := recover(); r != nil {
			log.Printf("sim panic: %v", r)
			err = fmt.Errorf("the sim stopped: %v", r)
		}
	}()
	return f(h)
}

// The fight every tool of the group sims: the one the player picked, else the 3 minute boss.
func (a *App) fightOf(key string, group int32) string {
	id := ""
	a.store.Read(func(d *store.Data) { id = d.Fights[groupKey(key, group)] })
	if _, ok := a.cat().Fight(id); !ok {
		return sims.DefaultFight
	}
	return id
}

// Picks the fight every tool of the group sims.
func (a *App) SetFight(key string, group int32, fightID string) error {
	if _, ok := a.cat().Fight(fightID); !ok {
		return fmt.Errorf("no fight %s", fightID)
	}
	a.store.Update(func(d *store.Data) { d.Fights[groupKey(key, group)] = fightID })
	return nil
}

// What a run is on now: the export's fingerprints and the fight.
func (a *App) runNow(key string, group int32, fightID string, auto bool) (*store.Run, error) {
	e, err := a.export(key)
	if err != nil {
		return nil, err
	}
	g, err := sims.ReadGroup(e, group)
	if err != nil {
		return nil, err
	}
	gear, bags, talents := sims.Fingerprints(e, g, a.playstyle(key, g))
	return &store.Run{At: time.Now().Unix(), Fight: fightID, Auto: auto, Gear: gear, Bags: bags, Talents: talents}, nil
}

// Why a saved run no longer matches now, or "": the gear, the bags (when the tool reads them), the talents or the fight.
func staleOf(r, now *store.Run, fight string, readsBags bool) string {
	switch {
	case r.Gear != now.Gear:
		return "gear"
	case readsBags && r.Bags != now.Bags:
		return "bags"
	case r.Talents != now.Talents:
		return "talents"
	case r.Fight != fight:
		return "fight"
	}
	return ""
}

func (a *App) save(key string, group int32, f func(s *store.Saved)) {
	a.store.Update(func(d *store.Data) {
		s := d.Saved[groupKey(key, group)]
		if s == nil {
			s = &store.Saved{}
			d.Saved[groupKey(key, group)] = s
		}
		f(s)
	})
	a.mu.Lock()
	a.savedAt = time.Now().UnixMilli()
	a.mu.Unlock()
}

// The group's fight, each tool's last result with what it ran on, and the options the player last ran them with.
func (a *App) Saved(key string, group int32) (*api.Saved, error) {
	fight := a.fightOf(key, group)
	now, err := a.runNow(key, group, fight, false)
	if err != nil {
		return nil, err
	}
	out := &api.Saved{Fight: fight}
	info := func(r *store.Run, readsBags bool) *api.RunInfo {
		if r == nil {
			return nil
		}
		return &api.RunInfo{At: r.At, Fight: r.Fight, Auto: r.Auto, Stale: staleOf(r, now, fight, readsBags)}
	}
	a.store.Read(func(d *store.Data) {
		s := d.Saved[groupKey(key, group)]
		if s == nil {
			return
		}
		out.UpgradeOptions, out.TopGearOptions, out.Pasted = s.UpgradeOptions, s.TopGearOptions, s.Pasted
		out.Quick, out.QuickRun = s.Quick, info(s.QuickRun, false)
		out.Upgrades, out.UpgradesRun = s.Upgrades, info(s.UpgradesRun, false)
		out.TopGear, out.TopGearRun = s.TopGear, info(s.TopGearRun, true)
		out.Talents, out.TalentsRun = s.Talents, info(s.TalentsRun, false)
	})
	return out, nil
}

func (a *App) QuickSim(key string, group int32, fightID string) (*api.QuickSimResult, error) {
	return a.quickSim(key, group, fightID, a.simming, false)
}

func (a *App) quickSim(key string, group int32, fightID string, run runner, auto bool) (*api.QuickSimResult, error) {
	e, g, ps, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	r, err := a.runNow(key, group, f.ID, auto)
	if err != nil {
		return nil, err
	}
	var res *api.QuickSimResult
	err = run("Quick Sim for "+e.Name, func(*sims.Hooks) error {
		var err error
		res, err = sims.QuickSim(s, g.Spec, f, ps.API().Name)
		return err
	})
	if err != nil {
		return nil, err
	}
	if f.ID == sims.DefaultFight {
		a.store.Update(func(d *store.Data) { d.DPS[groupKey(key, group)+"#"+ps.ID] = res.DPS })
	}
	a.save(key, group, func(s *store.Saved) { s.Quick, s.QuickRun = res, r })
	if group == e.ActiveGroup {
		a.updateInbox(key, func(ic *store.InboxCharacter) {
			ic.DPS = res.DPS
			ic.Spec = g.Trees[g.Main].Name + " · " + ps.API().Name
			ic.Fight = f.Name
		})
	}
	return res, nil
}

// Sims the group's gear under other talents: the other spec group's, every preset build of the class and the pasted
// talent strings, beside its own.
func (a *App) CompareTalents(key string, group int32, fightID string, pasted []string) (*api.TalentCompare, error) {
	e, g, ps, _, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	r, err := a.runNow(key, group, f.ID, false)
	if err != nil {
		return nil, err
	}
	var res *api.TalentCompare
	err = a.simming("Comparing talents for "+e.Name, func(h *sims.Hooks) error {
		var err error
		res, err = sims.CompareTalents(e, g, ps, f, pasted, h)
		return err
	})
	if err != nil {
		return nil, err
	}
	a.save(key, group, func(s *store.Saved) { s.Talents, s.TalentsRun, s.Pasted = res, r, pasted })
	return res, nil
}

func (a *App) UpgradeFinder(key string, group int32, fightID string, opts api.UpgradeOptions) (*api.UpgradeResult, error) {
	return a.upgradeFinder(key, group, fightID, opts, a.simming, false)
}

func (a *App) upgradeFinder(key string, group int32, fightID string, opts api.UpgradeOptions, run runner, auto bool) (*api.UpgradeResult, error) {
	e, g, _, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	r, err := a.runNow(key, group, f.ID, auto)
	if err != nil {
		return nil, err
	}
	var res *api.UpgradeResult
	err = run("Upgrade Finder for "+e.Name, func(h *sims.Hooks) error {
		var err error
		res, err = sims.UpgradeFinder(s, g.Spec, e, f, opts, h)
		return err
	})
	if err != nil {
		return nil, err
	}
	a.save(key, group, func(s *store.Saved) {
		s.Upgrades, s.UpgradesRun = res, r
		if !auto {
			s.UpgradeOptions = &opts
		}
	})
	// The gear pane's badges and the game's tooltips read DPS; a run on another metric leaves them as they are.
	if res.Metric != "dps" {
		return res, nil
	}
	// The best upgrade per slot for the badges, and every upgrade for the tooltips.
	hints := map[string]store.Hint{}
	byItem := map[int32]store.Hint{}
	for _, it := range res.Items {
		if !it.Upgrade {
			continue
		}
		source := ""
		for _, c := range res.Cards {
			for _, ci := range c.Items {
				if ci.Item.ID == it.Item.ID && source == "" {
					// A zone's drops from no one boss, such as its trash, name the zone too.
					source = c.Label
					if strings.Contains(c.Key, ":other:") {
						source += " (" + c.Detail + ")"
					}
				}
			}
		}
		h := store.Hint{UpgradeHint: api.UpgradeHint{Item: it.Item, DPS: round1(it.Gain), Source: source}, Fight: f.Name}
		if cur, ok := hints[it.Slot]; !ok || h.DPS > cur.DPS {
			hints[it.Slot] = h
		}
		if cur, ok := byItem[it.Item.ID]; !ok || h.DPS > cur.DPS {
			byItem[it.Item.ID] = h
		}
	}
	a.store.Update(func(d *store.Data) { d.Upgrades[groupKey(key, group)] = hints })
	if group == e.ActiveGroup {
		a.updateInbox(key, func(ic *store.InboxCharacter) { ic.Upgrades = byItem })
	}
	return res, nil
}

func (a *App) TopGear(key string, group int32, fightID string, opts api.TopGearOptions) (*api.TopGearResult, error) {
	return a.topGear(key, group, fightID, opts, a.simming, false)
}

func (a *App) topGear(key string, group int32, fightID string, opts api.TopGearOptions, run runner, auto bool) (*api.TopGearResult, error) {
	e, g, _, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	r, err := a.runNow(key, group, f.ID, auto)
	if err != nil {
		return nil, err
	}
	var res *api.TopGearResult
	err = run("Top Gear for "+e.Name, func(h *sims.Hooks) error {
		var err error
		res, err = sims.TopGear(s, g.Spec, e, f, opts, h)
		return err
	})
	if err != nil {
		return nil, err
	}
	a.save(key, group, func(s *store.Saved) {
		s.TopGear, s.TopGearRun = res, r
		if !auto {
			s.TopGearOptions = &opts
		}
	})
	return res, nil
}

// The most gear sets Top Gear sims on its own after an export; a bigger run waits for the player.
const backgroundTopGearLimit = 20000

// After each export, sims what changed for the character's active spec on its fight, on the options the player last
// ran each tool with (else the defaults): a Quick Sim, the Upgrade Finder and Top Gear. A result that still matches the
// character is left as it is. A run the player starts stops this one; it runs again once the player's is done.
func (a *App) autoSims(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case e := <-a.auto:
			seen := int64(0)
			a.store.Read(func(d *store.Data) { seen = d.Seen[e.Key] })
			if seen == e.Updated {
				continue
			}
			err := a.autoSim(e)
			if errors.Is(err, errAborted) {
				go a.requeue(e, stop)
				continue
			}
			if err != nil {
				log.Printf("auto sims of %s: %v", e.Key, err)
			}
			a.store.Update(func(d *store.Data) { d.Seen[e.Key] = e.Updated })
		}
	}
}

// Sends the export back to the queue once the player has run nothing for a while.
func (a *App) requeue(e *character.Export, stop <-chan struct{}) {
	quiet := 0
	for quiet < 10 {
		select {
		case <-stop:
			return
		case <-time.After(time.Second):
		}
		if atomic.LoadInt32(&a.manual) > 0 {
			quiet = 0
		} else {
			quiet++
		}
	}
	select {
	case a.auto <- e:
	default:
	}
}

func (a *App) autoSim(e *character.Export) error {
	key, group := e.Key, e.ActiveGroup
	g, err := sims.ReadGroup(e, group)
	if err != nil {
		return err
	}
	if ok, _ := g.Supported(); !ok {
		return nil
	}
	fight := a.fightOf(key, group)
	saved, err := a.Saved(key, group)
	if err != nil {
		return err
	}
	fresh := func(r *api.RunInfo) bool { return r != nil && r.Stale == "" }
	// The character list's DPS is on the 3 minute boss.
	if _, err := a.quickSim(key, group, sims.DefaultFight, a.background, true); err != nil {
		return err
	}
	if fight != sims.DefaultFight {
		if _, err := a.quickSim(key, group, fight, a.background, true); err != nil {
			return err
		}
	}
	if !fresh(saved.UpgradesRun) {
		opts := saved.UpgradeOptions
		if opts == nil {
			setup, err := a.DropsSetup(key, group)
			if err != nil {
				return err
			}
			opts = &api.UpgradeOptions{Sources: setup.Defaults}
		}
		if len(opts.Sources) > 0 {
			if _, err := a.upgradeFinder(key, group, fight, *opts, a.background, true); errors.Is(err, errAborted) {
				return err
			} else if err != nil {
				log.Printf("background Upgrade Finder for %s: %v", key, err)
			}
		}
	}
	if !fresh(saved.TopGearRun) {
		opts := saved.TopGearOptions
		if opts == nil {
			setup, err := a.TopGearSetup(key, group)
			if err != nil {
				return err
			}
			opts = &api.TopGearOptions{Enchants: map[string][]int32{}}
			for _, s := range setup.Slots {
				opts.Enchants[s.Slot] = s.Defaults
			}
		}
		n, err := a.TopGearCount(key, group, fight, *opts)
		if err == nil && n > 0 && n <= backgroundTopGearLimit {
			if _, err := a.topGear(key, group, fight, *opts, a.background, true); errors.Is(err, errAborted) {
				return err
			} else if err != nil {
				log.Printf("background Top Gear for %s: %v", key, err)
			}
		}
	}
	return nil
}
