package sims

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	googleProto "google.golang.org/protobuf/proto"

	"github.com/wowsims/forever/sim/core/bulk"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/rounds"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

// The Upgrade Finder is the site's Drops mode (ui/features/bulk/model/drops) run by the app on the character's own gear:
// the sim's single-change batch puts each item on in every slot it fits, ranks every gear set against the worn gear to
// the default Target ±, and the results group by source as the site's cards do.

var rankingMetrics = map[string]proto.PrecisionMetric{
	"dps": proto.PrecisionMetric_PrecisionMetricDps, "tps": proto.PrecisionMetric_PrecisionMetricTps,
	"dtps": proto.PrecisionMetric_PrecisionMetricDtps, "tmi": proto.PrecisionMetric_PrecisionMetricTmi,
}

func isTank(spec proto.Spec) bool {
	switch spec {
	case proto.Spec_SpecProtectionPaladin, proto.Spec_SpecProtectionWarrior, proto.Spec_SpecFeralBearDruid:
		return true
	}
	return false
}

// What the spec can rank on, the default first: a tank's threat, damage taken and TMI besides DPS.
func RankingMetrics(spec proto.Spec) []string {
	if isTank(spec) {
		return []string{"tps", "dps", "dtps", "tmi"}
	}
	return []string{"dps"}
}

// DTPS and TMI rank the lowest first.
func lowerFirst(m string) bool { return m == "dtps" || m == "tmi" }

// How far a difference to the worn gear puts a gear set ahead in the metric's order.
func lead(diff float64, m string) float64 {
	if lowerFirst(m) {
		return -diff
	}
	return diff
}

// A gear set's result against the worn gear.
type row struct {
	gear   *proto.EquipmentSpec
	diff   float64 // Its metric minus the worn gear's.
	err    float64 // The paired standard error of diff.
	tie    int32
	slot   proto.ItemSlot
	itemID int32
	suffix int32
}

func (r *row) margin() float64 { return rounds.Z95 * r.err }

// Better than the worn gear by more than the 95% margin.
func (r *row) proven(m string) bool {
	return lead(r.diff, m) > 0 && (r.err == 0 || math.Abs(r.diff) > r.margin())
}

// Whether two gear sets cannot be told apart: by the ranking's tie groups, else by their paired errors.
func tied(a, b *row) bool {
	if a.tie != 0 && b.tie != 0 {
		return a.tie == b.tie
	}
	return math.Abs(a.diff-b.diff) <= rounds.Z95*math.Hypot(a.err, b.err)
}

type itemKey struct{ id, suffix int32 }

func keyOf(it *proto.ItemSpec) itemKey { return itemKey{it.GetId(), it.GetRandomSuffix()} }

// What a caller hears from a run: how far it is, and the id a bulk run goes under, which simsignals.AbortById stops.
// A nil Hooks, or a nil field, hears nothing.
type Hooks struct {
	Progress func(float64)
	Started  func(requestID string)
}

func (h *Hooks) progress(f float64) {
	if h != nil && h.Progress != nil {
		h.Progress(f)
	}
}

func (h *Hooks) started(id string) {
	if h != nil && h.Started != nil {
		h.Started(id)
	}
}

// The hooks with progress scaled into [from, from+share] of the whole.
func (h *Hooks) part(from, share float64) *Hooks {
	return &Hooks{Progress: func(f float64) { h.progress(from + f*share) }, Started: func(id string) { h.started(id) }}
}

// Runs the bulk sim on the candidates (or the settings' single changes when there are none) and returns its result.
func runBulk(req *proto.BulkSimRequest, h *Hooks) (*proto.BulkSimResult, error) {
	if err := bulk.EnsureBulkSimCandidatesGenerated(req); err != nil {
		return nil, err
	}
	ch := make(chan *proto.ProgressMetrics, 64)
	bulk.BulkSimAsync(req, ch, req.RequestId)
	// BulkSimAsync has registered the id by the time it returns.
	h.started(req.RequestId)
	var result *proto.BulkSimResult
	for p := range ch {
		if p.FinalBulkSimResult != nil {
			result = p.FinalBulkSimResult
		} else if p.TotalIterations > 0 {
			h.progress(min(1, float64(p.CompletedIterations)/float64(p.TotalIterations)))
		}
	}
	if result == nil {
		return nil, fmt.Errorf("the sim returned no result")
	}
	if result.Error != nil {
		return nil, fmt.Errorf("the sim stopped: %s", result.Error.Message)
	}
	return result, nil
}

// One item as the run simmed it.
type simmedItem struct {
	id       int32
	best     *row
	upgrades []*row // Proven, best first.
}

// Sims every item the chosen sources give that the character could wear, one at a time in its gear, and groups the
// gains by source.
func UpgradeFinder(s *proto.IndividualSimSettings, spec proto.Spec, e *character.Export, f api.Fight, opts api.UpgradeOptions, h *Hooks) (*api.UpgradeResult, error) {
	// The combined gain's run is short beside the first: it gets the bar's last tenth.
	share := 1.0
	if opts.Combined {
		share = 0.9
	}
	start := time.Now()
	db := gamedb.Get()
	metric := opts.Metric
	if _, ok := rankingMetrics[metric]; !ok || !contains(RankingMetrics(spec), metric) {
		metric = RankingMetrics(spec)[0]
	}
	selected := map[string]bool{}
	for _, k := range opts.Sources {
		selected[k] = true
	}
	excluded := map[int32]bool{}
	for _, id := range opts.Excluded {
		excluded[id] = true
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("pick at least one place to look")
	}

	base := Request(s, Encounter(BaseEncounter(s), f), 0, seed)
	base.SimOptions.Precision = &proto.SimPrecision{TargetErrorPct: rounds.DefaultTargetErrorPct}
	worn := base.Raid.Parties[0].Players[0].Equipment
	wornKeys := map[itemKey]bool{}
	wornIDs := map[int32]bool{}
	for _, it := range worn.Items {
		if it.GetId() != 0 {
			wornKeys[keyOf(it)] = true
			wornIDs[it.Id] = true
		}
	}

	// The items, each random-suffix one with every suffix it rolls: the run keeps its best.
	all := dropItems(e)
	runKeys := map[int32][]string{}
	var items []*proto.ItemSpec
	for id, di := range all {
		var keys []string
		for _, k := range di.keys {
			if selected[k] {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			continue
		}
		runKeys[id] = keys
		if excluded[id] || wornIDs[id] {
			continue
		}
		if len(di.item.RandomSuffixOptions) == 0 {
			items = append(items, &proto.ItemSpec{Id: id})
		}
		for _, sfx := range suffixesOf(db, di.item) {
			items = append(items, &proto.ItemSpec{Id: id, RandomSuffix: sfx})
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("nothing to sim: every item there is worn or taken out")
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Id < items[j].Id || items[i].Id == items[j].Id && items[i].RandomSuffix < items[j].RandomSuffix
	})

	req := &proto.BulkSimRequest{
		RequestId:      fmt.Sprintf("upgrades-%d", time.Now().UnixNano()),
		BaseRequest:    base,
		BulkSettings:   &proto.BulkSettings{Items: items, SingleChange: true},
		RankToBaseline: true,
		RankingMetric:  rankingMetrics[metric],
	}
	if err := bulk.EnsureBulkSimCandidatesGenerated(req); err != nil {
		return nil, err
	}
	gearOf := map[int32]*proto.EquipmentSpec{}
	for _, c := range req.Candidates {
		gearOf[c.Index] = c.Gear
	}
	res, err := runBulk(req, h.part(0, share))
	if err != nil {
		return nil, err
	}
	current := res.GetBaseline().GetDpsMetrics()
	out := &api.UpgradeResult{
		Metric: metric, Current: current.GetAvg(), Candidates: int32(len(req.Candidates)),
		Margin: rounds.Z95 * current.GetStdev() / math.Sqrt(float64(max(current.GetAggregatorData().GetN(), 1))),
	}

	// Each item's rows, best first.
	byItem := map[int32]*simmedItem{}
	for _, r := range res.TopResults {
		gear := gearOf[r.CandidateIndex]
		if gear == nil {
			continue
		}
		rw := &row{gear: gear, diff: r.PairedDiffToBaseline, err: r.PairedErrorToBaseline, tie: r.TieGroup}
		for slot, it := range gear.Items {
			if it.GetId() != 0 && !wornKeys[keyOf(it)] {
				rw.slot, rw.itemID, rw.suffix = proto.ItemSlot(slot), it.Id, it.RandomSuffix
				break
			}
		}
		if rw.itemID == 0 {
			continue
		}
		si := byItem[rw.itemID]
		if si == nil {
			si = &simmedItem{id: rw.itemID}
			byItem[rw.itemID] = si
		}
		if rw.proven(metric) {
			si.upgrades = append(si.upgrades, rw)
		}
		if si.best == nil || lead(rw.diff, metric) > lead(si.best.diff, metric) {
			si.best = rw
		}
	}
	for _, si := range byItem {
		sort.SliceStable(si.upgrades, func(i, j int) bool { return lead(si.upgrades[i].diff, metric) > lead(si.upgrades[j].diff, metric) })
		if len(si.upgrades) > 0 {
			si.best = si.upgrades[0]
		}
	}
	out.Checked = int32(len(byItem))

	sourceText := func(key string) string {
		label, detail := sourceLabel(db, key)
		return label + " (" + detail + ")"
	}
	gainOf := func(si *simmedItem) api.ItemGain {
		g := api.ItemGain{
			Item: db.ItemRef(si.id), Slot: SlotNames[si.best.slot], Gain: si.best.diff, Margin: si.best.margin(),
			Pct: pct(si.best.diff, out.Current), Upgrade: len(si.upgrades) > 0,
		}
		if sfx := db.Suffixes[si.best.suffix]; sfx != nil {
			g.Suffix, g.SuffixID = sfx.Name, sfx.Id
			g.Item.Name += " " + sfx.Name
		}
		for _, k := range runKeys[si.id] {
			g.Sources = append(g.Sources, sourceText(k))
		}
		return g
	}
	ranked := make([]*simmedItem, 0, len(byItem))
	for _, si := range byItem {
		ranked = append(ranked, si)
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := lead(ranked[i].best.diff, metric), lead(ranked[j].best.diff, metric)
		return a > b || a == b && ranked[i].id < ranked[j].id
	})
	for _, si := range ranked {
		out.Items = append(out.Items, gainOf(si))
	}
	if len(ranked) > 0 && len(ranked[0].upgrades) > 0 {
		g := gainOf(ranked[0])
		out.BestDrop = &g
	}

	// One card per selected source the run reached, with the items worn from it.
	type card = sourceCard
	cards := map[string]*card{}
	cardOf := func(key string) *card {
		c := cards[key]
		if c == nil {
			label, detail := sourceLabel(db, key)
			c = &card{SourceCard: api.SourceCard{Key: key, Label: label, Detail: detail}}
			cards[key] = c
		}
		return c
	}
	for _, si := range ranked {
		for _, k := range runKeys[si.id] {
			c := cardOf(k)
			c.items = append(c.items, si)
			c.Items = append(c.Items, gainOf(si))
			if len(si.upgrades) > 0 {
				c.Upgrades++
			}
		}
	}
	for id := range wornIDs {
		if _, simmed := byItem[id]; simmed {
			continue
		}
		for _, k := range runKeys[id] {
			if c := cards[k]; c != nil {
				c.Items = append(c.Items, api.ItemGain{Item: db.ItemRef(id), Worn: true, Slot: TypeSlotName(db.Items[id].Type)})
			}
		}
	}
	lootTables := lootTableSizes(db, cards)
	var list []*card
	for _, c := range cards {
		c.Total = int32(len(c.Items))
		c.LootTable = lootTables[c.Key]
		if c.Upgrades > 0 {
			best := c.Items[0]
			c.Best = &best
		}
		c.Icon = cardIcon(db, c.Key, c.items)
		list = append(list, c)
	}

	bestLead := func(c *card) float64 { return lead(c.items[0].best.diff, metric) }
	byBest := func(a, b *card) bool {
		if (a.Upgrades > 0) != (b.Upgrades > 0) {
			return a.Upgrades > 0
		}
		if x, y := bestLead(a), bestLead(b); x != y {
			return x > y
		}
		return a.Key < b.Key
	}
	// A drop hands out one item of its loot table, so its upgrades are spread over the table; any other source hands
	// out the item the player picks, so it counts its best whole.
	perDrop := func(c *card) float64 {
		if !strings.HasPrefix(c.Key, "drop:") {
			return bestLead(c)
		}
		sum := 0.0
		for _, si := range c.items {
			if len(si.upgrades) > 0 {
				sum += lead(si.best.diff, metric)
			}
		}
		return sum / float64(max(c.LootTable, 1))
	}
	sort.Slice(list, func(i, j int) bool { return byBest(list[i], list[j]) })
	// Recommended order: cards whose best upgrade ties with the best of the card leading them go by gain per drop.
	var ordered []*card
	for i := 0; i < len(list); {
		j := i + 1
		if list[i].Upgrades > 0 {
			for j < len(list) && list[j].Upgrades > 0 && tied(list[i].items[0].best, list[j].items[0].best) {
				j++
			}
			run := list[i:j]
			sort.SliceStable(run, func(a, b int) bool {
				x, y := perDrop(run[a]), perDrop(run[b])
				if x != y {
					return x > y
				}
				return byBest(run[a], run[b])
			})
		}
		ordered = append(ordered, list[i:j]...)
		i = j
	}

	if opts.Combined {
		if err := combinedGains(req, ordered, metric, h.part(share, 1-share)); err != nil {
			return nil, err
		}
	}
	for _, c := range ordered {
		out.Cards = append(out.Cards, c.SourceCard)
	}
	if len(out.Cards) > 0 && out.Cards[0].Upgrades > 0 {
		ff := out.Cards[0]
		out.FarmFirst = &ff
	}
	out.Seconds = time.Since(start).Seconds()
	return out, nil
}

func pct(gain, of float64) float64 {
	if of == 0 {
		return 0
	}
	return gain / math.Abs(of) * 100
}

// How many items each card's source has, for any class: the database's whole loot table.
func lootTableSizes[C any](db *gamedb.DB, cards map[string]C) map[string]int32 {
	sizes := map[string]int32{}
	for _, it := range db.Items {
		for _, k := range itemSourceKeys(db, it) {
			if _, ok := cards[k]; ok {
				sizes[k]++
			}
		}
	}
	return sizes
}

// A card's icon: a raid's, else its best item's.
func cardIcon(db *gamedb.DB, key string, items []*simmedItem) string {
	if ic := raidIcons[dropZone(key)]; ic != "" && strings.HasPrefix(key, "drop:") && strings.Contains(key, ":other:") {
		return ic
	}
	for _, si := range items {
		if ref := db.ItemRef(si.id); ref.Icon != "" {
			return ref.Icon
		}
	}
	return "inv_misc_questionmark"
}

// A source's card as the run builds it.
type sourceCard struct {
	api.SourceCard
	items []*simmedItem // Simmed, best first.
}

// The card's upgrades worn together, nil when fewer than two fit. Each upgrade, best first, takes its best proven row
// whose changed slots no earlier pick took, and that wears no second copy of a unique item and no more of a limit
// category than it allows. A row brings every slot it changed, so a two-hander brings its empty off hand.
func combinedSet(base *proto.EquipmentSpec, c *sourceCard) (gear *proto.EquipmentSpec, picked, leftOut []int32) {
	db := gamedb.Get()
	gear = googleProto.Clone(base).(*proto.EquipmentSpec)
	taken := map[int]bool{}
	changedSlots := func(g *proto.EquipmentSpec) []int {
		var out []int
		for i := range g.Items {
			if i >= len(base.Items) || keyOf(g.Items[i]) != keyOf(base.Items[i]) {
				out = append(out, i)
			}
		}
		return out
	}
	fits := func(r *row, changed []int) bool {
		if len(picked) == 0 {
			return true
		}
		var kept, incoming []*proto.UIItem
		for i, it := range gear.Items {
			if it.GetId() != 0 && !contains(changed, i) {
				kept = append(kept, db.Items[it.Id])
			}
		}
		for _, i := range changed {
			if taken[i] {
				return false
			}
			if id := r.gear.Items[i].GetId(); id != 0 {
				incoming = append(incoming, db.Items[id])
			}
		}
		worn := append(append([]*proto.UIItem{}, kept...), incoming...)
		for _, it := range incoming {
			if it == nil {
				continue
			}
			for _, o := range kept {
				if o != nil && it.Unique && o.Id == it.Id {
					return false
				}
			}
			if it.LimitCategory != 0 {
				n := int32(0)
				for _, o := range worn {
					if o != nil && o.LimitCategory == it.LimitCategory {
						n++
					}
				}
				if n > max(it.LimitQuantity, 1) {
					return false
				}
			}
		}
		return true
	}
	for _, si := range c.items {
		if len(si.upgrades) == 0 {
			continue
		}
		ok := false
		for _, r := range si.upgrades {
			changed := changedSlots(r.gear)
			if !fits(r, changed) {
				continue
			}
			for _, i := range changed {
				gear.Items[i] = googleProto.Clone(r.gear.Items[i]).(*proto.ItemSpec)
				taken[i] = true
			}
			picked = append(picked, si.id)
			ok = true
			break
		}
		if !ok {
			leftOut = append(leftOut, si.id)
		}
	}
	if len(picked) < 2 {
		return nil, nil, nil
	}
	return gear, picked, leftOut
}

// Sims each card's upgrades worn together, for every card with two or more that fit, in one more run against the worn
// gear.
func combinedGains(req *proto.BulkSimRequest, cards []*sourceCard, metric string, h *Hooks) error {
	db := gamedb.Get()
	base := req.BaseRequest.Raid.Parties[0].Players[0].Equipment
	type set struct {
		card            *sourceCard
		index           int32
		picked, leftOut []int32
	}
	var sets []set
	indexOf := map[string]int32{}
	next := &proto.BulkSimRequest{
		RequestId:      req.RequestId + "-combined",
		BaseRequest:    req.BaseRequest,
		RankToBaseline: true,
		RankingMetric:  req.RankingMetric,
	}
	for _, c := range cards {
		if c.Upgrades < 2 {
			continue
		}
		gear, picked, leftOut := combinedSet(base, c)
		if gear == nil {
			continue
		}
		// Two cards can share a set: it is simmed once.
		id := fmt.Sprint(gear.Items)
		idx, ok := indexOf[id]
		if !ok {
			idx = int32(len(next.Candidates) + 1)
			indexOf[id] = idx
			next.Candidates = append(next.Candidates, &proto.BulkGearCandidate{Index: idx, Gear: gear})
		}
		sets = append(sets, set{c, idx, picked, leftOut})
	}
	if len(sets) == 0 {
		return nil
	}
	res, err := runBulk(next, h)
	if err != nil {
		return err
	}
	byIndex := map[int32]*proto.BulkGearResult{}
	for _, r := range res.TopResults {
		byIndex[r.CandidateIndex] = r
	}
	baseAvg := res.GetBaseline().GetDpsMetrics().GetAvg()
	for _, st := range sets {
		r := byIndex[st.index]
		if r == nil {
			continue
		}
		cg := &api.CombinedGain{
			Gain: r.PairedDiffToBaseline, Margin: rounds.Z95 * r.PairedErrorToBaseline, Pct: pct(r.PairedDiffToBaseline, baseAvg),
		}
		cg.Proven = cg.Margin > 0 && lead(cg.Gain, metric) > cg.Margin
		for _, id := range st.picked {
			cg.Items = append(cg.Items, db.ItemRef(id))
		}
		for _, id := range st.leftOut {
			cg.LeftOut = append(cg.LeftOut, db.ItemRef(id))
		}
		st.card.Combined = cg
	}
	return nil
}
