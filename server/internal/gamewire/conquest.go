package gamewire

import (
	"encoding/binary"
	"fmt"
)

// C12 identifies a party mode. C2285 instead uses a 64-bit content ID.
// Nightmare has two distinct registrations even though both use the same maps.
type conquestRegistration struct {
	content     uint16
	mode, route byte
	notice      uint16
	length      int
}

var conquestRegistrations = [...]conquestRegistration{
	{30, 32, 42, 2627, 21},  // source-bound Dream Tower
	{40, 47, 98, 2953, 132}, // source-bound Ember
	{24, 27, 45, 2622, 126}, // Moon Lake
	{25, 31, 41, 2621, 116}, // Azure Main
	{26, 30, 40, 2612, 60},  // Temple of Death
	{31, 35, 78, 2695, 32},  // Nightmare weekly
	{32, 36, 79, 2699, 44},
	{33, 39, 82, 2764, 20},  // World Boss (old native C12 mode=39, C2285 content=33)  // Nightmare challenge
	{35, 41, 87, 2837, 77},  // Zodiac Library
	{36, 42, 88, 2838, 195}, // Apostate Castle
	{37, 43, 92, 2867, 56},  // Final Trial
}

func conquestByContent(content uint64) (conquestRegistration, bool) {
	for _, reg := range conquestRegistrations {
		if uint64(reg.content) == content {
			return reg, true
		}
	}
	return conquestRegistration{}, false
}

type ConquestParty struct {
	Mode, Route byte
	Content     uint16
	Title       []byte
	Selection   uint32
	Variant     byte
	Matching    bool
}

func DecodeConquestParty(p []byte) (ConquestParty, error) {
	if err := ValidateMichaelaPartyCreate(p); err != nil {
		return ConquestParty{}, err
	}
	n := binary.LittleEndian.Uint32(p[2:])
	f := p[6+n:]
	for _, r := range conquestRegistrations {
		if r.mode != f[9] {
			continue
		}
		if n >= 64 || f[0] < 1 || f[0] > 8 {
			return ConquestParty{}, fmt.Errorf("invalid conquest party title or capacity")
		}
		return ConquestParty{
			Mode: r.mode, Route: r.route, Content: r.content,
			Title:     append([]byte(nil), p[6:6+n]...),
			Selection: binary.LittleEndian.Uint32(f[24:]), Variant: f[28],
			Matching: f[5] == 7 || binary.LittleEndian.Uint16(f[10:]) == 7,
		}, nil
	}
	return ConquestParty{}, fmt.Errorf("unknown conquest party mode %d", f[9])
}

func ConquestPartyPackets(key uint32, actor uint16, p []byte, entries, rewards byte) ([]RaidPacket, error) {
	req, err := DecodeConquestParty(p)
	if err != nil {
		return nil, err
	}
	// The N9 roster through the route and member count is shared with
	// legions. Each conquest member only has two remaining-count bytes.
	base := LegionParty{Mode: req.Mode, Route: req.Route, Title: req.Title}
	out, err := base.partyPackets(key, actor, p, 0, 0)
	if err != nil {
		return nil, err
	}
	if req.Content == 40 {
		b := out[0].Body[:131+len(req.Title)]
		b = binary.LittleEndian.AppendUint32(b, 1)
		b = append(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 1)
		out[0].Body = b
	} else {
		out[0].Body = append(out[0].Body[:131+len(req.Title)+4], entries, rewards)
	}
	return out, nil
}

func ConquestLeavePackets(key uint32) []RaidPacket {
	if uint16(key) == 0 || uint16(key) == 65535 {
		return nil
	}
	return []RaidPacket{{1, 13, []byte{1, 0, 0, 0, 0, 0, 0, 0}}, {0, 9, RaidDisband(key)}}
}

type ConquestCommand struct {
	Content      uint16
	Group, Index int32
	Mode         byte
	ID           uint32
	X, Y         int32
	Value        uint64 // signed damage (C2275), HP (C2278) or floor action (C2424)
	Map          uint32
	VoteKind     uint16
	vote         [57]byte
}

// DecodeConquestCommand reads the unframed body. Native structs with a
// reserved leading byte can contain arbitrary values there. Never infer
// an alternate layout based on that byte or shift an invalid field.
func DecodeConquestCommand(id uint16, p []byte) (ConquestCommand, error) {
	var c ConquestCommand
	u32 := binary.LittleEndian.Uint32
	i32 := func(offset int) int32 { return int32(u32(p[offset:])) }
	size := func(n, max int) bool {
		return len(p) == n || len(p) >= n && len(p) <= max && len(p)%8 == 0
	}
	switch id {
	case 2285:
		if !size(8, 16) {
			break
		}
		r, ok := conquestByContent(binary.LittleEndian.Uint64(p))
		if !ok {
			return c, fmt.Errorf("unsupported C2285 content %d", binary.LittleEndian.Uint64(p))
		}
		c.Content = r.content
		return c, nil
	case 1646, 1736, 2268, 2277, 2315, 2316, 2423:
		if !size(0, 16) {
			break
		}
		switch id {
		case 2268:
			c.Content = 26
		case 2277:
			c.Content = 24
		case 2315, 2316:
			c.Content = 32
		case 2423:
			c.Content = 37
		}
		return c, nil
	case 2269:
		if !size(17, 32) {
			break
		}
		c.Content, c.ID, c.Group, c.X, c.Y = 26, u32(p[1:]), i32(5), i32(9), i32(13)
		return c, nil
	case 2270:
		if !size(5, 32) {
			break
		}
		c.Content, c.Index = 26, i32(1)
		return c, nil
	case 2271:
		if !size(9, 32) {
			break
		}
		c.Content, c.ID = 26, u32(p[1:])
		c.X, c.Y = int32(int16(binary.LittleEndian.Uint16(p[5:]))), int32(int16(binary.LittleEndian.Uint16(p[7:])))
		return c, nil
	case 2272:
		if !size(57, 64) {
			break
		}
		c.Content, c.ID, c.X, c.Y, c.Map, c.Group = 26, u32(p[1:]), i32(9), i32(13), u32(p[17:]), i32(37)
		c.VoteKind = binary.LittleEndian.Uint16(p[5:])
		copy(c.vote[:], p)
		return c, nil
	case 2273:
		if !size(2, 8) || p[1] > 1 {
			break
		}
		c.Content, c.Mode = 26, p[1]
		return c, nil
	case 2275:
		if !size(20, 24) {
			break
		}
		c.Content, c.ID, c.Value, c.X, c.Y = 25, u32(p), binary.LittleEndian.Uint64(p[4:]), i32(12), i32(16)
		return c, nil
	case 2278:
		if !size(13, 32) {
			break
		}
		c.Content, c.Mode, c.Value, c.ID = 24, p[0], binary.LittleEndian.Uint64(p[1:]), u32(p[9:])
		return c, nil
	case 2372:
		if !size(14, 32) || p[1] > 1 || u32(p[2:]) == 0 {
			break
		}
		c.Content, c.Mode, c.ID, c.X, c.Y = 35, p[1], u32(p[2:]), i32(6), i32(10)
		return c, nil
	case 2392:
		if !size(5, 32) || u32(p[1:]) > 1 {
			break
		}
		c.Content, c.Index = 35, i32(1)
		return c, nil
	case 2422:
		if !size(9, 32) || u32(p[1:]) > 1 || i32(5) < 0 {
			break
		}
		c.Content, c.Group, c.Index = 37, i32(1), i32(5)
		return c, nil
	case 2424:
		if !size(5, 16) {
			break
		}
		c.Content, c.Value = 37, uint64(u32(p[1:]))
		return c, nil
	default:
		return c, fmt.Errorf("unknown conquest C%d", id)
	}
	return c, fmt.Errorf("invalid conquest C%d request (%d bytes)", id, len(p))
}

func ConquestStartResponse(code uint16) RaidPacket {
	if code == 0 {
		return RaidPacket{1, 2285, []byte{1}}
	}
	b := make([]byte, 19)
	binary.LittleEndian.PutUint16(b[1:], code)
	for i := 3; i < len(b); i++ {
		b[i] = 0xff
	}
	return RaidPacket{1, 2285, b}
}

// Commands that only trigger notifications have no direct ACK. In those
// cases return the zero packet so callers can skip it by checking ID.
func ConquestCommandResponse(id uint16, req ConquestCommand, code uint16) RaidPacket {
	put16, put32 := binary.LittleEndian.PutUint16, binary.LittleEndian.PutUint32
	b := []byte{0}
	if code == 0 {
		b[0] = 1
	}
	switch id {
	case 2285:
		return ConquestStartResponse(code)
	case 1736, 2268, 2270, 2272, 2273, 2275, 2316:
	case 2269:
		b = append(b, make([]byte, 20)...)
		put32(b[1:], uint32(code))
		put32(b[5:], req.ID)
		put32(b[9:], uint32(req.Group))
		put32(b[13:], uint32(req.X))
		put32(b[17:], uint32(req.Y))
	case 2271:
		b = append(b, make([]byte, 12)...)
		put32(b[1:], uint32(code))
		put32(b[5:], req.ID)
		put16(b[9:], uint16(req.X))
		put16(b[11:], uint16(req.Y))
	case 2277:
		if code == 0 {
			b = binary.LittleEndian.AppendUint32(b, uint32(req.Value))
		}
	case 2422, 2423, 2424:
		b = binary.LittleEndian.AppendUint16(b, code)
	default:
		return RaidPacket{}
	}
	return RaidPacket{1, id, b}
}

// A local one-seat vote resolves immediately. Do not copy client-supplied
// roster flags, ballot counts or seat numbers to the outgoing vote.
func ConquestTempleVotePackets(req ConquestCommand, moved bool) []RaidPacket {
	if req.Content != 26 {
		return nil
	}
	start := append([]byte(nil), req.vote[:]...)
	clear(start[7:9])
	clear(start[45:])
	start[45], start[53] = 1, 1
	state := make([]byte, 40)
	state[0], state[8] = 1, 1
	for i := 12; i < len(state); i++ {
		state[i] = 0xff
	}
	result := make([]byte, 7)
	if moved {
		result[0] = 1
	}
	copy(result[1:], start[1:7])
	return []RaidPacket{ConquestCommandResponse(2272, req, 0), {0, 2618, start}, {0, 2619, state}, {0, 2620, result}}
}
