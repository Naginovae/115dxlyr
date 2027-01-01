package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func ParseMoodSelect567(b []byte) (uint16, error) {
	if len(b) != 16 || len(bytes.Trim(b[2:], "\x00")) != 0 {
		return 0, fmt.Errorf("invalid C254")
	}
	return binary.LittleEndian.Uint16(b), nil
}
func MoodSelectReply567(m uint16, code byte) []byte {
	if code != 0 {
		return []byte{0, code, 0}
	}
	return []byte{1, byte(m), byte(m >> 8)}
}
func MoodOwned567(ids []uint16) []byte {
	b := make([]byte, (5+8*len(ids)+5+7)&^7)
	b[0] = 5
	binary.LittleEndian.PutUint16(b[3:], uint16(len(ids)))
	for i, id := range ids {
		binary.LittleEndian.PutUint32(b[5+8*i:], uint32(id))
	}
	return b
}
func ParseMoodUnlock567(b []byte) (uint16, error) {
	if len(b) != 80 {
		return 0, fmt.Errorf("invalid mood item request")
	}
	var expected [80]byte
	copy(expected[:2], b[:2])
	binary.LittleEndian.PutUint32(expected[7:], 262)
	expected[63] = 1
	if !bytes.Equal(b, expected[:]) {
		return 0, fmt.Errorf("invalid mood item fields")
	}
	return binary.LittleEndian.Uint16(b), nil
}
func MoodUnlockReply567(slot uint16, code uint16) []byte {
	b := make([]byte, 16)
	at := 1
	if code == 0 {
		b[0] = 1
	} else {
		binary.LittleEndian.PutUint16(b[at:], code)
		at += 2
	}
	binary.LittleEndian.PutUint16(b[at:], slot)
	at += 3
	binary.LittleEndian.PutUint32(b[at:], 262)
	if code == 0 {
		binary.LittleEndian.PutUint32(b[at+4:], 1)
	}
	return b
}

// Exact old CreatureWorld variable offset; current mode0 suffix has matching
// pet-name and guild-name prefixes. Only this two-byte projection is touched.
func WithMoodAppearance567(body []byte, actor, mood uint16) ([]byte, error) {
	if !IsEntry565ActorBasic(body) || len(body) < 195 || binary.LittleEndian.Uint16(body[183:185]) != actor {
		return nil, fmt.Errorf("invalid mood actor")
	}
	n := int(binary.LittleEndian.Uint32(body[185:]))
	countAt := 195 + n
	if countAt >= len(body) {
		return nil, fmt.Errorf("invalid name")
	}
	at := countAt + 1
	for i := 0; i < int(body[countAt]); i++ {
		if at+35 > len(body) || binary.LittleEndian.Uint32(body[at+5:]) != 0 {
			return nil, fmt.Errorf("unsupported variable appearance")
		}
		at += 35
	}
	tail := body[at:]
	if len(tail) < 105 || tail[8] != 0 {
		return nil, fmt.Errorf("missing mood tail")
	}
	pet := int(binary.LittleEndian.Uint32(tail[35:]))
	if pet < 0 || pet > 30 || 46+pet+4 > len(tail) {
		return nil, fmt.Errorf("invalid pet name extent")
	}
	guild := int(binary.LittleEndian.Uint32(tail[46+pet:]))
	pos := 103 + pet + guild
	if guild < 0 || guild > 255 || pos+2 > len(tail) {
		return nil, fmt.Errorf("invalid mood offset")
	}
	out := append([]byte(nil), body...)
	binary.LittleEndian.PutUint16(out[at+pos:], mood)
	return out, nil
}
