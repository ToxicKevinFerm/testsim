package character

import (
	"testing"

	"github.com/wowsims/forever/sim/core/proto"
)

const export = `
WoWSimsLinkDB = {
	["format"] = 1,
	["characters"] = {
		["Isold/Neteyes"] = {
			["name"] = "Neteyes", ["realm"] = "Isold", ["class"] = "HUNTER", ["race"] = "Orc", ["faction"] = "Horde",
			["level"] = 60, ["guild"] = "", ["updated"] = 1765833245, ["activeGroup"] = 2,
			["groups"] = {
				[1] = { ["talents"] = { [134476] = 5, [134461] = 5 } },
				[2] = { ["talents"] = { [134422] = 5 } },
			},
			["professions"] = { { ["skillLine"] = 202, ["level"] = 300 }, { ["skillLine"] = 186, ["level"] = 300 } },
			["equipped"] = { [18] = "item:18323:2523:0:0:0:0:0:0", [4] = "item:2575::::::" },
			["bags"] = { { ["item"] = "|cnIQ3:|Hitem:19107::::::::60:::::|h[Bloodseeker]|h|r", ["count"] = 1 } },
			["pet"] = { ["family"] = "Raptor" },
		},
	},
}
`

func TestReadExport(t *testing.T) {
	list, err := ParseExportFile([]byte(export), "ACCT")
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", err, list)
	}
	e := list[0]
	if e.SimClass() != proto.Class_ClassHunter || e.SimRace() != proto.Race_RaceOrc || e.PetFamily != "Raptor" {
		t.Fatalf("identity: %+v", e)
	}
	if got := e.GroupOrder(); len(got) != 2 || got[0] != 2 {
		t.Fatalf("groups %v", got)
	}
	ranks, _, err := e.TreeRanks(1)
	if err != nil {
		t.Fatal(err)
	}
	// 134476 is Marksmanship's third talent and 134461 Survival's first (the exporter's table).
	if s := TalentString(ranks); s != "-005-5" {
		t.Fatalf("talent string %q", s)
	}
	if main := MainTree(Points(ranks)); main != 1 {
		t.Fatalf("main tree %d", main)
	}
	if e.Bags[0].Item.ID != 19107 {
		t.Fatalf("bag link: %+v", e.Bags)
	}
	p1, p2 := e.SimProfessions()
	if p1 != proto.Profession_Engineering || p2 != proto.Profession_Mining {
		t.Fatalf("professions %v %v", p1, p2)
	}
	eq, _ := e.Equipment()
	if eq.Items[proto.ItemSlot_ItemSlotRanged].Id != 18323 {
		t.Fatalf("ranged %v", eq.Items[proto.ItemSlot_ItemSlotRanged])
	}
}

func TestSkyborneByFaction(t *testing.T) {
	if r := (&Export{Race: "Skyborne", Faction: "Alliance"}).SimRace(); r != proto.Race_RaceHighOrderSkyborne {
		t.Fatal(r)
	}
	if r := (&Export{Race: "Scourge"}).SimRace(); r != proto.Race_RaceUndead {
		t.Fatal(r)
	}
	if r := (&Export{Race: "NightElf"}).SimRace(); r != proto.Race_RaceNightElf {
		t.Fatal(r)
	}
}
