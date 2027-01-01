package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Legacy native C1905 five switch cells, each u16 skill/u8 boolean/u8
// reserved. Current build's wire is not captured; caller is opt-in only.
func DecodeSkillSwitchCN(body []byte) ([]byte, error) {
	if len(body) < 20 || len(body) > 35 || len(bytes.Trim(body[20:], "\x00")) != 0 {
		return nil, fmt.Errorf("invalid skill-switch extent")
	}
	out := make([]byte, 20)
	seen := map[uint16]bool{}
	n := 0
	for i := 0; i < 20; i += 4 {
		id := binary.LittleEndian.Uint16(body[i:])
		if id == 0 {
			continue
		}
		if seen[id] || body[i+2] > 1 {
			return nil, fmt.Errorf("invalid skill-switch cell")
		}
		seen[id] = true
		binary.LittleEndian.PutUint16(out[n:], id)
		out[n+2] = body[i+2]
		n += 4
	}
	return out, nil
}
