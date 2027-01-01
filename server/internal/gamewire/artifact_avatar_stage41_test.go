package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Optional native 56.7 capture. The seven-piece actor had all green source
// positions. On the eighth, the old projection erased every look template.
// The new projection must differ from the working summon capture only at
// these eight proven source ID dwords.
func TestArtifactAvatarStage41SourceMarkers(t *testing.T) {
	dir := os.Getenv("DNF_STAGE41_FIXTURES")
	if dir == "" {
		t.Skip("actual stage41 capture required")
	}
	read := func(seq, id string) []byte {
		t.Helper()
		fs, e := filepath.Glob(filepath.Join(dir, "*-send-"+seq+"-kind-0-id-"+id+".bin"))
		if e != nil || len(fs) != 1 {
			t.Fatal(fs, e)
		}
		b, e := os.ReadFile(fs[0])
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	clones := [8]uint32{401550201, 401560132, 401570103, 401500167, 401510140, 401540137, 401520116, 401530110}
	sources := [8]uint32{401550200, 401560131, 401570102, 401500166, 401510139, 401540136, 401520115, 401530109}
	for _, seqs := range [][4]string{{"000630", "000631", "000636", "000637"}, {"000754", "000755", "000760", "000761"}} {
		beforePos, before, afterPos, after := read(seqs[0], "1437"), read(seqs[1], "2"), read(seqs[2], "1437"), read(seqs[3], "2")
		for i := 0; i < 8; i++ {
			beforeIdx := binary.LittleEndian.Uint16(beforePos[2+3*i:])
			afterIdx := binary.LittleEndian.Uint16(afterPos[2+3*i:])
			if beforeIdx == 0xffff || afterIdx == 0xffff {
				t.Fatalf("source link lost slot %d", i)
			}
			if i != 5 && beforeIdx != afterIdx {
				t.Fatalf("unrelated source link changed slot %d", i)
			}
		}
		if before[138] != 0 || before[139] != 0xff || after[138] != 1 || after[139] != 0 {
			t.Fatal("artifact form evidence changed")
		}
		off := 199 + int(binary.LittleEndian.Uint32(before[189:193]))
		count := int(before[off])
		afterOff := 199 + int(binary.LittleEndian.Uint32(after[189:193]))
		if int(after[afterOff]) != count {
			t.Fatal("row count changed")
		}
		expected := append([]byte(nil), after...)
		base := append(append([]byte(nil), before[:183]...), before[187:]...)
		for i := 0; i < count; i++ {
			a := off + 1 + i*35
			b := afterOff + 1 + i*35
			slot := before[a]
			if slot >= 8 {
				continue
			}
			if binary.LittleEndian.Uint32(before[a+1:]) != clones[slot] || binary.LittleEndian.Uint32(after[b+1:]) != sources[slot] || binary.LittleEndian.Uint32(after[b+22:]) != 0 {
				t.Fatalf("unexpected capture at %d", slot)
			}
			if slot != 5 && binary.LittleEndian.Uint32(before[a+22:]) != sources[slot] {
				t.Fatalf("unexpected seven-piece source at %d", slot)
			}
			binary.LittleEndian.PutUint32(base[a-4+22:], sources[slot])
			binary.LittleEndian.PutUint32(expected[b+22:], sources[slot])
		}
		// Use successful actor snapshot as the invariant for all unrelated state;
		// restore its authoritative clone row identities for the input only.
		base = append(append([]byte(nil), after[:183]...), after[187:]...)
		for i := 0; i < count; i++ {
			off := afterOff - 4 + 1 + i*35
			slot := base[off]
			if slot < 8 {
				binary.LittleEndian.PutUint32(base[off+1:], clones[slot])
				binary.LittleEndian.PutUint32(base[off+22:], sources[slot])
			}
		}
		b, e := WithTownArtifactCloneVisual565(base, clones, sources)
		if e != nil {
			t.Fatal(e)
		}
		b, e = ActorBasic567(b)
		if e != nil || !bytes.Equal(b, expected) {
			t.Fatal("8-piece marker-safe projection changed non-source state", e)
		}
	}
}
