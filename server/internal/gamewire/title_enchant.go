package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"
)

// C272 supplies only two addresses. The inventory must resolve both item
// identities and distinguish an auto-enchant bead from an ordinary card.
type TitleEnchantRequest struct {
	SourceSpace byte
	SourceSlot  uint16
	TargetSpace byte
	TargetSlot  uint16
}

func DecodeTitleEnchant(p []byte) (TitleEnchantRequest, error) {
	if len(p) != 16 || [10]byte(p[6:]) != [10]byte{} {
		return TitleEnchantRequest{}, fmt.Errorf("invalid C272 enchant length or extension")
	}
	r := TitleEnchantRequest{
		SourceSpace: p[0], SourceSlot: binary.LittleEndian.Uint16(p[1:]),
		TargetSpace: p[3], TargetSlot: binary.LittleEndian.Uint16(p[4:]),
	}
	// Slots are signed 16-bit integers on the wire. The local inventory
	// uses unsigned addresses, so reject negative values before lookup.
	if r.SourceSpace != 0 || r.SourceSlot == 0 || r.SourceSlot > math.MaxInt16 {
		return TitleEnchantRequest{}, fmt.Errorf("invalid C272 source")
	}
	if (r.TargetSpace != 0 && r.TargetSpace != 3 && r.TargetSpace != 7) ||
		r.TargetSlot > math.MaxInt16 || (r.SourceSpace == r.TargetSpace && r.SourceSlot == r.TargetSlot) {
		return TitleEnchantRequest{}, fmt.Errorf("invalid C272 target")
	}
	return r, nil
}

// TitleEnchantSuccess echoes the target, five zero trailer bytes, then
// the same pool and one-based row stored in equipment state[97:100].
func TitleEnchantSuccess(r TitleEnchantRequest, pool uint16, index byte) []byte {
	b := OrdinaryEnchantSuccess(r)
	binary.LittleEndian.PutUint16(b[9:], pool)
	b[11] = index
	return b
}

// Ordinary card and tier are carried by the target's N14 state, never
// in the three random-title result bytes of S272.
func OrdinaryEnchantSuccess(r TitleEnchantRequest) []byte {
	b := make([]byte, 16)
	b[0], b[1] = 1, r.TargetSpace
	binary.LittleEndian.PutUint16(b[2:], r.TargetSlot)
	return b
}

func TitleEnchantFailure() []byte { return []byte{0, 7, 0, 0, 0, 0, 0, 0} }
