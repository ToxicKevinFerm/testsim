package sims

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"os"
	"strings"
	"testing"

	googleProto "google.golang.org/protobuf/proto"

	"github.com/wowsims/forever/sim"
	"github.com/wowsims/forever/sim/core/proto"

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
	e.Bags = []character.BagEntry{{Item: character.ItemString{ID: 19107}}, {Item: character.ItemString{ID: 22321}}, {Item: character.ItemString{ID: 2099}}}
	g, _ := ReadGroup(e, 1)
	ps := g.Playstyle("sv_weave")
	s, _, err := Settings(e, g, ps)
	if err != nil {
		t.Fatal(err)
	}
	cat := NewCatalog("/mnt/c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns/ForeverDungeonJournal")
	f, _ := cat.Fight(DefaultFight)
	var zones []int32
	for _, inst := range cat.Near(60) {
		t.Logf("instance %s (%d) lvl %d-%d, %d bosses", inst.Name, inst.ZoneID, inst.MinLevel, inst.MaxLevel, len(inst.Bosses))
		if !inst.Raid {
			t.Errorf("%s is listed at level 60; only raids are", inst.Name)
		}
		if inst.ZoneID == 16871 {
			zones = append(zones, inst.ZoneID)
		}
	}
	up, err := UpgradeFinder(s, g.Spec, e, cat, f, zones, []string{"crafted"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("upgrades: base %.1f, %d items in %.1f s", up.BaseDPS, up.Checked, up.Seconds)
	for _, b := range up.Bosses {
		t.Logf("  %s (%s) best %+.1f: %s %+.1f ± %.1f (%s)", b.Name, b.Zone, b.Best, b.Items[0].Item.Name, b.Items[0].DPS, b.Items[0].Stdev, b.Items[0].Slot)
	}
	bags, err := BestInBags(s, e, f, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bags: base %.1f, %d sets in %.1f s", bags.BaseDPS, bags.Checked, bags.Seconds)
	for _, set := range bags.Sets {
		t.Logf("  %.1f (%+.1f ± %.1f) tie=%v %d swaps", set.DPS, set.Delta, set.Stdev, set.Tie, len(set.Swaps))
		for _, sw := range set.Swaps {
			t.Logf("      %s -> %s", sw.Slot, sw.To.Name)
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
