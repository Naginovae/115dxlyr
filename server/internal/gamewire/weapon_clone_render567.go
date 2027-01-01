package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The actual 56.7.15 success/failure pair differs only in this source link.
// Clear only slot10's client-side rendering source, not the worn item,
// bag, skill, growth, engraving, or other appearance parts.
func ClearWeaponClonePosition567(body []byte) ([]byte, error) {
	if len(body) != 37 || body[0] != 12 {
		return nil, fmt.Errorf("invalid avatar source positions")
	}
	for i := 0; i < 12; i++ {
		if body[1+3*i] != byte(i) {
			return nil, fmt.Errorf("invalid avatar source position %d", i)
		}
	}
	out := append([]byte(nil), body...)
	binary.LittleEndian.PutUint16(out[32:34], 0xffff)
	return out, nil
}

// ProjectWeaponCloneDetail567 uses the exact original compact section
// and refuses any mismatch rather than guessing an offset or mutating
// the authoritative item. Preserve the odd-inventory count and tail.
func ProjectWeaponCloneDetail567(body []byte, rows []SpaceRow) ([]byte, error) {
	if !IsEntry565ActorDetail(body) {
		return nil, fmt.Errorf("not actor detail")
	}
	effective := append([]SpaceRow(nil), rows...)
	found := false
	for n := range effective {
		if binary.LittleEndian.Uint16(effective[n].Record[:2]) == 10 && effective[n].AvatarLookTemplate != 0 && effective[n].TableTypeAtMostEleven {
			effective[n].AvatarLookTemplate = 0
			found = true
		}
	}
	if !found {
		return body, nil
	}
	expected, e := EquipmentDetailSection(rows)
	if e != nil {
		return nil, e
	}
	projected, e := EquipmentDetailSection(effective)
	if e != nil {
		return nil, e
	}
	start := ActorDetail565EquipmentOffset
	end := start + len(expected) - 1
	if len(expected) != len(projected) || end >= len(body) || !bytes.Equal(body[start:end], expected[:len(expected)-1]) {
		return nil, fmt.Errorf("weapon clone compact section mismatch")
	}
	out := append([]byte(nil), body...)
	copy(out[start:end], projected[:len(projected)-1])
	return out, nil
}
