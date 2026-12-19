package sims

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/wowsims/forever/sim/core/bulk"
	"github.com/wowsims/forever/sim/core/itemfit"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/rounds"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
	"github.com/wowsims/forever-desktop/internal/simdata"
)

// Top Gear is the site's Combinations mode on the character's own gear: every mix of what it wears and what it carries
// in its bags and bank, each crossed with the enchants ticked for its slot, ranked against the worn gear.

// A slot group as Top Gear shows it, with the slots its items go in and the slot its enchant list is sent under.
type gearGroup struct {
	name        string
	slots       []proto.ItemSlot
	enchantSlot proto.ItemSlot // -1 for a slot that takes no enchant.
}

var gearGroups = []gearGroup{
	{"Head", []proto.ItemSlot{proto.ItemSlot_ItemSlotHead}, proto.ItemSlot_ItemSlotHead},
	{"Neck", []proto.ItemSlot{proto.ItemSlot_ItemSlotNeck}, proto.ItemSlot_ItemSlotNeck},
	{"Shoulder", []proto.ItemSlot{proto.ItemSlot_ItemSlotShoulder}, proto.ItemSlot_ItemSlotShoulder},
	{"Back", []proto.ItemSlot{proto.ItemSlot_ItemSlotBack}, proto.ItemSlot_ItemSlotBack},
	{"Chest", []proto.ItemSlot{proto.ItemSlot_ItemSlotChest}, proto.ItemSlot_ItemSlotChest},
	{"Wrist", []proto.ItemSlot{proto.ItemSlot_ItemSlotWrist}, proto.ItemSlot_ItemSlotWrist},
	{"Hands", []proto.ItemSlot{proto.ItemSlot_ItemSlotHands}, proto.ItemSlot_ItemSlotHands},
	{"Waist", []proto.ItemSlot{proto.ItemSlot_ItemSlotWaist}, proto.ItemSlot_ItemSlotWaist},
	{"Legs", []proto.ItemSlot{proto.ItemSlot_ItemSlotLegs}, proto.ItemSlot_ItemSlotLegs},
	{"Feet", []proto.ItemSlot{proto.ItemSlot_ItemSlotFeet}, proto.ItemSlot_ItemSlotFeet},
	{"Finger", []proto.ItemSlot{proto.ItemSlot_ItemSlotFinger1, proto.ItemSlot_ItemSlotFinger2}, proto.ItemSlot_ItemSlotFinger1},
	{"Trinket", []proto.ItemSlot{proto.ItemSlot_ItemSlotTrinket1, proto.ItemSlot_ItemSlotTrinket2}, -1},
	{"Main Hand", []proto.ItemSlot{proto.ItemSlot_ItemSlotMainHand}, proto.ItemSlot_ItemSlotMainHand},
	{"Off Hand", []proto.ItemSlot{proto.ItemSlot_ItemSlotOffHand}, proto.ItemSlot_ItemSlotOffHand},
	{"Ranged", []proto.ItemSlot{proto.ItemSlot_ItemSlotRanged}, proto.ItemSlot_ItemSlotRanged},
}

// The group an item from the bags goes under: a weapon a hand only the off hand takes under Off Hand, every other
// weapon under Main Hand.
func groupOf(it *proto.UIItem) string {
	if it.Type == proto.ItemType_ItemTypeWeapon {
		if it.HandType == proto.HandType_HandTypeOffHand || it.WeaponType == proto.WeaponType_WeaponTypeShield ||
			it.WeaponType == proto.WeaponType_WeaponTypeOffHand {
			return "Off Hand"
		}
		return "Main Hand"
	}
	switch it.Type {
	case proto.ItemType_ItemTypeFinger:
		return "Finger"
	case proto.ItemType_ItemTypeTrinket:
		return "Trinket"
	}
	return SlotNames[slotOfType(it.Type)]
}

func fitOf(it *proto.UIItem) itemfit.Item {
	return itemfit.Item{Type: it.Type, HandType: it.HandType, WeaponType: it.WeaponType, RangedType: it.RangedWeaponType}
}

func enchantFits(en *proto.UIEnchant, it *proto.UIItem) bool {
	return itemfit.EnchantFits(itemfit.Enchant{Type: en.Type, EnchantType: en.EnchantType, ExtraTypes: en.ExtraTypes}, fitOf(it))
}

// The bag and bank items Top Gear can try, once each, with the enchant and suffix they carry.
func bagSpecs(e *character.Export, excluded map[int32]bool) []*proto.ItemSpec {
	db := gamedb.Get()
	var out []*proto.ItemSpec
	seen := map[int32]bool{}
	for _, entries := range [][]character.BagEntry{e.Bags, e.Bank} {
		for _, b := range entries {
			it := db.Items[b.Item.ID]
			if it == nil || excluded[it.Id] || seen[it.Id] || !CanWear(e, it) {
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
			out = append(out, spec)
		}
	}
	return out
}

// The enchants the spec's preset gear wears, by slot: what Top Gear ticks besides the worn ones.
func presetEnchants(spec proto.Spec) map[proto.ItemSlot][]int32 {
	out := map[proto.ItemSlot][]int32{}
	files := simdata.Builds(spec)
	if d := simdata.Defaults(spec); d != nil {
		files = append(files, d)
	}
	for _, f := range files {
		for slot, it := range f.Settings.GetPlayer().GetEquipment().GetItems() {
			if en := it.GetEnchant(); en != 0 {
				s := proto.ItemSlot(slot)
				if s == proto.ItemSlot_ItemSlotFinger2 {
					s = proto.ItemSlot_ItemSlotFinger1
				}
				if !contains(out[s], en) {
					out[s] = append(out[s], en)
				}
			}
		}
	}
	return out
}

// Where the character's gear can come from for Top Gear, slot by slot, with the enchants each slot can take.
func TopGearSetup(e *character.Export, s *proto.IndividualSimSettings, spec proto.Spec) *api.TopGearSetup {
	db := gamedb.Get()
	worn := s.GetPlayer().GetEquipment()
	p1, p2 := e.SimProfessions()
	enchanter := p1 == proto.Profession_Enchanting || p2 == proto.Profession_Enchanting
	class := e.SimClass()
	presets := presetEnchants(spec)
	bags := map[string][]api.BagItem{}
	for _, b := range BagCandidates(e) {
		g := groupOf(db.Items[b.Item.ID])
		bags[g] = append(bags[g], b)
	}
	out := &api.TopGearSetup{Metrics: RankingMetrics(spec)}
	for _, g := range gearGroups {
		slot := api.TopGearSlot{Slot: g.name, Items: bags[g.name]}
		var items []*proto.UIItem
		// The enchants on the slot's items now, worn or carried, and which items have each.
		var current []int32
		on := map[int32][]string{}
		have := func(en int32, name string) {
			if en == 0 {
				return
			}
			if !contains(current, en) {
				current = append(current, en)
			}
			on[en] = append(on[en], name)
		}
		for _, s := range g.slots {
			it := worn.GetItems()[s]
			if it.GetId() == 0 {
				continue
			}
			w := api.BagItem{Item: db.ItemRef(it.Id), Where: "worn", Slot: g.name}
			if it.Enchant != 0 {
				w.Enchant = enchantRef(db, it.Enchant)
			}
			slot.Worn = append(slot.Worn, w)
			if ui := db.Items[it.Id]; ui != nil {
				items = append(items, ui)
			}
			have(it.Enchant, w.Item.Name)
		}
		for _, b := range slot.Items {
			items = append(items, db.Items[b.Item.ID])
			if b.Enchant != nil {
				have(b.Enchant.ID, b.Item.Name)
			}
		}
		if g.enchantSlot >= 0 && (g.name != "Finger" || enchanter) {
			seen := map[int32]bool{}
			for _, en := range db.EnchantRows {
				if seen[en.EffectId] || en.Phase == int32(proto.ContentPhase_ContentPhaseUnknown) ||
					(en.RequiredProfession == proto.Profession_Enchanting && !enchanter) || !classAllowed(en.ClassAllowlist, class) {
					continue
				}
				fits := false
				for _, it := range items {
					fits = fits || enchantFits(en, it)
				}
				if !fits {
					continue
				}
				seen[en.EffectId] = true
				slot.Enchants = append(slot.Enchants, api.EnchantOption{ID: en.EffectId, Name: en.Name, Icon: en.Icon, On: on[en.EffectId]})
			}
			// The ones on an item now first, then by name.
			sort.Slice(slot.Enchants, func(i, j int) bool {
				a, b := slot.Enchants[i], slot.Enchants[j]
				if (len(a.On) > 0) != (len(b.On) > 0) {
					return len(a.On) > 0
				}
				return a.Name < b.Name
			})
			// What the items have on now stays an option: a slot's ticked enchants replace an item's own.
			for _, id := range append(current, presets[g.enchantSlot]...) {
				if seen[id] && !contains(slot.Defaults, id) {
					slot.Defaults = append(slot.Defaults, id)
				}
			}
		}
		if len(slot.Worn) > 0 || len(slot.Items) > 0 {
			out.Slots = append(out.Slots, slot)
		}
	}
	return out
}

func classAllowed(allow []proto.Class, c proto.Class) bool {
	return len(allow) == 0 || contains(allow, c)
}

// The batch Top Gear sends: the bag and bank items, and each slot's ticked enchants. A slot with none ticked keeps
// the enchant each item carries.
func topGearRequest(s *proto.IndividualSimSettings, e *character.Export, f api.Fight, opts api.TopGearOptions) *proto.BulkSimRequest {
	excluded := map[int32]bool{}
	for _, id := range opts.Excluded {
		excluded[id] = true
	}
	settings := &proto.BulkSettings{Items: bagSpecs(e, excluded)}
	for _, g := range gearGroups {
		if ids := opts.Enchants[g.name]; g.enchantSlot >= 0 && len(ids) > 0 {
			sorted := append([]int32{}, ids...)
			sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
			settings.Enchants = append(settings.Enchants, &proto.BulkEnchantSlotOptions{Slot: g.enchantSlot, EffectIds: sorted})
		}
	}
	base := Request(s, Encounter(BaseEncounter(s), f), 0, seed)
	base.SimOptions.Precision = &proto.SimPrecision{TargetErrorPct: rounds.DefaultTargetErrorPct}
	return &proto.BulkSimRequest{
		RequestId:    fmt.Sprintf("topgear-%d", time.Now().UnixNano()),
		BaseRequest:  base,
		BulkSettings: settings,
		TopResults:   8,
	}
}

// How many gear sets Top Gear would sim.
func TopGearCount(s *proto.IndividualSimSettings, e *character.Export, f api.Fight, opts api.TopGearOptions) (int32, error) {
	req := topGearRequest(s, e, f, opts)
	res := bulk.BulkCombinationCount(&proto.BulkCombinationCountRequest{BaseRequest: req.BaseRequest, BulkSettings: req.BulkSettings})
	if res.Error != nil {
		return 0, fmt.Errorf("%s", res.Error.Message)
	}
	return res.Combinations, nil
}

// The best sets the character can make from its gear, bags and bank, with the ticked enchants, against the fight.
func TopGear(s *proto.IndividualSimSettings, spec proto.Spec, e *character.Export, f api.Fight, opts api.TopGearOptions, h *Hooks) (*api.TopGearResult, error) {
	start := time.Now()
	metric := opts.Metric
	if !contains(RankingMetrics(spec), metric) {
		metric = RankingMetrics(spec)[0]
	}
	req := topGearRequest(s, e, f, opts)
	req.RankingMetric = rankingMetrics[metric]
	if err := bulk.EnsureBulkSimCandidatesGenerated(req); err != nil {
		return nil, err
	}
	base := req.BaseRequest.Raid.Parties[0].Players[0].Equipment
	// The enchant each item has on now: in the bags and bank, and worn, for an item that moves to another slot.
	carried := map[int32]int32{}
	for _, it := range append(append([]*proto.ItemSpec{}, req.BulkSettings.Items...), base.Items...) {
		if _, ok := carried[it.GetId()]; !ok && it.GetId() != 0 {
			carried[it.Id] = it.Enchant
		}
	}
	out := &api.TopGearResult{Metric: metric, Combinations: int32(len(req.Candidates) + 1)}
	if len(req.Candidates) == 0 {
		return nil, fmt.Errorf("nothing to try: no other item or enchant fits")
	}
	res, err := runBulk(req, h)
	if err != nil {
		return nil, err
	}
	current := res.GetBaseline().GetDpsMetrics()
	out.Current = current.GetAvg()
	out.Margin = rounds.Z95 * current.GetStdev() / math.Sqrt(float64(max(current.GetAggregatorData().GetN(), 1)))
	listedBase := false
	for _, r := range res.TopResults {
		set := api.GearSet{Delta: r.PairedDiffToBaseline, Margin: rounds.Z95 * r.PairedErrorToBaseline, Swaps: swaps(base, r.Gear, carried)}
		set.Value = out.Current + set.Delta
		if len(set.Swaps) == 0 {
			listedBase = true
		}
		out.Sets = append(out.Sets, set)
	}
	// What the character wears ranks with the rest: when no set beats it, it is the answer.
	if !listedBase {
		out.Sets = append(out.Sets, api.GearSet{Value: out.Current})
	}
	sort.SliceStable(out.Sets, func(i, j int) bool { return lead(out.Sets[i].Delta, metric) > lead(out.Sets[j].Delta, metric) })
	top := out.Sets[0]
	for i := range out.Sets {
		d := math.Abs(top.Delta - out.Sets[i].Delta)
		out.Sets[i].Tie = i > 0 && d <= math.Hypot(top.Margin, out.Sets[i].Margin)
	}
	out.Seconds = time.Since(start).Seconds()
	return out, nil
}

// What changes from the worn gear to the set, slot by slot: an item with the enchant it goes on with, or the enchant
// on the same item. carried holds the enchant each item has on now, so a swap tells one it has from one to apply.
func swaps(base, set *proto.EquipmentSpec, carried map[int32]int32) []api.Swap {
	db := gamedb.Get()
	var out []api.Swap
	for slot := 0; slot < len(SlotNames); slot++ {
		var from, to *proto.ItemSpec
		if slot < len(base.GetItems()) {
			from = base.Items[slot]
		}
		if slot < len(set.GetItems()) {
			to = set.Items[slot]
		}
		if to.GetId() == 0 || (from.GetId() == to.GetId() && from.GetEnchant() == to.GetEnchant()) {
			continue
		}
		sw := api.Swap{Slot: SlotNames[slot], To: db.ItemRef(to.Id), SuffixID: to.RandomSuffix}
		if from.GetId() != 0 {
			ref := db.ItemRef(from.Id)
			sw.From = &ref
		}
		switch en := to.GetEnchant(); {
		case en == 0:
		case from.GetId() == to.Id:
			// The same item: the swap is its enchant.
			sw.Enchant = enchantRef(db, en)
		case carried[to.Id] == en:
			sw.Enchant, sw.Carried = enchantRef(db, en), true
		default:
			// A new item with an enchant it does not have yet, even one the item it replaces had.
			sw.Enchant = enchantRef(db, en)
		}
		out = append(out, sw)
	}
	return out
}

func enchantRef(db *gamedb.DB, id int32) *api.EnchantRef {
	name := fmt.Sprintf("Enchant %d", id)
	if en := db.Enchants[id]; en != nil {
		name = en.Name
	}
	return &api.EnchantRef{ID: id, Name: name}
}
