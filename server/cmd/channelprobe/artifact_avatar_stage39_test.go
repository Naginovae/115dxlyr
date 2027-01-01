package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/gamewire"
)

func TestArtifactTownReady567(t *testing.T) {
	if !artifactTownReady567(1, 1, false, false, false) {
		t.Fatal("stable actual town rejected")
	}
	for _, bad := range []struct {
		role, town                int64
		transient, birth, dungeon bool
	}{
		{0, 0, false, false, false}, {1, 2, false, false, false},
		{1, 1, true, false, false}, {1, 1, false, true, false}, {1, 1, false, false, true},
	} {
		if artifactTownReady567(bad.role, bad.town, bad.transient, bad.birth, bad.dungeon) {
			t.Fatal("not an actual stable town", bad)
		}
	}
}

func TestArtifactTownVisualStage39RealPair(t *testing.T) {
	dir := os.Getenv("DNF_STAGE39_FIXTURES")
	if dir == "" {
		t.Skip("actual stage39 capture required")
	}
	read := func(seq string) []byte {
		t.Helper()
		fs, e := filepath.Glob(filepath.Join(dir, "*-send-"+seq+"-kind-0-id-2.bin"))
		if e != nil || len(fs) != 1 {
			t.Fatal(fs, e)
		}
		raw, e := os.ReadFile(fs[0])
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	failed, success := read("000312"), read("000382")
	base := append(append([]byte(nil), failed[:183]...), failed[187:]...)
	sess := artifactSession567{form: 1, outfit: artifactOutfit567{role: 1, kind: 0,
		cloneTemplates: [8]uint32{401550201, 401560132, 401570103, 401500167, 401510140, 401540137, 401520116, 401530110},
		lookTemplates:  [8]uint32{401550200, 401560131, 401570102, 401500166, 401510139, 401540136, 401520115, 401530109},
	}}
	next, e := sess.project(base, artifactTownReady567(1, 1, false, false, false))
	if e != nil {
		t.Fatal(e)
	}
	// The old successful capture proved the summon/form state and primary
	// dragon templates. Restore only its eight previously erased look IDs
	// to form the new expected marker-visible projection.
	count := 199 + int(binary.LittleEndian.Uint32(success[189:193]))
	for off := count + 1; off < count+1+int(success[count])*35; off += 35 {
		row := success[off : off+35]
		if row[0] < 8 {
			binary.LittleEndian.PutUint32(row[22:26], sess.outfit.lookTemplates[row[0]])
		}
	}
	wire, e := gamewire.ActorBasic567(next)
	if e != nil || !bytes.Equal(wire, success) {
		t.Fatal("real button-visible town appearance not reproduced", e)
	}
	if binary.LittleEndian.Uint32(wire[127:131]) != binary.LittleEndian.Uint32(failed[127:131]) {
		t.Fatal("native weapon skin state changed")
	}
	if got, e := sess.project(base, false); e != nil || !bytes.Equal(got, base) {
		t.Fatal("active dungeon was changed", e)
	}
}

func TestArtifactReturnReady567(t *testing.T) {
	if artifactReturnReady567(true, false, false, false, false) || !artifactReturnReady567(true, true, false, false, false) {
		t.Fatal("C72 pending must be relaxed only after real C35 town activation")
	}
	if !artifactReturnReady567(false, false, false, false, false) {
		t.Fatal("normal town blocked")
	}
	for _, bad := range [][3]bool{{true, false, false}, {false, true, false}, {false, false, true}} {
		if artifactReturnReady567(true, true, bad[0], bad[1], bad[2]) {
			t.Fatal("dungeon transition not blocked", bad)
		}
	}
}
