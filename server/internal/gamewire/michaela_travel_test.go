package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func TestDecodeMichaelaLocation(t *testing.T) {
	for _, size := range []int{8, 16} {
		p := make([]byte, size)
		p[0] = 7
		if loc, err := DecodeMichaelaLocation(p); err != nil || loc != 7 {
			t.Fatalf("compact location %d, err %v", loc, err)
		}
		binary.LittleEndian.PutUint32(p[1:], 134)
		if loc, err := DecodeMichaelaLocation(p); err != nil || loc != 134 {
			t.Fatalf("prefixed location %d, err %v", loc, err)
		}
		binary.LittleEndian.PutUint32(p[1:], 0xffffffff)
		if _, err := DecodeMichaelaLocation(p); err == nil {
			t.Fatal("negative prefixed location fell back to first byte")
		}
	}
	p := make([]byte, 17)
	p[0], p[13] = 1, 2
	for _, bad := range [][]byte{nil, p[:7], p[:9], p[:15], p[:16], p, make([]byte, 8)} {
		if _, err := DecodeMichaelaLocation(bad); err == nil {
			t.Fatalf("accepted invalid C2367 %x", bad)
		}
	}
}

func TestMichaelaTravelTargets(t *testing.T) {
	epoch := time.Date(2026, 5, 13, 22, 0, 0, 0, time.UTC)
	normal := map[uint32]uint32{
		2: 100005134, 4: 100005126, 5: 100005131, 7: 100005135, 9: 100005127,
		10: 100005132, 13: 100005129, 14: 100005133, 16: 100005136, 18: 100005128, 19: 100005130,
	}
	for i := uint32(0); i <= 255; i++ {
		got, ok := MichaelaTarget(i, false, epoch)
		if want, exists := normal[i]; ok != exists || got != want {
			t.Errorf("normal location %d got (%d, %t), want (%d, %t)", i, got, ok, want, exists)
		}
		for w := uint32(0); w < 4; w++ {
			now := epoch.Add(time.Duration(w) * 7 * 24 * time.Hour)
			got, ok = MichaelaTarget(i, true, now)
			first := 100 + 10*w
			allowed := i >= first && i <= first+4
			if ok != allowed || ok && got != 100005226+w || !ok && got != 0 {
				t.Errorf("week %d location %d got (%d, %t)", w, i, got, ok)
			}
		}
	}
	for _, id := range []uint32{100005137, 100005156, 100005226, 0xffffffff} {
		for _, single := range []bool{false, true} {
			if _, ok := MichaelaTarget(id, single, epoch); ok {
				t.Fatalf("accepted dungeon ID %d as location", id)
			}
		}
	}
}

func michaelaTravelScene(actor uint16, dungeon uint32) []RaidPacket {
	state := RaidPacket{0, 3, []byte{1, byte(actor), byte(actor >> 8), 1}}
	return []RaidPacket{
		{0, 23, UserArea(actor, 244, 255, 500, 250)}, {0, 26, []byte{0}}, {0, 27, make([]byte, 45)}, state,
		{0, 28, binary.LittleEndian.AppendUint32(nil, dungeon)}, {0, 29, []byte{0, 0}}, state,
	}
}

func checkMichaelaTravel(t *testing.T, p []RaidPacket, ids ...uint16) {
	t.Helper()
	if len(p) != 1+len(ids) || p[0].Kind != 1 || p[0].ID != 2367 || !bytes.Equal(p[0].Body, []byte{1}) {
		t.Fatalf("missing C2367 ack or wrong travel count %d", len(p))
	}
	for i, id := range ids {
		if p[i+1].Kind != 0 || p[i+1].ID != id {
			t.Fatalf("packet %d got %d/%d, want N%d", i+1, p[i+1].Kind, p[i+1].ID, id)
		}
	}
}

func TestMichaelaTravelPackets(t *testing.T) {
	u32 := binary.LittleEndian.Uint32
	r := raidRoster214()
	r.State, r.Phase, r.Party = 2, 0, 3
	const home = 100005122
	for _, tc := range []struct{ dungeon, location, object, base uint32 }{
		{100005126, 4, 161, 1}, {100005135, 7, 172, 1},
		{100005226, 100, 262, 0}, {100005227, 111, 261, 0},
		{100005228, 122, 363, 0}, {100005229, 134, 351, 0},
	} {
		if tc.base == 0 {
			r.Request.Options = [6]byte{1, 0, 0, 7, 2, 0}
			r.Party = 1
		}
		scene := michaelaTravelScene(r.Actor, tc.dungeon)
		p, err := r.MichaelaTravelPackets(home, tc.dungeon, tc.location, scene, 13450*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		checkMichaelaTravel(t, p, 2781, 571, 23, 26, 27, 3, 28, 29, 3, 571, 2785, 578, 578)
		checkUpdates := func(move, old, next, rec, members []byte, from, to, prev, loc uint32) {
			t.Helper()
			if len(move) != 17 || u32(move) != uint32(r.Actor) || u32(move[4:]) != prev || u32(move[8:]) != loc || u32(move[13:]) != 200000 {
				t.Fatalf("bad N2781 %x", move)
			}
			left := MichaelaEntered(from, r.Actor)
			left[5] = 0
			if !bytes.Equal(old, left) || !bytes.Equal(next, MichaelaEntered(to, r.Actor)) {
				t.Fatalf("bad N571 pair %x %x", old, next)
			}
			if u32(rec[4:]) != 2 || u32(members[4:]) != 3 || u32(rec[len(rec)-8:]) != loc || u32(members[len(members)-13:]) != loc {
				t.Fatalf("N578 disagrees with N2781 location %d", loc)
			}
		}
		checkUpdates(p[1].Body, p[2].Body, p[10].Body, p[12].Body, p[13].Body, home, tc.dungeon, tc.base, tc.location)
		event := p[11].Body
		if len(event) != 24 || u32(event) != 1 || u32(event[4:]) != 13 || u32(event[8:]) != 0 || u32(event[12:]) != tc.object || u32(event[16:]) != 0xffffffff || u32(event[20:]) != uint32(r.Party) {
			t.Fatalf("bad N2785 %x", event)
		}
		p, err = r.MichaelaTravelPackets(tc.dungeon, home, tc.location, michaelaTravelScene(r.Actor, home), 691*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		want := []uint16{23, 26, 27, 3, 28, 29, 3, 571, 571, 2781, 578, 578}
		if tc.base != 0 {
			want = append(want, 570)
			if tick := p[len(p)-1].Body; len(tick) != 17 || tick[0] != 2 || u32(tick[1:]) != 981 || u32(tick[5:]) != 1000 || u32(tick[9:]) != 995 {
				t.Fatalf("bad sanctuary tick %x", tick)
			}
		}
		checkMichaelaTravel(t, p, want...)
		checkUpdates(p[10].Body, p[8].Body, p[9].Body, p[11].Body, p[12].Body, tc.dungeon, home, tc.location, tc.base)
	}
}

func TestMichaelaTravelRejectsWrongScene(t *testing.T) {
	const home = 100005122
	scene := michaelaTravelScene(214, 100005134)
	p, err := MichaelaTravelPackets(214, home, 100005134, 2, scene)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaTravel(t, p, 2781, 571, 23, 26, 27, 3, 28, 29, 3, 571, 2785)
	for _, test := range []struct {
		actor              uint16
		from, to, location uint32
		scene              []RaidPacket
	}{
		{0, home, 100005134, 2, scene}, {215, home, 100005134, 2, scene},
		{214, 100005126, 100005134, 2, scene}, {214, home, 100005134, 4, scene},
		{214, home, 100005126, 4, scene}, {214, home, 100005134, 2, scene[:5]},
		{214, home, 100005137, 4, michaelaTravelScene(214, 100005137)},
		{214, home, 100005226, 114, michaelaTravelScene(214, 100005226)},
	} {
		if packets, err := MichaelaTravelPackets(test.actor, test.from, test.to, test.location, test.scene); err == nil || packets != nil {
			t.Fatalf("accepted invalid change to %d at %d", test.to, test.location)
		}
	}
	r := raidRoster214()
	r.State = 2
	if _, err := r.MichaelaTravelPackets(home, 100005226, 100, michaelaTravelScene(r.Actor, 100005226), 0); err == nil {
		t.Fatal("ordinary raid accepted dedicated single route")
	}
}
