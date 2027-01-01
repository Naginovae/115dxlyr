package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"sort"
)

func DecodeAISelection567(b []byte) ([]int32, error) {
	if len(b) != 520 || binary.LittleEndian.Uint16(b[1:]) != 2 {
		return nil, fmt.Errorf("invalid C1719")
	}
	r := make([]int32, 4)
	for i := range r {
		r[i] = int32(binary.LittleEndian.Uint32(b[23+4*i:]))
		if r[i] < -1 {
			return nil, fmt.Errorf("invalid slot")
		}
	}
	return r, nil
}
func AISelection567(roles []characters.Role) []byte {
	b := make([]byte, 522)
	b[0] = 1
	b[2] = 2
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(b[24+4*i:], ^uint32(0))
	}
	for i, r := range roles {
		if i < 3 {
			binary.LittleEndian.PutUint32(b[28+4*i:], uint32(r.Slot))
		}
	}
	return b
}
func AITagRequest567(b []byte) bool {
	return len(b) == 8 && binary.LittleEndian.Uint32(b) == 2 && binary.LittleEndian.Uint32(b[4:]) == 0
}
func AIReply567() []byte   { return []byte{1, 0, 0, 0, 0, 0, 0, 0} }
func AITagDone567() []byte { b := make([]byte, 16); b[0] = 2; return b }

type AICompanionSnapshot567 struct {
	Role    characters.Role
	Stats   []byte
	Items   []characters.Item
	Worn    []SpaceRow
	Skills  []Skill
	Options characters.SkillOptions
	Page    byte
}

// Experimental old APC tag projection. Only actual source-compatible roles
// and current native compact equipment records may be encoded. No human party.
func AICompanionTag567(owner uint16, companions []AICompanionSnapshot567) ([]byte, error) {
	if owner == 0 || owner == 65535 || len(companions) > 3 {
		return nil, fmt.Errorf("invalid tag owner/count")
	}
	b := []byte{1}
	b = binary.LittleEndian.AppendUint16(b, owner)
	b = append(b, byte(len(companions)))
	seen := map[int64]bool{int64(owner): true}
	for i, c := range companions {
		r := c.Role
		if r.ID <= 0 || r.ID >= 65535 || seen[r.ID] || r.Level == 0 || len(c.Stats) > 91 || len(c.Stats) == 0 || len(c.Skills) > 255 || c.Page > 1 || len(c.Options.Enhancement) != 21 || len(c.Options.Evolution) != 40 {
			return nil, fmt.Errorf("invalid companion snapshot")
		}
		seen[r.ID] = true
		name, e := characters.EncodeName(r.Name)
		if e != nil || len(name) == 0 || len(name) >= 31 {
			return nil, fmt.Errorf("invalid name")
		}
		b = append(b, byte(i+1))
		b = binary.LittleEndian.AppendUint32(b, uint32(len(name)))
		b = append(b, name...)
		b = binary.LittleEndian.AppendUint16(b, uint16(r.ID))
		b = append(b, r.Level, r.Profession, r.PackedGrowth())
		b = append(b, make([]byte, 7)...)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(c.Stats)))
		b = append(b, c.Stats...)
		b = append(b, make([]byte, 11)...)
		// Native mode0 appearance row shape matches old tag avatar 35B.
		base, e := UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, c.Items)
		if e != nil {
			return nil, e
		}
		at := 195 + len(name)
		count := int(base[at])
		if at+1+35*count > len(base) {
			return nil, fmt.Errorf("appearance boundary")
		}
		b = append(b, byte(count))
		b = append(b, base[at+1:at+1+35*count]...)
		b = append(b, make([]byte, 9)...)
		rows := append([]SpaceRow(nil), c.Worn...)
		sort.Slice(rows, func(i, j int) bool {
			return binary.LittleEndian.Uint16(rows[i].Record[:2]) < binary.LittleEndian.Uint16(rows[j].Record[:2])
		})
		for j := range rows {
			if binary.LittleEndian.Uint16(rows[j].Record[:2]) == 9 {
				rows[j].AvatarLookTemplate = 0
			}
		}
		section, e := EquipmentDetailSection(rows)
		if e != nil {
			return nil, e
		}
		b = append(b, section[:len(section)-1]...)
		var odds []characters.Item
		for _, o := range c.Items {
			if o.Space == 47 && o.Slot >= 200 {
				if o.Slot > 208 || o.Template == 0 || o.Template == ^uint32(0) || len(o.State) != 212 || o.Quantity != 0 {
					return nil, fmt.Errorf("invalid odd")
				}
				odds = append(odds, o)
			}
		}
		sort.Slice(odds, func(i, j int) bool { return odds[i].Slot < odds[j].Slot })
		b = append(b, byte(len(odds)))
		for j, o := range odds {
			if j > 0 && odds[j-1].Slot == o.Slot {
				return nil, fmt.Errorf("duplicate odd")
			}
			b = append(b, byte(o.Slot))
			b = binary.LittleEndian.AppendUint32(b, o.Template)
			b = append(b, o.State[128:144]...)
		}
		b = append(b, 0, 0, byte(len(c.Skills)), c.Page)
		for _, s := range c.Skills {
			if s.Slot > 255 || s.ID == 0 || s.Level == 0 {
				return nil, fmt.Errorf("invalid skill")
			}
			b = append(b, byte(s.Slot))
			b = binary.LittleEndian.AppendUint16(b, s.ID)
			b = append(b, s.Level)
		}
		for j := 0; j < 21; j += 7 {
			b = append(b, c.Options.Enhancement[j:j+6]...)
		}
		for j := 0; j < 40; j += 8 {
			b = append(b, c.Options.Evolution[j:j+7]...)
		}
		b = append(b, make([]byte, 4+4+20)...)
		var nt [8]byte
		for _, it := range c.Items {
			if it.Space == 3 && it.Slot == 30 {
				if binary.LittleEndian.Uint32(nt[:]) != 0 {
					return nil, fmt.Errorf("duplicate name tag")
				}
				binary.LittleEndian.PutUint32(nt[:], it.Template)
				raw := StoredItemRecord(it)
				copy(nt[4:], raw[56:60])
			}
		}
		b = append(b, nt[:]...)
		b = append(b, make([]byte, 8+1+16)...)
	}
	return b, nil
}
