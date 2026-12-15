package sims

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	googleProto "google.golang.org/protobuf/proto"

	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/gamedb"
	"github.com/wowsims/forever-desktop/internal/luasv"
)

// The practice fights, before the dungeon bosses.
var practice = []api.Fight{
	{ID: "practice/boss3", Name: "3 min boss", Icon: "inv_misc_head_dragon_01", Group: "Practice", Level: 63, MobType: "Unknown", Targets: 1, Duration: 180},
	{ID: "practice/boss5", Name: "5 min boss", Icon: "inv_misc_head_dragon_black", Group: "Practice", Level: 63, MobType: "Unknown", Targets: 1, Duration: 300},
	{ID: "practice/trash", Name: "Trash pulls", Icon: "ability_upgrademoonglaive", Group: "Practice", Level: 60, MobType: "Unknown", Targets: 5, Duration: 40},
}

const DefaultFight = "practice/boss3"

// Dungeons, their bosses and the bosses' loot, from the item database. Levels come from the Dungeon Journal addon
// when the player has it installed, else from the loot's required level.
type Catalog struct {
	Instances []*Instance
	fights    map[string]api.Fight
}

type Instance struct {
	api.Instance
	Bosses []*Boss
}

type Boss struct {
	NpcID int32
	Name  string
	Fight api.Fight
	Loot  []*proto.UIItem
}

// Builds the catalog. journalDir is the Dungeon Journal addon's folder; "" or a missing folder leaves levels estimated.
func NewCatalog(journalDir string) *Catalog {
	db := gamedb.Get()
	levels, icons := readJournal(journalDir)
	byZone := map[int32]*Instance{}
	for npcID, all := range db.DropsByNPC {
		npc := db.NPCs[npcID]
		if npc == nil {
			continue
		}
		// Only loot that is in the game now: the database marks later content ContentPhaseUnknown.
		var loot []*proto.UIItem
		for _, it := range all {
			if it.Phase != int32(proto.ContentPhase_ContentPhaseUnknown) {
				loot = append(loot, it)
			}
		}
		if len(loot) == 0 {
			continue
		}
		zoneID := npc.ZoneId
		zone := db.Zones[zoneID]
		if zone == nil || (zone.InstanceType != proto.InstanceType_InstanceTypeDungeon && zone.InstanceType != proto.InstanceType_InstanceTypeRaid) {
			continue
		}
		inst := byZone[zoneID]
		if inst == nil {
			inst = &Instance{Instance: api.Instance{ZoneID: zoneID, Name: zone.Name, MinLevel: 99}}
			byZone[zoneID] = inst
		}
		maxReq := int32(0)
		for _, it := range loot {
			if it.ReqLvl > 0 {
				inst.MinLevel = min(inst.MinLevel, it.ReqLvl)
			}
			inst.MaxLevel = max(inst.MaxLevel, it.ReqLvl)
			maxReq = max(maxReq, it.ReqLvl)
		}
		inst.Bosses = append(inst.Bosses, &Boss{NpcID: npcID, Name: npc.Name, Loot: loot, Fight: api.Fight{Level: maxReq}})
	}

	c := &Catalog{fights: map[string]api.Fight{}}
	for _, f := range practice {
		c.fights[f.ID] = f
	}
	raids := readRaids()
	for _, r := range raids {
		delete(byZone, r.ZoneID)
		for _, b := range r.Bosses {
			c.fights[b.Fight.ID] = b.Fight
		}
	}
	for _, inst := range byZone {
		// A boss drops at least two items, or one the others in the dungeon do not: trash and rares with a single
		// shared drop are left out.
		var bosses []*Boss
		for _, b := range inst.Bosses {
			if len(b.Loot) >= 2 {
				bosses = append(bosses, b)
			}
		}
		if len(bosses) == 0 {
			continue
		}
		inst.Bosses = bosses
		inst.Instance.Bosses = int32(len(bosses))
		inst.Icon = icons[journalKey(inst.Name)]
		raid := db.Zones[inst.ZoneID].InstanceType == proto.InstanceType_InstanceTypeRaid
		for _, b := range bosses {
			level, known := levels[journalKey(inst.Name)][journalKey(b.Name)]
			estimated := !known
			if !known {
				level = min(63, b.Fight.Level+3)
				if raid {
					level = 63
				}
			}
			duration := 120.0
			if raid {
				duration = 240
			}
			b.Fight = api.Fight{
				ID: fmt.Sprintf("npc/%d", b.NpcID), Name: b.Name, Icon: bossIcon(b, inst), Group: inst.Name,
				Level: level, MobType: "Unknown", Targets: 1, Duration: duration, Estimated: estimated,
			}
			c.fights[b.Fight.ID] = b.Fight
		}
		sort.Slice(inst.Bosses, func(i, j int) bool {
			if inst.Bosses[i].Fight.Level != inst.Bosses[j].Fight.Level {
				return inst.Bosses[i].Fight.Level < inst.Bosses[j].Fight.Level
			}
			return inst.Bosses[i].Name < inst.Bosses[j].Name
		})
		c.Instances = append(c.Instances, inst)
	}
	sort.Slice(c.Instances, func(i, j int) bool {
		if c.Instances[i].MaxLevel != c.Instances[j].MaxLevel {
			return c.Instances[i].MaxLevel > c.Instances[j].MaxLevel
		}
		return c.Instances[i].Name < c.Instances[j].Name
	})
	// Raids first: they are where a level 60 character's upgrades are.
	c.Instances = append(raids, c.Instances...)
	return c
}

// A boss's icon: its dungeon's, else its best-known loot's.
func bossIcon(b *Boss, inst *Instance) string {
	for _, it := range b.Loot {
		if it.Icon != "" && it.Quality >= proto.ItemQuality_ItemQualityRare {
			return it.Icon
		}
	}
	if inst.Icon != "" {
		return inst.Icon
	}
	for _, it := range b.Loot {
		if it.Icon != "" {
			return it.Icon
		}
	}
	return ""
}

func (c *Catalog) Fight(id string) (api.Fight, bool) {
	f, ok := c.fights[id]
	return f, ok
}

// The fights for a character: practice, then the raids and dungeons whose loot suits its level.
func (c *Catalog) Groups(level int32) []api.FightGroup {
	out := []api.FightGroup{{Name: "Practice", Icon: practice[0].Icon, Fights: practice}}
	for _, inst := range c.Near(level) {
		g := api.FightGroup{Name: inst.Name, Icon: inst.Icon}
		for _, b := range inst.Bosses {
			g.Fights = append(g.Fights, b.Fight)
		}
		out = append(out, g)
	}
	return out
}

// The instances whose loot a character of the level can wear and might still want: the raids at level 60, the
// dungeons around its level before that.
func (c *Catalog) Near(level int32) []*Instance {
	var out []*Instance
	for _, inst := range c.Instances {
		if level >= 60 {
			if inst.Raid {
				out = append(out, inst)
			}
		} else if !inst.Raid && inst.MaxLevel <= level && inst.MaxLevel >= level-12 {
			out = append(out, inst)
		}
	}
	return out
}

func (c *Catalog) Instance(zoneID int32) *Instance {
	for _, inst := range c.Instances {
		if inst.ZoneID == zoneID {
			return inst
		}
	}
	return nil
}

var mobTypes = map[string]proto.MobType{
	"Beast": proto.MobType_MobTypeBeast, "Demon": proto.MobType_MobTypeDemon, "Dragonkin": proto.MobType_MobTypeDragonkin,
	"Elemental": proto.MobType_MobTypeElemental, "Giant": proto.MobType_MobTypeGiant, "Humanoid": proto.MobType_MobTypeHumanoid,
	"Mechanical": proto.MobType_MobTypeMechanical, "Undead": proto.MobType_MobTypeUndead,
}

// The encounter for a fight, built on base, the settings' own encounter: its first target, set to the fight's level
// and type, as many times as the fight has targets.
func Encounter(base *proto.Encounter, f api.Fight) *proto.Encounter {
	enc := googleProto.Clone(base).(*proto.Encounter)
	if f.Duration > 0 {
		enc.Duration = f.Duration
		enc.DurationVariation = min(enc.DurationVariation, f.Duration/10)
	}
	if len(enc.Targets) == 0 || f.ID == DefaultFight {
		return enc
	}
	enemies := f.Enemies
	if len(enemies) == 0 {
		for i := int32(0); i < max(f.Targets, 1); i++ {
			name := f.Name
			if i > 0 {
				name = fmt.Sprintf("%s %d", f.Name, i+1)
			}
			enemies = append(enemies, api.Enemy{Name: name, MobType: f.MobType, Level: f.Level})
		}
	}
	template := enc.Targets[0]
	enc.Targets = nil
	for _, e := range enemies {
		t := googleProto.Clone(template).(*proto.Target)
		t.Name = e.Name
		if e.Level > 0 {
			t.Level = e.Level
		}
		if mt, ok := mobTypes[e.MobType]; ok {
			t.MobType = mt
		}
		enc.Targets = append(enc.Targets, t)
	}
	return enc
}

func journalKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "the ")
	return strings.NewReplacer("'", "", "’", "", "-", " ", ":", "").Replace(s)
}

var (
	bossLevelsTable = regexp.MustCompile(`BOSS_LEVELS\s*=\s*`)
	dungeonIcon     = regexp.MustCompile(`(?s)\n    \["([^"]+)"\] = \{.*?icon = "Interface\\\\Icons\\\\([^"]+)"`)
)

// Reads boss levels and dungeon icons from the Dungeon Journal addon's data, if it is installed. The app reads the
// player's own copy at run time and keeps nothing of it.
func readJournal(dir string) (map[string]map[string]int32, map[string]string) {
	levels := map[string]map[string]int32{}
	icons := map[string]string{}
	if dir == "" {
		return levels, icons
	}
	if src, err := os.ReadFile(filepath.Join(dir, "Data", "Bosses.lua")); err == nil {
		if loc := bossLevelsTable.FindIndex(src); loc != nil {
			if v, err := luasv.ParseValue(src[loc[1]:]); err == nil {
				if t, ok := v.(luasv.Table); ok {
					for dk, dv := range t {
						dungeon, _ := dk.(string)
						bosses, _ := dv.(luasv.Table)
						m := map[string]int32{}
						for bk, bv := range bosses {
							name, _ := bk.(string)
							var level int32
							switch x := bv.(type) {
							case string:
								fmt.Sscan(x, &level)
							case float64:
								level = int32(x)
							}
							if level > 0 {
								m[journalKey(name)] = level
							}
						}
						levels[journalKey(dungeon)] = m
					}
				}
			}
		}
	}
	if src, err := os.ReadFile(filepath.Join(dir, "Data", "Dungeons.lua")); err == nil {
		for _, m := range dungeonIcon.FindAllSubmatch(src, -1) {
			key := journalKey(string(m[1]))
			if _, ok := icons[key]; !ok {
				icons[key] = strings.ToLower(string(m[2]))
			}
		}
	}
	return levels, icons
}
