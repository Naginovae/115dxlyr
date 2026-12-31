package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
)

// RaidPacket contains one unframed server notification (0) or command
// response (1). The order of roster changes and acknowledgments matters.
type RaidPacket struct {
	Kind byte
	ID   uint16
	Body []byte
}

// RaidCreateRequest keeps the title in the client's encoding. C656's six
// options are distinct from the filter and tail, even for one-member raids.
type RaidCreateRequest struct {
	Raid    byte
	Title   []byte
	Options [6]byte
	Filter  uint32
	Tail    byte
}

// HPScalePercent converts the C656 extra percentage once, when writing a
// board HP value. Keep the unmodified filter for lobby/roster round trips.
func (req RaidCreateRequest) HPScalePercent() uint32 {
	if req.Raid == 14 || req.Raid == 15 {
		return 100 + min(req.Filter, 500)
	}
	return 100
}

func (req RaidCreateRequest) boardMaxHP() uint32 {
	return 10000 * req.HPScalePercent() / 100
}

func validRaidTitle(title []byte) bool {
	return len(title) >= 1 && len(title) <= 255 && bytes.IndexByte(title, 0) < 0
}

func DecodeRaidCreate(p []byte) (RaidCreateRequest, error) {
	var req RaidCreateRequest
	if len(p) < 16 {
		return req, fmt.Errorf("short raid create request")
	}
	n := binary.LittleEndian.Uint32(p[1:])
	if n > 255 || len(p) != (16+int(n)+15)&^15 {
		return req, fmt.Errorf("invalid raid create extent")
	}
	end := 5 + int(n)
	if !validRaidTitle(p[5:end]) {
		return req, fmt.Errorf("invalid raid title")
	}
	req.Raid = p[0]
	req.Title = bytes.Clone(p[5:end])
	copy(req.Options[:], p[end:end+6])
	req.Filter = binary.LittleEndian.Uint32(p[end+6:])
	req.Tail = p[end+10]
	return req, nil
}

func DecodeRaidQuery(p []byte) (byte, error) {
	if len(p) != 8 || p[0] > 1 {
		return 0, fmt.Errorf("invalid raid cost query")
	}
	return p[0], nil
}

func DecodeRaidLeave(p []byte) (uint16, error) {
	if len(p) != 8 {
		return 0, fmt.Errorf("invalid raid leave extent")
	}
	return binary.LittleEndian.Uint16(p), nil
}

type RaidFormationRequest struct {
	Action, Actor, Party uint32
}

func DecodeRaidFormation(p []byte) (RaidFormationRequest, error) {
	if len(p) != 16 {
		return RaidFormationRequest{}, fmt.Errorf("invalid raid formation extent")
	}
	return RaidFormationRequest{
		Action: binary.LittleEndian.Uint32(p),
		Actor:  binary.LittleEndian.Uint32(p[4:]),
		Party:  binary.LittleEndian.Uint32(p[8:]),
	}, nil
}

// RaidKey packs the listener's channel number and server number above the
// local party ID. The channel type used to select the raid is separate.
func RaidKey(local uint16, server, channel byte) uint32 {
	if local == 0 || local == 0xffff {
		return 0
	}
	return uint32(local) | uint32(channel)<<16 | uint32(server)<<24
}

func RaidCreateResponse(key uint32) []byte {
	return binary.LittleEndian.AppendUint32([]byte{1}, key)
}

func RaidLeaveResponse(reason byte) []byte { return []byte{1, reason} }

func RaidFormationResponse(ok bool) []byte {
	if ok {
		return []byte{1}
	}
	return []byte{0}
}

// RaidEntryCost builds N585 for a raid without a ticket requirement.
func RaidEntryCost(actor uint16) []byte {
	return RaidTicketStatus(actor, true, 0)
}

func RaidTicketStatus(actor uint16, canPay bool, carried uint64) []byte {
	if actor == 0 {
		return make([]byte, 4)
	}
	b := []byte{1, 0, 0, 0, byte(actor), byte(actor >> 8), 0, 0, 0}
	if canPay {
		b[6] = 1
	}
	binary.LittleEndian.PutUint16(b[7:], uint16(min(carried, 32767)))
	return b
}

// RaidDisband builds N9. Server and channel are in reverse order to the key.
func RaidDisband(key uint32) []byte {
	return []byte{1, 0, 0x0f, 0x27, byte(key), byte(key >> 8), byte(key >> 24), byte(key >> 16), 0, 3, 0, 0}
}

func RaidRemove(key uint32) []byte {
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, key), 1)
}

// RaidRoster is the local one-member raid roster. While recruiting its
// state is 0, phase is -1 and party is 0 until the leader picks a squad.
type RaidRoster struct {
	Key          uint32
	Request      RaidCreateRequest
	Actor        uint16
	Name         string
	Profession   byte
	PackedGrowth byte
	Level        byte
	Party        byte
	PartySlot    byte // Prey / Inae use party*10 + seat in addition to party.
	State        byte
	Phase        int8
	Area         uint16
	Fame         uint32
}

// See RaidRosterCn115.WriteMember, Cn115RaidProjection.Record and
// Cn115RaidWireOptions.DefaultTail. The actor appears twice in N578/0.
func (r RaidRoster) member() ([]byte, error) {
	if uint16(r.Key) == 0 || uint16(r.Key) == 0xffff || !validRaidTitle(r.Request.Title) {
		return nil, fmt.Errorf("invalid raid roster")
	}
	switch r.Request.Raid {
	case 2, 3, 6, 7, 8, 11, 12, 13, 14, 15:
	default:
		return nil, fmt.Errorf("unsupported raid %d", r.Request.Raid)
	}
	if r.State > 2 || r.State != 0 && (r.Party == 0 || r.Phase < -1) {
		return nil, fmt.Errorf("invalid battle roster for raid %d", r.Request.Raid)
	}
	if r.PartySlot != 0 && ((r.Request.Raid != 3 && r.Request.Raid != 13) || r.Party == 0 ||
		r.PartySlot/10 != r.Party || r.PartySlot%10 < 1 || r.PartySlot%10 > 4) {
		return nil, fmt.Errorf("invalid raid formation slot")
	}
	name, err := characters.EncodeName(r.Name)
	if err != nil || len(name) > 30 || bytes.IndexByte(name, 0) >= 0 || r.Actor == 0 || r.Actor == 0xffff ||
		r.Level == 0 || r.PackedGrowth>>4 > 3 || r.Party > 8 || (r.Request.Raid == 15 && r.Party > 3) {
		return nil, fmt.Errorf("invalid raid member")
	}
	b := make([]byte, 89+len(name))
	binary.LittleEndian.PutUint16(b, r.Actor)
	// The first byte of the eight-byte native prefix precedes the name.
	binary.LittleEndian.PutUint32(b[3:], uint32(len(name)))
	copy(b[7:], name)
	profile := b[7+len(name):]
	profile[0], profile[1], profile[2] = r.Profession, r.PackedGrowth, r.Party
	profile[8] = 0xff // native prefix[6]
	profile[10] = r.Level
	// Empty affiliation, extra name, recovery timestamp and retry list.
	profile[26] = r.PartySlot
	binary.LittleEndian.PutUint16(profile[27:], r.Area)
	tail := profile[37:]
	binary.LittleEndian.PutUint32(tail[27:], r.Fame)
	binary.LittleEndian.PutUint32(tail[32:], 80000)
	location := int32(-1)
	if r.Request.Raid == 14 && r.State == 2 {
		// Delezie's active board starts at home (location 0). The client
		// silently cancels Enter before sending C2367 for an unplaced actor.
		// N2781 handles subsequent moves until the party returns home.
		location = 0
	}
	if r.Request.Raid == 15 && r.State >= 2 {
		location = 1
		if r.Request.Options[4] == 2 {
			location = 0 // dedicated single-player home
		}
	}
	binary.LittleEndian.PutUint32(tail[37:], uint32(location))
	return b, nil
}

func (r RaidRoster) appendRecord(b, member []byte, listing bool) []byte {
	b = binary.LittleEndian.AppendUint32(b, r.Key)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(r.Request.Title)))
	b = append(b, r.Request.Title...)
	b = append(b, r.Request.Raid, r.State, byte(r.Phase))
	b = binary.LittleEndian.AppendUint32(b, 0)
	var metadata [26]byte
	copy(metadata[:3], r.Request.Options[:3])
	metadata[7] = r.Request.Options[3]
	switch r.Request.Raid {
	case 7, 11, 14, 15:
		metadata[11] = r.Request.Options[4]
	case 12:
		metadata[11] = r.Request.NabelMode()
	}
	if r.Request.Raid == 11 {
		metadata[25] = r.Request.Tail
	}
	// Only Michaela places the filter after the directory insertion point.
	filter := 12
	if r.Request.Raid == 15 {
		filter = 21
	}
	binary.LittleEndian.PutUint32(metadata[filter:], r.Request.Filter)
	b = append(b, metadata[:21]...)
	if listing {
		b = append(b, 0, 0, 0) // directory search fields
	}
	b = append(b, metadata[21:]...)
	return append(b, member...)
}

// NabelMode follows the client priority for match, hard, single and normal.
func (req RaidCreateRequest) NabelMode() byte {
	switch {
	case req.Options[4] == 3:
		return 3
	case req.Options[1] != 0:
		return 1
	case req.Options[0] != 0:
		return 2
	default:
		return 0
	}
}

// N578 operations share a key and a 32-bit operation code. Only the member
// update has a filter and auxiliary list following the member array.
func (r RaidRoster) notification(op uint32) ([]byte, error) {
	member, err := r.member()
	if err != nil {
		return nil, err
	}
	b := binary.LittleEndian.AppendUint32(nil, r.Key)
	b = binary.LittleEndian.AppendUint32(b, op)
	if op != 3 {
		b = r.appendRecord(b, member, false)
	}
	if op != 2 {
		b = append(b, 1)
		b = append(b, member...)
	}
	if op == 3 {
		b = binary.LittleEndian.AppendUint32(b, r.Request.Filter)
		b = append(b, 0)
	}
	return b, nil
}

func (r RaidRoster) Full() ([]byte, error)    { return r.notification(0) }
func (r RaidRoster) Record() ([]byte, error)  { return r.notification(2) }
func (r RaidRoster) Members() ([]byte, error) { return r.notification(3) }

// Inspection answers C1353 for an owned raid only. Modes 0, 1 and 2 return
// the record, the members, or both respectively.
func (r RaidRoster) Inspection(p []byte) ([]byte, error) {
	if len(p) != 16 || p[0] > 2 || binary.LittleEndian.Uint32(p[1:]) != r.Key {
		return nil, fmt.Errorf("invalid raid inspection")
	}
	member, err := r.member()
	if err != nil {
		return nil, err
	}
	b := binary.LittleEndian.AppendUint32([]byte{1, p[0]}, r.Key)
	if p[0] != 1 {
		b = r.appendRecord(b, member, false)
	}
	if p[0] != 0 {
		b = append(b, 1)
		b = append(b, member...)
		b = append(b, 0)
	}
	return b, nil
}

// Search answers C825 with an N743 page of the local recruitment directory.
// The short mode-1 request expects no notification.
func (r RaidRoster) Search(p []byte) ([]byte, error) {
	if len(p) == 8 && p[0] == 1 {
		return nil, nil
	}
	if len(p) < 24 || p[0] != 0 {
		return nil, fmt.Errorf("invalid raid search")
	}
	n := binary.LittleEndian.Uint32(p[17:])
	if uint64(n) > uint64(len(p)-21) || len(p) != (21+int(n)+7)&^7 {
		return nil, fmt.Errorf("invalid raid search text extent")
	}
	b := make([]byte, 12) // total, offset and page size (u32 each)
	if r.Key == 0 || r.State != 0 || !bytes.Contains(r.Request.Title, p[21:21+int(n)]) {
		return b, nil
	}
	b[0] = 1
	if binary.LittleEndian.Uint32(p[1:]) > 0 {
		b[4] = 1 // offset clamped to total
		return b, nil
	}
	member, err := r.member()
	if err != nil {
		return nil, err
	}
	b[8] = 1
	b = r.appendRecord(b, member, true)
	return append(b, 1, 0, 0, 0, 0, 0), nil // one summary with zero role and value
}

// Status answers C883 with an empty result for actors on another channel.
func (r RaidRoster) Status(p []byte) ([]byte, error) {
	if len(p) < 4 {
		return nil, fmt.Errorf("short raid member query")
	}
	b := make([]byte, 11)
	b[0] = 1
	if r.Key != 0 && p[0] == byte(r.Key>>16) && p[3] == byte(r.Key>>24) && binary.LittleEndian.Uint16(p[1:]) == r.Actor {
		binary.LittleEndian.PutUint32(b[1:], r.Key)
		binary.LittleEndian.PutUint16(b[5:], r.Actor)
		b[7] = 1
	}
	return b, nil
}
