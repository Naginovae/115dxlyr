package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestActorBasicFame567CurrentProfile(t *testing.T) {
	b, e := UserInfoBasic565(1, "Demo", 0, 1, 115)
	if e != nil {
		t.Fatal(e)
	}
	original := append([]byte(nil), b...)
	b, e = WithActorBasicFame567(b, 1, 126104)
	if e != nil {
		t.Fatal(e)
	}
	expected := append([]byte(nil), original...)
	binary.LittleEndian.PutUint32(expected[151:155], 126104)
	if !bytes.Equal(b, expected) || binary.LittleEndian.Uint32(original[151:155]) != 0 {
		t.Fatal("other state changed")
	}
	expanded, e := ActorBasic567(b)
	if e != nil || binary.LittleEndian.Uint32(expanded[151:155]) != 126104 {
		t.Fatal("native 56.7 expansion lost fame", e)
	}
	if _, e = WithActorBasicFame567(original, 2, 126104); e == nil {
		t.Fatal("wrong owner")
	}
	detail, e := UserInfoAddition565(1, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = WithActorBasicFame567(detail, 1, 126104); e == nil {
		t.Fatal("mode1 accepted as mode0")
	}
}

// Replays the captured C42 return mode0 and subsequent town activation. The
// actual mode1 fame was 126104; this checks only the missing mode0 field.
func TestActorBasicFame567Stage31ActualReturn(t *testing.T) {
	dir := os.Getenv("DNF_STAGE31_FIXTURES")
	if dir == "" {
		t.Skip("no local stage31 capture")
	}
	for _, seq := range []string{"000290", "000297", "000309", "000316"} {
		paths, e := filepath.Glob(filepath.Join(dir, "*-send-"+seq+"-kind-0-id-2.bin"))
		if e != nil || len(paths) != 1 {
			t.Fatal(seq, e)
		}
		wire, e := os.ReadFile(paths[0])
		if e != nil {
			t.Fatal(e)
		}
		if wire[0] != 0 || binary.LittleEndian.Uint16(wire[187:189]) != 1 || binary.LittleEndian.Uint32(wire[151:155]) != 0 {
			t.Fatal("not the actual missing fame fixture", seq)
		}
		base := append([]byte(nil), wire[:183]...)
		base = append(base, wire[187:]...)
		projected, e := WithActorBasicFame567(base, 1, 126104)
		if e != nil {
			t.Fatal(e)
		}
		out, e := ActorBasic567(projected)
		if e != nil {
			t.Fatal(e)
		}
		expected := append([]byte(nil), wire...)
		binary.LittleEndian.PutUint32(expected[151:155], 126104)
		if !bytes.Equal(expected, out) {
			t.Fatal("other appearance or state changed", seq)
		}
	}
}
