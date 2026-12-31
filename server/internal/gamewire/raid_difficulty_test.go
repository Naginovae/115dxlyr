package gamewire

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestRaidDifficultySelector(t *testing.T) {
	for _, tc := range []struct {
		id   byte
		opt  [6]byte
		want string
	}{
		{3, [6]byte{1, 1}, "single"},
		{6, [6]byte{1, 1, 3}, "apc"},
		{7, [6]byte{0, 0, 0, 7, 3}, "normal"},
		{8, [6]byte{0, 1}, "hard"},
		{11, [6]byte{0, 1, 0, 7, 1}, "hard"},
		{12, [6]byte{1, 1, 0, 7, 3}, "match"},
		{12, [6]byte{1, 1, 0, 7, 2}, "hard"},
		{13, [6]byte{0, 1}, ""},
		{14, [6]byte{0, 2}, "heroes"},
		{14, [6]byte{0, 0, 0, 7, 4}, "heroes"},
		{14, [6]byte{1, 0, 0, 7, 3}, "match"},
		{15, [6]byte{0, 1}, "hard"},
		{15, [6]byte{0, 0, 0, 7, 0, 0}, "normal"},
		{15, [6]byte{0, 1, 0, 7, 1, 0}, "hard"},
		{15, [6]byte{0, 0, 0, 7, 4, 0}, "heroes"},
		{15, [6]byte{0, 1, 0, 7, 4, 0}, ""},
		{15, [6]byte{0, 0, 0, 7, 7, 0}, ""},
		{15, [6]byte{0, 0, 0, 7, 14, 0}, ""},
		{15, [6]byte{1, 0, 0, 7, 2}, "single"},
		{15, [6]byte{0, 0, 0, 7, 5}, ""},
		{255, [6]byte{}, ""},
	} {
		r := RaidCreateRequest{Raid: tc.id, Options: tc.opt}
		if got := r.Difficulty(); got != tc.want {
			t.Errorf("%d %v: got %q want %q", tc.id, tc.opt, got, tc.want)
		}
	}
}

func TestMichaelaDifficultyBoards(t *testing.T) {
	now := time.Unix(1800000000, 0)
	u32 := binary.LittleEndian.Uint32
	for _, tc := range []struct {
		mode      byte
		count     byte
		locations uint32
		seconds   uint32
		targets   map[uint32]uint32
		locked    []uint32
	}{
		{1, 21, 31, 9999, map[uint32]uint32{2: 144, 24: 142, 22: 143, 3: 137, 12: 138, 11: 139, 20: 140}, []uint32{7, 101}},
		{3, 13, 7, 3600, map[uint32]uint32{101: 126, 102: 127, 103: 128}, []uint32{111, 112, 113, 2, 7}},
	} {
		r := raidRoster214()
		r.Request.Options = [6]byte{0, 0, 0, 7, tc.mode}
		p, err := MichaelaWorldPackets(r, now, 100005122)
		if err != nil {
			t.Fatal(err)
		}
		if p[1].ID != 572 || p[1].Body[1] != tc.count || p[7].ID != 584 || u32(p[7].Body[1:]) != tc.seconds ||
			p[10].ID != 2944 || u32(p[10].Body) != tc.locations || u32(p[11].Body) != 7 {
			t.Fatalf("wrong world for mode %d", tc.mode)
		}
		for location, suffix := range tc.targets {
			id, ok := r.MichaelaTarget(location, now)
			if !ok || id != 100005000+suffix {
				t.Fatalf("mode %d, location %d gave %d", tc.mode, location, id)
			}
		}
		for _, location := range tc.locked {
			if _, ok := r.MichaelaTarget(location, now); ok {
				t.Fatalf("admitted %d in mode %d", location, tc.mode)
			}
		}
		if tc.mode == 3 {
			for i := 0; i < 7; i++ {
				want := byte(0)
				if i >= 3 {
					want = 2
				}
				if p[10].Body[12+25*i] != want || p[12].Body[4+93+94*i] != want/2 {
					t.Fatalf("bad lock at %d", i)
				}
			}
		} else {
			syms := p[8].Body
			found := map[uint32]uint32{}
			for i := 1; i < len(syms); i += 8 {
				found[u32(syms[i:])] = u32(syms[i+4:])
			}
			if found[102] != 2 || found[104] != 7500 || found[977] != 21 || found[983] != 330000 {
				t.Fatal(found)
			}
		}
	}
}
