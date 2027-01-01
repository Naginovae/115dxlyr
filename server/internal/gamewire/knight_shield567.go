package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func DecodeKnightFavorites567(b []byte) (characters.KnightShieldState567, error) {
	var out characters.KnightShieldState567
	if len(b) != 20 && len(b) != 24 {
		return out, fmt.Errorf("expected five shields")
	}
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return out, nil
}
func KnightShieldBody567(ids characters.KnightShieldState567, ack bool) []byte {
	b := make([]byte, 24)
	start := 0
	if ack {
		start = 2
		b[0] = 1
	}
	for i, v := range ids {
		binary.LittleEndian.PutUint32(b[start+i*4:], v)
	}
	return b
}
func KnightShieldFailure567() []byte { return []byte{0, 5, 0, 0, 0, 0, 0, 0} }
func KnightShieldMoveAck567(m characters.BagMove) []byte {
	// Old CN115 native shield C19 success uses Count=0 and a 24-byte response.
	// The current generic item ack has a different shape and is not substituted.
	b := make([]byte, 24)
	b[0] = 1
	b[1] = m.FromSpace
	b[8] = m.ToSpace
	b[15] = m.AppearanceFlag
	binary.LittleEndian.PutUint16(b[2:], m.FromSlot)
	binary.LittleEndian.PutUint32(b[4:], m.Amount)
	binary.LittleEndian.PutUint16(b[9:], m.ToSlot)
	copy(b[16:], []byte{0x5a, 0xd4, 0x21, 0xe8, 0x38})
	return b
}
