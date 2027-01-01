package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// GuildIdentityCN is the old CN mode-0 world suffix representation. V7's
// existing creature field is also read from this suffix (+31 template,
// +35 byte length, +39 name). This codec is deliberately kept separate from
// packet dispatch until the 56.7.15 guild reader is independently verified.
type GuildIdentityCN struct {
	GuildID uint32
	Name    string
	Mark    uint32
	Rank    byte
	Emblem  uint16
}

func guildIdentityOffsets(tail []byte) (nameAt, oldLen int, err error) {
	if len(tail) < 62 || tail[8] != 0 {
		return 0, 0, fmt.Errorf("unsupported mode0 world suffix")
	}
	pet := uint64(binary.LittleEndian.Uint32(tail[35:39]))
	if pet > 29 || pet+62 > uint64(len(tail)) {
		return 0, 0, fmt.Errorf("invalid mode0 pet name length")
	}
	nameAt = 46 + int(pet)
	length := uint64(binary.LittleEndian.Uint32(tail[nameAt : nameAt+4]))
	if length > 63 || uint64(nameAt+16)+length > uint64(len(tail)) {
		return 0, 0, fmt.Errorf("invalid mode0 guild name length")
	}
	oldLen = int(length)
	return
}
func DecodeGuildIdentityCN(tail []byte) (GuildIdentityCN, error) {
	at, n, e := guildIdentityOffsets(tail)
	if e != nil {
		return GuildIdentityCN{}, e
	}
	raw := tail[at+4 : at+4+n]
	name, e := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
	if e != nil || bytes.IndexByte(raw, 0) >= 0 {
		return GuildIdentityCN{}, fmt.Errorf("invalid guild name encoding")
	}
	back, e := simplifiedchinese.GBK.NewEncoder().Bytes(name)
	if e != nil || !bytes.Equal(back, raw) {
		return GuildIdentityCN{}, fmt.Errorf("guild name encoding failed roundtrip")
	}
	id := GuildIdentityCN{GuildID: binary.LittleEndian.Uint32(tail[26:30]), Name: string(name), Mark: binary.LittleEndian.Uint32(tail[at+4+n:]), Emblem: binary.LittleEndian.Uint16(tail[at+8+n:]), Rank: tail[at+15+n]}
	if id.GuildID != 0 && (id.Rank < 1 || id.Rank > 5 || n == 0) {
		return GuildIdentityCN{}, fmt.Errorf("invalid guild identity")
	}
	return id, nil
}

// ApplyGuildIdentityCN returns a fresh world-suffix body, preserves the pet
// and all unrelated fields, and clears all identity fields when GuildID=0.
func ApplyGuildIdentityCN(tail []byte, id GuildIdentityCN) ([]byte, error) {
	at, oldLen, e := guildIdentityOffsets(tail)
	if e != nil {
		return nil, e
	}
	if _, e = DecodeGuildIdentityCN(tail); e != nil {
		return nil, e
	}
	if id.GuildID == 0 {
		id = GuildIdentityCN{}
	}
	name, e := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(id.Name))
	if e != nil || len(name) > 63 || bytes.IndexByte(name, 0) >= 0 || id.GuildID != 0 && (id.Rank < 1 || id.Rank > 5 || len(name) == 0) {
		return nil, fmt.Errorf("invalid guild identity fields")
	}
	out := make([]byte, len(tail)-oldLen+len(name))
	copy(out[:at], tail[:at])
	binary.LittleEndian.PutUint32(out[26:30], id.GuildID)
	binary.LittleEndian.PutUint32(out[at:at+4], uint32(len(name)))
	copy(out[at+4:], name)
	p := at + 4 + len(name)
	binary.LittleEndian.PutUint32(out[p:], id.Mark)
	binary.LittleEndian.PutUint16(out[p+4:], id.Emblem)
	copy(out[p+6:], tail[at+10+oldLen:])
	out[p+11] = id.Rank
	return out, nil
}

// GuildActorSuffix567 locates the world suffix of the final 56.7.15 mode0
// body. This is validated against real 567 outgoing N2 fixtures with variable
// equipment rows, not against the old C# actor prefix. Patch only AFTER the
// ordinary 567 actor projection (avatars, weapon, oath, emblems) is complete.
func GuildActorSuffix567(body []byte, actor uint16) (int, error) {
	if len(body) < 889 || body[0] != 0 || binary.LittleEndian.Uint16(body[1:3]) != 1 || binary.LittleEndian.Uint32(body[183:187]) != 0 || binary.LittleEndian.Uint16(body[187:189]) != actor {
		return 0, fmt.Errorf("invalid final 567 actor_basic identity")
	}
	n := uint64(binary.LittleEndian.Uint32(body[189:193]))
	if n == 0 || n > 31 || 199+n >= uint64(len(body)) {
		return 0, fmt.Errorf("invalid 567 actor name size")
	}
	countAt := 199 + int(n)
	rows := int(body[countAt])
	if rows > 64 {
		return 0, fmt.Errorf("invalid 567 equipment count")
	}
	at := countAt + 1
	for i := 0; i < rows; i++ {
		if len(body)-at < 35 {
			return 0, fmt.Errorf("short 567 equipment row")
		}
		ext := uint64(binary.LittleEndian.Uint32(body[at+5 : at+9]))
		if ext > uint64(len(body)-at-35) {
			return 0, fmt.Errorf("invalid 567 equipment extension")
		}
		at += 35 + int(ext)
	}
	if len(body)-at < 261 {
		return 0, fmt.Errorf("invalid 567 world suffix")
	}
	if _, e := DecodeGuildIdentityCN(body[at:]); e != nil {
		return 0, e
	}
	return at, nil
}
func ApplyGuildIdentityActor567(body []byte, actor uint16, id GuildIdentityCN) ([]byte, error) {
	at, e := GuildActorSuffix567(body, actor)
	if e != nil {
		return nil, e
	}
	tail, e := ApplyGuildIdentityCN(body[at:], id)
	if e != nil {
		return nil, e
	}
	return append(append([]byte(nil), body[:at]...), tail...), nil
}
