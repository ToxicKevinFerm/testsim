package sims

import (
	"github.com/wowsims/forever/sim/core"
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
			bi := api.BagItem{Item: db.ItemRef(it.Id), Where: where, Slot: TypeSlotName(it.Type)}
			if b.Item.Enchant != 0 {
				bi.Enchant = enchantRef(db, b.Item.Enchant)
			}
			out = append(out, bi)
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
