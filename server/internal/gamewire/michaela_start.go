package gamewire

import (
	"encoding/binary"
	"fmt"
	"slices"
	"time"
)

// MichaelaStartDelay is the interval between N581 and the initial world
// snapshot. The client may request party creation during the countdown.
const MichaelaStartDelay = 4 * time.Second

type MichaelaStartRequest struct {
	NativePrefix, NativeFlag byte
	Action                   int32
	NativeMode               byte
}

// DecodeMichaelaStart applies the C2089 rules in Cn115RaidPreparation.
// The caller must already own raid 15. Other uses of action 2 are abandons.
func DecodeMichaelaStart(p []byte) (MichaelaStartRequest, error) {
	if len(p) != 16 {
		return MichaelaStartRequest{}, fmt.Errorf("invalid Michaela start extent")
	}
	r := MichaelaStartRequest{p[0], p[1], int32(binary.LittleEndian.Uint32(p[2:])), p[6]}
	confirm := r.Action == 2 && r.NativePrefix == 0xa8 && r.NativeMode == 1
	if r.NativeFlag > 1 || (r.Action != 1 && !confirm) {
		return MichaelaStartRequest{}, fmt.Errorf("invalid Michaela start action %d (prefix=%d flag=%d mode=%d)", r.Action, r.NativePrefix, r.NativeFlag, r.NativeMode)
	}
	return r, nil
}

// ValidateMichaelaPartyCreate checks the variable-length C12 layout in
// PartyCn115.ParseCreate. The raid already owns the party and its roster.
func ValidateMichaelaPartyCreate(p []byte) error {
	if len(p) < 32 || len(p)%16 != 0 {
		return fmt.Errorf("invalid party create extent")
	}
	n := binary.LittleEndian.Uint32(p[2:])
	if uint64(n) > uint64(len(p)-32) {
		return fmt.Errorf("invalid party create title extent")
	}
	fields := p[6+int(n):]
	filters := 8
	switch fields[9] {
	case 14, 18, 19:
		if binary.LittleEndian.Uint32(fields[12:]) == 0x07070707 {
			filters = 4
		}
	}
	if len(p) != (32+int(n)+filters+15)&^15 {
		return fmt.Errorf("invalid party create fields extent")
	}
	return nil
}

func michaelaRosterPackets(r RaidRoster, state byte, judgment bool) ([]RaidPacket, error) {
	// Judgment uses an independent board and must not inherit normal nodes.
	if r.Request.Raid != 15 || r.Request.Difficulty() == "" || r.Request.MichaelaJudgment() != judgment {
		return nil, fmt.Errorf("unsupported Michaela mode %v", r.Request.Options)
	}
	if r.Party == 0 {
		r.Party = 1
	}
	r.State, r.Phase = state, 0
	var packets []RaidPacket
	for _, build := range []func() ([]byte, error){r.Full, r.Record, r.Members} {
		b, err := build()
		if err != nil {
			return nil, err
		}
		packets = append(packets, RaidPacket{0, 578, b})
	}
	return packets, nil
}

// MichaelaStartPackets follows PublishMichaelaNativePartyR1784 for the
// leader of a one-member raid. Send this burst once, then start the clock.
// A repeated confirmation only needs the successful C2089 response.
func MichaelaStartPackets(r RaidRoster) ([]RaidPacket, error) {
	return michaelaStartPackets(r, false)
}

func MichaelaJudgmentStartPackets(r RaidRoster) ([]RaidPacket, error) {
	return michaelaStartPackets(r, true)
}

func michaelaStartPackets(r RaidRoster, judgment bool) ([]RaidPacket, error) {
	packets, err := michaelaRosterPackets(r, 1, judgment)
	if err != nil {
		return nil, err
	}
	party, err := michaelaPartyRoster(r.Key, r.Actor, r.Request.Title)
	if err != nil {
		return nil, err
	}
	packets = append(packets,
		RaidPacket{0, 574, []byte{1, 0, 0, 0, 0, 0, 0, 0}},
		RaidPacket{0, 766, make([]byte, 4)})
	if mode := r.Request.Difficulty(); judgment || mode == "normal" || mode == "hard" {
		packets = append(packets, RaidPacket{0, 2948, michaelaAvailability(0)})
	}
	return append(packets,
		RaidPacket{0, 581, nil},
		RaidPacket{1, 658, []byte{1}},
		RaidPacket{1, 2089, []byte{1}},
		RaidPacket{0, 9, party}), nil
}

// The single-member N9 layout comes from DiregieNativeBootstrapR1780.PartyRoster,
// shared by Michaela. Size the variable-length title as in PartyCn115.EncodeRoster.
func michaelaPartyRoster(key uint32, actor uint16, title []byte) ([]byte, error) {
	if uint16(key) == 0 || uint16(key) == 0xffff || actor == 0 || actor == 0xffff || len(title) >= 64 {
		return nil, fmt.Errorf("invalid Michaela party")
	}
	b := make([]byte, 141+len(title))
	binary.LittleEndian.PutUint16(b, 1)
	binary.LittleEndian.PutUint16(b[2:], 9999)
	binary.LittleEndian.PutUint16(b[4:], uint16(key))
	b[6], b[7] = byte(key>>24), byte(key>>16)
	binary.LittleEndian.PutUint32(b[14:], uint32(len(title)))
	copy(b[18:], title)
	info := b[18+len(title):]
	info[1] = 4  // party capacity
	info[56] = 1 // one member in seat zero
	binary.LittleEndian.PutUint16(info[58:], actor)
	info[108], info[114] = 1, 0xbc
	return b, nil
}

// MichaelaWorldPackets builds the first PublishMichaelaWorldSnapshotR2Async
// update at countdown expiry. The ordinary one-member raid uses preset 11.
// Dedicated single-player mode has one weekly node and no chain timer.
// Score and ranking are omitted here because their row sizes changed after
// the reference build and neither is part of room installation.
func MichaelaWorldPackets(r RaidRoster, now time.Time, home uint32) ([]RaidPacket, error) {
	roster, err := michaelaRosterPackets(r, 2, false)
	if err != nil {
		return nil, err
	}
	mode := r.Request.Difficulty()
	seconds, location := uint32(9999), uint32(1)
	nodes := michaelaNormalNodes()
	var singleDungeon uint32
	switch mode {
	case "hard":
		nodes = michaelaHardNodes()
	case "match":
		seconds = 3600
		nodes = michaelaMatchNodes()
	case "single":
		seconds, location = 3600, 0
		var node michaelaNode
		singleDungeon, node = michaelaSingleRoute(now)
		nodes = []michaelaNode{node}
	}
	if home == 0 || home > 0x7fffffff || now.Unix() < 0 || now.Unix() > 0x7fffffff-int64(seconds) {
		return nil, fmt.Errorf("invalid Michaela home or timer deadline")
	}
	start := uint32(now.Unix())
	clock := make([]byte, 9)
	binary.LittleEndian.PutUint32(clock[1:], seconds)
	objects, gauges, buffs := michaelaObjects(nodes, mode, r.Request.boardMaxHP())
	member := make([]byte, 17)
	binary.LittleEndian.PutUint32(member, uint32(r.Actor))
	binary.LittleEndian.PutUint32(member[8:], location)
	binary.LittleEndian.PutUint32(member[13:], 200000)

	packets := []RaidPacket{
		{0, 570, []byte{1, 0, 0, 0, 0, 0, 0, 0, 0}}, // reset symbols
		{0, 572, michaelaBoard(home, mode)},
		{0, 571, []byte{0}},
		{0, 574, []byte{2, 0, 0, 0, 0, 0, 0, 0}},
	}
	packets = append(packets, roster...)
	packets = append(packets,
		RaidPacket{0, 584, clock},
		RaidPacket{0, 570, michaelaSymbols(nodes, singleDungeon, mode)},
		RaidPacket{0, 583, michaelaTimer(4, 0, start, seconds)},
		RaidPacket{0, 2944, michaelaLocations(nodes, mode)},
		RaidPacket{0, 2945, objects},
		RaidPacket{0, 2946, gauges},
		RaidPacket{0, 2947, buffs})
	if mode == "normal" || mode == "hard" {
		packets = append(packets,
			RaidPacket{0, 2948, michaelaAvailability(1)},
			RaidPacket{0, 583, michaelaTimer(2, 1, start, 150)})
	}
	return append(packets, RaidPacket{0, 2781, member}), nil
}

// MichaelaEntered is the N571 participant update sent after installing the
// home room. The earlier N571 in the world snapshot has zero participants.
func MichaelaEntered(home uint32, actor uint16) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{1}, home)
	return binary.LittleEndian.AppendUint16(append(b, 1, 1), actor)
}

// N2944 links a resource location to a transient instance ID. N2945 maps
// that instance to a resource object. N2946 and N2947 use the object ID.
type michaelaNode struct {
	location, object uint32
	face             int32
}

// Cn110MichaelaFieldR32.BuildFallback, normal preset 11, in instance order.
func michaelaNormalNodes() []michaelaNode {
	return []michaelaNode{
		{2, 171, -1}, {4, 161, 3}, {5, 152, 10}, {7, 172, -1},
		{9, 162, 0}, {10, 153, 13}, {13, 164, 2}, {14, 154, 11},
		{16, 173, -1}, {18, 163, 1}, {19, 151, 12},
	}
}

// The single route changes every Thursday at 06:00 UTC+8, beginning May 14,
// 2026. Normalize the remainder so a date before the epoch selects week 3
// throughout the seven days immediately preceding the first rotation.
func michaelaSingleRoute(now time.Time) (uint32, michaelaNode) {
	epoch := time.Date(2026, 5, 13, 22, 0, 0, 0, time.UTC)
	const week = 7 * 24 * 60 * 60
	seconds := (now.Unix() - epoch.Unix()) % (4 * week)
	if seconds < 0 {
		seconds += 4 * week
	}
	index := uint32(seconds / week)
	object := [...]uint32{262, 261, 363, 351}[index]
	return 100005226 + index, michaelaNode{104 + 10*index, object, 12}
}

// Hard opens on phase 2 preset 21. Match shows all three phases, but
// only its outer lanes accept an initial C2367.
func michaelaHardNodes() []michaelaNode {
	return []michaelaNode{{2, 251, 24}, {24, 261, 22}, {22, 262, 23},
		{3, 271, 8}, {12, 272, 6}, {11, 273, 9}, {20, 274, 7}}
}

func michaelaMatchNodes() []michaelaNode {
	return []michaelaNode{{101, 101, 3}, {102, 102, 0}, {103, 103, 1},
		{111, 111, 12}, {112, 112, 10}, {113, 121, 22}, {2, 131, 24}}
}

func michaelaBoard(home uint32, mode string) []byte {
	dungeons := []uint32{100005226, 100005227, 100005228, 100005229}
	switch mode {
	case "hard":
		dungeons = []uint32{home, 100005125}
		for d := uint32(100005137); d <= 100005149; d++ {
			dungeons = append(dungeons, d)
		}
		for d := uint32(100005153); d <= 100005158; d++ {
			dungeons = append(dungeons, d)
		}
	case "match":
		dungeons = []uint32{home, 100005126, 100005127, 100005128, 100005129, 100005130, 100005131, 100005132, 100005133, 100005142, 100005143, 100005155, 100005144}
	case "normal":
		// The normal N572 has 30 entries in PublishMichaelaWorldSnapshotR2Async.
		// The local CN world index lists all four phase 3 Twainlight Path
		// rooms (145..148). The synthetic test fallback repeats 145.
		dungeons = []uint32{home, 100005125, 100005126, 100005127, 100005128,
			100005129, 100005130, 100005131, 100005132, 100005133, 100005134,
			100005135, 100005136, 100005137, 100005138, 100005139, 100005140,
			100005141, 100005142, 100005143, 100005144, 100005145, 100005146,
			100005147, 100005148, 100005149,
			100005153, 100005154, 100005155, 100005156}
		slices.Sort(dungeons)
		dungeons = slices.Compact(dungeons)
	}
	return michaelaDungeonList(dungeons)
}

func michaelaDungeonList(dungeons []uint32) []byte {
	b := []byte{0, byte(len(dungeons))}
	for _, id := range dungeons {
		b = binary.LittleEndian.AppendUint32(b, id)
		b = append(b, 0)
	}
	return binary.LittleEndian.AppendUint32(b, 0)
}

func michaelaSymbols(nodes []michaelaNode, singleDungeon uint32, mode string) []byte {
	var symbols [][2]uint32
	if singleDungeon != 0 {
		symbols = [][2]uint32{{600, singleDungeon}, {101, 1}, {102, 1}, {105, 1}, {601, nodes[0].location - 4}}
	} else if mode == "match" {
		symbols = [][2]uint32{{101, 1}, {102, 1}, {105, 1}, {700, 0}, {701, 0}, {702, 0}, {703, 90}, {704, 210}, {705, 330}, {706, 0},
			{161, 0}, {162, 0}, {163, 0}, {151, 0}, {152, 0}, {261, 0}, {251, 0}}
	} else if mode == "hard" {
		symbols = [][2]uint32{{101, 1}, {102, 2}, {103, 7500}, {104, 7500}, {105, 2}, {191, 0}, {963, 1}, {964, 5}, {971, 0}, {972, 10},
			{976, 0}, {977, 21}, {981, 0}, {982, 120}, {983, 330000}, {991, 0}, {992, 6}, {993, 4}, {994, 4}, {995, 0}, {999, 0},
			{975, 0}, {360, 0}, {920, 0}, {921, 10000}, {922, 0}, {290, 12}}
		for _, node := range nodes {
			symbols = append(symbols, [2]uint32{node.object, 0})
		}
	} else {
		// Normal phase 1. The sanctuary clock uses milliseconds.
		symbols = [][2]uint32{
			{101, 1}, {102, 1}, {103, 10000}, {104, 10000}, {105, 1}, {191, 0},
			{963, 1}, {964, 5}, {971, 0}, {972, 10}, {976, 0}, {977, 11},
			{981, 0}, {982, 112}, {983, 690000}, {991, 0}, {992, 10}, {993, 4},
			{994, 4}, {995, 0}, {999, 0}, {190, 2},
		}
		for _, node := range nodes {
			symbols = append(symbols, [2]uint32{node.object, 0})
		}
	}
	return inaeSymbols(symbols...)
}

func michaelaRows(n, size int) []byte {
	b := make([]byte, 4+n*size)
	binary.LittleEndian.PutUint32(b, uint32(n))
	return b
}

func michaelaLocations(nodes []michaelaNode, mode string) []byte {
	locations := []uint32{nodes[0].location}
	if mode == "match" {
		b := michaelaRows(len(nodes), 25)
		for i, n := range nodes {
			row := b[4+25*i:]
			binary.LittleEndian.PutUint32(row, n.location)
			binary.LittleEndian.PutUint32(row[4:], uint32(i+1))
			if i >= 3 {
				row[8] = 2
			}
		}
		return b
	}
	if mode != "single" {
		locations = make([]uint32, 29, 31)
		for i := range locations {
			locations[i] = uint32(i)
		}
		locations = append(locations, 91, 100)
	}
	b := michaelaRows(len(locations), 25)
	for i, location := range locations {
		row := b[4+25*i:]
		binary.LittleEndian.PutUint32(row, location)
		index := slices.IndexFunc(nodes, func(n michaelaNode) bool { return n.location == location })
		if index < 0 {
			binary.LittleEndian.PutUint32(row[4:], 0xffffffff)
			continue
		}
		binary.LittleEndian.PutUint32(row[4:], uint32(index+1))
		binary.LittleEndian.PutUint32(row[8:], 4)
	}
	return b
}

func michaelaObjects(nodes []michaelaNode, mode string, maxHP uint32) (objects, gauges, buffs []byte) {
	objects = michaelaRows(len(nodes), 24)
	gauges = michaelaRows(len(nodes), 94)
	buffs = michaelaRows(len(nodes), 25)
	for i, n := range nodes {
		object := objects[4+24*i:]
		binary.LittleEndian.PutUint32(object, uint32(i+1))
		binary.LittleEndian.PutUint32(object[8:], n.object)
		binary.LittleEndian.PutUint32(object[12:], n.location)
		binary.LittleEndian.PutUint32(object[16:], uint32(n.face))

		gauge := gauges[4+94*i:]
		binary.LittleEndian.PutUint32(gauge, n.object)
		gauge[84] = 0xff // HP lock index -1
		buff := buffs[4+25*i:]
		binary.LittleEndian.PutUint32(buff, n.object)
		if mode == "single" || mode == "match" {
			if mode == "match" {
				binary.LittleEndian.PutUint64(gauge[4:], uint64(maxHP))
				if i >= 3 {
					gauge[93] = 1
				}
			}
			buff[4], buff[9], buff[14] = 13, 13, 13
			continue
		}
		binary.LittleEndian.PutUint64(gauge[4:], uint64(maxHP))
		buff[4], buff[9], buff[14] = 11, 11, 11
		switch n.object {
		case 161:
			buff[4], buff[8] = 2, 1
		case 162:
			buff[4], buff[8] = 1, 1
		case 163:
			buff[4], buff[8] = 4, 2
		case 164:
			buff[4], buff[8] = 3, 1
		case 261, 262:
			buff[4], buff[8] = 0, 1
		case 251:
			gauge[84] = 0
		case 172, 173:
			gauge[84] = 0
			buff[4], buff[8] = 0, 1
		}
	}
	return objects, gauges, buffs
}

func michaelaAvailability(count byte) []byte {
	b := michaelaRows(1, 17)
	b[4], b[12] = 4, count // raid-wide chains
	return b
}

func michaelaTimer(kind, key, start, seconds uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, kind)
	b = binary.LittleEndian.AppendUint32(b, key)
	b = binary.LittleEndian.AppendUint32(b, start+seconds)
	return binary.LittleEndian.AppendUint32(b, seconds)
}
