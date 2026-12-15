// Package character reads the WoWSims Link export (docs/CONTRACTS.md §1) and turns a character into the sim's
// player settings.
package character

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/wowsims/forever-desktop/internal/luasv"
)

// One character's export entry.
type Export struct {
	Key          string // realm/name
	Account      string
	Name         string
	Realm        string
	Region       string // EU, NA, KR, TW or CN.
	RealmID      int32
	Class        string // HUNTER...
	Race         string // The game's race file token: Orc, Scourge, NightElf...
	Faction      string
	Level        int32
	Guild        string
	Updated      int64
	ActiveGroup  int32
	Groups       map[int32]map[int32]int32 // spec group -> TraitDefinitionID -> rank
	Professions  []Profession
	Equipped     map[int32]ItemString // inventory slot 1..19
	Bags         []BagEntry
	Bank         []BagEntry
	BankUpdated  int64
	PetFamily    string
	InboxApplied string
}

type Profession struct {
	SkillLine int32
	Level     int32
}

type BagEntry struct {
	Item  ItemString
	Count int32
}

// The fields of an item string the sim needs.
type ItemString struct {
	ID      int32
	Enchant int32
	Suffix  int32
}

// Reads item:id:enchant:gem1:gem2:gem3:gem4:suffix:..., or a full link holding one.
func ParseItemString(s string) (ItemString, bool) {
	i := strings.Index(s, "item:")
	if i < 0 {
		return ItemString{}, false
	}
	rest := s[i+len("item:"):]
	if end := strings.IndexFunc(rest, func(r rune) bool { return r != ':' && r != '-' && (r < '0' || r > '9') }); end >= 0 {
		rest = rest[:end]
	}
	f := strings.Split(rest, ":")
	num := func(k int) int32 {
		if k >= len(f) || f[k] == "" {
			return 0
		}
		n, _ := strconv.Atoi(f[k])
		return int32(n)
	}
	it := ItemString{ID: num(0), Enchant: num(1), Suffix: num(6)}
	return it, it.ID > 0
}

// Reads the export file of one account.
func ParseExportFile(src []byte, account string) ([]*Export, error) {
	vars, err := luasv.Parse(src)
	if err != nil {
		return nil, err
	}
	db, _ := vars["WoWSimsLinkDB"].(luasv.Table)
	if db == nil {
		return nil, nil
	}
	if f := db.Int("format"); f > 1 {
		return nil, fmt.Errorf("the export is format %d; update the app", f)
	}
	var out []*Export
	for k, v := range db.Table("characters") {
		key, _ := k.(string)
		t, _ := v.(luasv.Table)
		if key == "" || t == nil || t.String("name") == "" {
			continue
		}
		out = append(out, readEntry(key, account, t))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func readEntry(key, account string, t luasv.Table) *Export {
	e := &Export{
		Key: key, Account: account,
		Name: t.String("name"), Realm: t.String("realm"), Region: RegionName(t.String("region")), RealmID: t.Int("realmID"),
		Class: strings.ToUpper(t.String("class")),
		Race:  t.String("race"), Faction: t.String("faction"), Level: t.Int("level"), Guild: t.String("guild"),
		Updated: int64(t.Number("updated")), ActiveGroup: t.Int("activeGroup"),
		Groups: map[int32]map[int32]int32{}, Equipped: map[int32]ItemString{},
		BankUpdated: int64(t.Number("bankUpdated")), InboxApplied: t.String("inboxApplied"),
	}
	if e.ActiveGroup == 0 {
		e.ActiveGroup = 1
	}
	for gk, gv := range t.Table("groups") {
		g, _ := gk.(float64)
		gt, _ := gv.(luasv.Table)
		if g < 1 || gt == nil {
			continue
		}
		ranks := map[int32]int32{}
		for dk, dv := range gt.Table("talents") {
			def, _ := dk.(float64)
			rank, _ := dv.(float64)
			if def > 0 && rank > 0 {
				ranks[int32(def)] = int32(rank)
			}
		}
		e.Groups[int32(g)] = ranks
	}
	for _, p := range t.Table("professions").List() {
		if pt, ok := p.(luasv.Table); ok {
			e.Professions = append(e.Professions, Profession{SkillLine: pt.Int("skillLine"), Level: pt.Int("level")})
		}
	}
	for sk, sv := range t.Table("equipped") {
		slot, _ := sk.(float64)
		s, _ := sv.(string)
		if it, ok := ParseItemString(s); ok && slot >= 1 {
			e.Equipped[int32(slot)] = it
		}
	}
	e.Bags = readBag(t.Table("bags"))
	e.Bank = readBag(t.Table("bank"))
	if pet := t.Table("pet"); pet != nil {
		e.PetFamily = pet.String("family")
	}
	return e
}

func readBag(t luasv.Table) []BagEntry {
	var out []BagEntry
	for _, v := range t.List() {
		bt, _ := v.(luasv.Table)
		if bt == nil {
			continue
		}
		if it, ok := ParseItemString(bt.String("item")); ok {
			out = append(out, BagEntry{Item: it, Count: max(1, bt.Int("count"))})
		}
	}
	return out
}

// The region as players write it: the game's US is NA.
func RegionName(code string) string {
	switch c := strings.ToUpper(strings.TrimSpace(code)); c {
	case "US":
		return "NA"
	default:
		return c
	}
}
