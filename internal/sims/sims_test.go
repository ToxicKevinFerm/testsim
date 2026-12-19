package sims

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	googleProto "google.golang.org/protobuf/proto"

	"github.com/wowsims/forever/sim"
	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/simdata"
)

func init() { sim.RegisterAll() }

// A character that wears a preset build's gear with its talents, as the addon would export it.
func exportOf(t *testing.T, buildID string) *character.Export {
	t.Helper()
	var build *proto.IndividualSimSettings
	for _, b := range simdata.Builds(proto.Spec_SpecHunter) {
		if simdata.BuildID(b) == buildID {
			build = b.Settings
		}
	}
	if build == nil {
		t.Fatalf("no build %s", buildID)
	}
	e := &character.Export{
		Key: "Test/Hunter", Name: "Hunter", Realm: "Test", Class: "HUNTER", Race: "Orc", Faction: "Horde", Level: 60,
		ActiveGroup: 1, Groups: map[int32]map[int32]int32{1: {}}, Equipped: map[int32]character.ItemString{},
	}
	trees, _ := simdata.Trees(proto.Class_ClassHunter)
	for ti, tree := range splitTalents(build.Player.TalentsString) {
		for i, c := range tree {
			if r := int32(c - '0'); r > 0 {
				e.Groups[1][trees[ti].Talents[i].DefinitionID] = r
			}
		}
	}
	for slot, it := range build.Player.Equipment.Items {
		if it.GetId() == 0 {
			continue
		}
		e.Equipped[character.InventorySlot(proto.ItemSlot(slot))] = character.ItemString{ID: it.Id, Enchant: it.Enchant, Suffix: it.RandomSuffix}
	}
	return e
}

func splitTalents(s string) []string {
	out := []string{"", "", ""}
	t := 0
	for _, c := range s {
		if c == '-' {
			t++
			continue
		}
		out[t] += string(c)
	}
	return out
}

func TestQuickSimOfPresetCharacter(t *testing.T) {
	e := exportOf(t, "sv_weave")
	g, err := ReadGroup(e, 1)
	if err != nil {
		t.Fatal(err)
	}
	if g.Spec != proto.Spec_SpecHunter || g.Trees[g.Main].Name != "Survival" {
		t.Fatalf("spec %v main %d", g.Spec, g.Main)
	}
	ps := g.Playstyle("sv_weave")
	if ps == nil || ps.ID != "sv_weave" {
		t.Fatalf("playstyle %+v; have %+v", ps, g.Playstyles)
	}
	s, warnings, err := Settings(e, g, ps)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) > 0 {
		t.Fatalf("warnings: %v", warnings)
	}
	f, _ := NewCatalog("").Fight(DefaultFight)
	res, err := QuickSim(s, g.Spec, f, ps.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("DPS %.1f ± %.1f in %.1f s; %d abilities, top %s %.0f", res.DPS, res.Stdev, res.Seconds, len(res.Abilities), res.Abilities[0].Name, res.Abilities[0].DPS)
	for _, st := range res.Stats {
		t.Logf("  %s %s", st.Name, st.Value)
	}
	if res.DPS < 700 || res.DPS > 1600 {
		t.Fatalf("DPS %.1f is far from the preset's", res.DPS)
	}
}

func TestUpgradeFinderAndBags(t *testing.T) {
	e := exportOf(t, "sv_weave")
	// The gun in the bags has Sniper Scope on already.
	e.Bags = []character.BagEntry{{Item: character.ItemString{ID: 19107}}, {Item: character.ItemString{ID: 22321}}, {Item: character.ItemString{ID: 2099, Enchant: 664}}}
	g, _ := ReadGroup(e, 1)
	ps := g.Playstyle("sv_weave")
	s, _, err := Settings(e, g, ps)
	if err != nil {
		t.Fatal(err)
	}
	cat := NewCatalog("")
	f, _ := cat.Fight(DefaultFight)
	setup := DropsSetup(e, s.Player.Equipment, RankingMetrics(g.Spec))
	for _, n := range setup.Tree {
		t.Logf("source %s: %d items, %d sources", n.Label, n.Items, len(n.Leaves))
	}
	for _, p := range setup.Picks {
		t.Logf("pick %s: %d sources", p.Label, len(p.Keys))
	}
	if len(setup.Tree) == 0 || setup.Tree[0].Key != catRaid {
		t.Fatalf("the raids are not the first category")
	}
	if len(setup.Defaults) == 0 {
		t.Fatalf("nothing is ticked by default")
	}
	// One raid keeps the run short on CI's few cores; it still has bosses with several upgrades for the combined gain.
	var sources []string
	for _, p := range setup.Picks {
		if p.Label == "The Barrow Deeps" {
			sources = p.Keys
		}
	}
	if len(sources) == 0 {
		t.Fatal("no The Barrow Deeps pick")
	}
	up, err := UpgradeFinder(s, g.Spec, e, f, api.UpgradeOptions{Sources: sources, Combined: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("upgrades: now %.1f ± %.1f, %d items, %d gear sets in %.1f s", up.Current, up.Margin, up.Checked, up.Candidates, up.Seconds)
	if up.BestDrop != nil {
		t.Logf("best drop %s %+.1f ± %.1f (%s)", up.BestDrop.Item.Name, up.BestDrop.Gain, up.BestDrop.Margin, up.BestDrop.Slot)
	}
	if up.FarmFirst != nil {
		t.Logf("farm first %s (%s): %d of %d", up.FarmFirst.Label, up.FarmFirst.Detail, up.FarmFirst.Upgrades, up.FarmFirst.Total)
	}
	for _, c := range up.Cards {
		if c.Upgrades == 0 {
			continue
		}
		line := fmt.Sprintf("  %s (%s) %d of %d, loot %d, best %s %+.1f", c.Label, c.Detail, c.Upgrades, c.Total, c.LootTable, c.Best.Item.Name, c.Best.Gain)
		if c.Combined != nil {
			line += fmt.Sprintf(", together %+.1f ± %.1f (%d items, %d left out)", c.Combined.Gain, c.Combined.Margin, len(c.Combined.Items), len(c.Combined.LeftOut))
		}
		t.Log(line)
	}
	for _, it := range up.Items {
		if it.Upgrade && it.Gain <= 0 {
			t.Errorf("%s is an upgrade at %+.1f", it.Item.Name, it.Gain)
		}
	}
	tg := TopGearSetup(e, s, g.Spec)
	enchants := map[string][]int32{}
	for _, slot := range tg.Slots {
		t.Logf("top gear %s: %d worn, %d from bags, %d enchants, %d ticked", slot.Slot, len(slot.Worn), len(slot.Items), len(slot.Enchants), len(slot.Defaults))
		enchants[slot.Slot] = slot.Defaults
	}
	for _, slot := range tg.Slots {
		if slot.Slot != "Ranged" {
			continue
		}
		gun := ""
		for _, b := range slot.Items {
			if b.Item.ID == 2099 && b.Enchant != nil {
				gun = b.Item.Name
			}
		}
		marked := false
		for _, en := range slot.Enchants {
			if en.ID == 664 {
				marked = contains(en.On, gun)
			}
		}
		if gun == "" || !contains(slot.Defaults, 664) || !marked {
			t.Errorf("the bag gun's Sniper Scope: gun %q, ticked %v, marked on it %v", gun, contains(slot.Defaults, 664), marked)
		}
	}
	opts := api.TopGearOptions{Enchants: enchants}
	n, err := TopGearCount(s, e, f, opts)
	if err != nil {
		t.Fatal(err)
	}
	top, err := TopGear(s, g.Spec, e, f, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("top gear: now %.1f, %d sets (counted %d) in %.1f s", top.Current, top.Combinations, n, top.Seconds)
	for _, set := range top.Sets {
		t.Logf("  %.1f (%+.1f ± %.1f) tie=%v %d swaps", set.Value, set.Delta, set.Margin, set.Tie, len(set.Swaps))
		for _, sw := range set.Swaps {
			en := ""
			if sw.Enchant != nil {
				en = " with " + sw.Enchant.Name
			}
			t.Logf("      %s -> %s%s", sw.Slot, sw.To.Name, en)
		}
	}
}

func TestRaidEncounters(t *testing.T) {
	cat := NewCatalog("")
	for _, inst := range cat.Near(37) {
		if inst.Raid {
			t.Errorf("%s is listed at level 37", inst.Name)
		}
	}
	if len(cat.Near(37)) == 0 {
		t.Error("no dungeons at level 37")
	}
	f, ok := cat.Fight("raid/3339")
	if !ok {
		t.Fatal("no Time-Lost Battalion")
	}
	enc := Encounter(BaseEncounter(simdata.Defaults(proto.Spec_SpecHunter).Settings), f)
	want := []proto.MobType{proto.MobType_MobTypeHumanoid, proto.MobType_MobTypeGiant, proto.MobType_MobTypeDragonkin}
	if len(enc.Targets) != 3 || enc.Duration != 268 {
		t.Fatalf("targets %d, duration %v", len(enc.Targets), enc.Duration)
	}
	for i, tg := range enc.Targets {
		if tg.MobType != want[i] || tg.Level != 63 {
			t.Errorf("target %d: %s %v level %d", i, tg.Name, tg.MobType, tg.Level)
		}
	}
	if ony, _ := cat.Fight("raid/251084"); len(ony.Enemies) != 1 || ony.MobType != "Dragonkin" || ony.RaidSize != 40 {
		t.Fatalf("Onyxia: %+v", ony)
	}
	e := exportOf(t, "sv_weave")
	g, _ := ReadGroup(e, 1)
	s, _, _ := Settings(e, g, g.Playstyle("sv_weave"))
	for _, id := range []string{"raid/3484", "raid/3489"} {
		f, _ := cat.Fight(id)
		res, err := QuickSim(s, g.Spec, f, "Weave")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s (%d targets, %s): %.1f DPS", f.Name, len(f.Enemies), f.MobType, res.DPS)
	}
}

func TestLinkDecodesToTheSimmedSettings(t *testing.T) {
	e := exportOf(t, "sv_weave")
	g, _ := ReadGroup(e, 1)
	s, _, _ := Settings(e, g, g.Playstyle("sv_weave"))
	f, _ := NewCatalog("").Fight("raid/3484")
	s.Encounter = Encounter(BaseEncounter(s), f)
	link, err := Link(s, g.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link, SiteBase+"hunter/dps/#") {
		t.Fatalf("link %s", link[:60])
	}
	raw, err := base64.StdEncoding.DecodeString(strings.SplitN(link, "#", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(zr)
	got := &proto.IndividualSimSettings{}
	if err := googleProto.Unmarshal(data, got); err != nil {
		t.Fatal(err)
	}
	if got.ApiVersion == 0 || got.Player.ApiVersion != got.ApiVersion || got.Encounter.Duration != 169 {
		t.Fatalf("version %d/%d, duration %v", got.ApiVersion, got.Player.ApiVersion, got.Encounter.Duration)
	}
	got.ApiVersion, got.Player.ApiVersion = 0, 0
	stampVersion(got.ProtoReflect(), 0)
	want := googleProto.Clone(s).(*proto.IndividualSimSettings)
	stampVersion(want.ProtoReflect(), 0)
	if !googleProto.Equal(got, want) {
		t.Fatal("the link does not hold the simmed settings")
	}
	t.Logf("%d characters", len(link))
	if out := os.Getenv("SIM_LINK_OUT"); out != "" {
		os.WriteFile(out, []byte(link), 0o644)
	}
}

func TestParseTalents(t *testing.T) {
	trees, _ := simdata.Trees(proto.Class_ClassHunter)
	for in, want := range map[string]string{
		"-00530501114-500230230050221051":                                           "-00530501114-500230230050221051",
		"https://www.wowhead.com/classic/talent-calc/hunter/502-0053552501520051-5": "502-0053552501520051-5",
		"5000025050": "5000025050",
	} {
		if got, err := ParseTalents(in, trees); err != nil || got != want {
			t.Errorf("ParseTalents(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"nonsense", "9999999999999999999999999-5", "0-0-0", "https://www.wowhead.com/classic/talent-calc/hunter/-055030511-5002302300502210-5"} {
		if got, err := ParseTalents(in, trees); err == nil {
			t.Errorf("ParseTalents(%q) = %q; want an error", in, got)
		}
	}
}

func TestCompareTalents(t *testing.T) {
	e := exportOf(t, "sv_weave")
	g, _ := ReadGroup(e, 1)
	f, _ := NewCatalog("").Fight(DefaultFight)
	res, err := CompareTalents(e, g, g.Playstyle("sv_weave"), f, []string{"nonsense", "502-0053552501520051-5"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Builds[0].Kind != "yours" || res.Builds[len(res.Builds)-1].Error == "" {
		t.Fatalf("want the character's own talents first and the unread paste last: %+v", res.Builds)
	}
	for _, b := range res.Builds {
		t.Logf("%-16s %-7s %-12s %-16s %.1f %+.1f ± %.1f %s", b.Name, b.Kind, b.Tree, b.Playstyle, b.Value, b.Delta, b.Margin, b.Error)
		if b.Kind == "preset" && b.Value == 0 {
			t.Errorf("%s was not simmed: %s", b.Name, b.Error)
		}
	}
}
