package sims

import (
	"fmt"
	"sort"
	"time"

	googleProto "google.golang.org/protobuf/proto"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/bulk"
	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

func classWeapons(c proto.Class) map[proto.WeaponType]core.EligibleWeaponType {
	return core.ClassWeaponTypeCapabilities[c]
}
func classRanged(c proto.Class) []proto.RangedWeaponType { return core.ClassRangedWeaponTypeCapabilities[c] }
func classArmor(c proto.Class) []proto.ArmorType         { return core.ClassArmorTypeCapabilities[c] }

// Whether the spec can hold a weapon in the off hand.
func canDualWield(spec proto.Spec) bool {
	switch spec {
	case proto.Spec_SpecHunter, proto.Spec_SpecRogue, proto.Spec_SpecDpsWarrior, proto.Spec_SpecEnhancementShaman:
		return true
	}
	return false
}

// One gear set the Upgrade Finder sims: the worn gear with one item put in one slot.
type lane struct {
	item *proto.UIItem
	slot proto.ItemSlot
	gear *proto.EquipmentSpec
}

// The gear sets that try the item: each slot it fits, with the enchant of the item it replaces when that still fits.
func lanesFor(it *proto.UIItem, base *proto.EquipmentSpec, spec proto.Spec) []lane {
	slots := []proto.ItemSlot{}
	switch it.Type {
	case proto.ItemType_ItemTypeFinger:
		slots = append(slots, proto.ItemSlot_ItemSlotFinger1, proto.ItemSlot_ItemSlotFinger2)
	case proto.ItemType_ItemTypeTrinket:
		slots = append(slots, proto.ItemSlot_ItemSlotTrinket1, proto.ItemSlot_ItemSlotTrinket2)
	case proto.ItemType_ItemTypeWeapon:
		offHandOnly := it.HandType == proto.HandType_HandTypeOffHand ||
			it.WeaponType == proto.WeaponType_WeaponTypeShield || it.WeaponType == proto.WeaponType_WeaponTypeOffHand
		if !offHandOnly {
			slots = append(slots, proto.ItemSlot_ItemSlotMainHand)
		}
		mainIs2H := false
		if mh := gamedb.Get().Items[base.Items[proto.ItemSlot_ItemSlotMainHand].GetId()]; mh != nil {
			mainIs2H = mh.HandType == proto.HandType_HandTypeTwoHand
		}
		if !mainIs2H && it.HandType != proto.HandType_HandTypeTwoHand && it.HandType != proto.HandType_HandTypeMainHand &&
			(offHandOnly || canDualWield(spec)) {
			slots = append(slots, proto.ItemSlot_ItemSlotOffHand)
		}
	default:
		slots = append(slots, slotOfType(it.Type))
	}
	// A unique item already worn is not tried in a second slot.
	for _, worn := range base.Items {
		if worn.GetId() == it.Id {
			return nil
		}
	}
	var out []lane
	for _, slot := range slots {
		gear := googleProto.Clone(base).(*proto.EquipmentSpec)
		old := gear.Items[slot]
		spec := &proto.ItemSpec{Id: it.Id}
		if old.GetEnchant() != 0 && enchantStillFits(old.GetId(), it) {
			spec.Enchant = old.Enchant
		}
		if len(it.RandomSuffixOptions) > 0 {
			spec.RandomSuffix = it.RandomSuffixOptions[0]
		}
		gear.Items[slot] = spec
		if slot == proto.ItemSlot_ItemSlotMainHand && it.HandType == proto.HandType_HandTypeTwoHand {
			gear.Items[proto.ItemSlot_ItemSlotOffHand] = &proto.ItemSpec{}
		}
		out = append(out, lane{item: it, slot: slot, gear: gear})
	}
	return out
}

// A weapon enchant fits a two-handed weapon only if it was on one, and the other way round.
func enchantStillFits(oldID int32, it *proto.UIItem) bool {
	if it.Type != proto.ItemType_ItemTypeWeapon {
		return true
	}
	old := gamedb.Get().Items[oldID]
	if old == nil {
		return false
	}
	return (old.HandType == proto.HandType_HandTypeTwoHand) == (it.HandType == proto.HandType_HandTypeTwoHand)
}

// Sims every item the bosses of the zones drop that the character can wear, one slot at a time, and groups the gains
// by boss.
func UpgradeFinder(s *proto.IndividualSimSettings, spec proto.Spec, e *character.Export, cat *Catalog, f api.Fight, zoneIDs []int32, sources []string) (*api.UpgradeResult, error) {
	start := time.Now()
	db := gamedb.Get()
	base := s.GetPlayer().GetEquipment()
	type bossRef struct {
		boss *Boss
		zone string
	}
	var bosses []bossRef
	for _, z := range zoneIDs {
		if inst := cat.Instance(z); inst != nil {
			for _, b := range inst.Bosses {
				bosses = append(bosses, bossRef{b, inst.Name})
			}
		}
	}
	kinds := map[string]bool{}
	for _, k := range sources {
		kinds[k] = true
	}
	for _, b := range sourceBosses(e, kinds) {
		bosses = append(bosses, bossRef{b, b.Fight.Group})
	}
	if len(bosses) == 0 {
		return nil, fmt.Errorf("pick at least one raid, dungeon or other source")
	}
	lanesByItem := map[int32][]int{}
	var lanes []lane
	for _, br := range bosses {
		for _, it := range br.boss.Loot {
			if _, done := lanesByItem[it.Id]; done || !CanWear(e, it) {
				continue
			}
			lanesByItem[it.Id] = nil
			for _, l := range lanesFor(it, base, spec) {
				lanesByItem[it.Id] = append(lanesByItem[it.Id], len(lanes))
				lanes = append(lanes, l)
			}
		}
	}

	type laneResult struct{ dps, err float64 }
	results := make([]laneResult, len(lanes))
	baseDPS := 0.0
	if len(lanes) > 0 {
		req := &proto.BulkSimRequest{
			RequestId:   fmt.Sprintf("upgrades-%d", time.Now().UnixNano()),
			BaseRequest: Request(s, Encounter(BaseEncounter(s), f), QuickIterations, seed),
			// The ranking culls the weak candidates early; an item outside the top is no upgrade worth showing.
			TopResults: 30,
		}
		for i, l := range lanes {
			req.Candidates = append(req.Candidates, &proto.BulkGearCandidate{Index: int32(i + 1), Gear: l.gear})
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
		for i := range results {
			results[i] = laneResult{dps: -1}
		}
		for _, r := range result.TopResults {
			if i := int(r.CandidateIndex) - 1; i >= 0 && i < len(results) {
				results[i] = laneResult{dps: r.GetDpsMetrics().GetAvg(), err: r.PairedErrorToBaseline}
			}
		}
	}

	// Each item's best slot.
	best := map[int32]api.ItemUpgrade{}
	for id, idxs := range lanesByItem {
		for _, i := range idxs {
			if results[i].dps < 0 {
				continue
			}
			up := api.ItemUpgrade{Item: db.ItemRef(id), Slot: SlotNames[lanes[i].slot], DPS: results[i].dps - baseDPS, Stdev: results[i].err}
			if cur, ok := best[id]; !ok || up.DPS > cur.DPS {
				best[id] = up
			}
		}
	}
	out := &api.UpgradeResult{BaseDPS: baseDPS, Checked: int32(len(best))}
	for _, br := range bosses {
		icon := br.boss.Fight.Icon
		if icon == "" && len(br.boss.Loot) > 0 {
			icon = db.ItemRef(br.boss.Loot[0].Id).Icon
		}
		bu := api.BossUpgrades{NpcID: br.boss.NpcID, Name: br.boss.Name, Zone: br.zone, Icon: icon}
		for _, it := range br.boss.Loot {
			if up, ok := best[it.Id]; ok {
				bu.Items = append(bu.Items, up)
			}
		}
		if len(bu.Items) == 0 {
			continue
		}
		sort.Slice(bu.Items, func(i, j int) bool { return bu.Items[i].DPS > bu.Items[j].DPS })
		bu.Best = bu.Items[0].DPS
		out.Bosses = append(out.Bosses, bu)
	}
	sort.SliceStable(out.Bosses, func(i, j int) bool { return out.Bosses[i].Best > out.Bosses[j].Best })
	out.Seconds = time.Since(start).Seconds()
	return out, nil
}
