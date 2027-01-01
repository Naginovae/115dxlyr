package gamewire

import (
	"encoding/binary"
	"fmt"
)

// WithActorBasicFame567 ports self-repair FameStateCn115.Entity. The
// 56.7.15 native common-state reader copies 182 bytes to 0x14F421E00;
// 0x143cf1b8a reads u32 [0x14F421E92] and writes actor+0x66c;
// 0x143cee615 / 0x143cf368c pass the same u32 to 0x1444a4d6f.
// Offset 146 is before the 4-byte expansion. Mode1 stores the same fame
// at its independent proven offset; never publish a zero placeholder in
// mode0 when the current authoritative equipment fame is available.
func WithActorBasicFame567(body []byte, actor uint16, fame uint32) ([]byte, error) {
	if !IsEntry565ActorBasic(body) || actor == 0 || actor == 0xffff || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid basic fame owner")
	}
	out := append([]byte(nil), body...)
	binary.LittleEndian.PutUint32(out[5+146:5+150], fame)
	return out, nil
}
