package gamewire

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"testing"
	"time"
)

func soloTestRoster(id byte) RaidRoster {
	r := diregie214()
	r.Request.Raid = id
	return r
}

func soloTestIDs(p []RaidPacket) []uint16 {
	ids := make([]uint16, len(p))
	for i, row := range p {
		ids[i] = row.ID
	}
	return ids
}

func TestLegacySoloStart(t *testing.T) {
	for _, tc := range []struct {
		id      byte
		delay   time.Duration
		packets []uint16
	}{
		{2, 3, []uint16{1511, 581, 658}},
		{3, 15, []uint16{2343, 2344, 574, 581, 2089}},
		{6, 3, []uint16{2343, 2344, 574, 581, 2089}},
		{7, 3, []uint16{2343, 2344, 574, 581, 2089}},
		{8, 3, []uint16{2343, 2344, 578, 574, 581, 2089}},
		{11, 3, []uint16{2343, 2344, 578, 574, 581, 2518, 2089}},
		{12, 5, []uint16{2343, 2344, 578, 574, 581, 2089}},
	} {
		r := soloTestRoster(tc.id)
		out, err := LegacyStartPackets(r, 1)
		if err != nil || !slices.Equal(soloTestIDs(out), tc.packets) || LegacyStartDelay(tc.id) != tc.delay*time.Second {
			t.Fatalf("raid %d: %v %v", tc.id, soloTestIDs(out), err)
		}
		for i, p := range out {
			if (i == len(out)-1) != (p.Kind == 1) {
				t.Fatal("invalid acknowledgement placement", tc.id, i)
			}
			switch p.ID {
			case 2089, 658:
				if !bytes.Equal(p.Body, []byte{1}) {
					t.Fatal("invalid raid acknowledgement")
				}
			case 574:
				if !bytes.Equal(p.Body, []byte{1, 255}) {
					t.Fatal("unexpected countdown state")
				}
			case 1511:
				if !bytes.Equal(p.Body, []byte{1, 0, 0}) {
					t.Fatal("unexpected Fiend War state")
				}
			case 2343, 2344:
				if len(p.Body) != 170 || p.Body[9] != 2 || p.Body[169] != 1 {
					t.Fatal("invalid solo ballot")
				}
			case 2518:
				if len(p.Body) != 96 || binary.LittleEndian.Uint32(p.Body) != 2 || p.Body[95] != 255 {
					t.Fatal("invalid Mist choices")
				}
			}
		}
		if r.State != 0 || r.Party != 0 {
			t.Fatal("start changed input")
		}
	}
}

func TestLegacySoloWorld(t *testing.T) {
	now := time.Unix(1798510564, 200000000)
	for _, tc := range []struct {
		id, phase byte
		clock     uint32
		timers    int
	}{
		{2, 0, 3600, 0}, {3, 0, 3600, 0}, {6, 0, 2400, 0}, {7, 0, 1800, 1}, {8, 0, 0, 4}, {11, 0, 1200, 0}, {12, 0, 0, 1},
	} {
		r := soloTestRoster(tc.id)
		out, err := LegacyWorldPackets(r, now)
		if err != nil || len(out) < 2 || out[0].ID != 578 || out[0].Body[20] != 2 || out[0].Body[21] != tc.phase {
			t.Fatalf("world %d: %v %v", tc.id, soloTestIDs(out), err)
		}
		var timers int
		var clock uint32
		u32 := binary.LittleEndian.Uint32
		for _, p := range out {
			b := p.Body
			if p.Kind != 0 || len(b) == 0 {
				t.Fatalf("unexpected notification %d", p.ID)
			}
			switch p.ID {
			case 570:
				if len(b) != 1+8*int(b[0]) {
					t.Fatal("bad symbols")
				}
			case 572:
				if len(b) != 6+5*int(b[1]) || b[0] != tc.phase || u32(b[len(b)-4:]) != 0 {
					t.Fatal("bad board", tc.id)
				}
			case 574:
				if !bytes.Equal(b, []byte{2, tc.phase}) {
					t.Fatal("bad world state")
				}
			case 583:
				timers++
				if len(b) != 16 || u32(b[8:]) != uint32(now.Unix())+1+u32(b[12:]) {
					t.Fatal("bad deadline", tc.id)
				}
			case 584:
				if len(b) != 9 || b[0] != 0 {
					t.Fatal("bad clock")
				}
				clock = u32(b[1:])
			case 1513:
				if len(b) != 14 || b[5] != 2 || u32(b[6:]) != uint32(r.Actor) {
					t.Fatal("bad Fiend user")
				}
			case 2286:
				if len(b) != 1+19*102 || b[0] != 102 {
					t.Fatal("bad Bakal portraits")
				}
			case 2685:
				if len(b) != 4+20*49 || u32(b) != 49 || b[4] != 100 || b[len(b)-20] != 166 {
					t.Fatal("bad Nabel grid")
				}
			case 2688:
				if len(b) != 57 || b[1] != 1 || b[5] != 5 {
					t.Fatal("bad Nabel party")
				}
			}
		}
		if clock != tc.clock || timers != tc.timers {
			t.Fatal("wrong clock/timer count", tc.id, clock, timers)
		}
	}
}

func TestLegacyMistHard(t *testing.T) {
	raw, _ := hex.DecodeString("0b03000000323134000100070100000000000000000000000000000000000000")
	req, err := DecodeRaidCreate(raw)
	if err != nil {
		t.Fatal(err)
	}
	r := soloTestRoster(11)
	r.Request = req
	if _, err := LegacyStartPackets(r, 1); err != nil {
		t.Fatal(err)
	}
	out, err := LegacyWorldPackets(r, time.Unix(1798510564, 0))
	if err != nil || len(out) != 8 || out[2].ID != 584 || binary.LittleEndian.Uint32(out[2].Body[1:]) != 600 {
		t.Fatal("incorrect hard-mode world", soloTestIDs(out), err)
	}
	syms := out[6].Body
	if out[6].ID != 570 || binary.LittleEndian.Uint32(syms[len(syms)-8:]) != 1017 {
		t.Fatal("missing hard-mode Mu symbols")
	}
	r.Party = 4
	if _, err := LegacyStartPackets(r, 1); err == nil {
		t.Fatal("hard-mode Mist accepted party four")
	}
}

func TestLegacySoloParty(t *testing.T) {
	r := soloTestRoster(12)
	r.Party = 3
	out, err := LegacyPartyPackets(r, nil)
	if err != nil || len(out) != 1 || out[0].ID != 9 || len(out[0].Body) != 140 {
		t.Fatal("automatic party missing", err)
	}
	if b := out[0].Body; string(b[18:27]) != "Party : 3" || b[28] != 4 || b[83] != 1 || binary.LittleEndian.Uint16(b[85:]) != r.Actor {
		t.Fatalf("bad party %x", b)
	}
	req := make([]byte, 48)
	req[2], req[6], req[7] = 1, 'X', 8
	req[7+9] = 14
	copy(req[7+12:], []byte{7, 7, 7, 7})
	binary.LittleEndian.PutUint32(req[7+20:], 1234)
	out, err = LegacyPartyPackets(r, req)
	if err != nil || len(out) != 2 || out[1].Kind != 1 || out[1].ID != 12 {
		t.Fatal("no C12 acknowledgement", err)
	}
	if b := out[0].Body[19:]; b[1] != 4 || b[10] != 14 || b[98] != 14 || b[30] != 7 || b[31] != 0 || binary.LittleEndian.Uint32(b[43:]) != 1234 {
		t.Fatalf("bad C12 fields %x", b)
	}
	if _, err := LegacyPartyPackets(r, req[:47]); err == nil {
		t.Fatal("accepted truncated C12")
	}
}

func TestSoloEntered(t *testing.T) {
	for _, tc := range []struct {
		id      byte
		dungeon uint32
		ids     []uint16
	}{
		{2, 291100340, []uint16{1513}}, {2, 291100339, []uint16{1513}},
		{3, 4988, []uint16{571, 571, 572}}, {3, 4999, []uint16{578, 570, 570, 574, 571, 571, 572}},
		{6, 100000236, []uint16{571, 572}}, {6, 100000261, []uint16{578, 570, 570, 574, 584, 571, 572}},
		{6, 100000269, []uint16{570, 571, 572}}, {7, 100000608, []uint16{578, 570, 570, 574, 584, 571, 572}},
		{7, 100000610, []uint16{571, 572}}, {11, 100003665, []uint16{570, 572}},
		{11, 100003664, []uint16{570, 572}}, {11, 100003684, []uint16{570, 572}},
		{8, 100003149, []uint16{570, 2285}}, {11, 100003660, []uint16{572}}, {12, 100004112, []uint16{2688}},
		{14, 100004613, nil},
	} {
		out := SoloEnteredPackets(soloTestRoster(tc.id), tc.dungeon)
		if !slices.Equal(soloTestIDs(out), tc.ids) {
			t.Fatal(tc, soloTestIDs(out))
		}
		for _, p := range out {
			b := p.Body
			switch p.ID {
			case 1513:
				if tc.dungeon == 291100339 && b[5] != 31 || tc.dungeon == 291100340 && b[5] != 6 {
					t.Fatal("Fiend area")
				}
			case 571:
				if b[0] == 2 && (len(b) != 17 || b[5] != 0 || b[13] != 2 || b[15] != 2) {
					t.Fatal("members", b)
				}
			case 572:
				if binary.LittleEndian.Uint32(b[len(b)-4:]) != tc.dungeon {
					t.Fatal("wrong current dungeon")
				}
			case 2285:
				if len(b) != 173 || b[5] != 24 || b[9] != 8 || b[13] != 25 {
					t.Fatal("bad Bakal location")
				}
			}
		}
	}
}

func TestSoloBakalLocations(t *testing.T) {
	r := soloTestRoster(8)
	for index, loc := range []byte{24, 26, 12, 40, 2, 7, 28, 25, 23, 47, 35, 19, 8, 48, 14, 42} {
		d := uint32(100003149 + index)
		out := SoloEnteredPackets(r, d)
		if len(out) == 0 || out[len(out)-1].ID != 2285 || out[len(out)-1].Body[5] != loc {
			t.Fatalf("wrong Bakal location for %d: %v", d, soloTestIDs(out))
		}
	}
}

func TestSoloVictory(t *testing.T) {
	for _, id := range []byte{2, 3, 6, 7, 8, 11, 12, 13, 14, 15} {
		out := SoloVictoryPackets(soloTestRoster(id), 187*time.Second)
		if len(out) < 3 || out[0].ID != 588 || len(out[0].Body) != 10 || out[0].Body[0] != 2 || binary.LittleEndian.Uint32(out[0].Body[2:]) != 187 {
			t.Fatal("bad report", id)
		}
		phase := byte(0)
		if id == 3 || id == 6 || id == 7 {
			phase = 1
		}
		if out[0].Body[1] != phase || (out[0].Body[9] == 1) != (id == 11 || id == 13 || id == 15) {
			t.Fatal("bad result dialect", id)
		}
		var states []byte
		for _, p := range out {
			if p.ID == 574 {
				if (len(p.Body) == 8) != (id >= 14) || p.Body[1] != phase {
					t.Fatal("bad state encoding", id)
				}
				states = append(states, p.Body[0])
			}
		}
		want := []byte{3, 4, 6}
		if id == 8 || id == 12 {
			want = []byte{3, 6, 4}
		}
		if id >= 14 {
			want = []byte{4, 6}
		}
		if !bytes.Equal(states, want) {
			t.Fatal("bad results order", id, states)
		}
		if id == 15 && out[len(out)-1].ID != 2952 {
			t.Fatal("missing Michaela completion")
		}
		if id == 2 && !slices.Equal(soloTestIDs(out), []uint16{588, 574, 1511, 574, 574, 1511}) {
			t.Fatal("unexpected Fiend result")
		}
	}
}

func TestLegacySoloBadInput(t *testing.T) {
	for _, id := range []byte{0, 1, 4, 5, 9, 10, 13, 14, 15} {
		if out, err := LegacyStartPackets(soloTestRoster(id), 1); err == nil || len(out) > 0 {
			t.Fatal("unexpected legacy raid", id)
		}
	}
	r := soloTestRoster(3)
	if _, err := LegacyWorldPackets(r, time.Unix(-1, 0)); err == nil {
		t.Fatal("invalid time")
	}
	r.Request.Options[0], r.Request.Options[2] = 1, 3
	if _, err := LegacyStartPackets(r, 1); err == nil {
		t.Fatal("accepted APC mode on Prey")
	}
}
