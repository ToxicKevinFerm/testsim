// Package sims runs the sim for a character: Quick Sim, playstyle and talent comparison, Top Gear and the Upgrade
// Finder.
package sims

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	googleProto "google.golang.org/protobuf/proto"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/stats"
	"github.com/wowsims/forever/sim/siml"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/simdata"
)

// What the app knows about a playstyle id, the file name of a preset build. Others take their name from the id.
var playstyleInfo = map[string]struct {
	name, description string
	difficulty        int32
	preference        int // Lower is offered first when nothing is chosen yet.
}{
	"sv_weave":       {"Weave", "Step in for Raptor Strike between Auto Shots", 3, 0},
	"sv_melee":       {"Melee", "Fight in melee, shoot on the way back", 2, 1},
	"sv":             {"Turret", "Stand at range and shoot", 1, 2},
	"mm":             {"Turret", "Stand at range and shoot", 1, 0},
	"bm":             {"Turret with hawk", "Stand at range while your hawk fights", 1, 0},
	"holy_shock":     {"Holy Shock", "The Holy Shock build", 2, 1},
	"unsealed_wrath": {"Unsealed Wrath", "The Unsealed Wrath build", 2, 0},
	"default":        {"Default", "The sim's default rotation for the spec", 1, 0},
}

func playstyleName(id string) (string, string, int32, int) {
	if info, ok := playstyleInfo[id]; ok {
		return info.name, info.description, info.difficulty, info.preference
	}
	words := strings.Split(id, "_")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " "), "", 2, 5
}

// One spec group of a character, read for the sim.
type Group struct {
	Group      int32
	Ranks      [][]int32
	Trees      []simdata.TreeDef
	Points     []int32
	Main       int
	Spec       proto.Spec
	Talents    string
	Defaults   *siml.File
	Playstyles []Playstyle
}

type Playstyle struct {
	ID     string
	Build  *siml.File // nil for the spec's defaults alone.
	Usable bool
	Note   string
	pref   int
}

func ReadGroup(e *character.Export, group int32) (*Group, error) {
	ranks, trees, err := e.TreeRanks(group)
	if err != nil {
		return nil, err
	}
	g := &Group{Group: group, Ranks: ranks, Trees: trees, Points: character.Points(ranks)}
	g.Main = character.MainTree(g.Points)
	g.Spec = character.SimSpec(e.SimClass(), g.Main)
	g.Talents = character.TalentString(ranks)
	g.Defaults = simdata.Defaults(g.Spec)
	if g.Defaults == nil {
		return g, nil
	}
	for _, b := range simdata.Builds(g.Spec) {
		ps := Playstyle{ID: simdata.BuildID(b), Build: b, Usable: true}
		_, _, _, ps.pref = playstyleName(ps.ID)
		if buildMain := character.MainTree(pointsOf(b.Settings.GetPlayer().GetTalentsString())); buildMain != g.Main {
			ps.Usable = false
			ps.Note = fmt.Sprintf("Needs %s talents", trees[buildMain].Name)
		}
		g.Playstyles = append(g.Playstyles, ps)
	}
	if len(g.Playstyles) == 0 {
		g.Playstyles = append(g.Playstyles, Playstyle{ID: "default", Usable: true})
	}
	sort.SliceStable(g.Playstyles, func(i, j int) bool {
		a, b := g.Playstyles[i], g.Playstyles[j]
		if a.Usable != b.Usable {
			return a.Usable
		}
		return a.pref < b.pref
	})
	return g, nil
}

func pointsOf(talents string) []int32 {
	out := make([]int32, 3)
	for t, tree := range strings.Split(talents, "-") {
		if t > 2 {
			break
		}
		for _, c := range tree {
			if c >= '0' && c <= '9' {
				out[t] += c - '0'
			}
		}
	}
	return out
}

func (g *Group) Supported() (bool, string) {
	if g.Defaults == nil {
		return false, fmt.Sprintf("The app cannot sim %s yet: its presets are not in SIML in the sim yet.", strings.TrimPrefix(g.Spec.String(), "Spec"))
	}
	return true, ""
}

// The playstyle with the id, or the first usable one when id is "" or unknown.
func (g *Group) Playstyle(id string) *Playstyle {
	for i := range g.Playstyles {
		if g.Playstyles[i].ID == id && g.Playstyles[i].Usable {
			return &g.Playstyles[i]
		}
	}
	for i := range g.Playstyles {
		if g.Playstyles[i].Usable {
			return &g.Playstyles[i]
		}
	}
	return nil
}

func (p *Playstyle) API() api.Playstyle {
	name, desc, diff, _ := playstyleName(p.ID)
	return api.Playstyle{ID: p.ID, Name: name, Description: desc, Difficulty: diff, Usable: p.Usable, Note: p.Note}
}

// The character's settings for the group and playstyle: the spec's defaults, the build loaded over them as the site
// loads one, then the character's race, professions, talents and gear.
func Settings(e *character.Export, g *Group, ps *Playstyle) (*proto.IndividualSimSettings, []string, error) {
	if ok, why := g.Supported(); !ok {
		return nil, nil, fmt.Errorf("%s", why)
	}
	s := googleProto.Clone(g.Defaults.Settings).(*proto.IndividualSimSettings)
	if ps != nil && ps.Build != nil {
		siml.LoadBuild(s, ps.Build.Settings)
	}
	eq, warnings := e.Equipment()
	p := s.Player
	p.Name = e.Name
	p.Race = e.SimRace()
	p.Class = e.SimClass()
	p.Equipment = eq
	p.TalentsString = g.Talents
	p.Profession1, p.Profession2 = e.SimProfessions()
	p.EnableItemSwap = false
	p.ItemSwap = nil
	if e.Level < 60 {
		warnings = append(warnings, fmt.Sprintf("the sim plays every character at level 60; %s is %d", e.Name, e.Level))
	}
	return s, warnings, nil
}

// The request the site's individual sim sends for settings (cmd/wowsimcli's individualSimRequest): the player alone in
// the first of five parties, with the settings' buffs, debuffs, tanks and target dummies, against encounter. A ring
// enchant needs Enchanting, so without it rings are simmed without their enchants.
func Request(s *proto.IndividualSimSettings, encounter *proto.Encounter, iterations int32, seed int64) *proto.RaidSimRequest {
	player := googleProto.Clone(s.GetPlayer()).(*proto.Player)
	if player.Profession1 != proto.Profession_Enchanting && player.Profession2 != proto.Profession_Enchanting {
		for _, slot := range []proto.ItemSlot{proto.ItemSlot_ItemSlotFinger1, proto.ItemSlot_ItemSlotFinger2} {
			if items := player.GetEquipment().GetItems(); int(slot) < len(items) && items[slot] != nil {
				items[slot].Enchant = 0
			}
		}
	}
	orEmpty := func(m googleProto.Message) googleProto.Message {
		if m.ProtoReflect().IsValid() {
			return m
		}
		return m.ProtoReflect().Type().New().Interface()
	}
	raid := core.SinglePlayerRaidProto(player,
		orEmpty(s.PartyBuffs).(*proto.PartyBuffs), orEmpty(s.RaidBuffs).(*proto.RaidBuffs), orEmpty(s.Debuffs).(*proto.Debuffs))
	for len(raid.Parties) < 5 {
		raid.Parties = append(raid.Parties, &proto.Party{})
	}
	raid.Tanks = s.Tanks
	raid.TargetDummies = s.TargetDummies
	return &proto.RaidSimRequest{
		Raid:       raid,
		Encounter:  encounter,
		SimOptions: &proto.SimOptions{Iterations: iterations, RandomSeed: seed},
		Type:       proto.SimType_SimTypeIndividual,
	}
}

// The settings' own encounter, or the site's default fight: 180 s varied by 5 s against one raid target.
func BaseEncounter(s *proto.IndividualSimSettings) *proto.Encounter {
	if enc := s.GetEncounter(); enc != nil && len(enc.Targets) > 0 {
		return googleProto.Clone(enc).(*proto.Encounter)
	}
	target := core.FreshDefaultTargetConfig()
	target.Id, target.Name = 31146, "Raid Target"
	target.Stats[stats.Health] = 1428900
	target.Stats[stats.BlockValue] = 54
	return &proto.Encounter{
		Duration: 180, DurationVariation: 5, ExecuteProportion_20: 0.2, ExecuteProportion_35: 0.35,
		Targets: []*proto.Target{target},
	}
}

// What a run's result depends on from the export, each as a short hash, so a saved result can tell it is stale: the
// gear (with the level, race and professions it is worn under), the bags and bank, and the talents with the playstyle.
func Fingerprints(e *character.Export, g *Group, ps *Playstyle) (gear, bags, talents string) {
	var gl []string
	for slot, it := range e.Equipped {
		gl = append(gl, fmt.Sprintf("%d:%d:%d:%d", slot, it.ID, it.Enchant, it.Suffix))
	}
	for _, p := range e.Professions {
		gl = append(gl, fmt.Sprintf("p%d", p.SkillLine))
	}
	gl = append(gl, fmt.Sprintf("l%d", e.Level), "r"+e.Race)
	var bl []string
	for _, entries := range [][]character.BagEntry{e.Bags, e.Bank} {
		for _, b := range entries {
			bl = append(bl, fmt.Sprintf("%d:%d:%d", b.Item.ID, b.Item.Enchant, b.Item.Suffix))
		}
	}
	id := ""
	if ps != nil {
		id = ps.ID
	}
	return hashOf(gl), hashOf(bl), hashOf([]string{g.Talents, id})
}

func hashOf(parts []string) string {
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:6])
}
