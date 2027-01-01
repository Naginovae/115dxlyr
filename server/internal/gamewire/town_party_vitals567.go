package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Native N11 reader 145523200 consumes count and 26-byte endpoint rows.
// Final row byte is a shared town HP/MP display percent, not combat stats:
// 1455232b0 -> UserInfo+0x54c at 145523334. The demonstrated local self-peer
// profile (old Diregie SoloPeer and current Go) uses loopback and port 21141.
// Send only on the local player's town party admission, never on combat ticks.
func TownPartySelfPeer567(actor uint16, percent byte) (RaidPacket, error) {
	if actor == 0 || actor == 65535 || percent > 100 {
		return RaidPacket{}, fmt.Errorf("invalid town party peer")
	}
	b := []byte{1, 0, 0, 127, 0, 0, 1, 127, 0, 0, 1, 0x52, 0x95, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0xc0, 5, 0, 0, 0, 0, 0, 0, 0, 0}
	binary.LittleEndian.PutUint16(b[1:], actor)
	b[26] = percent
	return RaidPacket{0, 11, b}, nil
}

// Current N2 mode0 143cf2bc7 reads the same shared town display percent
// after u8 disguise/u32 form, u32,u16,12-byte helper,u8,u32. This is tail
// byte96 (plus pet/guild variable text), confirmed by the original C#
// configured entity tail[96]=100 and server-number tail[99]. A subsequent
// actor profile otherwise resets the N11 display to zero. This is a pure
// town cosmetic projection: combat health, MP, and physical items untouched.
func WithTownPartyVitals567(b []byte, actor uint16, percent byte) ([]byte, error) {
	if !IsEntry565ActorBasic(b) || len(b) < 185 || binary.LittleEndian.Uint16(b[183:185]) != actor || actor == 0 || actor == 65535 || percent > 100 {
		return nil, fmt.Errorf("invalid town party actor/percent")
	}
	emblem, e := ActorEmblemOffset567(b)
	if e != nil {
		return nil, e
	}
	at := emblem - 41 // emblem begins at suffix137, HP/MP display at suffix96
	if at < 185 || at >= len(b) {
		return nil, fmt.Errorf("invalid town party percentage extent")
	}
	out := append([]byte(nil), b...)
	out[at] = percent
	return out, nil
}
