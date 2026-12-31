package gamewire

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
)

// 56.7.15 N2047 reads an entire 0x116-byte account profile. The client
// subtracts allocated costs from Total itself. The three equipped effects
// and the 24 collected inventory items use different ID spaces.
func Destiny3Growth(p characters.Destiny3Profile) []byte {
	b := make([]byte, 278)
	put := binary.LittleEndian.PutUint32
	put(b[1:], p.Total)
	for i, rank := range p.Bless {
		put(b[17+8*i:], uint32(i+1))
		put(b[21+8*i:], rank)
	}
	for i, effect := range p.Equipped {
		put(b[142+i*4:], effect)
	}
	put(b[170:], p.BestFloor)
	for i, item := range p.Owned {
		put(b[174+i*4:], item)
	}
	put(b[270:], p.Weekly)
	return b
}

func IsDestiny3Change(op uint16, b []byte) bool {
	u32 := binary.LittleEndian.Uint32
	return op == 1896 || op == 2504 || op == 681 && len(b) >= 8 && u32(b) == DestinyEvent && u32(b[4:]) == 3
}

func DecodeDestiny3Change(op uint16, b []byte) (characters.Destiny3Change, error) {
	u32 := binary.LittleEndian.Uint32
	var change characters.Destiny3Change
	switch {
	case op == 2504 && len(b) == 64:
		// C2504 replaces all ranks together, including unchanged rows.
		var ranks [8]uint32
		var seen [8]bool
		for i := range ranks {
			id := u32(b[8*i:])
			if id < 1 || id > 8 || seen[id-1] {
				return change, fmt.Errorf("invalid destiny III blessing key %d", id)
			}
			seen[id-1] = true
			ranks[id-1] = u32(b[8*i+4:])
		}
		change.Ranks = &ranks
	case (len(b) == 8 || len(b) == 16 && binary.LittleEndian.Uint64(b[8:]) == 0) && IsDestiny3Change(op, b):
		switch op {
		case 1896:
			change.Effect, change.Slot = u32(b), u32(b[4:])
		case 681:
			change.Ranks = &[8]uint32{}
		default:
			return change, fmt.Errorf("truncated destiny III change")
		}
	default:
		return change, fmt.Errorf("invalid destiny III change %d (%d bytes)", op, len(b))
	}
	return change, nil
}

func Destiny3ChangeReply(op uint16, request []byte, success bool) []byte {
	if op == 681 {
		return DestinyReply(request, success)
	}
	if !success {
		return characters.Refusal()
	}
	if op == 2504 {
		return []byte{1, 0, 0, 0, 0}
	}
	return []byte{1}
}
