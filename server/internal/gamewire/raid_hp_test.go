package gamewire

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestRaidCreateHPScaling(t *testing.T) {
	for _, tc := range []struct {
		raid        byte
		bonus, want uint32
	}{
		{15, 0, 100}, {14, 50, 150}, {15, 150, 250}, {14, 500, 600},
		{15, 501, 600}, {14, ^uint32(0), 600}, {13, 500, 100},
	} {
		p := make([]byte, 32)
		p[0], p[1], p[5] = tc.raid, 1, 'A'
		binary.LittleEndian.PutUint32(p[12:], tc.bonus)
		req, err := DecodeRaidCreate(p)
		if err != nil || req.Filter != tc.bonus || req.HPScalePercent() != tc.want {
			t.Fatalf("raid %d bonus %d: %+v %v", tc.raid, tc.bonus, req, err)
		}
	}
}

func TestMichaelaBoardHPScaling(t *testing.T) {
	r := raidRoster214()
	r.Request.Filter = 150
	for mode := byte(0); mode <= 4; mode++ {
		r.Request.Options[4] = mode
		packets, err := MichaelaWorldPackets(r, time.Unix(1800000000, 0), 100005122)
		// An HP multiplier must not put Judgment on another mode's board.
		if mode == 4 {
			if err == nil || len(packets) != 0 {
				t.Fatal("judgment received another mode's scaled board")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		want := uint64(25000)
		if mode == 2 {
			want = 0 // weekly single-node sentinel
		}
		found := false
		for _, p := range packets {
			if p.ID != 2946 {
				continue
			}
			for i := 0; i < int(binary.LittleEndian.Uint32(p.Body)); i++ {
				found = true
				if got := binary.LittleEndian.Uint64(p.Body[8+94*i:]); got != want {
					t.Fatalf("mode %d N2946 row %d HP=%d want %d", mode, i, got, want)
				}
			}
		}
		if !found {
			t.Fatalf("mode %d missing gauge", mode)
		}
	}
}

func TestDiregieBoardHPScaling(t *testing.T) {
	r := diregie214()
	r.Request.Options[4], r.Request.Filter = 1, 150
	now := time.Unix(1800000000, 0)
	world, err := DiregieWorldPackets(r, now)
	if err != nil {
		t.Fatal(err)
	}
	u32, u64 := binary.LittleEndian.Uint32, binary.LittleEndian.Uint64
	if world[7].ID != 2788 || u64(world[7].Body[8:]) != 25000 || u32(world[5].Body[29:]) != 25000 {
		t.Fatal("opening board HP and core symbol out of sync")
	}
	for range 2 {
		p := DiregieEnteredPackets(r, 100004683, 4, now)
		hp, sym := p[len(p)-4], p[len(p)-7]
		if hp.ID != 2788 || u64(hp.Body[8:]) != 25000 || u64(hp.Body[16:]) != 75000 ||
			sym.ID != 570 || u32(sym.Body[13:]) != 100000 {
			t.Fatal("core failed to preserve scaled base and heal on re-entry")
		}
	}
}

func TestLegionPartyHPOptions(t *testing.T) {
	for _, tc := range []struct {
		mode  byte
		tail  uint32
		extra byte
		field uint32
		want  uint16
	}{
		{38, 900, 2, 300, 900}, {38, 150, 2, 300, 200}, {38, 0, 10, 300, 300},
		{38, 0, 0, 5, 500}, {38, 1000, 0, 150, 0}, {34, 900, 2, 300, 0},
	} {
		p := make([]byte, 48)
		p[2], p[6] = 1, 'A'
		f := p[7:]
		f[0], f[9], f[29] = 4, tc.mode, tc.extra
		binary.LittleEndian.PutUint32(f[30:], tc.tail)
		binary.LittleEndian.PutUint32(f[20:], tc.field)
		req, err := DecodeLegionParty(p)
		if err != nil || req.ExtraHPPercent != tc.want {
			t.Fatalf("%+v => %+v %v", tc, req, err)
		}
	}
}
