package gamewire

import (
	"encoding/binary"
	"fmt"
)

// DungeonVisibleAppearance565 projects ONLY the model list in canonical mode0.
// The native CN appearance list contains the visible slots, unlike the full
// equipment/state snapshot. Clone look links have already been validated
// against owned PVF part types by the caller. Mode1, space 1/3, links, and
// instance state are not changed. No look is invented for an empty clone.
func DungeonVisibleAppearance565(body []byte) ([]byte, error) {
	return actorVisibleAppearance565(body, true)
}

// TownVisibleAppearance565 matches C# Cn115Inventory.Appearance's visible
// slot predicate without flattening clone links. Equipment details and
// full worn inventory remain separate, authoritative packets.
func TownVisibleAppearance565(body []byte) ([]byte, error) {
	return actorVisibleAppearance565(body, false)
}

func actorVisibleAppearance565(body []byte, flattenClone bool) ([]byte, error) {
	if !IsEntry565ActorBasic(body) {
		return nil, fmt.Errorf("invalid dungeon actor profile")
	}
	n := int(binary.LittleEndian.Uint32(body[185:189]))
	at := 195 + n
	if n < 1 || n > 12 || at >= len(body) {
		return nil, fmt.Errorf("invalid dungeon avatar name")
	}
	job := body[189+n]
	count := int(body[at])
	end := at + 1 + count*actorBasic565EquipmentRowSize
	if count > actorBasic565MaxEquipmentRows || end > len(body) {
		return nil, fmt.Errorf("invalid dungeon avatar rows")
	}
	out := append([]byte(nil), body[:at+1]...)
	out[at] = 0
	seen := make(map[byte]bool)
	for off := at + 1; off < end; off += actorBasic565EquipmentRowSize {
		row := body[off : off+actorBasic565EquipmentRowSize]
		slot := row[0]
		if seen[slot] || binary.LittleEndian.Uint32(row[5:9]) != 0 {
			return nil, fmt.Errorf("invalid dungeon appearance slot %d", slot)
		}
		seen[slot] = true
		if slot > 13 && !(slot >= 27 && slot <= 31) && !(job == 12 && slot == 24) {
			continue
		}
		begin := len(out)
		out = append(out, row...)
		out[at]++
		if flattenClone && slot <= 8 {
			if look := binary.LittleEndian.Uint32(row[22:26]); look != 0 && look != ^uint32(0) {
				binary.LittleEndian.PutUint32(out[begin+1:begin+5], look)
				binary.LittleEndian.PutUint32(out[begin+22:begin+26], 0)
			}
		}
	}
	out = append(out, body[end:]...)
	if !IsEntry565ActorBasic(out) {
		return nil, fmt.Errorf("invalid rebuilt dungeon actor")
	}
	return out, nil
}
