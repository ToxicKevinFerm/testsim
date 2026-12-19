package sims

import (
	"fmt"
	"sort"
	"time"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/bulk"
	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

// The sim's slot names, by ItemSlot.
var SlotNames = []string{"Head", "Neck", "Shoulder", "Back", "Chest", "Wrist", "Hands", "Waist", "Legs", "Feet",
	"Finger 1", "Finger 2", "Trinket 1", "Trinket 2", "Main Hand", "Off Hand", "Ranged"}

// The slot an item type goes in, as BagItem.Slot names it.
func TypeSlotName(t proto.ItemType) string {
	switch t {
	case proto.ItemType_ItemTypeFinger:
		return "Finger"
	case proto.ItemType_ItemTypeTrinket:
		return "Trinket"
	case proto.ItemType_ItemTypeWeapon:
		return "Weapon"
	case proto.ItemType_ItemTypeUnknown:
		return ""
	}
	return SlotNames[slotOfType(t)]
}

func slotOfType(t proto.ItemType) proto.ItemSlot {
	return map[proto.ItemType]proto.ItemSlot{
		proto.ItemType_ItemTypeHead: proto.ItemSlot_ItemSlotHead, proto.ItemType_ItemTypeNeck: proto.ItemSlot_ItemSlotNeck,
		proto.ItemType_ItemTypeShoulder: proto.ItemSlot_ItemSlotShoulder, proto.ItemType_ItemTypeBack: proto.ItemSlot_ItemSlotBack,
		proto.ItemType_ItemTypeChest: proto.ItemSlot_ItemSlotChest, proto.ItemType_ItemTypeWrist: proto.ItemSlot_ItemSlotWrist,
		proto.ItemType_ItemTypeHands: proto.ItemSlot_ItemSlotHands, proto.ItemType_ItemTypeWaist: proto.ItemSlot_ItemSlotWaist,
		proto.ItemType_ItemTypeLegs: proto.ItemSlot_ItemSlotLegs, proto.ItemType_ItemTypeFeet: proto.ItemSlot_ItemSlotFeet,
		proto.ItemType_ItemTypeFinger: proto.ItemSlot_ItemSlotFinger1, proto.ItemType_ItemTypeTrinket: proto.ItemSlot_ItemSlotTrinket1,
		proto.ItemType_ItemTypeWeapon: proto.ItemSlot_ItemSlotMainHand, proto.ItemType_ItemTypeRanged: proto.ItemSlot_ItemSlotRanged,
	}[t]
}

// The items in the bags and bank the character could wear, once each.
func BagCandidates(e *character.Export) []api.BagItem {
	db := gamedb.Get()
	seen := map[int32]bool{}
	var out []api.BagItem
	add := func(entries []character.BagEntry, where string) {
		for _, b := range entries {
			it := db.Items[b.Item.ID]
			if it == nil || seen[it.Id] || !CanWear(e, it) {
				continue
			}
			seen[it.Id] = true
			out = append(out, api.BagItem{Item: db.ItemRef(it.Id), Where: where, Slot: TypeSlotName(it.Type)})
		}
	}
	add(e.Bags, "bags")
	add(e.Bank, "bank")
	return out
}

func classWeapons(c proto.Class) map[proto.WeaponType]core.EligibleWeaponType {
	return core.ClassWeaponTypeCapabilities[c]
}
func classRanged(c proto.Class) []proto.RangedWeaponType {
	return core.ClassRangedWeaponTypeCapabilities[c]
}
func classArmor(c proto.Class) []proto.ArmorType { return core.ClassArmorTypeCapabilities[c] }

// Whether the class can wear the item at the character's level: the class rules the sim's UI applies
// (canEquipItem in ui/sim/proto/items.ts).
func CanWear(e *character.Export, it *proto.UIItem) bool {
	class := e.SimClass()
	if it.Type == proto.ItemType_ItemTypeUnknown || (it.ReqLvl > 0 && it.ReqLvl > max(e.Level, 1)) {
		return false
	}
	if len(it.ClassAllowlist) > 0 {
		ok := false
		for _, c := range it.ClassAllowlist {
			ok = ok || c == class
		}
		if !ok {
			return false
		}
	}
	switch it.Type {
	case proto.ItemType_ItemTypeFinger, proto.ItemType_ItemTypeTrinket, proto.ItemType_ItemTypeNeck, proto.ItemType_ItemTypeBack:
		return true
	case proto.ItemType_ItemTypeWeapon:
		wt, ok := classWeapons(class)[it.WeaponType]
		if !ok {
			return false
		}
		return it.HandType != proto.HandType_HandTypeTwoHand || wt.CanUseTwoHand
	case proto.ItemType_ItemTypeRanged:
		for _, rt := range classRanged(class) {
			if rt == it.RangedWeaponType {
				return true
			}
		}
		return false
	}
	armor := classArmor(class)
	return len(armor) > 0 && armor[0] >= it.ArmorType
}

// The best sets the character can wear from its bags, bank and gear against the fight.
func BestInBags(s *proto.IndividualSimSettings, e *character.Export, f api.Fight, exclude map[int32]bool) (*api.BagsResult, error) {
	start := time.Now()
	db := gamedb.Get()
	var items []*proto.ItemSpec
	seen := map[int32]bool{}
	for _, entries := range [][]character.BagEntry{e.Bags, e.Bank} {
		for _, b := range entries {
			it := db.Items[b.Item.ID]
			if it == nil || exclude[it.Id] || seen[it.Id] || !CanWear(e, it) {
				continue
			}
			seen[it.Id] = true
			spec := &proto.ItemSpec{Id: it.Id}
			if b.Item.Enchant != 0 && db.Enchants[b.Item.Enchant] != nil {
				spec.Enchant = b.Item.Enchant
			}
			if b.Item.Suffix != 0 && db.Suffixes[b.Item.Suffix] != nil {
				spec.RandomSuffix = b.Item.Suffix
			}
			items = append(items, spec)
		}
	}
	base := s.GetPlayer().GetEquipment()
	baseDPS := 0.0
	if len(items) == 0 {
		return &api.BagsResult{Sets: []api.BagSet{{}}, Seconds: time.Since(start).Seconds()}, nil
	}
	req := &proto.BulkSimRequest{
		RequestId:    fmt.Sprintf("bags-%d", time.Now().UnixNano()),
		BaseRequest:  Request(s, Encounter(BaseEncounter(s), f), QuickIterations, seed),
		BulkSettings: &proto.BulkSettings{Items: items},
		TopResults:   5,
	}
	if err := bulk.EnsureBulkSimCandidatesGenerated(req); err != nil {
		return nil, err
	}
	progress := make(chan *proto.ProgressMetrics, 64)
	bulk.BulkSimAsync(req, progress, req.RequestId)
	var result *proto.BulkSimResult
	for p := range progress {
		if p.FinalBulkSimResult != nil {
			result = p.FinalBulkSimResult
		}
	}
	if result == nil {
		return nil, fmt.Errorf("the sim returned no result")
	}
	if result.Error != nil {
		return nil, fmt.Errorf("the sim stopped: %s", result.Error.Message)
	}
	baseDPS = result.GetBaseline().GetDpsMetrics().GetAvg()
	out := &api.BagsResult{BaseDPS: baseDPS, Checked: int32(len(req.Candidates) + 1)}
	topGroup := int32(0)
	baselineListed := false
	for i, r := range result.TopResults {
		dps := r.GetDpsMetrics().GetAvg()
		set := api.BagSet{DPS: dps, Delta: dps - baseDPS, Stdev: r.PairedErrorToBaseline, Swaps: swaps(base, r.Gear)}
		if i == 0 {
			topGroup = r.TieGroup
		} else if r.TieGroup == topGroup && topGroup != 0 {
			set.Tie = true
		}
		if len(set.Swaps) == 0 {
			baselineListed = true
		}
		out.Sets = append(out.Sets, set)
	}
	if !baselineListed {
		out.Sets = append(out.Sets, api.BagSet{DPS: baseDPS})
	}
	// What the character wears ranks with the rest: when no set beats it, it is the answer.
	sort.SliceStable(out.Sets, func(i, j int) bool { return out.Sets[i].DPS > out.Sets[j].DPS })
	for i := range out.Sets {
		out.Sets[i].Tie = i > 0 && out.Sets[0].DPS-out.Sets[i].DPS <= 2*max(out.Sets[i].Stdev, out.Sets[0].Stdev)
	}
	if len(out.Sets) > 6 {
		out.Sets = out.Sets[:6]
	}
	out.Seconds = time.Since(start).Seconds()
	return out, nil
}

// What changes from the worn gear to the set, slot by slot.
func swaps(base, set *proto.EquipmentSpec) []api.Swap {
	db := gamedb.Get()
	var out []api.Swap
	for slot := 0; slot < len(SlotNames); slot++ {
		var from, to int32
		if slot < len(base.GetItems()) {
			from = base.Items[slot].GetId()
		}
		if slot < len(set.GetItems()) {
			to = set.Items[slot].GetId()
		}
		if from == to || to == 0 {
			continue
		}
		sw := api.Swap{Slot: SlotNames[slot], To: db.ItemRef(to)}
		if from != 0 {
			ref := db.ItemRef(from)
			sw.From = &ref
		}
		out = append(out, sw)
	}
	return out
}
