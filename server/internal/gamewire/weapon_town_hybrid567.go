package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// ProjectTownWeaponHybrid567 retains the actual equipped weapon and its
// reinforcement on native alias routes, while the validated avatar-resource
// alias renders the selected skin. It operates solely on mode0 appearance.
// Without an alias, the stage29/old C# hybrid fallback uses the skin in the
// existing avatar row; same-group engraved weapons retain their actual slot12.
func ProjectTownWeaponHybrid567(body []byte, actor uint16, weapon characters.Item, skin, nativeAlias uint32, sameGroupImprint bool) ([]byte, error) {
	base, e := ProjectWeaponSingleVisualNative567(body, actor, weapon, 0, false)
	if e != nil || weapon.Template == 0 || skin == 0 {
		return base, e
	}
	if nativeAlias == 0 {
		return ProjectTownWeaponSkin565(base, actor, skin, sameGroupImprint)
	}
	if nativeAlias < 690100000 || nativeAlias >= 690200000 || nativeAlias == skin {
		return nil, fmt.Errorf("invalid generated weapon avatar alias")
	}
	pos := 195 + int(binary.LittleEndian.Uint32(base[185:189]))
	count := int(base[pos])
	start := pos + 1
	end := start + count*actorBasic565EquipmentRowSize
	if end > len(base) || count > actorBasic565MaxEquipmentRows {
		return nil, fmt.Errorf("invalid weapon alias rows")
	}
	avatar, actual := -1, -1
	for off := start; off < end; off += actorBasic565EquipmentRowSize {
		row := base[off : off+actorBasic565EquipmentRowSize]
		if binary.LittleEndian.Uint32(row[5:9]) != 0 {
			return nil, fmt.Errorf("unsupported weapon alias extension")
		}
		switch row[0] {
		case 10:
			if avatar >= 0 {
				return nil, fmt.Errorf("duplicate avatar")
			}
			avatar = off
		case 12:
			if actual >= 0 {
				return nil, fmt.Errorf("duplicate weapon")
			}
			actual = off
		}
	}
	if actual < 0 {
		return body, nil
	}
	if avatar >= 0 {
		out := append([]byte(nil), base...)
		if binary.LittleEndian.Uint32(base[avatar+22:avatar+26]) != 0 {
			// Old C# clone projection preserves clone template and replaces its
			// visual link only. Storage/ownership remain the original items.
			binary.LittleEndian.PutUint32(out[avatar+22:avatar+26], nativeAlias)
		} else {
			binary.LittleEndian.PutUint32(out[avatar+1:avatar+5], nativeAlias)
		}
		return out, nil
	}
	if count >= actorBasic565MaxEquipmentRows {
		return nil, fmt.Errorf("no space for appearance-only alias row")
	}
	// Native alias created from a verified weapon script; a render-only row
	// is allowed even without a worn weapon avatar (same old C# behavior).
	at := actual
	for off := start; off < actual; off += actorBasic565EquipmentRowSize {
		if base[off] > 10 {
			at = off
			break
		}
	}
	row := make([]byte, actorBasic565EquipmentRowSize)
	row[0] = 10
	binary.LittleEndian.PutUint32(row[1:5], nativeAlias)
	out := append([]byte(nil), base[:at]...)
	out[pos]++
	out = append(out, row...)
	out = append(out, base[at:]...)
	return out, nil
}

// ProjectDungeonWeaponVisual567 uses only a verified native weapon-avatar
// alias to explicitly replace the client's cached avatar renderer on non-
// artifact outfits. Stage35 capture showed the single-model packet was correct
// but the stale avatar still rendered. Unlike a skin weapon in slot10, this
// alias is an actual weapon-avatar PVF resource. Keep the real weapon and
// its reinforcement/imprint; never change mode1 or inventory.
func ProjectDungeonWeaponVisual567(body []byte, actor uint16, weapon characters.Item, skin, nativeAlias uint32, artifactOutfit, wornAvatar bool) ([]byte, error) {
	if artifactOutfit || !wornAvatar || skin == 0 || nativeAlias == 0 {
		return ProjectWeaponSingleVisual567(body, actor, weapon, skin)
	}
	// Drop the old visual row, then add the direct native avatar alias, not a
	// clone link whose stale source may be chosen from the authoritative bag.
	base, err := ProjectWeaponSingleVisualNative567(body, actor, weapon, skin, true)
	if err != nil {
		return nil, err
	}
	return ProjectTownWeaponHybrid567(base, actor, weapon, skin, nativeAlias, true)
}
