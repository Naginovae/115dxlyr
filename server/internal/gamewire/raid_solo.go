package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"time"
)

// Normal [start delay time] values from etc/raid/raid.lst. Prey's
// [single start delay time] belongs to its separate guide-mode route.
func LegacyStartDelay(id byte) time.Duration {
	switch id {
	case 2, 6, 7, 8, 11:
		return 3 * time.Second
	case 3:
		return 15 * time.Second
	case 12:
		return 5 * time.Second
	}
	return 0
}

func soloRoster(r RaidRoster, state byte) (RaidRoster, []byte, error) {
	id := r.Request.Raid
	o := r.Request.Options
	mistHard := id == 11 && r.Request.Difficulty() == "hard"
	if LegacyStartDelay(id) == 0 || r.Request.Difficulty() == "" {
		return r, nil, fmt.Errorf("unsupported raid %d options %v", id, o)
	}
	if r.Party == 0 {
		r.Party = 1
	}
	if r.Party > 3 && id != 2 && id != 6 && (id != 11 || mistHard) {
		return r, nil, fmt.Errorf("invalid raid %d party %d", id, r.Party)
	}
	if id == 3 && r.PartySlot == 0 {
		r.PartySlot = r.Party*10 + 1
	}
	r.State, r.Phase = state, -1
	if state == 2 {
		r.Phase = 0
	}
	b, err := r.Full()
	return r, b, err
}

// LegacyStartPackets follows ProcessPending for 2/3/6/7 and ProcessVotes
// for 8/11/12. Fiend War has a dedicated state packet and no ballot.
func LegacyStartPackets(r RaidRoster, mode byte) ([]RaidPacket, error) {
	r, roster, err := soloRoster(r, 1)
	if err != nil {
		return nil, err
	}
	if r.Request.Raid == 2 {
		return []RaidPacket{{0, 1511, []byte{1, 0, 0}}, {0, 581, nil}, {1, 658, []byte{1}}}, nil
	}
	vote := raidSoloVote(r.Actor, mode)
	out := []RaidPacket{{0, 2343, vote}, {0, 2344, vote}}
	if r.Request.Raid >= 8 {
		out = append(out, RaidPacket{0, 578, roster})
	}
	out = append(out, RaidPacket{0, 574, []byte{1, 255}}, RaidPacket{0, 581, nil})
	if r.Request.Raid == 11 {
		// PublishMist always sends the initial seat choices, even in countdown.
		choices := bytes.Repeat([]byte{255}, 96)
		binary.LittleEndian.PutUint32(choices, uint32(r.Actor))
		out = append(out, RaidPacket{0, 2518, choices})
	}
	return append(out, RaidPacket{1, 2089, []byte{1}}), nil
}

// LegacyPartyPackets implements PartyCn115.EncodeRoster with the automatic
// four-seat formation from SendNabelParty / DeliverMistCombatPartyAsync.
// Only a client-initiated C12 carries a corresponding command response.
func LegacyPartyPackets(r RaidRoster, request []byte) ([]RaidPacket, error) {
	r, _, err := soloRoster(r, 2)
	if err != nil {
		return nil, err
	}
	title := []byte(fmt.Sprintf("Party : %d", r.Party))
	var fields []byte
	if request != nil {
		if err := ValidateMichaelaPartyCreate(request); err != nil {
			return nil, err
		}
		n := binary.LittleEndian.Uint32(request[2:])
		if n >= 64 {
			return nil, fmt.Errorf("raid party title too long")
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
	info[1] = 4
	if fields == nil {
		put32(info[2:], 0xffffffff)
		info[6] = 5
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
	out := []RaidPacket{{0, 9, b}}
	if request != nil {
		out = append(out, RaidPacket{1, 12, []byte{1}})
	}
	return out, nil
}

// N572 uses a different state for hidden dungeons on Siroco (3) and
// Prey/Ozma/Mist (2). Look up the selected variant of each logical
// board position before publishing its availability or phase boundary.
func (req RaidCreateRequest) boardDungeon(d uint32) uint32 {
	mode := req.Difficulty()
	switch req.Raid {
	case 3:
		if mode == "single" {
			switch {
			case d == 4988:
				return 291100382
			case d >= 4989 && d <= 4999:
				return 291100384 + d - 4989
			case d >= 5001 && d <= 5003:
				return 291100395 + d - 5001
			}
		}
	case 6:
		if mode != "normal" {
			base := map[string]uint32{"hard": 100000343, "single": 100000387, "apc": 100000447}[mode]
			if d >= 100000261 {
				return base + 16 + d - 100000261
			}
			return base + d - 100000231
		}
	case 7:
		if mode == "single" || mode == "apc" {
			base := uint32(400001551)
			if mode == "apc" {
				base += 5
			}
			switch d {
			case 100000592:
				return base
			case 100000597:
				return base + 1
			case 100000602:
				return base + 2
			case 100000607:
				return base + 3
			case 100000610:
				return base + 4
			}
		}
	}
	return d
}

func (req RaidCreateRequest) secondPhase() uint32 {
	switch req.Raid {
	case 3:
		return req.boardDungeon(4999)
	case 6:
		return req.boardDungeon(100000261)
	case 7:
		return 100000608
	}
	return 0
}

func (req RaidCreateRequest) LegacyPhase(dungeon uint32) int8 {
	if req.Raid == 7 {
		// The guide's phase-one rooms have higher IDs than the shared
		// phase-two rooms. They cannot be classified by a range check.
		if dungeon >= 100000608 && dungeon <= 100000612 || dungeon == req.boardDungeon(100000610) {
			return 1
		}
		return 0
	}
	if second := req.secondPhase(); second != 0 && dungeon >= second {
		return 1
	}
	return 0
}

func soloBoard(req RaidCreateRequest, phase byte, current uint32) []byte {
	id := req.Raid
	b := []byte{phase, 0}
	add := func(d uint32, state byte) {
		d = req.boardDungeon(d)
		if d == current {
			state = 0
		}
		b[1]++
		b = append(binary.LittleEndian.AppendUint32(b, d), state)
	}
	switch id {
	case 3:
		if phase == 0 {
			for d := uint32(4988); d <= 4998; d++ {
				add(d, 0)
			}
		} else {
			add(4999, 1)
			add(5001, 1)
			add(5002, 0)
			add(5003, 0)
		}
	case 6:
		if phase == 0 {
			// The solo route starts in the Gate of Intelligence (floor 1).
			for d := uint32(100000231); d <= 100000246; d++ {
				state := byte(3)
				if d >= 100000235 && d <= 100000238 {
					state = 0
				}
				add(d, state)
			}
			if req.Difficulty() == "hard" {
				for _, d := range []uint32{100000374, 100000550, 100000549} {
					b[1]++
					b = append(binary.LittleEndian.AppendUint32(b, d), 3)
				}
			}
			break
		}
		for d := uint32(100000261); d <= 100000274; d++ {
			state := byte(3)
			if current < req.boardDungeon(100000269) && d <= 100000264 || current >= req.boardDungeon(100000269) && d >= 100000269 {
				state = 0
			}
			add(d, state)
		}
	case 7:
		if phase == 0 {
			for d := uint32(100000592); d <= 100000607; d++ {
				state := byte(2)
				if d <= 100000595 || d == 100000602 || d >= 100000604 && d <= 100000606 {
					state = 0
				}
				add(d, state)
			}
		} else {
			add(100000608, 2)
			add(100000609, 2)
			add(100000610, 0)
			add(100000611, 0)
			add(100000612, 0)
		}
	case 11:
		for _, suffix := range []uint32{656, 657, 659, 660, 661, 662, 664, 665, 667, 668, 669, 670, 671, 672, 673, 674, 684, 685} {
			add(100003000+suffix, 2)
		}
	}
	return binary.LittleEndian.AppendUint32(b, current)
}

func soloClock(seconds uint32) RaidPacket {
	b := make([]byte, 9)
	binary.LittleEndian.PutUint32(b[1:], seconds)
	return RaidPacket{0, 584, b}
}

func fiendUser(actor uint16, area byte) RaidPacket {
	b := make([]byte, 14)
	b[0], b[1], b[5] = 1, 1, area
	binary.LittleEndian.PutUint32(b[6:], uint32(actor))
	return RaidPacket{0, 1513, b}
}

// LegacyWorldPackets initializes the one-player combat board. Its N9 party
// and the actual dungeon scene are installed by the caller separately.
func LegacyWorldPackets(r RaidRoster, now time.Time) ([]RaidPacket, error) {
	r, roster, err := soloRoster(r, 2)
	if err != nil {
		return nil, err
	}
	if now.Unix() < 0 || now.Unix() > 0x7fffffff-3601 {
		return nil, fmt.Errorf("invalid raid timer deadline")
	}
	base := uint32(now.Unix())
	if now.Nanosecond() != 0 {
		base++
	}
	id, phase := r.Request.Raid, byte(r.Phase)
	out := []RaidPacket{{0, 578, roster}}
	if id == 2 {
		area := byte(2)
		if r.Request.Difficulty() == "single" {
			area = 33
		}
		return append(out, RaidPacket{0, 1511, []byte{2, 0, 0}}, soloClock(3600), fiendUser(r.Actor, area)), nil
	}
	mistHard := id == 11 && r.Request.Difficulty() == "hard"
	symbols := []RaidPacket{{0, 570, inaeSymbols([2]uint32{0, 0})}, {0, 570, soloInitialSymbols(id, phase, mistHard)}}
	if id <= 7 {
		out = append(out, symbols...)
	}
	if id == 11 {
		seconds := uint32(1200)
		if mistHard {
			seconds = 600
		}
		out = append(out, RaidPacket{0, 572, soloBoard(r.Request, 0, 0)}, soloClock(seconds))
	}
	out = append(out, RaidPacket{0, 574, []byte{2, phase}})
	if id == 11 {
		out = append(out, RaidPacket{0, 766, []byte{0, 0}})
	}
	if id >= 8 {
		out = append(out, symbols...)
	}
	switch id {
	case 3, 6, 7:
		seconds := map[byte]uint32{3: 3600, 6: 2400, 7: 1800}
		out = append(out, soloClock(seconds[id]), RaidPacket{0, 572, soloBoard(r.Request, phase, 0)})
		if id == 7 {
			out = append(out, RaidPacket{0, 583, michaelaTimer(1, r.Request.boardDungeon(100000607), base, 300)})
		}
	case 8:
		// BakalBattleCn115.EncodeAvailability, then the four initial timers.
		for d := uint32(100003149); d <= 100003165; d++ {
			out = append(out, RaidPacket{0, 573, append(binary.LittleEndian.AppendUint32(nil, d), 0, 0)})
		}
		out = append(out, RaidPacket{0, 2286, soloBakalPortraits()})
		for _, t := range [][3]uint32{{18, 0, 5}, {19, 0, 60}, {20, 0, 60}, {27, 24, 120}} {
			out = append(out, RaidPacket{0, 583, michaelaTimer(t[0], t[1], base, t[2])})
		}
	case 11:
		members := make([]byte, 60)
		for i := 0; i < 12; i++ {
			binary.LittleEndian.PutUint32(members[5*i:], 0xffffffff)
			members[5*i+4] = 5
		}
		binary.LittleEndian.PutUint32(members, uint32(r.Actor))
		out = append(out, RaidPacket{0, 2516, members})
	case 12:
		// IsNabelField: seven by seven locations, no markers before intro.
		loc := michaelaRows(49, 20)
		for i := 0; i < 49; i++ {
			row := loc[4+i*20:]
			binary.LittleEndian.PutUint16(row, uint16(100+10*(i/7)+i%7))
			row[16] = 7
		}
		buffs := make([]byte, 14)
		buffs[6] = 6
		out = append(out, RaidPacket{0, 2685, loc}, RaidPacket{0, 2687, buffs}, nabelSoloParty(r.Party), RaidPacket{0, 583, michaelaTimer(14, 14, base, 30)})
	}
	return out, nil
}

func nabelSoloParty(party byte) RaidPacket {
	b := make([]byte, 57)
	b[0], b[1], b[5] = 1, party, 5
	return RaidPacket{0, 2688, b}
}

// Cn115BakalWorldProjection.Changes clears inactive slots and replaces the
// eight [create monster] portraits before the first scheduled spawn.
func soloBakalPortraits() []byte {
	monsters := map[uint32]uint32{24: 1, 12: 2, 26: 3, 40: 4, 23: 5, 7: 6, 25: 7, 47: 8}
	b := []byte{0}
	add := func(kind, pos, state, hp uint32) {
		b[0]++
		for _, v := range []uint32{kind, pos, state, hp} {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
		b = append(b, 25, 25, 25)
	}
	for p := uint32(1); p <= 51; p++ {
		if monsters[p] == 0 {
			add(0, p, 1, 0)
			add(0, p, 3, 0)
		}
	}
	for p := uint32(1); p <= 51; p++ {
		if monsters[p] != 0 {
			add(0, p, 1, 0)
			add(monsters[p], p, 0, 10000)
		}
	}
	return b
}

// SoloEnteredPackets sends only the notifications owned by that raid.
// Diregie's EnterDiregieStage installs the scene directly. Inae and
// Michaela have separate entry senders with their own location state.
func SoloEnteredPackets(r RaidRoster, dungeon uint32) []RaidPacket {
	if dungeon == 0 || r.Actor == 0 || r.Actor == 0xffff {
		return nil
	}
	id := r.Request.Raid
	if r.Party == 0 {
		r.Party = 1
	}
	var out []RaidPacket
	switch id {
	case 2:
		// FiendWar.etc [area info]: the boss has area 31, before it the
		// authored dungeon IDs run continuously from area 6 to area 30.
		if r.Request.Difficulty() == "single" {
			for i, id := range [...]uint32{5350, 5351, 5352, 5353, 5354, 5357, 5355, 5358, 5356} {
				if dungeon == id {
					return []RaidPacket{fiendUser(r.Actor, byte(35+i))}
				}
			}
			return nil
		}
		area := byte(31)
		if dungeon != 291100339 {
			if dungeon < 291100340 || dungeon > 291100364 {
				return nil
			}
			area = byte(dungeon-291100340) + 6
		}
		return []RaidPacket{fiendUser(r.Actor, area)}
	case 3, 6, 7:
		phase := byte(r.Request.LegacyPhase(dungeon))
		if dungeon == r.Request.secondPhase() {
			r, _, err := soloRoster(r, 2)
			if err != nil {
				return nil
			}
			r.Phase = 1
			roster, err := r.Full()
			if err != nil {
				return nil
			}
			out = append(out, RaidPacket{0, 578, roster}, RaidPacket{0, 570, inaeSymbols([2]uint32{0, 0})}, RaidPacket{0, 570, soloInitialSymbols(id, 1, false)}, RaidPacket{0, 574, []byte{2, 1}})
			if id == 7 {
				out = append(out, soloClock(1200))
			} else if id == 6 {
				out = append(out, soloClock(2400))
			}
		}
		if id == 6 && dungeon >= r.Request.boardDungeon(100000269) {
			out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{201, 6})})
		}
		// QueuePreyNotice announces the encounter. The membership snapshot
		// clears the current site's old row before adding operation 2.
		if id == 3 {
			out = append(out, RaidPacket{0, 571, MichaelaEntered(dungeon, r.Actor)})
		}
		rows := []byte{2}
		for _, op := range []byte{0, 2} {
			rows = binary.LittleEndian.AppendUint32(rows, dungeon)
			rows = binary.LittleEndian.AppendUint16(append(rows, op, 1), r.Actor)
		}
		return append(out, RaidPacket{0, 571, rows}, RaidPacket{0, 572, soloBoard(r.Request, phase, dungeon)})
	case 8:
		// [location index] of the selected boss or patrol map, in the
		// same dungeon order as catalog.loadBakalLocations / choose.
		slots := [...]byte{24, 26, 12, 40, 2, 7, 28, 25, 23, 47, 35, 19, 8, 48, 14, 42}
		if dungeon < 100003149 || dungeon >= 100003149+uint32(len(slots)) || r.Party > 3 {
			return nil
		}
		loc := slots[dungeon-100003149]
		party := make([]byte, 173)
		party[0], party[1], party[5], party[9] = 1, r.Party, loc, 8
		for i := 0; i < 20; i++ {
			party[13+8*i] = 25
		}
		switch dungeon {
		case 100003149:
			out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{216, 0}, [2]uint32{239, 1})})
		case 100003150, 100003151, 100003152:
			key := [...]uint32{206, 205, 207}[dungeon-100003150]
			out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{key, 1})})
		case 100003154, 100003156, 100003157, 100003158:
			out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{253, 1})})
		}
		return append(out, RaidPacket{0, 2285, party})
	case 11:
		switch dungeon {
		case 100003665, 100003668, 100003669, 100003670, 100003671, 100003672, 100003673, 100003674, 100003664:
			out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{201, 2})})
		case 100003684:
			out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{201, 3}, [2]uint32{207, 1})})
		}
		return append(out, RaidPacket{0, 572, soloBoard(r.Request, 0, dungeon)})
	case 12:
		if r.Party > 3 {
			return nil
		}
		return []RaidPacket{nabelSoloParty(r.Party)}
	}
	return nil
}

// SoloVictoryPackets reports final success, without inventing item records.
// The actual inventory update belongs to the transaction that granted it.
// RaidResultCn115.Encode has a 10-byte body even in the 8-byte N574 dialect.
func SoloVictoryPackets(r RaidRoster, elapsed time.Duration) []RaidPacket {
	id := r.Request.Raid
	if LegacyStartDelay(id) == 0 && id != 13 && id != 14 && id != 15 {
		return nil
	}
	phase := byte(0)
	if id == 3 || id == 6 || id == 7 {
		phase = 1
	}
	report := make([]byte, 10)
	report[0], report[1] = 2, phase
	seconds := min(max(elapsed/time.Second, 0), 0xffffffff)
	if id >= 14 {
		seconds = max(1, seconds)
	}
	binary.LittleEndian.PutUint32(report[2:], uint32(seconds))
	if id == 11 || id == 13 || id == 15 {
		report[9] = 1
	}
	if id == 15 {
		report[8] = 4
	}
	out := []RaidPacket{{0, 588, report}}
	state := func(n byte) {
		body := []byte{n, phase}
		if id >= 14 {
			body = []byte{n, 0, 0, 0, phase, 0, 0, 0}
		}
		out = append(out, RaidPacket{0, 574, body})
		if id == 2 && n != 4 {
			out = append(out, RaidPacket{0, 1511, []byte{n, phase, 1}})
		}
	}
	if id < 14 {
		state(3)
	}
	if id == 8 || id == 12 {
		// PublishResult sends these two state changes in reverse order for
		// Bakal and Nabel.
		state(6)
		state(4)
		return out
	}
	state(4)
	if id == 11 || id >= 13 {
		// InaeCards/MistCards and the two standalone settlements terminate
		// their card streams with category 13 and an empty member list.
		end := []byte{13, 0, 0, 0, 0, 0}
		if id == 11 || id == 13 {
			binary.LittleEndian.PutUint32(end[1:], 0xffffffff)
		}
		out = append(out, RaidPacket{0, 587, end})
	}
	state(6)
	if id == 15 {
		out = append(out, RaidPacket{0, 2952, make([]byte, 4)})
	}
	return out
}

// Initial [hp info], [set] and [assign] rows translated through each
// raid's .etc.symbol file. The cutoff is the first phase-initialization
// behavior, before movement and encounter triggers start modifying values.
func soloInitialSymbols(id, phase byte, mistHard bool) []byte {
	if phase == 1 {
		switch id {
		case 3:
			return inaeSymbols([][2]uint32{{61, 9999}, {62, 9999}, {63, 9999}, {64, 9999}, {106, 1}, {202, 10}, {203, 0}, {204, 317}, {205, 0}, {206, 1}, {209, 10000}, {317, 5002}, {318, 4999}, {319, 5001}, {320, 5003}}...)
		case 6:
			return inaeSymbols([][2]uint32{{66, 1}, {67, 1}, {68, 1}, {69, 1}, {70, 1}, {71, 1}, {72, 1}, {73, 1}, {74, 9999}, {75, 9999}, {76, 9999}, {77, 9999}, {78, 1}, {79, 9999}, {106, 1}, {201, 4}, {226, 10000}}...)
		case 7:
			return inaeSymbols([][2]uint32{{67, 1}, {68, 1}, {69, 1}, {70, 1}, {71, 1}, {106, 1}, {216, 1}, {220, 0}, {227, 0}, {237, 10000}, {239, 1}, {245, 0}, {302, 10000}, {303, 10000}, {304, 0}}...)
		}
	}
	switch id {
	case 3:
		return inaeSymbols([][2]uint32{
			{50, 9999}, {51, 9999}, {52, 9999}, {53, 1}, {54, 1}, {55, 1}, {56, 1}, {57, 1}, {58, 1}, {59, 1}, {60, 1},
			{107, 1}, {140, 0}, {150, 0}, {202, 15}, {203, 0}, {204, 301}, {205, 0}, {206, 0}, {209, 10000}, {210, 10000}, {212, 10000}, {226, 0xffffffff},
		}...)
	case 6:
		return inaeSymbols([][2]uint32{
			{50, 1}, {51, 1}, {52, 1}, {53, 1}, {54, 1}, {55, 1}, {56, 1}, {57, 1}, {58, 1}, {59, 1}, {60, 1}, {61, 1},
			{62, 9999}, {63, 9999}, {64, 1}, {65, 1}, {107, 1}, {201, 1},
		}...)
	case 7:
		return inaeSymbols([][2]uint32{
			{51, 1}, {52, 1}, {53, 1}, {54, 1}, {55, 1}, {56, 1}, {57, 1}, {58, 1}, {59, 1}, {60, 1}, {61, 1}, {62, 1}, {63, 1}, {64, 1}, {65, 1}, {66, 1},
			{107, 1}, {201, 0}, {202, 0}, {207, 1}, {208, 100}, {210, 0}, {215, 1},
		}...)
	case 8:
		return inaeSymbols([][2]uint32{
			{107, 1}, {195, 1}, {196, 1}, {197, 1}, {198, 1}, {199, 1}, {200, 0}, {201, 10000}, {202, 10000}, {203, 10000}, {204, 10000},
			{205, 0}, {206, 0}, {207, 0}, {216, 1}, {229, 10000}, {230, 0}, {231, 3}, {235, 0}, {236, 0}, {237, 0}, {238, 0}, {239, 0}, {253, 0},
		}...)
	case 11:
		rows := [][2]uint32{
			{107, 1}, {201, 1}, {202, 0}, {203, 0}, {204, 0}, {205, 0}, {206, 0}, {207, 0}, {208, 0}, {209, 10000}, {210, 0}, {211, 10000},
			{212, 0}, {213, 0xffffffff}, {214, 0}, {216, 0}, {217, 0}, {218, 0}, {220, 0}, {221, 0}, {222, 0}, {223, 0}, {227, 100}, {228, 1200},
			{229, 10000}, {230, 0}, {231, 1}, {232, 2}, {233, 3}, {234, 4}, {246, 0xffffffff}, {247, 0xffffffff}, {248, 0xffffffff},
			{249, 0xffffffff}, {250, 0xffffffff}, {251, 0xffffffff}, {252, 0}, {253, 0}, {254, 0xffffffff}, {255, 0xffffffff}, {256, 0xffffffff},
			{257, 0}, {258, 0}, {259, 0}, {260, 0}, {261, 0}, {262, 0}, {331, 10000}, {337, 10000}, {343, 10000}, {365, 10000}, {373, 0},
			{374, 0}, {375, 10000}, {376, 10000}, {377, 10000}, {378, 10000}, {383, 0}, {384, 0}, {385, 0}, {386, 0}, {387, 0}, {388, 0},
			{389, 0}, {409, 0}, {410, 0}, {411, 0}, {431, 0}, {432, 0},
		}
		keys := []uint32{433, 1006, 1007}
		if mistHard {
			keys = []uint32{1005, 1006, 1007, 1012, 1013, 1014, 1015, 1016, 1017}
		}
		for _, key := range keys {
			rows = append(rows, [2]uint32{key, 0})
		}
		return inaeSymbols(rows...)
	case 12:
		return inaeSymbols([][2]uint32{{107, 1}, {205, 0}, {291, 0}, {292, 0}, {293, 1}, {294, 1}, {295, 1}, {296, 1}, {300, 0}, {303, 30}, {304, 0}}...)
	}
	return nil
}
