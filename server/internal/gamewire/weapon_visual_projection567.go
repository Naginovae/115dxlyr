package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// WeaponSkinRosterItems567 returns an appearance-only list. The real
// inventory, equipped instance, and its state are not modified. A selected
// skin takes precedence over the avatar slot; without a weapon it is inert.
func WeaponSkinRosterItems567(items []characters.Item, skin uint32) []characters.Item {
	if skin == 0 || skin == ^uint32(0) {
		return items
	}
	hasWeapon := false
	for _, item := range items {
		if item.Space == 3 && item.Slot == 12 {
			hasWeapon = true
			break
		}
	}
	if !hasWeapon {
		return items
	}
	out := make([]characters.Item, 0, len(items))
	for _, item := range items {
		if item.Space == 3 {
			if item.Slot == 10 {
				continue
			}
			if item.Slot == 12 {
				item.Template = skin
			}
		}
		out = append(out, item)
	}
	return out
}

// ProjectTownWeaponSkin565 operates only on canonical mode-0 actor_basic.
// preserveActual is appropriate when the actual weapon has an independently
// validated imprint and the skin has the same native weapon group.
func ProjectTownWeaponSkin565(body []byte, actor uint16, skin uint32, preserveActual bool) ([]byte, error) {
	if skin == 0 {
		return body, nil
	}
	if skin == ^uint32(0) || !IsEntry565ActorBasic(body) || len(body) < 195 || actor == 0 || actor == 0xffff || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid town weapon skin header")
	}
	nameLen := uint64(binary.LittleEndian.Uint32(body[185:189]))
	if 195+nameLen >= uint64(len(body)) {
		return nil, fmt.Errorf("invalid town weapon skin name length")
	}
	countPos := 195 + int(nameLen)
	count := int(body[countPos])
	pos := countPos + 1
	if count > actorBasic565MaxEquipmentRows {
		return nil, fmt.Errorf("too many town visual slots")
	}
	avatar, weapon := -1, -1
	for i := 0; i < count; i++ {
		if pos+actorBasic565EquipmentRowSize > len(body) {
			return nil, fmt.Errorf("truncated town visual slot")
		}
		if binary.LittleEndian.Uint32(body[pos+5:pos+9]) != 0 {
			return nil, fmt.Errorf("unsupported variable-length town visual slot")
		}
		switch body[pos] {
		case 10:
			if avatar >= 0 {
				return nil, fmt.Errorf("duplicate town avatar slot")
			}
			avatar = pos
		case 12:
			if weapon >= 0 {
				return nil, fmt.Errorf("duplicate town weapon slot")
			}
			weapon = pos
		}
		pos += actorBasic565EquipmentRowSize
	}
	if weapon < 0 {
		return body, nil
	}
	out := append([]byte(nil), body...)
	if avatar >= 0 {
		binary.LittleEndian.PutUint32(out[avatar+1:avatar+5], skin)
		// Native clone look is another competing visual. Only this outbound
		// appearance row is changed; clone ownership and slot state stay intact.
		binary.LittleEndian.PutUint32(out[avatar+22:avatar+26], 0)
	}
	if !preserveActual || avatar < 0 {
		binary.LittleEndian.PutUint32(out[weapon+1:weapon+5], skin)
	}
	return out, nil
}
