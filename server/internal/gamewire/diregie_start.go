package gamewire

import (
	"encoding/binary"
	"fmt"
	"time"
)

// Cn110DiregieCountdownSchedulerR1789 uses the long native countdown only
// when the client has reported its early C166. Both deadlines are measured
// from the same N581 and neither requires a second C166.
const (
	DiregieStartDelay     = 4 * time.Second
	DiregieCountdownDelay = 25 * time.Second
)

// RaidVoteCn115.EncodeStart. Twenty seats are present even with just the
// leader. Unoccupied seats have choice 3, which is distinct from waiting.
func raidSoloVote(actor uint16, mode byte) []byte {
	vote := make([]byte, 170)
	vote[1], vote[5], vote[169] = 1, 1, mode
	binary.LittleEndian.PutUint16(vote[9:], actor)
	vote[13] = 1
	for i := 1; i < 20; i++ {
		vote[13+8*i] = 3
	}
	return vote
}

func diregieRoster(r RaidRoster, state byte, phase int8) ([]byte, error) {
	if r.Request.Raid != 14 || r.Request.Difficulty() == "" || r.Party > 3 {
		return nil, fmt.Errorf("invalid Diregie raid or difficulty")
	}
	if r.Party == 0 {
		r.Party = 1
	}
	r.State, r.Phase = state, phase
	return r.Full()
}

// DiregieStartPackets follows PublishDiregieSoloStartR1778. The completed
// vote and native local party must both arrive before the first dungeon.
func DiregieStartPackets(r RaidRoster, mode byte) ([]RaidPacket, error) {
	roster, err := diregieRoster(r, 1, -1)
	if err != nil {
		return nil, err
	}
	party, err := michaelaPartyRoster(r.Key, r.Actor, r.Request.Title)
	if err != nil {
		return nil, err
	}
	vote := raidSoloVote(r.Actor, mode)
	ids := [...]uint32{16, 17, 18, 19, 31}
	buffs := michaelaRows(len(ids), 36)
	for i, id := range ids {
		binary.LittleEndian.PutUint32(buffs[4+i*36:], id)
	}
	// N11 uses the local single-peer profile, N9 carries the character.
	peer := []byte{
		1, 1, 0, 127, 0, 0, 1, 127, 0, 0, 1, 0x52, 0x95,
		0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0xc0, 5, 0, 0, 100, 0, 0, 0, 0, 0,
	}
	return []RaidPacket{
		{0, 578, roster}, {0, 2343, vote}, {0, 2344, vote}, {0, 578, roster},
		{0, 574, []byte{1, 0, 0, 0, 255, 255, 255, 255}},
		{0, 766, make([]byte, 4)}, {0, 581, nil}, {0, 2789, buffs},
		{1, 2089, []byte{1}}, {0, 11, peer}, {0, 9, party},
	}, nil
}

// DiregieWorldPackets finishes the countdown at the airship. Combat
// requires a separate player selection on the published board.
func DiregieWorldPackets(r RaidRoster, now time.Time) ([]RaidPacket, error) {
	const seconds = 600
	if now.Unix() < 0 || now.Unix() > 0x7fffffff-seconds {
		return nil, fmt.Errorf("invalid Diregie timer deadline")
	}
	roster, err := diregieRoster(r, 2, 0)
	if err != nil {
		return nil, err
	}
	values := [][2]uint32{
		{101, 1}, {102, 1}, {105, 1}, {107, 0}, {111, 0},
		{112, 100000}, {301, 1}, {302, 1}, {303, 1}, {311, 0},
	}
	mode := r.Request.Difficulty()
	maxHP := r.Request.boardMaxHP()
	if mode == "hard" || mode == "heroes" {
		values = [][2]uint32{{101, 1}, {diregiePhaseSymbol, 1}, {107, 0}, {diregieCoreHPSymbol, maxHP}, {111, 0}, {112, 100000},
			{103, 0}, {104, 0}, {401, 0}, {212, 0}, {202, 208}, {203, 2080}, {233, 100}}
	}
	objects, islands, locations := diregieInitialBoard(mode, maxHP)
	marker := make([]byte, 16)
	marker[0] = 7
	out := []RaidPacket{
		{0, 578, roster}, {0, 574, []byte{2, 0, 0, 0, 0, 0, 0, 0}},
		{0, 2793, []byte{1, 0, 0, 0, 0, 9, 0x3d, 0}}, {0, 2291, marker},
		{0, 570, []byte{1, 0, 0, 0, 0, 0, 0, 0, 0}}, {0, 570, inaeSymbols(values...)},
		{0, 2787, objects}, {0, 2788, islands}, {0, 2786, locations},
		{0, 583, michaelaTimer(3, 0, uint32(now.Unix()), seconds)},
	}
	if mode == "hard" || mode == "heroes" {
		// No previous party marker may select an island at startup.
		reset := make([]byte, 24)
		for i := 0; i < 20; i++ {
			reset[i] = 0xff
		}
		out = append(out, RaidPacket{0, 2792, reset}, RaidPacket{0, 583, michaelaTimer(5001, 0, uint32(now.Unix()), 120)})
	}
	return out, nil
}

// DiregieNativeBootstrapR1780 has three initial object instances and 68
// locations. Keep its trailing data words separate from record strides.
func diregieOpeningBoard() (objects, islands, locations []byte) {
	return diregieInitialBoard("normal", 10000)
}

func diregieInitialBoard(mode string, maxHP uint32) (objects, islands, locations []byte) {
	spawns := diregieOpeningObjects(mode)
	objects = diregieObjects(spawns, false)
	islands = diregieObjectHP(spawns, maxHP)
	owners := make(map[uint32]uint32, len(spawns))
	for _, s := range spawns {
		owners[s.node] = s.instance
	}
	// The middle column of each 14-byte location is a u16, not a u32.
	type span struct{ first, last, pad uint32 }
	spans := []span{
		{0, 0, 0}, {2, 4, 1}, {14, 19, 1}, {26, 31, 1}, {41, 43, 1},
		{45, 47, 0}, {48, 50, 1}, {53, 53, 0}, {57, 59, 0}, {60, 62, 1},
		{64, 66, 0}, {69, 71, 0}, {72, 74, 1}, {75, 82, 0}, {84, 86, 1},
		{88, 90, 0}, {92, 94, 0}, {96, 98, 1}, {101, 101, 0}, {104, 106, 0}, {108, 110, 1},
	}
	if mode == "hard" || mode == "heroes" {
		// 56.7.15 [LOCATION INFO] has 79 distinct entries in these two
		// variants, including shared HP (8) and the three finale gates (5-7).
		spans = []span{
			{0, 0, 0}, {2, 8, 0}, {14, 19, 0}, {26, 31, 0}, {38, 38, 0}, {41, 50, 0},
			{53, 53, 0}, {57, 62, 0}, {64, 66, 0}, {69, 82, 0}, {84, 86, 0},
			{88, 90, 0}, {92, 94, 0}, {96, 98, 0}, {104, 106, 0}, {108, 116, 0},
		}
	}
	locations = make([]byte, 4, 8+14*79)
	for _, s := range spans {
		for node := s.first; node <= s.last; node++ {
			locations = appendDiregieLocation(locations, node, uint16(s.pad), owners[node])
		}
	}
	binary.LittleEndian.PutUint32(locations, uint32((len(locations)-4)/14))
	return objects, islands, append(locations, 0, 0, 0, 0)
}
