// Package gamedb indexes the sim's item database (wowsims/forever assets/database) for lookups by id.
package gamedb

import (
	"sync"

	"github.com/wowsims/forever/assets/database"
	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
)

type DB struct {
	Items    map[int32]*proto.UIItem
	Enchants map[int32]*proto.UIEnchant // By effect id; the first of several that share it.
	// Every enchant row: one effect id can carry several, each with its own slot rules.
	EnchantRows []*proto.UIEnchant
	Suffixes    map[int32]*proto.ItemRandomSuffix
	Spells      map[int32]*proto.IconData
	ItemIcons   map[int32]*proto.IconData
	Zones       map[int32]*proto.UIZone
	NPCs        map[int32]*proto.UINPC
	Factions    map[int32]string
	DropsByNPC  map[int32][]*proto.UIItem // The items each NPC drops, in database order.
	// The items a zone drops from no NPC, by zone and the name the source gives, such as "16597/Council of Thorns" or
	// "16597/Trash".
	DropsByName map[string][]*proto.UIItem
}

var (
	once sync.Once
	db   *DB
)

// The database, read on first use.
func Get() *DB {
	once.Do(func() { db = build(database.Load()) })
	return db
}

func build(ui *proto.UIDatabase) *DB {
	d := &DB{
		Items:       make(map[int32]*proto.UIItem, len(ui.Items)),
		Enchants:    map[int32]*proto.UIEnchant{},
		Suffixes:    map[int32]*proto.ItemRandomSuffix{},
		Spells:      map[int32]*proto.IconData{},
		ItemIcons:   map[int32]*proto.IconData{},
		Zones:       map[int32]*proto.UIZone{},
		NPCs:        map[int32]*proto.UINPC{},
		Factions:    map[int32]string{},
		DropsByNPC:  map[int32][]*proto.UIItem{},
		DropsByName: map[string][]*proto.UIItem{},
	}
	for _, it := range ui.Items {
		d.Items[it.Id] = it
		for _, s := range it.Sources {
			if drop := s.GetDrop(); drop != nil && drop.NpcId != 0 {
				d.DropsByNPC[drop.NpcId] = append(d.DropsByNPC[drop.NpcId], it)
			} else if drop != nil && drop.OtherName != "" {
				key := itoa(drop.ZoneId) + "/" + drop.OtherName
				d.DropsByName[key] = append(d.DropsByName[key], it)
			}
		}
	}
	d.EnchantRows = ui.Enchants
	for _, e := range ui.Enchants {
		if _, ok := d.Enchants[e.EffectId]; !ok {
			d.Enchants[e.EffectId] = e
		}
	}
	for _, s := range ui.RandomSuffixes {
		d.Suffixes[s.Id] = s
	}
	for _, s := range ui.SpellIcons {
		if _, ok := d.Spells[s.Id]; !ok {
			d.Spells[s.Id] = s
		}
	}
	for _, s := range ui.ItemIcons {
		d.ItemIcons[s.Id] = s
	}
	for _, z := range ui.Zones {
		d.Zones[z.Id] = z
	}
	for _, f := range ui.Factions {
		d.Factions[f.Id] = f.Name
	}
	for _, n := range ui.Npcs {
		d.NPCs[n.Id] = n
	}
	return d
}

// The item as the UI shows it; a name of "Item <id>" when the database does not hold it.
func (d *DB) ItemRef(id int32) api.ItemRef {
	if it := d.Items[id]; it != nil {
		icon := it.Icon
		if icon == "" {
			if ic := d.ItemIcons[id]; ic != nil && ic.Icon != "" {
				icon = ic.Icon
			} else {
				icon = typeIcon(it)
			}
		}
		return api.ItemRef{ID: id, Name: it.Name, Icon: icon, Quality: int32(it.Quality)}
	}
	if ic := d.ItemIcons[id]; ic != nil {
		return api.ItemRef{ID: id, Name: ic.Name, Icon: ic.Icon, Quality: 1}
	}
	return api.ItemRef{ID: id, Name: "Item " + itoa(id), Quality: 1}
}

// The zone a drop source names: its own zone, else its NPC's.
func (d *DB) DropZone(drop *proto.DropSource) int32 {
	if drop.ZoneId != 0 {
		return drop.ZoneId
	}
	if n := d.NPCs[drop.NpcId]; n != nil {
		return n.ZoneId
	}
	return 0
}

func itoa(n int32) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// A stand-in icon for an item the database gives none: a common icon of its kind.
func typeIcon(it *proto.UIItem) string {
	switch it.Type {
	case proto.ItemType_ItemTypeHead:
		return "inv_helmet_01"
	case proto.ItemType_ItemTypeNeck:
		return "inv_jewelry_necklace_01"
	case proto.ItemType_ItemTypeShoulder:
		return "inv_shoulder_01"
	case proto.ItemType_ItemTypeBack:
		return "inv_misc_cape_01"
	case proto.ItemType_ItemTypeChest:
		return "inv_chest_chain"
	case proto.ItemType_ItemTypeWrist:
		return "inv_bracer_01"
	case proto.ItemType_ItemTypeHands:
		return "inv_gauntlets_01"
	case proto.ItemType_ItemTypeWaist:
		return "inv_belt_01"
	case proto.ItemType_ItemTypeLegs:
		return "inv_pants_01"
	case proto.ItemType_ItemTypeFeet:
		return "inv_boots_01"
	case proto.ItemType_ItemTypeFinger:
		return "inv_jewelry_ring_01"
	case proto.ItemType_ItemTypeTrinket:
		return "inv_misc_gem_01"
	case proto.ItemType_ItemTypeRanged:
		switch it.RangedWeaponType {
		case proto.RangedWeaponType_RangedWeaponTypeGun:
			return "inv_weapon_rifle_01"
		case proto.RangedWeaponType_RangedWeaponTypeCrossbow:
			return "inv_weapon_crossbow_01"
		case proto.RangedWeaponType_RangedWeaponTypeWand:
			return "inv_wand_01"
		}
		return "inv_weapon_bow_01"
	case proto.ItemType_ItemTypeWeapon:
		switch it.WeaponType {
		case proto.WeaponType_WeaponTypeAxe:
			return "inv_axe_01"
		case proto.WeaponType_WeaponTypeDagger:
			return "inv_weapon_shortblade_01"
		case proto.WeaponType_WeaponTypeMace:
			return "inv_mace_01"
		case proto.WeaponType_WeaponTypePolearm:
			return "inv_weapon_halberd_02"
		case proto.WeaponType_WeaponTypeStaff:
			return "inv_staff_01"
		case proto.WeaponType_WeaponTypeShield:
			return "inv_shield_01"
		case proto.WeaponType_WeaponTypeFist:
			return "inv_gauntlets_04"
		}
		return "inv_sword_01"
	}
	return "inv_misc_questionmark"
}
