// Package app is what the UI calls: every exported method of App is one of docs/CONTRACTS.md §3.
package app

import (
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wowsims/forever/sim"
	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/addon"
	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
	"github.com/wowsims/forever-desktop/internal/luasv"
	"github.com/wowsims/forever-desktop/internal/simdata"
	"github.com/wowsims/forever-desktop/internal/sims"
	"github.com/wowsims/forever-desktop/internal/store"
	"github.com/wowsims/forever-desktop/internal/wow"
)

type App struct {
	store   *store.Store
	watcher *wow.Watcher

	mu         sync.Mutex
	catalog    *sims.Catalog
	catalogDir string
	busy       string
	progress   float64 // 0..1 of the running sim, for the ones that report it.
	inboxAt    int64   // When the inbox was last written.
	latest     string  // A newer app release, for the inbox.

	simMu sync.Mutex // One sim at a time: each already uses every core.
	auto  chan *character.Export
}

var registerOnce sync.Once

func New(st *store.Store) *App {
	registerOnce.Do(sim.RegisterAll)
	a := &App{store: st, auto: make(chan *character.Export, 32)}
	a.watcher = wow.NewWatcher(func(changed []*character.Export) {
		for _, e := range changed {
			select {
			case a.auto <- e:
			default:
			}
		}
	})
	return a
}

// Finds the install, then watches it and sims every character whose export changes, until stop is closed.
func Start(a *App, stop <-chan struct{}) {
	dir := ""
	a.store.Read(func(d *store.Data) { dir = d.WowDir })
	if !wow.Valid(dir) {
		dir = wow.Find()
		a.store.Update(func(d *store.Data) { d.WowDir = dir })
	}
	// An app update brings a newer addon: put it in, keeping the inbox.
	if v := wow.InstalledVersion(dir); v != "" && v != addon.Version() {
		if err := wow.InstallAddon(dir); err != nil {
			log.Printf("updating the addon: %v", err)
		}
	}
	a.watcher.SetDir(dir)
	go a.watcher.Run(1500*time.Millisecond, stop)
	go a.autoSims(stop)
	startUpdates(a, stop)
}

func (a *App) dir() string {
	dir := ""
	a.store.Read(func(d *store.Data) { dir = d.WowDir })
	return dir
}

func (a *App) cat() *sims.Catalog {
	a.mu.Lock()
	defer a.mu.Unlock()
	dir := a.dir()
	if a.catalog == nil || a.catalogDir != dir {
		journal := ""
		if dir != "" {
			journal = filepath.Join(dir, "Interface", "AddOns", "ForeverDungeonJournal")
		}
		a.catalog = sims.NewCatalog(journal)
		a.catalogDir = dir
	}
	return a.catalog
}

func (a *App) setBusy(s string) {
	a.mu.Lock()
	a.busy, a.progress = s, 0
	a.mu.Unlock()
}

func (a *App) setProgress(f float64) {
	a.mu.Lock()
	a.progress = f
	a.mu.Unlock()
}

// Runs f as the one sim running now, with what it is shown in Status.
func (a *App) simming(what string, f func() error) error {
	a.simMu.Lock()
	defer a.simMu.Unlock()
	a.setBusy(what)
	defer a.setBusy("")
	defer func() {
		if r := recover(); r != nil {
			log.Printf("sim panic: %v", r)
		}
	}()
	return f()
}

func groupKey(key string, group int32) string { return fmt.Sprintf("%s#%d", key, group) }

func (a *App) Status() api.Status {
	dir := a.dir()
	last, who := a.watcher.Latest()
	installed := wow.InstalledVersion(dir)
	a.mu.Lock()
	busy, progress, inboxAt := a.busy, a.progress, a.inboxAt
	a.mu.Unlock()
	return api.Status{
		WowDir: dir, Found: wow.Valid(dir),
		AddonInstalled: installed != "", AddonOutdated: installed != "" && installed != addon.Version(),
		ExportFiles: wow.ExportFiles(dir), LastExport: last, LastExportCharacter: who,
		InboxPending: inboxAt > last, Busy: busy, Progress: progress, Version: Version, SimVersion: shortCommit(simdata.SimCommit()),
	}
}

func shortCommit(c string) string {
	if len(c) > 10 {
		return c[:10]
	}
	return c
}

func (a *App) SetWowDir(path string) (api.Status, error) {
	dir := wow.Normalize(path)
	if !wow.Valid(dir) {
		return a.Status(), fmt.Errorf("%s holds no WTF or Interface folder: pick the World of Warcraft folder or its _forever_ folder", path)
	}
	a.store.Update(func(d *store.Data) { d.WowDir = dir })
	a.watcher.SetDir(dir)
	return a.Status(), nil
}

func (a *App) InstallAddon() (api.Status, error) {
	dir := a.dir()
	if !wow.Valid(dir) {
		return a.Status(), fmt.Errorf("the app has not found the game yet: set its folder first")
	}
	if err := wow.InstallAddon(dir); err != nil {
		return a.Status(), fmt.Errorf("installing the addon: %w", err)
	}
	return a.Status(), nil
}

func (a *App) export(key string) (*character.Export, error) {
	e := a.watcher.Character(key)
	if e == nil {
		return nil, fmt.Errorf("no character %s: log in on it with the addon and /reload", key)
	}
	return e, nil
}

func (a *App) Characters() []api.CharacterSummary {
	var out []api.CharacterSummary
	for _, e := range a.watcher.Characters() {
		out = append(out, a.summary(e))
	}
	return out
}

func (a *App) summary(e *character.Export) api.CharacterSummary {
	s := api.CharacterSummary{
		Key: e.Key, Name: e.Name, Realm: e.Realm, Region: e.Region, Class: e.Class, Race: e.RaceName(), Level: e.Level,
		Faction: e.Faction, Guild: e.Guild, LastSync: e.Updated,
	}
	a.store.Read(func(d *store.Data) { s.Ruleset = d.Rulesets[e.Region+"/"+e.Realm] })
	upgrades := 0
	for _, g := range e.GroupOrder() {
		grp, err := sims.ReadGroup(e, g)
		if err != nil {
			continue
		}
		ps := a.playstyle(e.Key, grp)
		name := ""
		if ps != nil {
			name = ps.API().Name
		}
		s.Specs = append(s.Specs, api.SpecSummary{
			Group: g, Active: g == e.ActiveGroup, Name: grp.Trees[grp.Main].Name,
			Icon: character.TreeIcon(e.SimClass(), grp.Main), Playstyle: name, Points: grp.Points,
		})
		a.store.Read(func(d *store.Data) {
			if g == e.ActiveGroup && ps != nil {
				s.DPS = d.DPS[groupKey(e.Key, g)+"#"+ps.ID]
				for _, h := range d.Upgrades[groupKey(e.Key, g)] {
					if h.DPS > 0 {
						upgrades++
					}
				}
			}
		})
	}
	switch {
	case upgrades == 1:
		s.Note = "1 upgrade"
	case upgrades > 1:
		s.Note = fmt.Sprintf("%d upgrades", upgrades)
	}
	if missing := missingEnchants(e); missing > 0 && s.Note == "" {
		s.Note = "1 missing enchant"
		if missing > 1 {
			s.Note = fmt.Sprintf("%d missing enchants", missing)
		}
	}
	return s
}

// The enchantable slots without an enchant, at level 60.
func missingEnchants(e *character.Export) int {
	if e.Level < 60 {
		return 0
	}
	n := 0
	for _, inv := range []int32{1, 3, 15, 5, 9, 10, 7, 8, 16} {
		if it, ok := e.Equipped[inv]; ok && it.Enchant == 0 {
			n++
		}
	}
	return n
}

// The chosen playstyle of a group, or its default.
func (a *App) playstyle(key string, g *sims.Group) *sims.Playstyle {
	id := ""
	a.store.Read(func(d *store.Data) { id = d.Playstyles[groupKey(key, g.Group)] })
	return g.Playstyle(id)
}

var rulesets = []string{"PvP", "Normal", "RP", "RP-PvP", "Hardcore"}

// Sets the ruleset of a realm, which the game shows only on the realm list before login. "" clears it.
func (a *App) SetRuleset(region, realm, ruleset string) ([]api.CharacterSummary, error) {
	if ruleset != "" && !slices.Contains(rulesets, ruleset) {
		return nil, fmt.Errorf("no ruleset %s: pick one of %s", ruleset, strings.Join(rulesets, ", "))
	}
	a.store.Update(func(d *store.Data) {
		if ruleset == "" {
			delete(d.Rulesets, region+"/"+realm)
		} else {
			d.Rulesets[region+"/"+realm] = ruleset
		}
	})
	return a.Characters(), nil
}

func (a *App) Character(key string) (api.Character, error) {
	e, err := a.export(key)
	if err != nil {
		return api.Character{}, err
	}
	db := gamedb.Get()
	c := api.Character{CharacterSummary: a.summary(e), BankUpdated: e.BankUpdated, Pet: e.PetFamily}
	var hints map[string]store.Hint
	for _, g := range e.GroupOrder() {
		grp, err := sims.ReadGroup(e, g)
		if err != nil {
			c.Warnings = append(c.Warnings, err.Error())
			continue
		}
		spec := api.Spec{
			Group: g, Active: g == e.ActiveGroup, Name: grp.Trees[grp.Main].Name, Icon: character.TreeIcon(e.SimClass(), grp.Main),
			SimSpec: strings.TrimPrefix(grp.Spec.String(), "Spec"), Talents: grp.Talents, Points: grp.Points,
		}
		for ti, tree := range grp.Trees {
			t := api.Tree{Name: tree.Name, Points: grp.Points[ti]}
			for i, td := range tree.Talents {
				icon := ""
				if s := db.Spells[td.SpellID]; s != nil {
					icon = s.Icon
				}
				t.Talents = append(t.Talents, api.Talent{Name: td.FancyName, Icon: icon, Row: td.Location.RowIdx, Col: td.Location.ColIdx, Rank: grp.Ranks[ti][i], Max: td.MaxPoints})
			}
			spec.Trees = append(spec.Trees, t)
		}
		spec.Supported, spec.Unsupported = grp.Supported()
		if spec.Supported {
			chosen := a.playstyle(key, grp)
			if chosen != nil {
				spec.Playstyle = chosen.ID
			}
			a.store.Read(func(d *store.Data) {
				for _, ps := range grp.Playstyles {
					p := ps.API()
					p.DPS = d.DPS[groupKey(key, g)+"#"+ps.ID]
					spec.Playstyles = append(spec.Playstyles, p)
				}
				if chosen != nil {
					spec.DPS = d.DPS[groupKey(key, g)+"#"+chosen.ID]
				}
				if g == e.ActiveGroup {
					hints = d.Upgrades[groupKey(key, g)]
				}
			})
			if s, warnings, err := sims.Settings(e, grp, chosen); err == nil {
				f, _ := a.cat().Fight(sims.DefaultFight)
				spec.Stats = sims.Stats(grp.Spec, sims.Request(s, sims.Encounter(sims.BaseEncounter(s), f), 1, 1))
				if g == e.ActiveGroup {
					c.Warnings = append(c.Warnings, warnings...)
				}
			}
		}
		c.Spec = append(c.Spec, spec)
	}
	eq, _ := e.Equipment()
	for slot, name := range sims.SlotNames {
		gs := api.GearSlot{Slot: name, SlotID: int32(slot)}
		if it, ok := e.Equipped[character.InventorySlot(proto.ItemSlot(slot))]; ok {
			ref := db.ItemRef(it.ID)
			gs.Item = &ref
			gs.Unknown = eq.Items[slot].GetId() == 0
			if it.Enchant != 0 {
				name := fmt.Sprintf("Enchant %d", it.Enchant)
				if en := db.Enchants[it.Enchant]; en != nil {
					name = en.Name
				}
				gs.Enchant = &api.EnchantRef{ID: it.Enchant, Name: name}
			}
			if sf := db.Suffixes[it.Suffix]; sf != nil {
				gs.Suffix = sf.Name
			}
		}
		if h, ok := hints[name]; ok && h.DPS > 0 {
			hint := h.UpgradeHint
			gs.Upgrade = &hint
		}
		c.Gear = append(c.Gear, gs)
	}
	c.Bags = sims.BagCandidates(e)
	return c, nil
}

func (a *App) Fights(key string) ([]api.FightGroup, error) {
	e, err := a.export(key)
	if err != nil {
		return nil, err
	}
	return a.cat().Groups(e.Level), nil
}

// The settings to sim a group with its chosen playstyle, the group and the fight.
func (a *App) prepare(key string, group int32, fightID string) (*character.Export, *sims.Group, *sims.Playstyle, *proto.IndividualSimSettings, api.Fight, error) {
	e, err := a.export(key)
	if err != nil {
		return nil, nil, nil, nil, api.Fight{}, err
	}
	g, err := sims.ReadGroup(e, group)
	if err != nil {
		return nil, nil, nil, nil, api.Fight{}, err
	}
	ps := a.playstyle(key, g)
	s, _, err := sims.Settings(e, g, ps)
	if err != nil {
		return nil, nil, nil, nil, api.Fight{}, err
	}
	if fightID == "" {
		fightID = sims.DefaultFight
	}
	f, ok := a.cat().Fight(fightID)
	if !ok {
		return nil, nil, nil, nil, api.Fight{}, fmt.Errorf("no fight %s", fightID)
	}
	return e, g, ps, s, f, nil
}

// The site's link to what the app sims for the group against the fight, with the swaps made: the same gear,
// talents, race, professions, rotation, buffs, consumables and encounter.
func (a *App) SimLink(key string, group int32, fightID string, swaps []api.Swap) (string, error) {
	e, g, _, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return "", err
	}
	if len(swaps) > 0 {
		if s.Player.Equipment, err = sims.ApplySwaps(e, s.Player.Equipment, swaps); err != nil {
			return "", err
		}
	}
	s.Encounter = sims.Encounter(sims.BaseEncounter(s), f)
	return sims.Link(s, g.Spec)
}

func (a *App) SetPlaystyle(key string, group int32, playstyle string) (api.Character, error) {
	e, err := a.export(key)
	if err != nil {
		return api.Character{}, err
	}
	g, err := sims.ReadGroup(e, group)
	if err != nil {
		return api.Character{}, err
	}
	if ps := g.Playstyle(playstyle); ps == nil || ps.ID != playstyle {
		return api.Character{}, fmt.Errorf("%s does not fit these talents", playstyle)
	}
	a.store.Update(func(d *store.Data) { d.Playstyles[groupKey(key, group)] = playstyle })
	return a.Character(key)
}

func (a *App) QuickSim(key string, group int32, fightID string) (*api.QuickSimResult, error) {
	e, g, ps, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	var res *api.QuickSimResult
	err = a.simming("Quick Sim for "+e.Name, func() error {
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
	if group == e.ActiveGroup {
		a.updateInbox(key, func(ic *store.InboxCharacter) {
			ic.DPS = res.DPS
			ic.Spec = g.Trees[g.Main].Name + " · " + ps.API().Name
			ic.Fight = f.Name
		})
	}
	return res, nil
}

func (a *App) ComparePlaystyles(key string, group int32, fightID string) ([]api.Playstyle, error) {
	e, err := a.export(key)
	if err != nil {
		return nil, err
	}
	g, err := sims.ReadGroup(e, group)
	if err != nil {
		return nil, err
	}
	if fightID == "" {
		fightID = sims.DefaultFight
	}
	f, ok := a.cat().Fight(fightID)
	if !ok {
		return nil, fmt.Errorf("no fight %s", fightID)
	}
	var out []api.Playstyle
	err = a.simming("Comparing playstyles for "+e.Name, func() error {
		for i := range g.Playstyles {
			ps := &g.Playstyles[i]
			p := ps.API()
			if ps.Usable {
				s, _, err := sims.Settings(e, g, ps)
				if err != nil {
					return err
				}
				if p.DPS, err = sims.DPS(s, f, sims.CompareIterations); err != nil {
					return err
				}
				if f.ID == sims.DefaultFight {
					a.store.Update(func(d *store.Data) { d.DPS[groupKey(key, group)+"#"+ps.ID] = p.DPS })
				}
			}
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// Sims the group's gear under other talents: the other spec group's, every preset build of the class and the pasted
// talent strings, beside its own.
func (a *App) CompareTalents(key string, group int32, fightID string, pasted []string) (*api.TalentCompare, error) {
	e, g, ps, _, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	var res *api.TalentCompare
	err = a.simming("Comparing talents for "+e.Name, func() error {
		var err error
		res, err = sims.CompareTalents(e, g, ps, f, pasted, a.setProgress)
		return err
	})
	return res, err
}

// Where the group's gear can come from, every item there the character could wear, and what the spec can rank on.
func (a *App) DropsSetup(key string, group int32) (*api.DropsSetup, error) {
	e, g, _, s, _, err := a.prepare(key, group, "")
	if err != nil {
		return nil, err
	}
	return sims.DropsSetup(e, s.GetPlayer().GetEquipment(), sims.RankingMetrics(g.Spec)), nil
}

func (a *App) UpgradeFinder(key string, group int32, fightID string, opts api.UpgradeOptions) (*api.UpgradeResult, error) {
	e, g, _, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	var res *api.UpgradeResult
	err = a.simming("Upgrade Finder for "+e.Name, func() error {
		var err error
		res, err = sims.UpgradeFinder(s, g.Spec, e, f, opts, a.setProgress)
		return err
	})
	if err != nil {
		return nil, err
	}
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
		slot := it.Slot
		if cur, ok := hints[slot]; !ok || h.DPS > cur.DPS {
			hints[slot] = h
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

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// What Top Gear can try for the group: the gear, bags and bank by slot, and the enchants each slot can take.
func (a *App) TopGearSetup(key string, group int32) (*api.TopGearSetup, error) {
	e, g, _, s, _, err := a.prepare(key, group, "")
	if err != nil {
		return nil, err
	}
	return sims.TopGearSetup(e, s, g.Spec), nil
}

// How many gear sets Top Gear would sim with the options.
func (a *App) TopGearCount(key string, group int32, fightID string, opts api.TopGearOptions) (int32, error) {
	e, _, _, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return 0, err
	}
	return sims.TopGearCount(s, e, f, opts)
}

func (a *App) TopGear(key string, group int32, fightID string, opts api.TopGearOptions) (*api.TopGearResult, error) {
	e, g, _, s, f, err := a.prepare(key, group, fightID)
	if err != nil {
		return nil, err
	}
	var res *api.TopGearResult
	err = a.simming("Top Gear for "+e.Name, func() error {
		var err error
		res, err = sims.TopGear(s, g.Spec, e, f, opts, a.setProgress)
		return err
	})
	return res, err
}

// Puts a gear set in the inbox: what the character wears with the swaps made.
func (a *App) SendSetToGame(key string, name string, swaps []api.Swap) (api.Status, error) {
	e, err := a.export(key)
	if err != nil {
		return a.Status(), err
	}
	items := map[int32]int32{}
	for _, sw := range swaps {
		slot := -1
		for i, n := range sims.SlotNames {
			if n == sw.Slot {
				slot = i
			}
		}
		if slot < 0 {
			return a.Status(), fmt.Errorf("unknown slot %s", sw.Slot)
		}
		// An equipment set holds items, not enchants: a swap of the enchant alone stays out of it.
		if sw.From != nil && sw.From.ID == sw.To.ID {
			continue
		}
		items[character.InventorySlot(proto.ItemSlot(slot))] = sw.To.ID
	}
	if len(items) == 0 {
		return a.Status(), fmt.Errorf("the set changes no item, only enchants")
	}
	if name == "" {
		name = "WoWSims"
	}
	a.updateInbox(e.Key, func(ic *store.InboxCharacter) {
		ic.Sets = append([]store.InboxSet{{Name: name, Items: items}}, ic.Sets...)
		if len(ic.Sets) > 3 {
			ic.Sets = ic.Sets[:3]
		}
	})
	return a.Status(), nil
}

// Has the addon tell the player in game that a newer app is out.
func (a *App) noteUpdateInGame(latest string) {
	a.mu.Lock()
	a.latest = latest
	a.mu.Unlock()
	go a.updateInbox("", nil)
}

// Changes what the inbox holds for a character (f may be nil) and writes the inbox file.
func (a *App) updateInbox(key string, f func(ic *store.InboxCharacter)) {
	var inbox luasv.Table
	a.mu.Lock()
	latest := a.latest
	a.mu.Unlock()
	a.store.Update(func(d *store.Data) {
		if f != nil {
			ic := d.Inbox[key]
			if ic == nil {
				ic = &store.InboxCharacter{}
				d.Inbox[key] = ic
			}
			f(ic)
		}
		inbox = inboxTable(d.Inbox)
	})
	// The newest app release the game should mention, when this copy is older.
	if latest != "" {
		inbox["app"] = luasv.Table{"version": Version, "latest": latest}
	}
	dir := a.dir()
	if !wow.Valid(dir) || wow.InstalledVersion(dir) == "" {
		return
	}
	if err := wow.WriteInbox(dir, inbox); err != nil {
		log.Printf("writing the inbox: %v", err)
		return
	}
	a.mu.Lock()
	a.inboxAt = time.Now().Unix()
	a.mu.Unlock()
}

func inboxTable(all map[string]*store.InboxCharacter) luasv.Table {
	chars := luasv.Table{}
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ic := all[k]
		ups := luasv.Table{}
		for id, h := range ic.Upgrades {
			ups[float64(id)] = luasv.Table{"dps": h.DPS, "source": h.Source}
		}
		sets := luasv.Table{}
		for i, s := range ic.Sets {
			items := luasv.Table{}
			for slot, id := range s.Items {
				items[float64(slot)] = float64(id)
			}
			sets[float64(i+1)] = luasv.Table{"name": s.Name, "items": items}
		}
		chars[k] = luasv.Table{"dps": round1(ic.DPS), "spec": ic.Spec, "fight": ic.Fight, "upgrades": ups, "sets": sets}
	}
	return luasv.Table{"format": 1.0, "id": time.Now().UTC().Format("20060102T150405"), "characters": chars}
}

// Quick Sims each character whose export changed, with its active spec and playstyle on the default fight.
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
			if _, err := a.QuickSim(e.Key, e.ActiveGroup, sims.DefaultFight); err != nil {
				log.Printf("auto sim of %s: %v", e.Key, err)
			}
			a.store.Update(func(d *store.Data) { d.Seen[e.Key] = e.Updated })
		}
	}
}
