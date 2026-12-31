package gamewire

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestDecodeMichaelaStart(t *testing.T) {
	p := make([]byte, 16)
	p[2] = 1
	if r, err := DecodeMichaelaStart(p); err != nil || r.Action != 1 {
		t.Fatal(r, err)
	}
	copy(p, []byte{0xa8, 1, 2, 0, 0, 0, 1})
	if r, err := DecodeMichaelaStart(p); err != nil || r != (MichaelaStartRequest{0xa8, 1, 2, 1}) {
		t.Fatal(r, err)
	}
	for _, bad := range [][]byte{nil, p[:7], p[:15], append(bytes.Clone(p), 0), make([]byte, 16)} {
		if _, err := DecodeMichaelaStart(bad); err == nil {
			t.Fatalf("accepted malformed C2089 %x", bad)
		}
	}
	for offset, value := range map[int]byte{0: 0, 1: 2, 2: 3, 5: 1, 6: 0} {
		bad := bytes.Clone(p)
		bad[offset] = value
		if _, err := DecodeMichaelaStart(bad); err == nil {
			t.Fatalf("accepted non-start C2089 %x", bad)
		}
	}
}

func TestValidateMichaelaPartyCreate(t *testing.T) {
	p := make([]byte, 48)
	if err := ValidateMichaelaPartyCreate(p); err != nil {
		t.Fatal(err)
	}
	p[2] = 12 // 12 title bytes + 32 regular bytes + 4 filters = 48
	fields := p[18:]
	copy(fields[12:], []byte{7, 7, 7, 7})
	for _, mode := range []byte{14, 18, 19} {
		fields[9] = mode
		if err := ValidateMichaelaPartyCreate(p); err != nil {
			t.Fatal(err)
		}
	}
	fields[9] = 15
	for _, bad := range [][]byte{nil, p[:31], p[:32], p[:47], p, bytes.Repeat([]byte{255}, 48)} {
		if err := ValidateMichaelaPartyCreate(bad); err == nil {
			t.Fatalf("accepted malformed C12 %x", bad)
		}
	}
	if err := ValidateMichaelaPartyCreate(append(p, make([]byte, 16)...)); err != nil {
		t.Fatal(err)
	}
}

func TestMichaelaPartyRoster(t *testing.T) {
	// Exact 144-byte single-member N9 from DiregieNativeBootstrapR1780.
	const want = "01000f2701000248000000000000030000003131310004000000000000000000" +
		"0000000000000000000000000000000000000000000000000000000000000000" +
		"0000000000000000000000000001000100000000000000000000000000000000" +
		"0000000000000000000000000000000000000000000000000000000000000000" +
		"00010000000000bc0000000000000000"
	b, err := michaelaPartyRoster(RaidKey(1, 2, 72), 1, []byte("111"))
	if err != nil || hex.EncodeToString(b) != want {
		t.Fatalf("N9 %x, err %v", b, err)
	}
	b, err = michaelaPartyRoster(RaidKey(0x1234, 2, 80), 0x4321, []byte("party"))
	if err != nil || len(b) != 146 || !bytes.Equal(b[4:8], []byte{0x34, 0x12, 2, 80}) ||
		!bytes.Equal(b[14:23], []byte{5, 0, 0, 0, 'p', 'a', 'r', 't', 'y'}) ||
		!bytes.Equal(b[79:83], []byte{1, 0, 0x21, 0x43}) {
		t.Fatalf("variable N9 %x, err %v", b, err)
	}
}

func checkMichaelaOrder(t *testing.T, p []RaidPacket, ids ...uint16) {
	t.Helper()
	if len(p) != len(ids) {
		t.Fatalf("got %d packets, want %d", len(p), len(ids))
	}
	for i, id := range ids {
		kind := byte(0)
		if id == 658 || id == 2089 {
			kind = 1
			if !bytes.Equal(p[i].Body, []byte{1}) {
				t.Fatalf("bad ack %d: %x", id, p[i].Body)
			}
		}
		if p[i].Kind != kind || p[i].ID != id {
			t.Fatalf("packet %d: got %d/%d, want %d/%d", i, p[i].Kind, p[i].ID, kind, id)
		}
	}
}

func TestMichaelaStartPackets(t *testing.T) {
	r := raidRoster214()
	p, err := MichaelaStartPackets(r)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, p, 578, 578, 578, 574, 766, 2948, 581, 658, 2089, 9)
	for i, op := range []uint32{0, 2, 3} {
		if binary.LittleEndian.Uint32(p[i].Body[4:]) != op {
			t.Fatalf("N578/%d: %x", op, p[i].Body)
		}
	}
	if !bytes.Equal(p[1].Body[19:22], []byte{15, 1, 0}) || p[1].Body[65] != 1 ||
		!bytes.Equal(p[3].Body, []byte{1, 0, 0, 0, 0, 0, 0, 0}) || !bytes.Equal(p[4].Body, make([]byte, 4)) ||
		len(p[5].Body) != 21 || p[5].Body[4] != 4 || p[5].Body[12] != 0 || len(p[6].Body) != 0 {
		t.Fatal("missing preparation state, squad or countdown")
	}
	r.Request.Options = [6]byte{1, 0, 0, 7, 2, 0}
	r.Party = 3
	p, err = MichaelaStartPackets(r)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, p, 578, 578, 578, 574, 766, 581, 658, 2089, 9)
	if p[1].Body[65] != 3 || MichaelaStartDelay != 4*time.Second {
		t.Fatal("explicit party or countdown changed")
	}
	for _, mode := range []byte{4, 5, 6, 255} {
		r.Request.Options = [6]byte{0, 0, 0, 7, mode}
		if p, err := MichaelaStartPackets(r); err == nil || p != nil {
			t.Fatalf("started unsupported mode %d", mode)
		}
		if p, err := MichaelaWorldPackets(r, time.Unix(1800000000, 0), 100005122); err == nil || p != nil {
			t.Fatalf("sent another board for unsupported mode %d", mode)
		}
		if _, ok := r.MichaelaTarget(2, time.Unix(1800000000, 0)); ok {
			t.Fatalf("accepted location 2 for unsupported mode %d", mode)
		}
	}
}

func TestMichaelaNormalWorld(t *testing.T) {
	r := raidRoster214()
	now := time.Unix(1800000000, 0)
	p, err := MichaelaWorldPackets(r, now, 100005122)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, p, 570, 572, 571, 574, 578, 578, 578, 584, 570, 583, 2944, 2945, 2946, 2947, 2948, 583, 2781)
	u32 := binary.LittleEndian.Uint32
	if !bytes.Equal(p[0].Body, []byte{1, 0, 0, 0, 0, 0, 0, 0, 0}) ||
		u32(p[1].Body[2:]) != 100005122 || p[1].Body[1] != 30 || len(p[1].Body) != 156 ||
		!bytes.Equal(p[2].Body, []byte{0}) || !bytes.Equal(p[3].Body, []byte{2, 0, 0, 0, 0, 0, 0, 0}) ||
		!bytes.Equal(p[5].Body[19:22], []byte{15, 2, 0}) || u32(p[7].Body[1:]) != 9999 {
		t.Fatal("invalid initial board or state")
	}
	if p[8].Body[0] != 33 || u32(p[8].Body[113:]) != 983 || u32(p[8].Body[117:]) != 690000 ||
		u32(p[9].Body) != 4 || u32(p[9].Body[8:]) != 1800009999 || u32(p[9].Body[12:]) != 9999 {
		t.Fatal("invalid sanctuary or main timer")
	}
	for i, size := range []int{25, 24, 94, 25, 17} {
		b := p[10+i].Body
		count := []int{31, 11, 11, 11, 1}[i]
		if len(b) != 4+size*count || int(u32(b)) != count {
			t.Fatalf("N%d size %d count %d", 2944+i, len(b), u32(b))
		}
	}
	locations, objects := p[10].Body[4:], p[11].Body[4:]
	if u32(locations[4:]) != 0xffffffff || u32(locations[29*25:]) != 91 || u32(locations[30*25:]) != 100 {
		t.Fatal("empty or special location missing")
	}
	for i := 0; i < 11; i++ {
		object := objects[24*i:]
		location := locations[25*u32(object[12:]):]
		gauge := p[12].Body[4+94*i:]
		buff := p[13].Body[4+25*i:]
		if u32(location[4:]) != uint32(i+1) || u32(location[8:]) != 4 || u32(object) != u32(location[4:]) ||
			u32(object[8:]) != u32(gauge) || u32(buff) != u32(gauge) || binary.LittleEndian.Uint64(gauge[4:]) != 10000 {
			t.Fatalf("inconsistent object %d", i)
		}
	}
	if p[12].Body[4+84] != 0xff || p[12].Body[4+94*3+84] != 0 || p[14].Body[12] != 1 ||
		u32(p[15].Body[8:]) != 1800000150 || len(p[16].Body) != 17 || u32(p[16].Body) != 214 ||
		u32(p[16].Body[8:]) != 1 || u32(p[16].Body[13:]) != 200000 {
		t.Fatal("invalid initial gauges, chains or member location")
	}
	if b := MichaelaEntered(100005122, 0x4321); hex.EncodeToString(b) != "0102f5f50501012143" {
		t.Fatalf("post-install N571: %x", b)
	}
}

func TestMichaelaSingleWorldRotation(t *testing.T) {
	r := raidRoster214()
	r.Request.Options = [6]byte{1, 0, 0, 7, 2, 0}
	epoch := time.Date(2026, 5, 14, 6, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	const week = 7 * 24 * time.Hour
	for i, delta := range []time.Duration{-time.Nanosecond, 0, week, 2 * week, 3 * week, 4 * week} {
		p, err := MichaelaWorldPackets(r, epoch.Add(delta), 100005122)
		if err != nil {
			t.Fatal(err)
		}
		checkMichaelaOrder(t, p, 570, 572, 571, 574, 578, 578, 578, 584, 570, 583, 2944, 2945, 2946, 2947, 2781)
		u32 := binary.LittleEndian.Uint32
		dungeon := []uint32{100005229, 100005226, 100005227, 100005228, 100005229, 100005226}[i]
		save := []uint32{130, 100, 110, 120, 130, 100}[i]
		object := []uint32{351, 262, 261, 363, 351, 262}[i]
		if p[1].Body[1] != 4 || u32(p[7].Body[1:]) != 3600 || p[8].Body[0] != 5 || u32(p[8].Body[5:]) != dungeon ||
			u32(p[8].Body[37:]) != save || u32(p[10].Body[4:]) != save+4 || u32(p[10].Body[8:]) != 1 ||
			u32(p[11].Body[12:]) != object || u32(p[11].Body[16:]) != save+4 || u32(p[12].Body[8:]) != 0 ||
			p[12].Body[88] != 0xff || p[13].Body[8] != 13 || u32(p[14].Body[8:]) != 0 {
			t.Fatalf("bad dedicated route at %v", epoch.Add(delta))
		}
	}
}
