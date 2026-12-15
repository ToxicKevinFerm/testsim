package sims

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

// The kinds of gear from outside dungeons and raids, in the order the UI offers them.
var sourceKinds = []api.Source{
	{ID: "crafted", Name: "Crafted"}, {ID: "pvp", Name: "PvP"}, {ID: "rep", Name: "Reputation"},
	{ID: "vendor", Name: "Vendors"}, {ID: "quest", Name: "Quests"},
}

// How far below the character's level gear from these sources is still worth simming.
const sourceLevelWindow = 8

// The group an item source puts the item in, such as "Leatherworking" or "Argent Dawn · Exalted", under its kind.
func sourceGroup(db *gamedb.DB, s *proto.UIItemSource) (kind, group string) {
	switch src := s.Source.(type) {
	case *proto.UIItemSource_Crafted:
		return "crafted", strings.TrimPrefix(src.Crafted.Profession.String(), "Profession")
	case *proto.UIItemSource_Pvp:
		return "pvp", "PvP rewards"
	case *proto.UIItemSource_Rep:
		name := fmt.Sprintf("Faction %d", src.Rep.RepFactionId)
		if f := db.Factions[src.Rep.RepFactionId]; f != "" {
			name = f
		}
		return "rep", name + " · " + strings.TrimPrefix(src.Rep.RepLevel.String(), "RepLevel")
	case *proto.UIItemSource_SoldBy:
		name := src.SoldBy.NpcName
		if name == "" {
			name = fmt.Sprintf("NPC %d", src.SoldBy.NpcId)
		}
		return "vendor", name
	case *proto.UIItemSource_Quest:
		return "quest", src.Quest.Name
	}
	return "", ""
}

// The gear of the kinds the character could wear, grouped as the Upgrade Finder shows it.
func sourceBosses(e *character.Export, kinds map[string]bool) []*Boss {
	db := gamedb.Get()
	groups := map[string]*Boss{}
	for _, it := range db.Items {
		if it.Phase == int32(proto.ContentPhase_ContentPhaseUnknown) || it.ReqLvl < e.Level-sourceLevelWindow || !CanWear(e, it) {
			continue
		}
		for _, s := range it.Sources {
			kind, group := sourceGroup(db, s)
			if !kinds[kind] || group == "" {
				continue
			}
			key := kind + "/" + group
			b := groups[key]
			if b == nil {
				b = &Boss{Name: group, Fight: api.Fight{Group: kindName(kind)}}
				groups[key] = b
			}
			b.Loot = append(b.Loot, it)
			break
		}
	}
	out := make([]*Boss, 0, len(groups))
	for _, b := range groups {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Fight.Group+out[i].Name < out[j].Fight.Group+out[j].Name })
	return out
}

func kindName(id string) string {
	for _, k := range sourceKinds {
		if k.ID == id {
			return k.Name
		}
	}
	return id
}

// The kinds with how many items of each the character could wear.
func Sources(e *character.Export) []api.Source {
	out := make([]api.Source, len(sourceKinds))
	copy(out, sourceKinds)
	for i := range out {
		for _, b := range sourceBosses(e, map[string]bool{out[i].ID: true}) {
			out[i].Items += int32(len(b.Loot))
		}
	}
	return out
}
