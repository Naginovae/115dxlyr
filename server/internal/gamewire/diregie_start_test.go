package gamewire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func diregie214() RaidRoster {
	return RaidRoster{
		Key: RaidKey(2, 2, 73), Actor: 2, Name: "214", Profession: 11, PackedGrowth: 0x31, Level: 115, Fame: 120760,
		Area: 2, Phase: -1, Request: RaidCreateRequest{Raid: 14, Title: []byte("214"), Options: [6]byte{0, 0, 0, 7, 0, 0}},
	}
}

func TestDiregieStartPackets(t *testing.T) {
	req, err := hex.DecodeString("80000100000001000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	r := diregie214()
	out, err := DiregieStartPackets(r, req[6])
	want := [...]uint16{578, 2343, 2344, 578, 574, 766, 581, 2789, 2089, 11, 9}
	if err != nil || len(out) != len(want) {
		t.Fatalf("start: %d, %v", len(out), err)
	}
	for i, id := range want {
		if out[i].ID != id || (out[i].Kind == 1) != (id == 2089) {
			t.Fatalf("packet %d: %v", i, out[i])
		}
	}
	if roster := out[0].Body; len(roster) != 237 || !bytes.Equal(roster, out[3].Body) ||
		!bytes.Equal(roster[19:22], []byte{14, 1, 255}) || roster[64] != 1 || roster[157] != 1 || roster[89] != 2 || roster[182] != 2 {
		t.Fatalf("invalid roster %x", roster)
	}
	vote := out[1].Body
	if len(vote) != 170 || !bytes.Equal(vote, out[2].Body) || vote[169] != 1 ||
		hex.EncodeToString(vote[:17]) != "0001000000010000000200000001000000" {
		t.Fatalf("invalid ballot %x", vote)
	}
	for i := 1; i < 20; i++ {
		if hex.EncodeToString(vote[9+8*i:17+8*i]) != "0000000003000000" {
			t.Fatalf("seat %d active", i)
		}
	}
	if hex.EncodeToString(out[4].Body) != "01000000ffffffff" || len(out[5].Body) != 4 || len(out[6].Body) != 0 ||
		!bytes.Equal(out[8].Body, []byte{1}) {
		t.Fatal("invalid state or acknowledgment")
	}
	buffs := out[7].Body
	if len(buffs) != 184 || binary.LittleEndian.Uint32(buffs) != 5 {
		t.Fatal("invalid buff count")
	}
	for i, id := range []uint32{16, 17, 18, 19, 31} {
		if binary.LittleEndian.Uint32(buffs[4+36*i:]) != id {
			t.Fatalf("invalid buff %d", i)
		}
	}
	if peer := out[9].Body; hex.EncodeToString(peer) != "0101007f0000017f000001529500000000000000000005c0050000640000000000" {
		t.Fatalf("incorrect local peer %x", peer)
	}
	if party := out[10].Body; len(party) != 144 || !bytes.Equal(party[4:8], []byte{2, 0, 2, 73}) ||
		string(party[18:21]) != "214" || binary.LittleEndian.Uint16(party[79:]) != 2 {
		t.Fatalf("invalid party %x", party)
	}
	if r.State != 0 || r.Party != 0 {
		t.Fatal("packet builder committed state")
	}
}

func TestDiregieOpeningBoard(t *testing.T) {
	// Independent checksums of the complete reference vectors, including
	// trailing words after the 64-, 93- and 14-byte records.
	o, hp, loc := diregieOpeningBoard()
	for _, tc := range []struct {
		body        []byte
		size, count int
		sum         string
	}{
		{o, 200, 3, "66e3bc04f11034378c79a53e0f0d79df0f14ee4179adccebe7c23ad3aed27c1a"},
		{hp, 288, 3, "3bedec5cf4104631f51b77fc8e17d71096959836387fedb221832579569427da"},
		{loc, 960, 68, "9a8c20b2e8c4d92abd8d410957becdce15f076420417a98520a5c3ca8d9c24cb"},
	} {
		sum := sha256.Sum256(tc.body)
		if len(tc.body) != tc.size || int(binary.LittleEndian.Uint32(tc.body)) != tc.count || hex.EncodeToString(sum[:]) != tc.sum {
			t.Fatalf("world vector size %d, checksum %x", len(tc.body), sum)
		}
	}
}

func TestDiregieWorldPackets(t *testing.T) {
	r := diregie214()
	r.State, r.Party = 1, 3
	now := time.Unix(1798510564, 0)
	out, err := DiregieWorldPackets(r, now)
	want := [...]uint16{578, 574, 2793, 2291, 570, 570, 2787, 2788, 2786, 583}
	if err != nil || len(out) != len(want) {
		t.Fatalf("world: %d, %v", len(out), err)
	}
	for i, id := range want {
		if out[i].ID != id || out[i].Kind != 0 {
			t.Fatalf("packet %d: %v", i, out[i])
		}
	}
	u32 := binary.LittleEndian.Uint32
	if roster := out[0].Body; len(roster) != 237 || !bytes.Equal(roster[19:22], []byte{14, 2, 0}) ||
		roster[64] != 3 || roster[157] != 3 || u32(roster[136:]) != 0xffffffff || u32(roster[229:]) != 0xffffffff {
		t.Fatalf("wrong active roster %x", roster)
	}
	if hex.EncodeToString(out[1].Body) != "0200000000000000" || hex.EncodeToString(out[2].Body) != "0100000000093d00" ||
		len(out[3].Body) != 16 || out[3].Body[0] != 7 || hex.EncodeToString(out[4].Body) != "010000000000000000" {
		t.Fatal("world prefix")
	}
	if s := out[5].Body; len(s) != 81 || s[0] != 10 || u32(s[41:]) != 112 || u32(s[45:]) != 100000 {
		t.Fatalf("bad initial symbols %x", s)
	}
	if clock := out[9].Body; len(clock) != 16 || u32(clock) != 3 || u32(clock[4:]) != 0 || u32(clock[8:]) != uint32(now.Unix())+600 || u32(clock[12:]) != 600 {
		t.Fatalf("bad deadline %x", clock)
	}
	if DiregieStartDelay != 4*time.Second || DiregieCountdownDelay != 25*time.Second {
		t.Fatal("countdown changed")
	}
}

func TestDiregieRejectWrongModeOrDeadline(t *testing.T) {
	for i := 0; i < 6; i++ {
		r := diregie214()
		switch i {
		case 0:
			r.Request.Raid = 15
		case 1:
			r.Request.Options[0] = 2
		case 2:
			r.Request.Options[1] = 3
		case 3:
			r.Request.Options[4] = 5
		case 4:
			r.Actor = 0
		case 5:
			r.Party = 4
		}
		if p, e := DiregieStartPackets(r, 1); e == nil || len(p) > 0 {
			t.Fatalf("invalid start %d accepted", i)
		}
		if p, e := DiregieWorldPackets(r, time.Unix(100, 0)); e == nil || len(p) > 0 {
			t.Fatalf("invalid world %d accepted", i)
		}
	}
	for _, ts := range []int64{-1, 0x7fffffff - 599} {
		if p, e := DiregieWorldPackets(diregie214(), time.Unix(ts, 0)); e == nil || len(p) > 0 {
			t.Fatalf("bad deadline %d accepted", ts)
		}
	}
}
