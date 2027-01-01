package gamewire

import (
	"encoding/binary"
	"fmt"
)

// WithWeaponSkinAppearance565 changes only the visual equipment rows in
// the common mode-0 envelope. The body/inventory (mode 1, NOTI13/14), original
// item instances and their 212-byte attributes are never passed to this edit.
// This projection is separate from the category-4 selection notification;
// its actual 56.7 client precedence and engraving rendering require replay.
func WithWeaponSkinAppearance565(body []byte, actor uint16, visual uint32) ([]byte, error) {
	if visual == 0 {
		return body, nil
	}
	if visual == ^uint32(0) || !IsEntry565ActorBasic(body) || len(body) < 195 || actor == 0 || actor == 0xffff || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid weapon skin appearance header")
	}
	nameLen := int(binary.LittleEndian.Uint32(body[185:189]))
	countPos := 195 + nameLen
	if countPos >= len(body) {
		return nil, fmt.Errorf("invalid weapon skin appearance name length")
	}
	count := int(body[countPos])
	pos := countPos + 1
	if count > actorBasic565MaxEquipmentRows {
		return nil, fmt.Errorf("too many visual slots")
	}
	// Match the old C# appearance projection for only the actual weapon and
	// weapon avatar visual slots. Leave all auxiliary bytes untouched.
	var offsets []int
	for i := 0; i < count; i++ {
		if pos+actorBasic565EquipmentRowSize > len(body) {
			return nil, fmt.Errorf("truncated visual slot")
		}
		if binary.LittleEndian.Uint32(body[pos+5:pos+9]) != 0 {
			return nil, fmt.Errorf("unsupported variable-length visual slot")
		}
		slot := body[pos]
		if slot == 12 || slot == 10 {
			offsets = append(offsets, pos+1)
		}
		pos += actorBasic565EquipmentRowSize
	}
	if len(offsets) == 0 {
		return body, nil
	}
	out := append([]byte(nil), body...)
	for _, at := range offsets {
		binary.LittleEndian.PutUint32(out[at:at+4], visual)
	}
	return out, nil
}
