package sims

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/gamedb"
)

// The raid encounters as Warcraft Logs shows them, built by tools/raidlogs.
//
//go:embed raids.json
var raidsJSON []byte

type raidEncounter struct {
	Encounter        int32   `json:"encounter"`
	Name             string  `json:"name"`
	Raid             string  `json:"raid"`
	ZoneID           int32   `json:"zoneId"`
	RaidSize         int32   `json:"raidSize"`
	NpcIDs           []int32 `json:"npcIds"`
	Level            int32   `json:"level"`
	MobType          string  `json:"mobType"`
	MobTypeEstimated bool    `json:"mobTypeEstimated"`
	Targets          int32   `json:"targets"`
	Health           int64   `json:"health"`
	Adds             string  `json:"adds"`
	Duration         float64 `json:"duration"`
	Kills            int32   `json:"kills"`
}

var raidIcons = map[int32]string{16597: "inv_misc_head_dragon_green", 16871: "spell_shadow_raisedead", 2159: "inv_misc_head_dragon_01"}

// The raids, their encounters as fights and each encounter's loot: what its bosses drop and what the zone drops under
// the encounter's name. Each raid ends with its trash, simmed as trash pulls.
func readRaids() []*Instance {
	var data struct {
		Encounters []raidEncounter `json:"encounters"`
	}
	if err := json.Unmarshal(raidsJSON, &data); err != nil {
		panic(fmt.Errorf("raids.json: %w", err))
	}
	db := gamedb.Get()
	byZone := map[int32]*Instance{}
	var order []*Instance
	for _, e := range data.Encounters {
		inst := byZone[e.ZoneID]
		if inst == nil {
			inst = &Instance{Instance: api.Instance{ZoneID: e.ZoneID, Name: e.Raid, Icon: raidIcons[e.ZoneID], Raid: true, MinLevel: 60, MaxLevel: 60}}
			byZone[e.ZoneID] = inst
			order = append(order, inst)
		}
		seen := map[int32]bool{}
		var loot []*proto.UIItem
		add := func(items []*proto.UIItem) {
			for _, it := range items {
				if !seen[it.Id] && it.Phase != int32(proto.ContentPhase_ContentPhaseUnknown) {
					seen[it.Id] = true
					loot = append(loot, it)
				}
			}
		}
		for _, id := range e.NpcIDs {
			add(db.DropsByNPC[id])
		}
		add(db.DropsByName[fmt.Sprintf("%d/%s", e.ZoneID, e.Name)])
		mobType := e.MobType
		if mobType == "" {
			mobType = "Unknown"
		}
		b := &Boss{NpcID: e.NpcIDs[0], Name: e.Name, Loot: loot, Fight: api.Fight{
			ID: fmt.Sprintf("raid/%d", e.Encounter), Name: e.Name, Group: e.Raid, Level: e.Level, MobType: mobType,
			Targets: max(e.Targets, 1), Duration: e.Duration, Estimated: e.MobTypeEstimated, Adds: e.Adds,
			RaidSize: e.RaidSize, Kills: e.Kills,
		}}
		b.Fight.Icon = bossIcon(b, inst)
		inst.Bosses = append(inst.Bosses, b)
	}
	for _, inst := range order {
		if trash := db.DropsByName[fmt.Sprintf("%d/Trash", inst.ZoneID)]; len(trash) > 0 {
			b := &Boss{Name: "Trash", Loot: trash, Fight: practice[2]}
			b.Fight.ID = fmt.Sprintf("raid/%d/trash", inst.ZoneID)
			b.Fight.Name = inst.Name + " trash"
			b.Fight.Group = inst.Name
			b.Fight.Icon = bossIcon(b, inst)
			inst.Bosses = append(inst.Bosses, b)
		}
		inst.Instance.Bosses = int32(len(inst.Bosses))
	}
	return order
}
