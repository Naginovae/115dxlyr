package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type DisguiseRequest567 struct {
	Kind       byte
	Form, Item uint32
}

func ParseDisguiseRequest567(b []byte) (DisguiseRequest567, error) {
	var r DisguiseRequest567
	if len(b) != 16 || b[0] < 1 || b[0] > 3 || !bytes.Equal(b[9:], make([]byte, 7)) {
		return r, fmt.Errorf("invalid C211 disguise activation")
	}
	r = DisguiseRequest567{b[0], binary.LittleEndian.Uint32(b[1:]), binary.LittleEndian.Uint32(b[5:])}
	if r.Form == 0 || r.Form == ^uint32(0) || r.Item == 0 || r.Item == ^uint32(0) {
		return r, fmt.Errorf("invalid disguise identity")
	}
	return r, nil
}
func ParseDisguiseClear567(b []byte) bool {
	return len(b) == 0 || len(b) == 16 && bytes.Equal(b, make([]byte, 16))
}
func ParseDisguiseRegister567(b []byte) (uint16, error) {
	if len(b) != 80 {
		return 0, fmt.Errorf("invalid C507 disguise registration")
	}
	var want [80]byte
	copy(want[:2], b[:2])
	binary.LittleEndian.PutUint32(want[7:], 375)
	want[63] = 1
	slot := binary.LittleEndian.Uint16(b)
	if slot < 3 || !bytes.Equal(want[:], b) {
		return 0, fmt.Errorf("invalid disguise registration source")
	}
	return slot, nil
}
func DisguiseRegisterReply567(slot, code uint16) []byte {
	b := make([]byte, 16)
	at := 1
	if code == 0 {
		b[0] = 1
	} else {
		binary.LittleEndian.PutUint16(b[1:], code)
		at += 2
	}
	binary.LittleEndian.PutUint16(b[at:], slot)
	binary.LittleEndian.PutUint32(b[at+3:], 375)
	if code == 0 {
		binary.LittleEndian.PutUint32(b[at+7:], 1)
	}
	return b
}

// Current 56.7.15 reader 143cf2002 consumes the expert u8/u32 then
// 143cf201b/25 consumes disguise u8/u32 into actor +544/+548. Same as
// C# CreatureWorld variable tail +68. The native emblem offset is +137.
func WithDisguiseAppearance567(body []byte, actor uint16, kind byte, form uint32) ([]byte, error) {
	if kind > 3 || kind == 0 && form != 0 || kind != 0 && (form == 0 || form == ^uint32(0)) || len(body) < 185 || binary.LittleEndian.Uint16(body[183:]) != actor {
		return nil, fmt.Errorf("invalid disguise actor")
	}
	emblem, e := ActorEmblemOffset567(body)
	if e != nil {
		return nil, e
	}
	at := emblem - 69
	if at < 185 || at+5 > len(body) {
		return nil, fmt.Errorf("invalid disguise extent")
	}
	out := append([]byte(nil), body...)
	out[at] = kind
	binary.LittleEndian.PutUint32(out[at+1:], form)
	return out, nil
}
