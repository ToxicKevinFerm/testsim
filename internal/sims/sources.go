package sims

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

// Where gear comes from, keyed as the site's Drops mode keys it (ui/features/bulk/model/drops/sources.ts), so a
// selection reads the same in both:
//
//	drop:<zone>:<npc>            a boss or other NPC
//	drop:<zone>:other:<name>     a zone's drops from no NPC, such as its trash; drop:0:other:World Drop
//	quest:<zone>, quest:other    quests, by the quest's zone
//	crafted:<profession>
//	rep:<faction>
//	soldBy:<zone>, soldBy:0      vendors, by the vendor's zone
//
// PvP rewards are left out, as the site leaves them out.
const (
	catRaid    = "drop_raid"
	catDungeon = "drop_dungeon"
	catWorld   = "drop_world"
	catQuest   = "quest"
	catCrafted = "crafted"
	catRep     = "rep"
	catVendor  = "soldBy"

	worldDropKey   = "drop:0:other:World Drop"
	otherQuestKey  = "quest:other"
	otherVendorKey = "soldBy:0"
)

var categories = []string{catRaid, catDungeon, catWorld, catQuest, catCrafted, catRep, catVendor}

var categoryNames = map[string]string{
	catRaid: "Raids", catDungeon: "Dungeons", catWorld: "World drops", catQuest: "Quests", catCrafted: "Crafted",
	catRep: "Reputation", catVendor: "Vendors",
}

// The leaf key a source counts under, "" for PvP and for a source with nothing to key on.
func sourceKey(db *gamedb.DB, s *proto.UIItemSource) string {
	switch src := s.Source.(type) {
	case *proto.UIItemSource_Drop:
		d := src.Drop
		if d.NpcId > 0 {
			return fmt.Sprintf("drop:%d:%d", d.ZoneId, d.NpcId)
		}
		if d.OtherName != "" {
			return fmt.Sprintf("drop:%d:other:%s", d.ZoneId, d.OtherName)
		}
	case *proto.UIItemSource_Quest:
		if z := src.Quest.ZoneId; z > 0 && db.Zones[z] != nil {
			return fmt.Sprintf("quest:%d", z)
		}
		return otherQuestKey
	case *proto.UIItemSource_Crafted:
		return fmt.Sprintf("crafted:%d", src.Crafted.Profession)
	case *proto.UIItemSource_Rep:
		return fmt.Sprintf("rep:%d", src.Rep.RepFactionId)
	case *proto.UIItemSource_SoldBy:
		if z := src.SoldBy.ZoneId; z > 0 && db.Zones[z] != nil {
			return fmt.Sprintf("soldBy:%d", z)
		}
		return otherVendorKey
	}
	return ""
}

// A drop's difficulty picks its category; every other kind is its key's prefix.
func sourceCategory(s *proto.UIItemSource, key string) string {
	if d := s.GetDrop(); d != nil {
		switch d.Difficulty {
		case proto.DungeonDifficulty_DifficultyRaid:
			return catRaid
		case proto.DungeonDifficulty_DifficultyDungeon:
			return catDungeon
		}
		return catWorld
	}
	return key[:strings.IndexByte(key, ':')]
}

// The item's keys, each once, in source order.
func itemSourceKeys(db *gamedb.DB, it *proto.UIItem) []string {
	var keys []string
	for _, s := range it.Sources {
		if k := sourceKey(db, s); k != "" && !contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

func contains[T comparable](xs []T, x T) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// The zone of a drop key, 0 for one with no zone or another kind.
func dropZone(key string) int32 {
	parts := strings.SplitN(key, ":", 3)
	if parts[0] != "drop" || len(parts) < 2 {
		return 0
	}
	z, _ := strconv.Atoi(parts[1])
	return int32(z)
}

func zoneName(db *gamedb.DB, id int32) string {
	if z := db.Zones[id]; z != nil && z.Name != "" {
		return z.Name
	}
	return fmt.Sprintf("Zone %d", id)
}

// A source's name and, under it, its zone or its category.
func sourceLabel(db *gamedb.DB, key string) (label, detail string) {
	parts := strings.SplitN(key, ":", 3)
	id, _ := strconv.Atoi(parts[1])
	switch parts[0] {
	case "drop":
		zone := categoryNames[catWorld]
		if id > 0 {
			zone = zoneName(db, int32(id))
		}
		if rest := parts[2]; strings.HasPrefix(rest, "other:") {
			name := strings.TrimPrefix(rest, "other:")
			if key == worldDropKey {
				name = "World drops"
			}
			return name, zone
		}
		npc, _ := strconv.Atoi(parts[2])
		if n := db.NPCs[int32(npc)]; n != nil && n.Name != "" {
			return n.Name, zone
		}
		return fmt.Sprintf("NPC %d", npc), zone
	case "quest":
		if key == otherQuestKey {
			return "Other quests", categoryNames[catQuest]
		}
		return zoneName(db, int32(id)), categoryNames[catQuest]
	case "crafted":
		return strings.TrimPrefix(proto.Profession(id).String(), "Profession"), categoryNames[catCrafted]
	case "rep":
		if f := db.Factions[int32(id)]; f != "" {
			return f, categoryNames[catRep]
		}
		return fmt.Sprintf("Faction %d", id), categoryNames[catRep]
	}
	if key == otherVendorKey {
		return "Other vendors", categoryNames[catVendor]
	}
	return zoneName(db, int32(id)), categoryNames[catVendor]
}

// The item level the site shows (baseIlvl): its base scaling option's, else its own.
func baseIlvl(it *proto.UIItem) int32 {
	if o := it.ScalingOptions[0]; o != nil && o.Ilvl != 0 {
		return o.Ilvl
	}
	return it.Ilvl
}

// The required level the site reads an item at (Player.requiredLevelOf): its own, else 60 from item level 60, else
// five under its item level.
func requiredLevel(it *proto.UIItem) int32 {
	if it.ReqLvl != 0 {
		return it.ReqLvl
	}
	if ilvl := baseIlvl(it); ilvl < 60 {
		return max(1, ilvl-5)
	}
	return 60
}

// Each raid's and dungeon's level: the highest required level among its drops, over the whole database.
var zoneLevels = sync.OnceValue(func() map[int32]int32 {
	levels := map[int32]int32{}
	for _, it := range gamedb.Get().Items {
		for _, s := range it.Sources {
			if d := s.GetDrop(); d != nil && d.Difficulty != proto.DungeonDifficulty_DifficultyUnknown {
				levels[d.ZoneId] = max(levels[d.ZoneId], requiredLevel(it))
			}
		}
	}
	return levels
})

// How far under the character's level gear is still worth looking at: at level 60 the site's cutoff of 45.
const levelWindow = 15

// How far over the character's level a raid or dungeon is still worth running.
const aboveWindow = 5

// The sources of the item the character could get and still want: open to its side, a raid or dungeon whose loot
// reaches near its level and that is no more than a few levels over it, and any other source on an item that needs
// near its level. At level 60 that is the site's rule: every raid, the dungeons of level 45 and up.
func openSources(db *gamedb.DB, e *character.Export, it *proto.UIItem) []*proto.UIItemSource {
	minLevel := max(1, e.Level-levelWindow)
	horde := e.Faction == "Horde"
	if (horde && it.FactionRestriction == proto.UIItem_FACTION_RESTRICTION_ALLIANCE_ONLY) ||
		(!horde && it.FactionRestriction == proto.UIItem_FACTION_RESTRICTION_HORDE_ONLY) {
		return nil
	}
	side := proto.Faction_Alliance
	if horde {
		side = proto.Faction_Horde
	}
	opens := func(f proto.Faction) bool { return f == proto.Faction_Unknown || f == side }
	needsLevel := requiredLevel(it) >= minLevel
	var out []*proto.UIItemSource
	for _, s := range it.Sources {
		ok := needsLevel
		switch src := s.Source.(type) {
		case *proto.UIItemSource_Drop:
			if src.Drop.Difficulty != proto.DungeonDifficulty_DifficultyUnknown {
				level := zoneLevels()[src.Drop.ZoneId]
				ok = level >= minLevel && level <= e.Level+aboveWindow
			}
		case *proto.UIItemSource_Quest:
			ok = ok && opens(src.Quest.Faction)
		case *proto.UIItemSource_SoldBy:
			ok = ok && opens(src.SoldBy.Faction)
		case *proto.UIItemSource_Rep:
			ok = ok && opens(src.Rep.FactionId)
		}
		if ok {
			out = append(out, s)
		}
	}
	return out
}

// An item the Upgrade Finder can offer, with the sources the character could get it from.
type dropItem struct {
	item *proto.UIItem
	keys []string
}

// Every item in the game the character can wear and get, by id, with its open sources' keys.
func dropItems(e *character.Export) map[int32]*dropItem {
	db := gamedb.Get()
	out := map[int32]*dropItem{}
	for _, it := range db.Items {
		if it.Phase == int32(proto.ContentPhase_ContentPhaseUnknown) || !CanWear(e, it) || !suffixFits(db, it) {
			continue
		}
		var keys []string
		for _, s := range openSources(db, e, it) {
			if k := sourceKey(db, s); k != "" && !contains(keys, k) {
				keys = append(keys, k)
			}
		}
		if len(keys) > 0 {
			out[it.Id] = &dropItem{item: it, keys: keys}
		}
	}
	return out
}

// A random-suffix item is offered only when it drops and the database holds one of its suffixes.
func suffixFits(db *gamedb.DB, it *proto.UIItem) bool {
	if len(it.RandomSuffixOptions) == 0 {
		return true
	}
	drops := false
	for _, s := range it.Sources {
		drops = drops || s.GetDrop() != nil
	}
	return drops && len(suffixesOf(db, it)) > 0
}

func suffixesOf(db *gamedb.DB, it *proto.UIItem) []int32 {
	var out []int32
	for _, id := range it.RandomSuffixOptions {
		if db.Suffixes[id] != nil {
			out = append(out, id)
		}
	}
	return out
}

// The categories, each with its zones and sources, built from the items, sorted as the site sorts them: zones and
// sources by name, a catch-all last, bosses before a zone's other drops.
func sourceTree(items map[int32]*dropItem) []api.SourceNode {
	db := gamedb.Get()
	itemsByKey := map[string][]int32{}
	catByKey := map[string]string{}
	ids := make([]int32, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		di := items[id]
		for _, k := range di.keys {
			itemsByKey[k] = append(itemsByKey[k], id)
		}
		for _, s := range di.item.Sources {
			if k := sourceKey(db, s); k != "" && catByKey[k] == "" {
				catByKey[k] = sourceCategory(s, k)
			}
		}
	}
	leaf := func(key string) api.SourceNode {
		label, detail := sourceLabel(db, key)
		return api.SourceNode{Key: key, Label: label, Detail: detail, Items: int32(len(itemsByKey[key])), Leaves: []string{key}}
	}
	byLabel := func(ns []api.SourceNode, last string) {
		sort.SliceStable(ns, func(i, j int) bool {
			if (ns[i].Key == last) != (ns[j].Key == last) {
				return ns[j].Key == last
			}
			if ns[i].Label != ns[j].Label {
				return ns[i].Label < ns[j].Label
			}
			return ns[i].Key < ns[j].Key
		})
	}
	parent := func(key, label, detail string, children []api.SourceNode) api.SourceNode {
		n := api.SourceNode{Key: key, Label: label, Detail: detail, Children: children}
		seen := map[int32]bool{}
		for _, c := range children {
			n.Leaves = append(n.Leaves, c.Leaves...)
			for _, l := range c.Leaves {
				for _, id := range itemsByKey[l] {
					seen[id] = true
				}
			}
		}
		n.Items = int32(len(seen))
		return n
	}
	var tree []api.SourceNode
	for _, cat := range categories {
		var leaves []api.SourceNode
		for k, c := range catByKey {
			if c == cat && len(itemsByKey[k]) > 0 {
				leaves = append(leaves, leaf(k))
			}
		}
		if len(leaves) == 0 {
			continue
		}
		var children []api.SourceNode
		switch cat {
		case catRaid, catDungeon, catWorld:
			zoned := map[int32][]api.SourceNode{}
			var unzoned []api.SourceNode
			for _, l := range leaves {
				if z := dropZone(l.Key); z > 0 {
					zoned[z] = append(zoned[z], l)
				} else {
					unzoned = append(unzoned, l)
				}
			}
			for z, ls := range zoned {
				var bosses, others []api.SourceNode
				for _, l := range ls {
					if strings.Contains(l.Key, ":other:") {
						others = append(others, l)
					} else {
						bosses = append(bosses, l)
					}
				}
				byLabel(bosses, "")
				byLabel(others, "")
				n := parent(fmt.Sprintf("drop:%d", z), zoneName(db, z), categoryNames[cat], append(bosses, others...))
				if cat == catDungeon {
					n.Level = zoneLevels()[z]
				}
				children = append(children, n)
			}
			byLabel(children, "")
			byLabel(unzoned, "")
			children = append(children, unzoned...)
		case catQuest:
			children = leaves
			byLabel(children, otherQuestKey)
		case catVendor:
			children = leaves
			byLabel(children, otherVendorKey)
		default:
			children = leaves
			byLabel(children, "")
		}
		tree = append(tree, parent(cat, categoryNames[cat], "", children))
	}
	return tree
}

// Endgame dungeons are those whose loot reaches this far under the character's level: level 55 at 60, as on the site.
const endgameWindow = 5

// The quick picks with a source to select: each raid, then endgame dungeons, every dungeon, the character's own
// professions, reputation and world drops.
func quickPicks(tree []api.SourceNode, e *character.Export) []api.QuickPick {
	find := func(key string) *api.SourceNode {
		for i := range tree {
			if tree[i].Key == key {
				return &tree[i]
			}
		}
		return nil
	}
	var picks []api.QuickPick
	if raids := find(catRaid); raids != nil {
		for _, z := range raids.Children {
			if dropZone(z.Key) > 0 {
				picks = append(picks, api.QuickPick{ID: z.Key, Label: z.Label, Keys: z.Leaves})
			}
		}
	}
	var endgame, dungeons []string
	if d := find(catDungeon); d != nil {
		dungeons = d.Leaves
		for _, z := range d.Children {
			if z.Level >= e.Level-endgameWindow {
				endgame = append(endgame, z.Leaves...)
			}
		}
	}
	endgameLabel := "Endgame dungeons"
	if e.Level < 60 {
		endgameLabel = "Dungeons near your level"
	}
	p1, p2 := e.SimProfessions()
	var mine []string
	if c := find(catCrafted); c != nil {
		for _, l := range c.Leaves {
			if l == fmt.Sprintf("crafted:%d", p1) || l == fmt.Sprintf("crafted:%d", p2) {
				mine = append(mine, l)
			}
		}
	}
	leaves := func(key string) []string {
		if n := find(key); n != nil {
			return n.Leaves
		}
		return nil
	}
	for _, p := range []api.QuickPick{
		{ID: "endgame_dungeons", Label: endgameLabel, Keys: endgame},
		{ID: "all_dungeons", Label: "All dungeons", Keys: dungeons},
		{ID: "my_professions", Label: "My professions", Keys: mine},
		{ID: "reputation", Label: "Reputation", Keys: leaves(catRep)},
		{ID: "world_drops", Label: "World drops", Keys: leaves(catWorld)},
	} {
		if len(p.Keys) > 0 {
			picks = append(picks, p)
		}
	}
	return picks
}

// What a character starts with ticked: every raid at level 60, before it the dungeons whose loot reaches near its
// level; and its own professions either way. The endgame dungeons are a pick away: at 60 they hold three times the
// raids' items.
func defaultSources(tree []api.SourceNode, picks []api.QuickPick, e *character.Export) []string {
	var out []string
	for _, p := range picks {
		if (e.Level >= 60 && strings.HasPrefix(p.ID, "drop:")) || p.ID == "my_professions" {
			out = append(out, p.Keys...)
		}
	}
	if e.Level < 60 {
		for _, c := range tree {
			if c.Key != catDungeon {
				continue
			}
			for _, z := range c.Children {
				if z.Level >= e.Level-endgameWindow && z.Level <= e.Level+endgameWindow {
					out = append(out, z.Leaves...)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// The setup the Upgrade Finder shows for the character: where its gear can come from and every item there.
func DropsSetup(e *character.Export, worn *proto.EquipmentSpec, metrics []string) *api.DropsSetup {
	db := gamedb.Get()
	items := dropItems(e)
	tree := sourceTree(items)
	picks := quickPicks(tree, e)
	wornIDs := map[int32]bool{}
	for _, it := range worn.GetItems() {
		wornIDs[it.GetId()] = true
	}
	out := &api.DropsSetup{Tree: tree, Picks: picks, Defaults: defaultSources(tree, picks, e), Metrics: metrics}
	for _, di := range items {
		it := di.item
		out.Items = append(out.Items, api.DropItem{
			Item: db.ItemRef(it.Id), Slot: TypeSlotName(it.Type), Ilvl: baseIlvl(it), Sources: di.keys, Worn: wornIDs[it.Id],
			Armor:  strings.TrimPrefix(it.ArmorType.String(), "ArmorType"),
			Suffix: len(it.RandomSuffixOptions) > 0,
		})
	}
	sort.Slice(out.Items, func(i, j int) bool { return out.Items[i].Item.Name < out.Items[j].Item.Name })
	return out
}
