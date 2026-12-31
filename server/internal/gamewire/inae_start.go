package gamewire

import (
	"encoding/binary"
	"fmt"
	"time"
)

// Normal InaeDuskWar.etc, first floor. The second floor stays closed until
// the upper-floor boss trigger fires. Starting the raid never clears a floor.
const (
	InaeStartDelay = 5 * time.Second
	inaePhaseTime  = 1800 * time.Second
	inaeUpper      = 100004498
	inaeLower      = 100004500
)

func inaeRoster(r RaidRoster, state byte, phase int8) ([]byte, error) {
	o := r.Request.Options
	if r.Request.Raid != 13 || o[0] != 0 || o[1] != 0 || o[4] != 0 || r.Party > 1 {
		return nil, fmt.Errorf("expected normal Inae raid")
	}
	r.Party, r.State, r.Phase = 1, state, phase
	return r.Full()
}

// ProcessVotes publishes the complete one-member ballot and countdown
// before S2089. N574 here has two bytes, unlike the 8-byte Michaela variant.
func InaeStartPackets(r RaidRoster, mode byte) ([]RaidPacket, error) {
	b, err := inaeRoster(r, 1, -1)
	if err != nil {
		return nil, err
	}
	vote := raidSoloVote(r.Actor, mode)
	return []RaidPacket{
		{0, 2343, vote}, {0, 2344, vote}, {0, 578, b}, {0, 574, []byte{1, 255}},
		{0, 581, nil}, {1, 2089, []byte{1}},
	}, nil
}

// ReconcileInaeRooms installs an eight-seat local party immediately before
// EnterInaeDungeon. A non-nil request is a separate client C12 and requires
// its own acknowledgement after N9. Copy only the fields of PartyCn115.
func InaePartyPackets(r RaidRoster, request []byte) ([]RaidPacket, error) {
	if _, err := inaeRoster(r, 1, -1); err != nil {
		return nil, err
	}
	title := []byte("Party : 1")
	var fields []byte
	if request != nil {
		if err := ValidateMichaelaPartyCreate(request); err != nil {
			return nil, err
		}
		n := binary.LittleEndian.Uint32(request[2:])
		if n >= 64 {
			return nil, fmt.Errorf("Inae party title too long")
		}
		title, fields = request[6:6+n], request[6+n:]
	}
	b := make([]byte, 131+len(title))
	put16, put32 := binary.LittleEndian.PutUint16, binary.LittleEndian.PutUint32
	put16(b, 1)
	put16(b[2:], 9999)
	put16(b[4:], uint16(r.Key))
	b[6], b[7] = byte(r.Key>>24), byte(r.Key>>16)
	put32(b[14:], uint32(len(title)))
	copy(b[18:], title)
	info := b[18+len(title):]
	info[1] = 8
	if fields == nil {
		for i := 27; i < 35; i++ {
			info[i] = 7
		}
	} else {
		copy(info[2:13], fields[1:12])
		n := 8
		switch fields[9] {
		case 14, 18, 19:
			if binary.LittleEndian.Uint32(fields[12:]) == 0x07070707 {
				n = 4
			}
		}
		copy(info[27:35], fields[12:12+n])
		copy(info[43:48], fields[16+n:21+n])
		info[98] = fields[9]
	}
	info[56] = 1
	put16(info[58:], r.Actor)
	packets := []RaidPacket{{0, 9, b}}
	if request != nil {
		packets = append(packets, RaidPacket{1, 12, []byte{1}})
	}
	return packets, nil
}

// InaeDuskWarObject.cos places Omma, Sponger and Scar. The next two
// bosses and Piper are reservations, not live actors. Use a stable preset
// per run so the post-load refresh cannot move Piper to another location.
func inaeInitialBoard(location uint32, started time.Time) (locations, objects []byte) {
	put := binary.LittleEndian.PutUint32
	locations = michaelaRows(22, 21)
	for i := uint32(1); i <= 22; i++ {
		row := locations[4+21*(i-1):]
		put(row, i)
		switch {
		case i <= 5:
			put(row[12:], 1) // RESTRICT LOCATION
		case i == 11:
			put(row[12:], 2) // Stathmos is initially blocked.
		}
		if i == location {
			put(row[17:], 1)
		}
	}
	piper := 6 + uint32(started.UnixNano())%4
	actors := [...]struct {
		kind, pos uint32
		reserved  bool
	}{
		{44, 1, false}, {45, 2, false}, {46, 3, false},
		{47, 4, true}, {48, 5, true}, {50, piper, true},
	}
	objects = michaelaRows(len(actors), 99)
	for i, actor := range actors {
		row := objects[4+99*i:]
		put(row, actor.kind)
		binary.LittleEndian.PutUint64(row[4:], 10000)
		row[84] = 255
		put(row[93:], actor.pos)
		loc := locations[4+21*(actor.pos-1):]
		if actor.reserved {
			row[98] = 1
			put(loc[8:], actor.kind)
		} else {
			put(loc[4:], actor.kind)
		}
	}
	return locations, objects
}

func inaeClock(elapsed time.Duration) []byte {
	b := make([]byte, 9)
	left := inaePhaseTime - min(max(elapsed, 0), inaePhaseTime)
	binary.LittleEndian.PutUint32(b[1:], uint32((left+time.Second-1)/time.Second))
	return b
}

func inaeSymbols(pairs ...[2]uint32) []byte {
	b := make([]byte, 1, 1+8*len(pairs))
	b[0] = byte(len(pairs))
	for _, p := range pairs {
		b = binary.LittleEndian.AppendUint32(b, p[0])
		b = binary.LittleEndian.AppendUint32(b, p[1])
	}
	return b
}

// Weekly rotation in InaeDuskWar.etc starts with Sponger at the CN
// October 3 reset (Saturday 06:00, UTC+8). Use floor for older dates.
func inaeWeeklyBoss(started time.Time) uint32 {
	anchor := time.Date(2026, 10, 3, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	const week = 7 * 24 * time.Hour
	d := started.Sub(anchor)
	weeks := d / week
	if d%week < 0 {
		weeks--
	}
	return [...]uint32{210, 220, 200}[(weeks%3+3)%3]
}

// PublishInae and the shared world projection run before party creation.
func InaeWorldPackets(r RaidRoster, started time.Time) ([]RaidPacket, error) {
	roster, err := inaeRoster(r, 2, 0)
	if err != nil {
		return nil, err
	}
	if started.Unix() < 0 || started.Unix() > 0x7fffffff-1801 {
		return nil, fmt.Errorf("invalid Inae timer deadline")
	}
	base := uint32(started.Unix())
	if started.Nanosecond() != 0 {
		base++
	}
	board := make([]byte, 16)
	board[1], board[11] = 2, 1
	binary.LittleEndian.PutUint32(board[2:], inaeUpper)
	binary.LittleEndian.PutUint32(board[7:], inaeLower)
	locations, objects := inaeInitialBoard(0, started)
	symbols := [][2]uint32{
		{107, 1}, {111, 0}, {120, 0}, {150, inaeWeeklyBoss(started)},
		{151, 0}, {152, 0}, {153, 480}, {170, 0}, {231, 0}, {350, 0}, {351, 0}, {352, 0}, {353, 0},
	}
	return []RaidPacket{
		{0, 578, roster}, {0, 574, []byte{2, 0}}, {0, 572, board},
		{0, 584, inaeClock(0)}, {0, 766, []byte{0, 0}},
		{0, 2753, locations}, {0, 2754, objects},
		{0, 570, inaeSymbols([2]uint32{0, 0})}, {0, 570, inaeSymbols(symbols...)},
		{0, 583, michaelaTimer(1, 120, base, 100)},
		{0, 583, michaelaTimer(1, 230, base, 30)},
		{0, 583, michaelaTimer(1, 250, base, 480)},
	}, nil
}

// PublishInae filters N2753 by floor, but N2754 keeps the placed objects
// from both floors. In the sequential solo route the earlier rooms have
// already been cleared. Type 49 (Stathmos) is a wave, not a placed object.
func inaeLowerBoard(location uint32, started time.Time) (locations, objects []byte) {
	put := binary.LittleEndian.PutUint32
	locations = michaelaRows(8, 21)
	for i := uint32(23); i <= 30; i++ {
		row := locations[4+21*(i-23):]
		put(row, i)
		if i == location {
			put(row[17:], 1)
		}
		if i == 27 && location < 27 {
			put(row[12:], 2)
		}
	}
	_, upper := inaeInitialBoard(0, started)
	// InaeDuskWarObject.cos fixes Juris at 24. Despair/Deception
	// enter as a pair while Vanity at 27 is still a reservation.
	count := 10
	if location == 24 {
		count = 7
	}
	objects = michaelaRows(count, 99)
	copy(objects[4:], upper[4:])
	for i := 0; i < 6; i++ {
		row := objects[4+99*i:]
		binary.LittleEndian.PutUint64(row[20:], 10000)
		row[98] = 0
	}
	for i := 6; i < count; i++ {
		pos, typ := uint32(i+18), uint32(i+46)
		row := objects[4+99*i:]
		put(row, typ)
		binary.LittleEndian.PutUint64(row[4:], 10000)
		row[84] = 255
		put(row[93:], pos)
		loc := locations[4+21*(pos-23):]
		if pos == 27 && location < 27 {
			row[98] = 1
			put(loc[8:], typ)
			continue
		}
		put(loc[4:], typ)
		if pos < location {
			binary.LittleEndian.PutUint64(row[20:], 10000)
			put(loc[12:], 3)
		}
	}
	return locations, objects
}

// PublishInaeProgress closes the upper dungeon before installing the
// lower one. C37 refreshes the same board with the elapsed phase clock.
func inaeLowerEntered(actor uint16, location uint32, started time.Time) []RaidPacket {
	var out []RaidPacket
	symbols := [][2]uint32{{501, location}}
	if location == 24 {
		board := make([]byte, 16)
		board[1], board[6] = 2, 1
		binary.LittleEndian.PutUint32(board[2:], inaeUpper)
		binary.LittleEndian.PutUint32(board[7:], inaeLower)
		leave := MichaelaEntered(inaeUpper, actor)
		leave[5] = 0
		out = append(out, RaidPacket{0, 572, board}, RaidPacket{0, 571, leave})
		symbols = [][2]uint32{{110, 0}, {111, 3}, {154, 0}, {180, 1}, {181, 1}, {183, 0}, {350, 0}, {351, 0}, {352, 0}, {360, 0}, {361, 60}, {501, location}}
	} else if location == 27 {
		symbols = [][2]uint32{{154, 1}, {501, location}}
	}
	locations, objects := inaeLowerBoard(location, started)
	out = append(out, RaidPacket{0, 571, MichaelaEntered(inaeLower, actor)}, RaidPacket{0, 2753, locations},
		RaidPacket{0, 2754, objects}, RaidPacket{0, 570, inaeSymbols(symbols...)})
	if location == 24 {
		for _, key := range []uint32{120, 230, 231, 250} {
			out = append(out, RaidPacket{0, 583, michaelaTimer(1, key, 0, 0)})
		}
	}
	return out
}

func InaeEnteredPackets(actor uint16, location uint32, started time.Time) []RaidPacket {
	if actor == 0 || actor == 65535 || location == 0 || location == 23 || location > 27 {
		return nil
	}
	if location >= 24 {
		return inaeLowerEntered(actor, location, started)
	}
	locations, _ := inaeInitialBoard(location, started)
	return []RaidPacket{
		{0, 571, MichaelaEntered(inaeUpper, actor)},
		{0, 2753, locations},
		{0, 570, inaeSymbols([2]uint32{501, location})},
	}
}

func InaeLoadedPackets(location uint32, started time.Time, elapsed time.Duration) []RaidPacket {
	if location == 0 || location == 23 || location > 27 {
		return nil
	}
	makeBoard := inaeInitialBoard
	if location >= 24 {
		makeBoard = inaeLowerBoard
	}
	locations, objects := makeBoard(location, started)
	return []RaidPacket{{0, 584, inaeClock(elapsed)}, {0, 2753, locations}, {0, 2754, objects}}
}
