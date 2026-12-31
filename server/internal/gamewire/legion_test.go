package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func TestLegionPartyRoutes(t *testing.T) {
	key := RaidKey(324, 2, 62)
	for i, mode := range []byte{11, 13, 16, 24, 25, 34, 38} {
		p := make([]byte, 48)
		p[2] = 3
		copy(p[6:], "214")
		p[9], p[18], p[33], p[37] = 4, mode, 8, 2
		req, err := DecodeLegionParty(p)
		route := []byte{23, 28, 36, 39, 39, 48, 91}[i]
		if err != nil || req.Route != route || req.Content != uint16(101+i) || req.Selection != 8 || req.Variant != 2 {
			t.Fatalf("mode %d got %+v, %v", mode, req, err)
		}
		out, err := LegionPartyPacketsWithCounters(key, 2, p, 1, 3)
		if err != nil || len(out) != 2 || out[0].ID != 9 || out[1].ID != 12 || out[1].Kind != 1 {
			t.Fatalf("invalid party sequence %v, %v", out, err)
		}
		b := out[0].Body
		if len(b) != 147 || !bytes.Equal(b[4:8], []byte{68, 1, 2, 62}) || string(b[18:21]) != "214" || b[22] != 4 || b[31] != mode ||
			b[64] != 8 || b[68] != 2 || b[77] != 1 || b[79] != 2 || b[119] != mode || b[133] != route || b[134] != 1 || b[139] != 1 || b[141] != 3 {
			t.Fatalf("mode %d N9 offsets: %x", mode, b)
		}
	}
	for _, p := range [][]byte{nil, make([]byte, 16), make([]byte, 48), bytes.Repeat([]byte{255}, 64)} {
		if _, err := DecodeLegionParty(p); err == nil {
			t.Fatal("accepted invalid C12")
		}
	}
}

func TestLegionCommandExtents(t *testing.T) {
	for id, size := range map[uint16]int{2043: 8, 2044: 16, 2045: 16, 2046: 16, 2047: 16, 2059: 8, 2062: 48, 2080: 8, 2143: 8, 2227: 8, 2291: 16, 2292: 8, 2294: 0, 2355: 16, 2356: 16} {
		if _, err := DecodeLegionCommand(id, make([]byte, size)); err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeLegionCommand(id, make([]byte, size+1)); err == nil {
			t.Fatalf("C%d accepted wrong extent", id)
		}
	}
	command, err := DecodeLegionCommand(2143, []byte{9, 1, 0, 0, 0, 255, 255, 0})
	if err != nil || command.First != 1 || command.Second != -1 {
		t.Fatal(command, err)
	}
	response := LegionSelectionResponse(2143, command, 123456)
	if len(response.Body) != 20 || response.Body[5] != 255 || binary.LittleEndian.Uint32(response.Body[12:]) != 123456 {
		t.Fatal(response)
	}
}

func TestLegionStateLayouts(t *testing.T) {
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	for i, id := range []uint16{2255, 2314, 2467, 2563, 2565, 2655, 2864} {
		s := LegionState{Content: uint16(101 + i), Status: 2, Choice: 1, Stages: []LegionStage{{Index: 3, Dungeon: 100001}}, Role: 2, Submode: 1, RelicMask: 4}
		if s.Content < 105 {
			s.Offers = []LegionOffer{{ID: 13, Fixed: 5, Value: 75, Grade: 3}}
		}
		p, err := s.Packet()
		if err != nil || p.ID != id || len(p.Body) != []int{79, 107, 133, 125, 54, 86, 206}[i] {
			t.Fatal(p, err)
		}
		b := p.Body
		stage := []int{19, 23, 23, 19, 18, 23, 29}[i]
		if b[stage] != 3 || u32(b[stage+4:]) != 0 {
			t.Fatalf("N%d stage %x", id, b)
		}
		if s.Content >= 104 && (u32(b[stage+8:]) != 100001 || b[stage+12] != 255 || u32(b[stage+16:]) != ^uint32(0)) {
			t.Fatalf("N%d incomplete stage or padding", id)
		}
		if s.Content <= 104 {
			pos := []int{51, 63, 89, 85}[i]
			grade := pos + 6
			if s.Content == 101 {
				grade -= 2
			}
			if u16(b[pos:]) != 13 || u16(b[grade-2:]) != 75 || u16(b[grade:]) != 3 {
				t.Fatalf("N%d card offsets", id)
			}
		}
		if s.Content == 106 && (b[85] != 1 || u32(b[77:]) != 4) {
			t.Fatal("Venus submode/relic")
		}
		if s.Content == 107 && (u16(b) != 107 || u32(b[25:]) != 107 || u32(b[109:]) != 2 || b[125] != 1) {
			t.Fatal("Apocalypse header/role")
		}
		s.Status = 1
		if p, err = s.Packet(); err != nil || p.Body[stage] != 255 {
			t.Fatal("countdown exposed active stage", p, err)
		}
		closed := LegionClosedPacket(s.Content)
		if closed.ID != id || closed.Body[stage] != 255 {
			t.Fatal("disband exposed active stage", closed)
		}
	}
	if _, err := (LegionState{Content: 103, Offers: make([]LegionOffer, 5)}).Packet(); err == nil {
		t.Fatal("oversized card array accepted")
	}
}

func TestLegionSoloRewardRows(t *testing.T) {
	out, err := LegionRewardPackets(10338472, 1, 2450*time.Millisecond, false)
	if err != nil || len(out) != 2 || out[0].ID != 2252 || out[1].ID != 2253 {
		t.Fatal(err)
	}
	base, op := out[0].Body, out[1].Body
	if len(base) != 8412 || len(op) != 2405 || binary.LittleEndian.Uint32(base[2240:]) != 10338472 || base[2244] != 1 || binary.LittleEndian.Uint64(base[8400:]) != 2450 || base[8408] != 0 || op[0] != 0 {
		t.Fatal("bad basic reward")
	}
	out, err = LegionRewardPackets(0, 0, 0, false)
	if err != nil || out[0].Body[8408] != 1 || out[1].Body[2401] != 1 {
		t.Fatal("missing exhausted seat flag")
	}
	items := make([]LegionReward, 50)
	for i := range items {
		items[i] = LegionReward{uint32(i + 1), 1}
	}
	out, err = LegionRewardRows(items[:37], time.Second, true)
	if err != nil {
		t.Fatal(err)
	}
	b := out[0].Body
	u32 := binary.LittleEndian.Uint32
	if u32(b) != 36 || u32(b[40:]) != 37 || u32(b[2240+44*34:]) != 35 || u32(b[2240+44*35:]) != 0 || u32(b[14*40:]) != 0 {
		t.Fatal("reward overflow affected another seat")
	}
	if _, err = LegionRewardRows(items, time.Second, true); err == nil {
		t.Fatal("oversized solo result")
	}
}
