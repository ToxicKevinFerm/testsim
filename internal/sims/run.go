package sims

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/stats"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

const (
	QuickIterations   = 10000
	CompareIterations = 3000
	seed              = 4242
)

// Runs a request on every core and returns the result, or the sim's error.
func run(req *proto.RaidSimRequest) (*proto.RaidSimResult, error) {
	res := core.RunRaidSimConcurrent(req)
	if res.Error != nil {
		msg, _, _ := strings.Cut(res.Error.Message, "\nStack Trace:")
		if msg == "" {
			msg = res.Error.Type.String()
		}
		return nil, fmt.Errorf("the sim stopped: %s", msg)
	}
	return res, nil
}

func playerMetrics(res *proto.RaidSimResult) *proto.UnitMetrics {
	return res.GetRaidMetrics().GetParties()[0].GetPlayers()[0]
}

// A Quick Sim of the settings against the fight.
func QuickSim(s *proto.IndividualSimSettings, spec proto.Spec, f api.Fight, playstyle string) (*api.QuickSimResult, error) {
	start := time.Now()
	req := Request(s, Encounter(BaseEncounter(s), f), QuickIterations, seed)
	res, err := run(req)
	if err != nil {
		return nil, err
	}
	pm := playerMetrics(res)
	out := &api.QuickSimResult{
		DPS:        res.RaidMetrics.Dps.Avg,
		Stdev:      res.RaidMetrics.Dps.Stdev / math.Sqrt(float64(max(res.IterationsDone, 1))),
		Iterations: res.IterationsDone,
		Seconds:    time.Since(start).Seconds(),
		Fight:      f,
		Playstyle:  playstyle,
	}
	out.Abilities, out.PetShare = abilities(pm, out.DPS, spec)
	if tto := pm.GetTto().GetAvg(); tto > 0 && tto < f.Duration {
		out.OOMSeconds = tto
	}
	out.Stats = Stats(spec, req)
	return out, nil
}

// The DPS of the settings against the fight, with fewer iterations: for comparing playstyles.
func DPS(s *proto.IndividualSimSettings, f api.Fight, iterations int32) (float64, error) {
	res, err := run(Request(s, Encounter(BaseEncounter(s), f), iterations, seed))
	if err != nil {
		return 0, err
	}
	return res.RaidMetrics.Dps.Avg, nil
}

func actionDamage(a *proto.ActionMetrics) (damage float64, casts float64) {
	for _, t := range a.Targets {
		damage += t.Damage
		casts += float64(t.Casts)
	}
	return
}

// The damage meter: the player's actions by name, the pets as one row each. dps is the raid's DPS, which is the
// player's and the pets' together.
func abilities(pm *proto.UnitMetrics, dps float64, spec proto.Spec) ([]api.Ability, float64) {
	db := gamedb.Get()
	type row struct {
		api.Ability
		damage float64
	}
	rows := map[string]*row{}
	var total, pet float64
	add := func(name, icon string, damage, casts float64) {
		if damage <= 0 {
			return
		}
		r := rows[name]
		if r == nil {
			r = &row{Ability: api.Ability{Name: name, Icon: icon}}
			rows[name] = r
		}
		r.damage += damage
		r.Casts += casts
		total += damage
	}
	for _, a := range pm.Actions {
		damage, casts := actionDamage(a)
		name, icon := actionName(db, a.Id)
		if spec == proto.Spec_SpecHunter && name == "Shoot" {
			name, icon = "Auto Shot", "ability_whirlwind"
		}
		add(name, icon, damage, casts)
	}
	for _, p := range pm.Pets {
		var damage float64
		for _, a := range p.Actions {
			d, _ := actionDamage(a)
			damage += d
		}
		pet += damage
		add(p.Name+" (pet)", "ability_hunter_beastcall", damage, 0)
	}
	out := make([]api.Ability, 0, len(rows))
	for _, r := range rows {
		if total > 0 {
			r.Share = r.damage / total
			r.DPS = r.Share * dps
		}
		out = append(out, r.Ability)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DPS > out[j].DPS })
	if total == 0 {
		return out, 0
	}
	return out, pet / total
}

func actionName(db *gamedb.DB, id *proto.ActionID) (string, string) {
	switch raw := id.GetRawId().(type) {
	case *proto.ActionID_SpellId:
		if s := db.Spells[raw.SpellId]; s != nil {
			return s.Name, s.Icon
		}
		return fmt.Sprintf("Spell %d", raw.SpellId), ""
	case *proto.ActionID_ItemId:
		ref := db.ItemRef(raw.ItemId)
		return ref.Name, ref.Icon
	case *proto.ActionID_OtherId:
		switch raw.OtherId {
		case proto.OtherAction_OtherActionAttack:
			if id.Tag == 2 {
				return "Off-hand melee", "inv_sword_04"
			}
			return "Melee", "inv_sword_04"
		case proto.OtherAction_OtherActionShoot:
			return "Shoot", "ability_shootwand"
		}
		return strings.TrimPrefix(raw.OtherId.String(), "OtherAction"), ""
	}
	return "Other", ""
}

// The role the spec plays, for which stats the pane shows.
type role int

const (
	physicalRanged role = iota
	physicalMelee
	caster
)

func roleOf(spec proto.Spec) role {
	switch spec {
	case proto.Spec_SpecHunter:
		return physicalRanged
	case proto.Spec_SpecBalanceDruid, proto.Spec_SpecDpsPriest, proto.Spec_SpecElementalShaman, proto.Spec_SpecMage,
		proto.Spec_SpecWarlock, proto.Spec_SpecHealerPriest, proto.Spec_SpecHolyPaladin, proto.Spec_SpecRestorationDruid,
		proto.Spec_SpecRestorationShaman:
		return caster
	}
	return physicalMelee
}

// Every race and weapon hits the boss with 8% hit (Forever has no racial weapon skill).
const physicalHitCap = 8.0

// The key stats of the settings' player, raid buffed, as the character pane shows them.
func Stats(spec proto.Spec, req *proto.RaidSimRequest) []api.Stat {
	res := core.ComputeStats(&proto.ComputeStatsRequest{Raid: req.Raid, Encounter: req.Encounter, SkipRotation: true})
	if res.ErrorResult != "" || len(res.GetRaidStats().GetParties()) == 0 {
		return nil
	}
	ps := res.RaidStats.Parties[0].Players[0]
	st := stats.FromUnitStatsProto(ps.FinalStats)
	num := func(name string, v float64) api.Stat {
		return api.Stat{Name: name, Value: thousands(v), Current: v}
	}
	pct := func(name string, v float64) api.Stat {
		return api.Stat{Name: name, Value: fmt.Sprintf("%.1f%%", v), Current: v}
	}
	hit := func(v float64) api.Stat {
		h := pct("Hit", v)
		h.Cap = physicalHitCap
		if short := physicalHitCap - v; short >= 0.05 {
			h.Hint = fmt.Sprintf("%.1f%% short", short)
		}
		return h
	}
	switch roleOf(spec) {
	case physicalRanged:
		return []api.Stat{
			hit(st[stats.PhysicalHitPercent] + st[stats.RangedHitPercent]),
			pct("Crit", st[stats.PhysicalCritPercent]+st[stats.RangedCritPercent]),
			num("Ranged AP", st[stats.RangedAttackPower]),
			num("Melee AP", st[stats.AttackPower]),
			num("Agility", st[stats.Agility]),
			num("Mana", st[stats.Mana]),
		}
	case caster:
		return []api.Stat{
			pct("Spell Hit", st[stats.SpellHitPercent]),
			pct("Spell Crit", st[stats.SpellCritPercent]),
			num("Spell Damage", st[stats.SpellDamage]),
			num("Intellect", st[stats.Intellect]),
			num("Spirit", st[stats.Spirit]),
			num("Mana", st[stats.Mana]),
		}
	}
	return []api.Stat{
		hit(st[stats.PhysicalHitPercent]),
		pct("Crit", st[stats.PhysicalCritPercent]),
		num("Attack Power", st[stats.AttackPower]),
		num("Strength", st[stats.Strength]),
		num("Agility", st[stats.Agility]),
		num("Mana", st[stats.Mana]),
	}
}

func thousands(v float64) string {
	n := int64(math.Round(v))
	s := fmt.Sprint(n)
	if n < 0 {
		return "-" + thousands(-v)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
