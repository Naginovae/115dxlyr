package gamewire

import (
	"encoding/binary"
	"fmt"
)

// WithNativeWeaponSkinAppearance567 is the native mode0 common state field
// consumed by the exact 56.7.15 reader 0x143cf1ac0. It copies 182 bytes from
// the state block to 0x14f421e00; 0x143cf2a0d reads u32 at +0x7a (122).
// At 0x143cf2b0e it compares the current native weapon-skin getter
// 0x145acd530 (actor+0x1834), and at 0x143cf2b2c calls the same setter
// 0x145ae2cc0 used by category4 S1565. All stage36–38 captures had zero.
// The caller validates real skill/ownership; never put an avatar alias here.
// This is a presentation field only, and does not alter clone/source/gear.
func WithNativeWeaponSkinAppearance567(body []byte, actor uint16, skin uint32) ([]byte, error) {
	if !IsEntry565ActorBasic(body) || len(body) < 185 || actor == 0 || actor == 0xffff || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid weapon skin actor header")
	}
	if skin == ^uint32(0) || skin >= 690100000 && skin < 690200000 {
		return nil, fmt.Errorf("invalid native weapon skin template")
	}
	out := append([]byte(nil), body...)
	binary.LittleEndian.PutUint32(out[5+122:5+126], skin)
	return out, nil
}
