package gamewire

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
)

// WithExpertJob567 projects the real saved type/XP into common mode0 before
// ActorBasic567 adds the four-byte 567 header extension. Exact 56.7.15
// 143cf2002 calls 143cecd90, reading u8/u32 into actor info+580/+584, and
// uses the same expert window 0x459 as N205. This is not the old 55 tail
// relative to packet length: variable pet/guild strings and padding matter.
func WithExpertJob567(body []byte, state catalog.ExpertInitial) ([]byte, error) {
	if state.Type > 4 || state.Type == 0 && state.Experience != 0 {
		return nil, fmt.Errorf("invalid saved expert profession")
	}
	emblem, e := ActorEmblemOffset567(body)
	if e != nil {
		return nil, e
	}
	n := int(binary.LittleEndian.Uint32(body[185:]))
	pos := 195 + n
	rows := int(body[pos])
	pos++
	for i := 0; i < rows; i++ {
		pos += actorBasic565EquipmentRowSize + int(binary.LittleEndian.Uint32(body[pos+5:]))
	}
	if body[pos+8] != 0 {
		return nil, fmt.Errorf("unsupported variable expert mode0 prefix")
	}
	at := emblem - 74
	if at < pos+63 || at+5 > len(body) {
		return nil, fmt.Errorf("invalid expert mode0 field")
	}
	out := append([]byte(nil), body...)
	out[at] = state.Type
	binary.LittleEndian.PutUint32(out[at+1:], state.Experience)
	return out, nil
}
