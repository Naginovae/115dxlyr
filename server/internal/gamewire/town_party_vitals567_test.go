package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestTownPartyVitals567Actual(t *testing.T) {
	peer, e := TownPartySelfPeer567(1, 100)
	expected := []byte{1, 1, 0, 127, 0, 0, 1, 127, 0, 0, 1, 0x52, 0x95, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0xc0, 5, 0, 0, 100, 0, 0, 0, 0, 0}
	if e != nil || peer.ID != 11 || peer.Kind != 0 || !bytes.Equal(peer.Body, expected) {
		t.Fatal("original endpoint profile mismatch", peer, e)
	}
	other, e := TownPartySelfPeer567(37, 45)
	if e != nil || binary.LittleEndian.Uint16(other.Body[1:]) != 37 || other.Body[26] != 45 {
		t.Fatal("wrong peer actor/percent", other, e)
	}
	for _, bad := range []struct {
		a uint16
		p byte
	}{{0, 100}, {65535, 100}, {1, 101}} {
		if _, e := TownPartySelfPeer567(bad.a, bad.p); e == nil {
			t.Fatal("malformed peer accepted")
		}
	}
	d := os.Getenv("DNF_TOWN_PARTY_ACTUAL_FIXTURE")
	if d == "" {
		t.Skip("real stage58 role1 actor capture")
	}
	files, e := filepath.Glob(filepath.Join(d, "game-1798726154068754100-send-000152-kind-0-id-2.bin"))
	if e != nil || len(files) != 1 {
		t.Fatal("missing actual role1 actor after party creation", files, e)
	}
	b, e := os.ReadFile(files[0])
	if e != nil || len(b) != 1539 || b[0] != 0 {
		t.Fatal("unexpected actual body", len(b), e)
	}
	common := append(append([]byte(nil), b[:183]...), b[187:]...)
	at, e := ActorEmblemOffset567(common)
	if e != nil {
		t.Fatal(e)
	}
	at -= 41
	if common[at] != 0 {
		t.Fatal("original runtime percentage was not zero", at, common[at])
	}
	for _, percent := range []byte{0, 45, 100} {
		out, e := WithTownPartyVitals567(common, 1, percent)
		if e != nil || len(out) != len(common) || out[at] != percent || !bytes.Equal(out[:at], common[:at]) || !bytes.Equal(out[at+1:], common[at+1:]) {
			t.Fatal("other actor bytes changed", percent, e)
		}
		wire, e := ActorBasic567(out)
		if e != nil || len(wire) != len(b) || wire[at+4] != percent || !bytes.Equal(wire[:at+4], b[:at+4]) || !bytes.Equal(wire[at+5:], b[at+5:]) {
			t.Fatal("native body mismatch", e)
		}
	}
	if _, e := WithTownPartyVitals567(common, 2, 100); e == nil {
		t.Fatal("foreign role accepted")
	}
	if _, e := WithTownPartyVitals567(common, 1, 101); e == nil {
		t.Fatal("invalid percent accepted")
	}
	t.Logf("actual role1 N2 body %d bytes; native shared town percent at wire %d initially zero", len(b), at+4)
}
