package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Legacy 56.0 implementation shape. 56.7.15 use is explicit opt-in only.
func DecodeSky567(cmd uint16, p []byte) (byte, uint32, error) {
	switch cmd {
	case 2425:
		if len(p) == 2 && p[1] < 3 {
			return p[1], 0, nil
		}
	case 2426:
		if len(p) == 5 {
			n := binary.LittleEndian.Uint32(p[1:])
			if n > 0 {
				return 255, n, nil
			}
		}
	case 2427:
		if len(p) == 0 || len(p) == 1 {
			return 255, 0, nil
		}
	}
	return 255, 0, fmt.Errorf("invalid legacy sky payload")
}
func SkyInfo567(s characters.SkyState567) []byte {
	b := make([]byte, 19)
	b[0] = s.State
	b[1] = s.Route
	binary.LittleEndian.PutUint32(b[2:], uint32(s.Start))
	binary.LittleEndian.PutUint32(b[6:], s.Accel)
	copy(b[14:], s.Weekly[:])
	return b
}
func SkySuccess567(cmd uint16, r characters.SkyResult567) []byte {
	switch cmd {
	case 2425:
		b := make([]byte, 13)
		b[0] = 1
		b[3] = r.State.Route
		binary.LittleEndian.PutUint32(b[4:], uint32(r.State.Start))
		return b
	case 2426:
		b := make([]byte, 15)
		b[0] = 1
		binary.LittleEndian.PutUint32(b[3:], r.Used)
		binary.LittleEndian.PutUint32(b[7:], r.Reduced)
		binary.LittleEndian.PutUint32(b[11:], r.State.Remaining)
		return b
	case 2427:
		b := make([]byte, 47)
		b[0] = 1
		n := min(5, len(r.Rewards))
		binary.LittleEndian.PutUint32(b[3:], uint32(n))
		for i := 0; i < n; i++ {
			binary.LittleEndian.PutUint32(b[7+4*i:], r.Rewards[i].Item)
			binary.LittleEndian.PutUint32(b[27+4*i:], r.Rewards[i].Count)
		}
		return b
	}
	return SkyFailure567(3)
}
func SkyFailure567(code uint16) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b[1:], code)
	return b
}
