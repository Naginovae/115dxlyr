package catalog

import (
	"fmt"
	"strings"
)

// The native 56.7.15 condition quests have a different objective shape from
// count-based achievements. Bind only independently verified PVF scripts.
type TitleCondition567 struct {
	MinimumLevel, MaximumLevel uint32
	Equipment                  []TitleEquipmentCondition567
	Materials                  []TitleMaterialCondition567
	AvatarCount                uint32
	Awakening                  byte
}
type TitleEquipmentCondition567 struct {
	Slot          uint16
	Kind          string
	Rarity, Level int32
	Clone         bool
}
type TitleMaterialCondition567 struct{ Template, Quantity uint32 }

var titleConditionHashes567 = map[uint32]string{
	6565: "b5557e00e9827d78635278d7e34ca272b017096754e6f9425b8909e301b82d25",
	6566: "c6fb3cabf5e77772b6288ee0b57d7bb53f9c2426626f87414907374a2d48842d",
	6567: "067799a6c8141840bc1ce2a5fe924a0a5b5c2b09861d1138f66ea4f19cc1f22b",
	6568: "7b1ee8d374e47e331950c85b0d88a1a934dd0d06ddb37c09d181b704a32f7e08",
	6581: "a49ba76e95f575bfd53ce3bcf84b026d6423d88bcc384af866d8b6deb7377b88",
	6582: "932ac24b4e1edf9cf1e4cefaa5bd1e833cf7641e3116b6a2c4dcb5f5ff95d455",
	6585: "7564755e63c0aac24d4ded235f3f8e2818407f4251ad90c8b2fb1b98216df641",
	6588: "536b7c1d5f367e478a15bd84f829f9646fefa94837befa15e88e6fa0cb3b17ba",
	6761: "33e11943e5d497266d633cf14029f0bfac5957bf0580edd615509d2bcc5c2167",
	6762: "795165040dbe3ce6a74e2974f08c0b48aa4cba8dae85e4f9871bee29be128fd3",
}

// Native string-data names map to the real worn object slots, not the clone
// appearance source or bag indexes. The old quests predate the earring slot.
var titleConditionWornSlots567 = map[string]uint16{
	"hat avatar": 0, "hair avatar": 1, "face avatar": 2, "coat avatar": 3, "pants avatar": 4, "shoes avatar": 5, "breast avatar": 6, "waist avatar": 7,
	"weapon": 12, "coat": 14, "shoulder": 15, "pants": 16, "shoes": 17, "waist": 18, "amulet": 19, "wrist": 20, "ring": 21, "support": 22, "magic stone": 23,
}

func titleCondition567(id uint32, q QuestDefinition) (TitleCondition567, bool, error) {
	hash, known := titleConditionHashes567[id]
	if !known {
		return TitleCondition567{}, false, nil
	}
	if q.ID != id || q.Grade != "[title]" || !strings.HasPrefix(q.Script.Path, "n_quest/title/") || q.Script.SHA256 != hash {
		return TitleCondition567{}, false, fmt.Errorf("unverified conditional title %d", id)
	}
	c := TitleCondition567{MinimumLevel: q.MinimumLevel, MaximumLevel: q.MaximumLevel}
	bad := func() (TitleCondition567, bool, error) {
		return TitleCondition567{}, false, fmt.Errorf("invalid native conditional title %d", id)
	}
	v := q.ObjectiveCells
	for _, x := range v {
		if x.Type != 0 {
			return bad()
		}
	}
	switch q.Kind {
	case "[equipped item]":
		names := section(q.Script.Cells, "[string data]")
		if len(names) == 0 || len(v) != 2*len(names) {
			return bad()
		}
		wantCount := map[uint32]int{6565: 9, 6566: 11, 6567: 1, 6568: 3, 6582: 8}[id]
		if len(names) != wantCount {
			return bad()
		}
		seen := map[uint16]bool{}
		for i, n := range names {
			s, ok := titleConditionWornSlots567[n.Text]
			if n.Type != 6 || !ok || seen[s] || ((id == 6582) != (s < 8)) || v[2*i].Value < 2 || v[2*i].Value > 3 || v[2*i+1].Value < 1 {
				return bad()
			}
			seen[s] = true
			c.Equipment = append(c.Equipment, TitleEquipmentCondition567{Slot: s, Kind: "[" + n.Text + "]", Rarity: v[2*i].Value, Level: v[2*i+1].Value, Clone: id == 6582})
		}
	case "[seeking]":
		if id == 6581 {
			if len(v) != 2 || v[0].Value != -7 || v[1].Value != 30 {
				return bad()
			}
			c.AvatarCount = uint32(v[1].Value)
		} else {
			if (id == 6585 && len(v) != 10) || (id == 6588 && len(v) != 2) || (id != 6585 && id != 6588) {
				return bad()
			}
			seen := map[uint32]bool{}
			for i := 0; i < len(v); i += 2 {
				template, quantity := v[i].Value, v[i+1].Value
				if template <= 0 || quantity <= 0 || seen[uint32(template)] {
					return bad()
				}
				if _, ok := SharedMaterialSlot(uint32(template)); !ok {
					return bad()
				}
				seen[uint32(template)] = true
				c.Materials = append(c.Materials, TitleMaterialCondition567{uint32(template), uint32(quantity)})
			}
		}
	case "[awakening]":
		if len(v) != 1 || (id != 6761 && id != 6762) || v[0].Value != int32(id-6760) {
			return bad()
		}
		c.Awakening = byte(v[0].Value)
	default:
		return bad()
	}
	return c, true, nil
}
