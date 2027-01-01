package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

const BuffSwapEdit = 1421
const BuffSwapNotification = 1361

func BuffSwapResult(ok bool) []byte {
	out := make([]byte, 8)
	if ok {
		out[0] = 1
	} else {
		binary.LittleEndian.PutUint16(out[1:], 19)
	}
	return out
}
func BuffSwapSnapshot(s characters.BuffSwapState) ([]byte, error) {
	if len(s.Bindings) > 50 {
		return nil, fmt.Errorf("too many buff bindings")
	}
	out := make([]byte, (3+5*len(s.Bindings)+15)/16*16)
	binary.LittleEndian.PutUint16(out, s.Skill)
	out[2] = byte(len(s.Bindings))
	seen := map[byte]bool{}
	for k, r := range s.Bindings {
		if seen[r.Target] || r.Target >= 50 || r.Item.Space == 50 || r.Item.Slot == 65535 {
			return nil, fmt.Errorf("invalid buff binding")
		}
		seen[r.Target] = true
		n := 3 + k*5
		out[n], out[n+1], out[n+2] = 1, r.Target, r.Item.Space
		binary.LittleEndian.PutUint16(out[n+3:], r.Item.Slot)
	}
	return out, nil
}
