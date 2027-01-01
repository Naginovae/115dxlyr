package gamewire

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
)

func TestEmblem567ProfileWindow(t *testing.T) {
	le := binary.LittleEndian
	pet := ordinaryPetForWire(26, 81)
	pet.Space = 3
	for _, test := range []struct {
		name     string
		worn     []characters.Item
		petBytes int
	}{
		{"214", nil, 0},
		{"驭剑士", []characters.Item{{Space: 3, Slot: 12, Template: 101011322}, pet}, 4},
	} {
		original, err := UserInfoBasic565WithEquipment(3, test.name, 11, 0x31, 115, test.worn)
		if err != nil {
			t.Fatal(err)
		}
		name, _ := characters.EncodeName(test.name)
		rows := len(test.worn)
		if test.petBytes > 0 {
			rows--
		}
		start := 196 + len(name) + 35*rows
		at := start + 137 + test.petBytes
		// Include an adjacent season level and a marker after the consumed
		// segment to detect both off-by-one shifts and writes into padding.
		le.PutUint32(original[at-4:], 57)
		original[at+124] = 0x81
		before := bytes.Clone(original)
		empty, err := WithActorEmblems567(original, characters.EmblemBoard567{})
		if err != nil || !bytes.Equal(before, original) || !bytes.Equal(empty[:at], before[:at]) || !bytes.Equal(empty[at+124:], before[at+124:]) {
			t.Fatal("damaged adjacent fields", err)
		}
		for i := 0; i < 124; i++ {
			want := byte(255)
			if i < 100 && i%20 < 4 {
				want = [4]byte{byte(i / 20), 0, 1, 0}[i%20]
			}
			if empty[at+i] != want {
				t.Fatalf("tail at +%d: %x, want %x", i, empty[at+i], want)
			}
		}
		empty[at+21], empty[at+22] = 2, 7
		var board characters.EmblemBoard567
		board[1][0], board[4][5], board[5][0], board[6][1] = 490718830, 1111, 2222, 3333
		placed, err := WithActorEmblems567(empty, board)
		if err != nil {
			t.Fatal(err)
		}
		expanded, err := ActorBasic567(placed)
		if err != nil {
			t.Fatal(err)
		}
		for off, id := range map[int]uint32{24: 490718830, 104: 1111, 108: 2222, 120: 3333, 116: math.MaxUint32} {
			if le.Uint32(expanded[at+4+off:]) != id {
				t.Fatal("expanded position", off)
			}
		}
		if placed[at+21] != 2 || placed[at+22] != 7 || le.Uint32(placed[at-4:]) != 57 {
			t.Fatal("resonance or season changed")
		}
		guild := bytes.Clone(original)
		le.PutUint32(guild[start+46+test.petBytes:], 12)
		if i, e := ActorEmblemOffset567(guild); e != nil || i != at+12 {
			t.Fatal(i, e)
		}
		le.PutUint32(guild[start+46+test.petBytes:], 64)
		if _, e := ActorEmblemOffset567(guild); e == nil {
			t.Fatal("oversized guild")
		}
		bad := bytes.Clone(original)
		le.PutUint32(bad[start+35:], 31)
		if _, e := ActorEmblemOffset567(bad); e == nil {
			t.Fatal("oversized pet")
		}
	}
}

func TestEmblem567Request(t *testing.T) {
	le := binary.LittleEndian
	p := make([]byte, 32)
	le.PutUint32(p[1:], 1)
	le.PutUint32(p[5:], 289)
	le.PutUint32(p[9:], 490718830)
	le.PutUint32(p[17:], math.MaxUint32)
	r, err := DecodeEmblem567(p)
	if err != nil || r.Previous != 0 || r.Template != 490718830 || r.Group != 1 || r.BagSlot != 289 {
		t.Fatal(r, err)
	}
	b := EmblemReply567(r, true)
	if len(b) != 24 || b[0] != 1 || le.Uint32(b[5:]) != 2 || le.Uint32(b[9:]) != 0 || le.Uint32(b[13:]) != 490718830 || !bytes.Equal(b[17:], make([]byte, 7)) {
		t.Fatalf("reply %x", b)
	}
	for _, change := range []struct {
		at    int
		value uint32
	}{{0, 1}, {1, 7}, {5, 288}, {5, 361}, {5, math.MaxUint32}, {9, 0}, {9, math.MaxUint32}, {13, 4}, {17, 490718830}, {21, 1}, {28, 1}} {
		q := bytes.Clone(p)
		le.PutUint32(q[change.at:], change.value)
		if _, err = DecodeEmblem567(q); err == nil {
			t.Fatal("accepted invalid request", change)
		}
	}
	if _, err = DecodeEmblem567(p[:31]); err == nil {
		t.Fatal("short request accepted")
	}
	le.PutUint32(p[5:], math.MaxUint32)
	le.PutUint32(p[9:], math.MaxUint32)
	if _, err = DecodeEmblem567(p); err == nil {
		t.Fatal("empty remove")
	}
	le.PutUint32(p[17:], 490718830)
	r, err = DecodeEmblem567(p)
	if err != nil {
		t.Fatal(err)
	}
	if b = EmblemReply567(r, true); b[5] != 1 || le.Uint32(b[13:]) != math.MaxUint32 {
		t.Fatal(b)
	}
	if b = EmblemReply567(r, false); len(b) != 24 || b[0] != 0 || le.Uint16(b[1:]) != 19 {
		t.Fatal(b)
	}
}

func TestEmblem567ObservedProfiles(t *testing.T) {
	paths := os.Getenv("DNF_TEST_OATH_ACTORS")
	if paths == "" {
		t.Skip("set DNF_TEST_OATH_ACTORS to the 56.7 mode-0 packet paths")
	}
	season := oathSeasonFixture567(t)
	for _, path := range filepath.SplitList(paths) {
		wire, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(wire) < 889 || wire[0] != 0 || binary.LittleEndian.Uint16(wire[187:]) != 3 {
			t.Fatal("wrong profile fixture")
		}
		n := int(wire[211])
		if n != 24 && n != 25 {
			t.Fatal("wrong appearance count")
		}
		base := append(bytes.Clone(wire[:183]), wire[187:]...)
		base, err = WithOathSeason567(base, season)
		if err != nil {
			t.Fatal(err)
		}
		var board characters.EmblemBoard567
		board[1][0] = 490718830
		base, err = WithActorEmblems567(base, board)
		if err != nil {
			t.Fatal(err)
		}
		converted, err := ActorBasic567(base)
		if err != nil {
			t.Fatal(err)
		}
		at := 200 + 12 + n*35 + 137
		if converted[at-4] != 1 || !bytes.Equal(wire[:at-4], converted[:at-4]) || !bytes.Equal(wire[at+124:], converted[at+124:]) {
			t.Fatal("other profile fields changed")
		}
		if binary.LittleEndian.Uint32(converted[at+24:]) != 490718830 || binary.LittleEndian.Uint32(converted[at+28:]) != math.MaxUint32 {
			t.Fatal("observed group 1 mismatch")
		}
	}
}

func TestActorSymbols567PreserveStarSocketRows(t *testing.T) {
	b, e := UserInfoBasic565WithEquipment(3, "test", 11, 0x31, 115, nil)
	if e != nil {
		t.Fatal(e)
	}
	var board characters.EmblemBoard567
	board[0][0] = 123456
	board[4][5] = 987654
	board[6][1] = 111
	b, e = WithActorEmblems567(b, board)
	if e != nil {
		t.Fatal(e)
	}
	at, e := ActorEmblemOffset567(b)
	if e != nil {
		t.Fatal(e)
	}
	var symbols [15]byte
	for i := 0; i < 5; i++ {
		symbols[i*3] = byte(i)
		symbols[i*3+1] = 3
		symbols[i*3+2] = 1
	}
	out, e := WithActorSymbols567(b, symbols)
	if e != nil {
		t.Fatal(e)
	}
	for i := range b {
		if i >= at && i < at+100 && (i-at)%20 < 3 {
			continue
		}
		if out[i] != b[i] {
			t.Fatal("unrelated actor bytes changed", i)
		}
	}
	for i := 0; i < 5; i++ {
		if out[at+20*i+1] != 3 || out[at+20*i+2] != 1 {
			t.Fatal("not max grade", i)
		}
	}
}
