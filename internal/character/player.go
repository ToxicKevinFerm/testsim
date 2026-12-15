package character

import (
	"fmt"
	"strings"

	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/gamedb"
	"github.com/wowsims/forever-desktop/internal/simdata"
)

var classTokens = map[string]proto.Class{
	"WARRIOR": proto.Class_ClassWarrior, "PALADIN": proto.Class_ClassPaladin, "HUNTER": proto.Class_ClassHunter,
	"ROGUE": proto.Class_ClassRogue, "PRIEST": proto.Class_ClassPriest, "SHAMAN": proto.Class_ClassShaman,
	"MAGE": proto.Class_ClassMage, "WARLOCK": proto.Class_ClassWarlock, "DRUID": proto.Class_ClassDruid,
}

func (e *Export) SimClass() proto.Class { return classTokens[e.Class] }

// The sim's race for the game's race file token. The game has one Skyborne token; the sim has a race per faction
// (ui/sim/proto/utils.ts: High Order is Alliance, Windshaper Horde).
func (e *Export) SimRace() proto.Race {
	token := strings.ReplaceAll(strings.ToLower(e.Race), " ", "")
	switch token {
	case "scourge", "undead":
		return proto.Race_RaceUndead
	case "skyborne":
		if e.Faction == "Alliance" {
			return proto.Race_RaceHighOrderSkyborne
		}
		return proto.Race_RaceWindshaperSkyborne
	}
	for name, v := range proto.Race_value {
		if strings.ToLower(strings.TrimPrefix(name, "Race")) == token {
			return proto.Race(v)
		}
	}
	return proto.Race_RaceUnknown
}

// The race as players write it.
func (e *Export) RaceName() string {
	switch r := e.SimRace(); r {
	case proto.Race_RaceNightElf:
		return "Night Elf"
	case proto.Race_RaceBloodElf:
		return "Blood Elf"
	case proto.Race_RaceHighOrderSkyborne, proto.Race_RaceWindshaperSkyborne:
		return "Skyborne"
	case proto.Race_RaceUnknown:
		return e.Race
	default:
		return strings.TrimPrefix(r.String(), "Race")
	}
}

// SkillLine.db2 ids.
var professionSkillLines = map[int32]proto.Profession{
	164: proto.Profession_Blacksmithing, 165: proto.Profession_Leatherworking, 171: proto.Profession_Alchemy,
	182: proto.Profession_Herbalism, 186: proto.Profession_Mining, 197: proto.Profession_Tailoring,
	202: proto.Profession_Engineering, 333: proto.Profession_Enchanting, 393: proto.Profession_Skinning,
	773: proto.Profession_Inscription,
}

// Inventory slot ids (INVSLOT_*) to the sim's item slots. Shirt (4) and tabard (19) have none.
var inventorySlots = map[int32]proto.ItemSlot{
	1: proto.ItemSlot_ItemSlotHead, 2: proto.ItemSlot_ItemSlotNeck, 3: proto.ItemSlot_ItemSlotShoulder,
	15: proto.ItemSlot_ItemSlotBack, 5: proto.ItemSlot_ItemSlotChest, 9: proto.ItemSlot_ItemSlotWrist,
	10: proto.ItemSlot_ItemSlotHands, 6: proto.ItemSlot_ItemSlotWaist, 7: proto.ItemSlot_ItemSlotLegs,
	8: proto.ItemSlot_ItemSlotFeet, 11: proto.ItemSlot_ItemSlotFinger1, 12: proto.ItemSlot_ItemSlotFinger2,
	13: proto.ItemSlot_ItemSlotTrinket1, 14: proto.ItemSlot_ItemSlotTrinket2, 16: proto.ItemSlot_ItemSlotMainHand,
	17: proto.ItemSlot_ItemSlotOffHand, 18: proto.ItemSlot_ItemSlotRanged,
}

// The inventory slot id of a sim item slot, for the inbox's gear sets.
func InventorySlot(slot proto.ItemSlot) int32 {
	for inv, s := range inventorySlots {
		if s == slot {
			return inv
		}
	}
	return 0
}

const NumSlots = 17

// The equipped items as the sim's equipment, and the items and enchants the sim's database does not hold, which are
// left out.
func (e *Export) Equipment() (*proto.EquipmentSpec, []string) {
	db := gamedb.Get()
	eq := &proto.EquipmentSpec{Items: make([]*proto.ItemSpec, NumSlots)}
	var missing []string
	for i := range eq.Items {
		eq.Items[i] = &proto.ItemSpec{}
	}
	for inv, it := range e.Equipped {
		slot, ok := inventorySlots[inv]
		if !ok {
			continue
		}
		if db.Items[it.ID] == nil {
			missing = append(missing, fmt.Sprintf("the sim does not know %s; it is simmed without it", db.ItemRef(it.ID).Name))
			continue
		}
		spec := &proto.ItemSpec{Id: it.ID}
		if it.Enchant != 0 {
			if db.Enchants[it.Enchant] != nil {
				spec.Enchant = it.Enchant
			} else {
				missing = append(missing, fmt.Sprintf("the sim does not know enchant %d on %s", it.Enchant, db.Items[it.ID].Name))
			}
		}
		if it.Suffix != 0 && db.Suffixes[it.Suffix] != nil {
			spec.RandomSuffix = it.Suffix
		}
		eq.Items[slot] = spec
	}
	return eq, missing
}

// The professions, at most two.
func (e *Export) SimProfessions() (proto.Profession, proto.Profession) {
	var ps []proto.Profession
	for _, p := range e.Professions {
		if prof, ok := professionSkillLines[p.SkillLine]; ok {
			ps = append(ps, prof)
		}
	}
	ps = append(ps, proto.Profession_ProfessionUnknown, proto.Profession_ProfessionUnknown)
	return ps[0], ps[1]
}

// The spec groups the character has talents for, the active one first.
func (e *Export) GroupOrder() []int32 {
	out := []int32{}
	if _, ok := e.Groups[e.ActiveGroup]; ok {
		out = append(out, e.ActiveGroup)
	}
	for g := int32(1); g <= 4; g++ {
		if _, ok := e.Groups[g]; ok && g != e.ActiveGroup {
			out = append(out, g)
		}
	}
	if len(out) == 0 {
		out = append(out, e.ActiveGroup)
	}
	return out
}

// The ranks of a spec group laid out like the sim's trees, and the trees.
func (e *Export) TreeRanks(group int32) ([][]int32, []simdata.TreeDef, error) {
	trees, err := simdata.Trees(e.SimClass())
	if err != nil {
		return nil, nil, err
	}
	ranks := e.Groups[group]
	out := make([][]int32, len(trees))
	for t, tree := range trees {
		out[t] = make([]int32, len(tree.Talents))
		for i, talent := range tree.Talents {
			out[t][i] = ranks[talent.DefinitionID]
		}
	}
	return out, trees, nil
}

// The sim's talent string for a spec group, such as -00530501114-500230230050221051.
func TalentString(ranks [][]int32) string {
	parts := make([]string, len(ranks))
	for t, tree := range ranks {
		var b strings.Builder
		for _, r := range tree {
			b.WriteByte(byte('0' + min(r, 9)))
		}
		parts[t] = strings.TrimRight(b.String(), "0")
	}
	return strings.TrimRight(strings.Join(parts, "-"), "-")
}

func Points(ranks [][]int32) []int32 {
	out := make([]int32, len(ranks))
	for t, tree := range ranks {
		for _, r := range tree {
			out[t] += r
		}
	}
	return out
}

// The tree with the most points, the first on a tie.
func MainTree(points []int32) int {
	best := 0
	for i, p := range points {
		if p > points[best] {
			best = i
		}
	}
	return best
}

// The sim's spec for a class and its main tree.
func SimSpec(c proto.Class, main int) proto.Spec {
	pick := func(specs ...proto.Spec) proto.Spec { return specs[min(main, len(specs)-1)] }
	switch c {
	case proto.Class_ClassDruid:
		return pick(proto.Spec_SpecBalanceDruid, proto.Spec_SpecFeralCatDruid, proto.Spec_SpecRestorationDruid)
	case proto.Class_ClassHunter:
		return proto.Spec_SpecHunter
	case proto.Class_ClassMage:
		return proto.Spec_SpecMage
	case proto.Class_ClassPaladin:
		return pick(proto.Spec_SpecHolyPaladin, proto.Spec_SpecProtectionPaladin, proto.Spec_SpecRetributionPaladin)
	case proto.Class_ClassPriest:
		return pick(proto.Spec_SpecHealerPriest, proto.Spec_SpecHealerPriest, proto.Spec_SpecDpsPriest)
	case proto.Class_ClassRogue:
		return proto.Spec_SpecRogue
	case proto.Class_ClassShaman:
		return pick(proto.Spec_SpecElementalShaman, proto.Spec_SpecEnhancementShaman, proto.Spec_SpecRestorationShaman)
	case proto.Class_ClassWarlock:
		return proto.Spec_SpecWarlock
	case proto.Class_ClassWarrior:
		return pick(proto.Spec_SpecDpsWarrior, proto.Spec_SpecDpsWarrior, proto.Spec_SpecProtectionWarrior)
	}
	return proto.Spec_SpecUnknown
}

// The game's icon for each class's trees, in the sim's tree order.
var treeIcons = map[proto.Class][3]string{
	proto.Class_ClassDruid:   {"spell_nature_starfall", "ability_racial_bearform", "spell_nature_healingtouch"},
	proto.Class_ClassHunter:  {"ability_hunter_beasttaming", "ability_marksmanship", "ability_hunter_swiftstrike"},
	proto.Class_ClassMage:    {"spell_holy_magicalsentry", "spell_fire_firebolt02", "spell_frost_frostbolt02"},
	proto.Class_ClassPaladin: {"spell_holy_holybolt", "spell_holy_devotionaura", "spell_holy_auraoflight"},
	proto.Class_ClassPriest:  {"spell_holy_wordfortitude", "spell_holy_guardianspirit", "spell_shadow_shadowwordpain"},
	proto.Class_ClassRogue:   {"ability_rogue_eviscerate", "ability_backstab", "ability_stealth"},
	proto.Class_ClassShaman:  {"spell_nature_lightning", "spell_nature_lightningshield", "spell_nature_magicimmunity"},
	proto.Class_ClassWarlock: {"spell_shadow_deathcoil", "spell_shadow_metamorphosis", "spell_shadow_rainoffire"},
	proto.Class_ClassWarrior: {"ability_rogue_eviscerate", "ability_warrior_innerrage", "ability_warrior_defensivestance"},
}

func TreeIcon(c proto.Class, tree int) string {
	icons, ok := treeIcons[c]
	if !ok || tree < 0 || tree > 2 {
		return ""
	}
	return icons[tree]
}
