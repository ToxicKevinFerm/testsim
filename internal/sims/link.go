package sims

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"

	googleProto "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/wowsims/forever/sim/core"
	"github.com/wowsims/forever/sim/core/proto"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/gamedb"
	"github.com/wowsims/forever-desktop/internal/simdata"
)

// The sim's site; a spec's page is SiteBase + its folder, such as hunter/dps.
const SiteBase = "https://www.wowsims.com/forever/"

// The site's link to the settings: the spec's page with the settings in the hash as the site writes them
// (encodeLinkHash in ui/sim/state/sim_links.ts): IndividualSimSettings' binary form, zlib-wrapped deflate, standard
// base64. Every api_version field holds the sim's current proto version, as the site stamps them, so the site
// migrates nothing.
func Link(s *proto.IndividualSimSettings, spec proto.Spec) (string, error) {
	path := simdata.SitePath(spec)
	if path == "" {
		return "", fmt.Errorf("the site has no page the app knows for %s", spec)
	}
	s = googleProto.Clone(s).(*proto.IndividualSimSettings)
	stampVersion(s.ProtoReflect(), core.GetCurrentProtoVersion())
	raw, err := googleProto.Marshal(s)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&b, zlib.BestCompression)
	zw.Write(raw)
	if err := zw.Close(); err != nil {
		return "", err
	}
	return SiteBase + path + "/#" + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

// Sets every int32 field named api_version in m and the messages it holds.
func stampVersion(m protoreflect.Message, version int32) {
	fields := m.Descriptor().Fields()
	if f := fields.ByName("api_version"); f != nil && f.Kind() == protoreflect.Int32Kind && f.Cardinality() != protoreflect.Repeated {
		m.Set(f, protoreflect.ValueOfInt32(version))
	}
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case f.IsMap():
			if f.MapValue().Kind() == protoreflect.MessageKind {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					stampVersion(mv.Message(), version)
					return true
				})
			}
		case f.IsList():
			if f.Kind() == protoreflect.MessageKind {
				for i := 0; i < v.List().Len(); i++ {
					stampVersion(v.List().Get(i).Message(), version)
				}
			}
		case f.Kind() == protoreflect.MessageKind:
			stampVersion(v.Message(), version)
		}
		return true
	})
}

// The equipment with the swaps made: each item goes in its slot with the swap's enchant, else the enchant it carries
// in the bags or bank, else the one of the item it replaces when that still fits. A two-hander empties the off hand.
func ApplySwaps(e *character.Export, eq *proto.EquipmentSpec, swaps []api.Swap) (*proto.EquipmentSpec, error) {
	db := gamedb.Get()
	eq = googleProto.Clone(eq).(*proto.EquipmentSpec)
	carried := map[int32]character.ItemString{}
	for _, entries := range [][]character.BagEntry{e.Bags, e.Bank} {
		for _, b := range entries {
			if _, ok := carried[b.Item.ID]; !ok {
				carried[b.Item.ID] = b.Item
			}
		}
	}
	for _, sw := range swaps {
		slot := -1
		for i, n := range SlotNames {
			if n == sw.Slot {
				slot = i
			}
		}
		it := db.Items[sw.To.ID]
		if slot < 0 || it == nil {
			return nil, fmt.Errorf("cannot put %s in %s", sw.To.Name, sw.Slot)
		}
		spec := &proto.ItemSpec{Id: it.Id}
		if old := eq.Items[slot]; old.GetId() == it.Id {
			// The same item: it keeps its enchant and suffix unless the swap names others.
			spec = googleProto.Clone(old).(*proto.ItemSpec)
		} else if c, ok := carried[it.Id]; ok {
			if db.Enchants[c.Enchant] != nil {
				spec.Enchant = c.Enchant
			}
			if db.Suffixes[c.Suffix] != nil {
				spec.RandomSuffix = c.Suffix
			}
		} else if old := eq.Items[slot]; old.GetEnchant() != 0 && enchantStillFits(old.GetId(), it) {
			spec.Enchant = old.Enchant
		}
		if sw.Enchant != nil && db.Enchants[sw.Enchant.ID] != nil {
			spec.Enchant = sw.Enchant.ID
		}
		if spec.RandomSuffix == 0 && db.Suffixes[sw.SuffixID] != nil {
			spec.RandomSuffix = sw.SuffixID
		}
		if spec.RandomSuffix == 0 && len(it.RandomSuffixOptions) > 0 {
			spec.RandomSuffix = it.RandomSuffixOptions[0]
		}
		eq.Items[slot] = spec
		if proto.ItemSlot(slot) == proto.ItemSlot_ItemSlotMainHand && it.HandType == proto.HandType_HandTypeTwoHand {
			eq.Items[proto.ItemSlot_ItemSlotOffHand] = &proto.ItemSpec{}
		}
	}
	return eq, nil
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
