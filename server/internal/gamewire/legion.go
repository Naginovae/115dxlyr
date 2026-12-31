package gamewire

import (
	"encoding/binary"
	"fmt"
	"time"
)

// One registration links the party menu, dungeon commands and state view.
// In particular, Forest normal and hard share a route and selection opcode.
type legionRegistration struct {
	mode, route                      byte
	content, selection, notification uint16
	length, stages, offers           int
}

var legionRegistrations = [...]legionRegistration{
	{11, 23, 101, 2047, 2255, 79, 4, 3},
	{13, 28, 102, 2080, 2314, 107, 5, 4},
	{16, 36, 103, 2143, 2467, 133, 3, 4},
	{24, 39, 104, 2227, 2563, 125, 3, 3},
	{25, 39, 105, 2227, 2565, 54, 3, 0},
	{34, 48, 106, 2291, 2655, 86, 4, 0},
	{38, 91, 107, 2355, 2864, 206, 6, 0},
}

func legionByContent(content uint16) legionRegistration {
	for _, r := range legionRegistrations {
		if r.content == content {
			return r
		}
	}
	return legionRegistration{}
}

func LegionSelectionOpcode(content uint16) uint16 {
	return legionByContent(content).selection
}

type LegionParty struct {
	Mode, Route    byte
	Content        uint16
	Title          []byte
	Selection      uint32
	Variant        byte
	ExtraHPPercent uint16
}

// C12's optional fields use different units. Only party mode 38 uses
// the extra-HP option here. Venus supplies a total factor in C2291.
func apocalypseExtraHP(f []byte) uint16 {
	if len(f) < 34 || f[9] != 38 {
		return 0
	}
	percentage := func(v uint32) bool { return v >= 100 && v <= 900 && v%100 == 0 }
	if tail := binary.LittleEndian.Uint32(f[30:]); percentage(tail) {
		return uint16(tail)
	}
	if f[29] >= 1 && f[29] <= 9 {
		return uint16(f[29]) * 100
	}
	v := binary.LittleEndian.Uint32(f[20:])
	if percentage(v) {
		return uint16(v)
	}
	if v >= 1 && v <= 9 {
		return uint16(v) * 100
	}
	return 0
}

func DecodeLegionParty(p []byte) (LegionParty, error) {
	if err := ValidateMichaelaPartyCreate(p); err != nil {
		return LegionParty{}, err
	}
	n := binary.LittleEndian.Uint32(p[2:])
	f := p[6+n:]
	for _, r := range legionRegistrations {
		if r.mode != f[9] {
			continue
		}
		if n >= 64 || f[0] < 1 || f[0] > 8 {
			return LegionParty{}, fmt.Errorf("invalid legion party title or capacity")
		}
		return LegionParty{
			Mode: r.mode, Route: r.route, Content: r.content,
			Title:     append([]byte(nil), p[6:6+n]...),
			Selection: binary.LittleEndian.Uint32(f[24:]), Variant: f[28],
			ExtraHPPercent: apocalypseExtraHP(f),
		}, nil
	}
	return LegionParty{}, fmt.Errorf("unknown legion party mode %d", f[9])
}

func LegionPartyPackets(key uint32, actor uint16, p []byte) ([]RaidPacket, error) {
	req, err := DecodeLegionParty(p)
	if err != nil {
		return nil, err
	}
	// legionsystem.cos [weekly enter count] for a fresh character.
	limit := uint16(3)
	if req.Content == 105 {
		limit = 10
	}
	return req.partyPackets(key, actor, p, 0, limit)
}

func LegionPartyPacketsWithCounters(key uint32, actor uint16, p []byte, used, limit uint16) ([]RaidPacket, error) {
	req, err := DecodeLegionParty(p)
	if err != nil {
		return nil, err
	}
	return req.partyPackets(key, actor, p, used, limit)
}

func (req LegionParty) partyPackets(key uint32, actor uint16, p []byte, used, limit uint16) ([]RaidPacket, error) {
	if uint16(key) == 0 || uint16(key) == 65535 || actor == 0 || actor == 65535 || used > limit {
		return nil, fmt.Errorf("invalid legion party identity or counters")
	}
	n := len(req.Title)
	f := p[6+n:]
	put16, put32 := binary.LittleEndian.PutUint16, binary.LittleEndian.PutUint32
	b := make([]byte, 131+n+13)
	put16(b, 1)
	put16(b[2:], 9999)
	put16(b[4:], uint16(key))
	b[6], b[7] = byte(key>>24), byte(key>>16)
	put32(b[14:], uint32(n))
	copy(b[18:], req.Title)
	info := b[18+n:]
	copy(info[1:13], f[:12])
	copy(info[27:35], f[12:20])
	copy(info[43:48], f[24:29])
	info[56] = 1
	put16(info[58:], actor)
	info[98], info[112] = req.Mode, req.Route
	// N9 extension: one member, no per-stage counters, weekly usage.
	counters := info[113:]
	put32(counters, 1)
	put16(counters[5:], used)
	put16(counters[7:], limit)
	return []RaidPacket{{0, 9, b}, {1, 12, []byte{1}}}, nil
}

func LegionLeavePackets(key uint32, content uint16) []RaidPacket {
	if legionByContent(content).content == 0 || uint16(key) == 0 {
		return nil
	}
	return []RaidPacket{{1, 13, []byte{1, 0, 0, 0, 0, 0, 0, 0}}, {0, 9, RaidDisband(key)}}
}

type LegionCommand struct {
	Prefix        byte
	First, Second int32
	Flag          byte
	Content       uint32
}

// Each command uses its own padded extent. For C2047/2080/2143/2227
// Second is a signed operation ID, while Venus and Apocalypse use one byte.
func DecodeLegionCommand(id uint16, p []byte) (LegionCommand, error) {
	var size int
	switch id {
	case 2043, 2059, 2080, 2143, 2227, 2292:
		size = 8
	case 2044, 2045, 2046, 2047, 2291, 2355, 2356:
		size = 16
	case 2062:
		size = 48
	case 2294:
		size = 0
	default:
		return LegionCommand{}, fmt.Errorf("unsupported legion C%d", id)
	}
	if len(p) != size {
		return LegionCommand{}, fmt.Errorf("invalid legion C%d extent %d", id, len(p))
	}
	if size == 0 {
		return LegionCommand{}, nil
	}
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	req := LegionCommand{Prefix: p[0], First: int32(u32(p[1:]))}
	switch id {
	case 2045, 2046:
		req.Second = int32(u32(p[5:]))
		if id == 2046 {
			req.Flag = p[9]
		}
	case 2047, 2080, 2143, 2227:
		req.Second = int32(int16(u16(p[5:])))
	case 2059:
		req.First, req.Second = int32(u16(p[1:])), int32(u16(p[3:]))
	case 2062:
		req.Second, req.Flag = int32(u32(p[5:])), p[33]
	case 2291, 2355:
		req.Second = int32(p[5])
		if p[5] == 255 {
			req.Second = -1
		}
		if id == 2291 {
			req.Flag = p[6]
		} else {
			req.Content = u32(p[6:])
		}
	case 2292:
		req.Flag = p[5]
	case 2356:
		req.Content = u32(p[5:])
	}
	return req, nil
}

func LegionStartResponse(errorCode int32) RaidPacket {
	b := make([]byte, 5)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], uint32(errorCode))
	return RaidPacket{1, 2043, b}
}

func LegionAbandonResponse() RaidPacket {
	return RaidPacket{1, 2044, []byte{1, 0, 0, 0, 0, 255, 255, 255, 255}}
}

func LegionStageResponse(id uint16, errorCode, content, phase int32, flag byte) RaidPacket {
	b := make([]byte, 14)
	b[0], b[13] = 1, flag
	put := binary.LittleEndian.PutUint32
	put(b[1:], uint32(errorCode))
	put(b[5:], uint32(content))
	put(b[9:], uint32(phase))
	return RaidPacket{1, id, b}
}

func LegionSelectionResponse(id uint16, req LegionCommand, deadline int32) RaidPacket {
	var b []byte
	put16, put32 := binary.LittleEndian.PutUint16, binary.LittleEndian.PutUint32
	switch id {
	case 2291:
		b = make([]byte, 16)
		put32(b[1:], uint32(req.First))
		b[5], b[15] = byte(req.Second), req.Flag
		put32(b[7:], uint32(deadline))
	case 2355:
		b = make([]byte, 17)
		put16(b[1:], 107)
		put32(b[3:], uint32(req.First))
		b[7] = byte(req.Second)
		put32(b[9:], uint32(deadline))
	default:
		b = make([]byte, 20)
		put32(b[1:], uint32(req.First))
		put16(b[5:], uint16(req.Second))
		put32(b[12:], uint32(deadline))
	}
	b[0] = 1
	return RaidPacket{1, id, b}
}

func LegionRelicResponse(req LegionCommand) RaidPacket {
	b := make([]byte, 6)
	b[0], b[5] = 1, req.Flag
	binary.LittleEndian.PutUint32(b[1:], uint32(req.First))
	return RaidPacket{1, 2292, b}
}

func LegionRoleResponse() RaidPacket     { return RaidPacket{1, 2356, []byte{1}} }
func LegionVenusEndResponse() RaidPacket { return RaidPacket{1, 2294, []byte{1}} }
func LegionPhaseAccepted() RaidPacket    { return RaidPacket{1, 2059, []byte{1, 0, 0, 0, 0, 0, 0, 0}} }

func LegionTimer(seconds uint32, entered time.Time) RaidPacket {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, seconds)
	binary.LittleEndian.PutUint32(b[4:], uint32(entered.Unix()))
	return RaidPacket{0, 1474, b}
}

// LegionRewardPackets projects the solo character's basic reward. Inventory
// and eligibility must already be committed. Zero/zero marks an exhausted seat.
func LegionRewardPackets(item, quantity uint32, elapsed time.Duration, operationSucceeded bool) ([]RaidPacket, error) {
	if item == 0 && quantity == 0 {
		return LegionRewardRows(nil, elapsed, operationSucceeded)
	}
	return LegionRewardRows([]LegionReward{{item, quantity}}, elapsed, operationSucceeded)
}

type LegionReward struct{ Item, Quantity uint32 }

func LegionRewardRows(items []LegionReward, elapsed time.Duration, operationSucceeded bool) ([]RaidPacket, error) {
	const baseSlots, additionalSlots = 14, 35
	if len(items) > baseSlots+additionalSlots || elapsed < 0 {
		return nil, fmt.Errorf("invalid legion reward extent")
	}
	base, operation := make([]byte, 8412), make([]byte, 2405)
	// [basic] items normally use seat zero's additional rows. Apocalypse
	// master can draw 37 items. Use its base slots for overflow, without
	// spilling into another seat or failing after mail has been committed.
	for i, item := range items {
		if item.Item == 0 || item.Item == ^uint32(0) || item.Quantity == 0 {
			return nil, fmt.Errorf("invalid legion reward")
		}
		offset := 4*baseSlots*40 + 44*i
		if i >= additionalSlots {
			offset = 40 * (i - additionalSlots)
		}
		binary.LittleEndian.PutUint32(base[offset:], item.Item)
		binary.LittleEndian.PutUint32(base[offset+4:], item.Quantity)
	}
	if len(items) == 0 {
		base[8408], operation[2401] = 1, 1
	}
	binary.LittleEndian.PutUint64(base[8400:], uint64(elapsed.Milliseconds()))
	if operationSucceeded {
		operation[0] = 1
	}
	return []RaidPacket{{0, 2252, base}, {0, 2253, operation}}, nil
}
