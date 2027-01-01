package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Exact old native layout, not sent unless the current source-bound path is explicitly opted in.
func EmberState567(r characters.EmberRun567) []byte {
	b := make([]byte, 132)
	binary.LittleEndian.PutUint32(b, uint32(r.Phase))
	if r.Phase == characters.EmberSucceeded567 {
		binary.LittleEndian.PutUint32(b[4:], 1)
	} else if r.Phase == characters.EmberFailed567 {
		binary.LittleEndian.PutUint32(b[4:], 2)
	}
	for i, id := range r.Route.Dungeons {
		if i >= 6 {
			break
		}
		binary.LittleEndian.PutUint32(b[8+4*i:], id)
	}
	binary.LittleEndian.PutUint32(b[32:], r.Route.Bonus)
	binary.LittleEndian.PutUint32(b[36:], uint32(r.Stage))
	for seat := 0; seat < 4; seat++ {
		off := 40 + 16*seat
		binary.LittleEndian.PutUint32(b[off:], 0xffffffff)
		for i := 0; i < 6; i++ {
			card := int16(-1)
			if seat == 0 {
				card = r.Selected[i]
				if i == 4 && r.Route.Bonus == 0 {
					card = r.Selected[3]
				}
			}
			binary.LittleEndian.PutUint16(b[off+4+i*2:], uint16(card))
		}
		for i := 0; i < 3; i++ {
			card := uint16(0xffff)
			if seat == 0 && r.HasCards {
				card = uint16(r.Candidates[i])
			}
			binary.LittleEndian.PutUint16(b[104+seat*6+i*2:], card)
		}
	}
	binary.LittleEndian.PutUint32(b[128:], uint32(r.UI))
	return b
}
func EmberCardRequest567(b []byte) (action, slot byte, card uint32, err error) {
	if len(b) < 6 || len(b) > 32 {
		return 0, 0, 0, fmt.Errorf("ember card length")
	}
	action, slot = b[0], b[1]
	card = binary.LittleEndian.Uint32(b[2:])
	if action < 1 || action > 3 || action == 3 && card > 32767 {
		return 0, 0, 0, fmt.Errorf("ember card option")
	}
	for _, v := range b[6:] {
		if v != 0 {
			return 0, 0, 0, fmt.Errorf("ember card unsupported tail")
		}
	}
	return
}
func EmberMultiplier567(enabled byte, mult uint32) []byte {
	return binary.LittleEndian.AppendUint32([]byte{enabled}, mult)
}
