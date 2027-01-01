package gamewire

import (
	"encoding/binary"
	"fmt"
)

// WeaponImprintTownCode567 is the original C# Cn110WeaponImprint.TownEffectCode
// mapping for native outlines. The 56.7.15 client reads a 182-byte block at
// 0x143cf1b2b -> 0x14f421e00, then reads State[132] at 0x143cf20c8 into
// actor+0x668. Adjacent fields 133/134 are the verified artifact-avatar pair.
// Asrahan has no source-proven dedicated town outline.
func WeaponImprintTownCode567(ticket uint32) byte {
	switch ticket {
	case 490028417:
		return 2
	case 490038614:
		return 5
	case 490040532:
		return 6
	case 490043407:
		return 7
	}
	return 0
}

// WithWeaponImprintTown567 sets only the mode-0 actor state byte from a
// previously validated real equipped weapon ticket. Call before ActorBasic567.
// Zero means clear the previously applied outline.
func WithWeaponImprintTown567(body []byte, actor uint16, code byte) ([]byte, error) {
	if !IsEntry565ActorBasic(body) || len(body) < 185 || actor == 0 || actor == 0xffff || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid weapon imprint actor header")
	}
	switch code {
	case 0, 2, 5, 6, 7:
	default:
		return nil, fmt.Errorf("invalid weapon imprint outline code %d", code)
	}
	out := append([]byte(nil), body...)
	out[5+132] = code
	return out, nil
}
