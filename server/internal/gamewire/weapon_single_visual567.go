package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// ProjectWeaponSingleVisual567 produces a single visible weapon model. Mode0
// is only appearance; the authoritative mode1/N13/N14 remain real unchanged.
// Stage29 showed two conflicting models after C1565 followed by a mode0 with
// an additional slot10. Roster (proven in-game) uses the same single model.
// The old C# Appearance method writes reinforcement <<1 to tail[0] (row[9]).
// Forging remains in actual mode1 compact tail[0] and full 212-byte state;
// no independent mode0 forging byte has been established.
func ProjectWeaponSingleVisual567(body []byte, actor uint16, weapon characters.Item, skin uint32) ([]byte, error) {
	return ProjectWeaponSingleVisualNative567(body, actor, weapon, skin, false)
}

// ProjectWeaponSingleVisualNative567 keeps the equipped weapon template for
// a native skin selection that must retain the original imprint identity.
// Suppressing the competing slot10 still ensures a single visible model;
// N1546/S1565 selects the skin on that real weapon. The actor's imprint code
// and reinforcement flag come from the original equipped instance.
func ProjectWeaponSingleVisualNative567(body []byte, actor uint16, weapon characters.Item, skin uint32, preserveActual bool) ([]byte, error) {
	if weapon.Template == 0 {
		return body, nil
	}
	if weapon.Space != 3 || weapon.Slot != 12 || skin == ^uint32(0) || !IsEntry565ActorBasic(body) || len(body) < 195 || actor == 0 || actor == 0xffff || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid single weapon appearance")
	}
	nameLen := uint64(binary.LittleEndian.Uint32(body[185:189]))
	if 195+nameLen >= uint64(len(body)) {
		return nil, fmt.Errorf("invalid weapon appearance name")
	}
	countPos := 195 + int(nameLen)
	count := int(body[countPos])
	start := countPos + 1
	end := start + count*actorBasic565EquipmentRowSize
	if count > actorBasic565MaxEquipmentRows || end > len(body) {
		return nil, fmt.Errorf("invalid weapon appearance extent")
	}
	weaponPos := -1
	avatarPos := -1
	for off := start; off < end; off += actorBasic565EquipmentRowSize {
		row := body[off : off+actorBasic565EquipmentRowSize]
		if binary.LittleEndian.Uint32(row[5:9]) != 0 {
			return nil, fmt.Errorf("invalid weapon appearance extension")
		}
		switch row[0] {
		case 10:
			if avatarPos >= 0 {
				return nil, fmt.Errorf("duplicate weapon avatar")
			}
			avatarPos = off
		case 12:
			if weaponPos >= 0 {
				return nil, fmt.Errorf("duplicate weapon")
			}
			weaponPos = off
		}
	}
	if weaponPos < 0 {
		return body, nil
	}
	oldTemplate := binary.LittleEndian.Uint32(body[weaponPos+1 : weaponPos+5])
	if oldTemplate != weapon.Template && (skin == 0 || oldTemplate != skin) {
		return nil, fmt.Errorf("appearance weapon does not match equipped instance")
	}
	out := append([]byte(nil), body[:start]...)
	for off := start; off < end; off += actorBasic565EquipmentRowSize {
		if off == avatarPos && skin != 0 {
			out[countPos]--
			continue
		}
		at := len(out)
		out = append(out, body[off:off+actorBasic565EquipmentRowSize]...)
		if off != weaponPos {
			continue
		}
		if skin != 0 && !preserveActual {
			binary.LittleEndian.PutUint32(out[at+1:at+5], skin)
		} else if preserveActual {
			binary.LittleEndian.PutUint32(out[at+1:at+5], weapon.Template)
		}
		if len(weapon.State) == 212 && binary.LittleEndian.Uint32(weapon.State[2:6]) == weapon.Template {
			out[at+9] = (weapon.State[10] & 0x1f) << 1
		}
	}
	out = append(out, body[end:]...)
	return out, nil
}
