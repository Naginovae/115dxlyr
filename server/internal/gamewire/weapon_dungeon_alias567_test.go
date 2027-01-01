package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestDungeonWeaponAlias567Stage35Capture(t *testing.T) {
	dir := os.Getenv("DNF_STAGE35_FIXTURES")
	if dir == "" {
		t.Skip("requires stage35 capture")
	}
	files, e := filepath.Glob(filepath.Join(dir, "*-send-000291-kind-0-id-2.bin"))
	if e != nil || len(files) != 1 {
		t.Fatal(files, e)
	}
	wire, e := os.ReadFile(files[0])
	if e != nil {
		t.Fatal(e)
	}
	base := append(append([]byte(nil), wire[:183]...), wire[187:]...)
	weapon := characters.Item{Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}
	binary.LittleEndian.PutUint32(weapon.State[2:], weapon.Template)
	weapon.State[10] = 19
	// Stage35 actual packet already projected the short sword; reconstruct
	// actual mode0 weapon identity before retrying a visual-only alias.
	pos := 195 + int(binary.LittleEndian.Uint32(base[185:189]))
	backup := append([]byte(nil), base...)
	for j := 0; j < int(base[pos]); j++ {
		at := pos + 1 + 35*j
		if base[at] == 12 {
			if binary.LittleEndian.Uint32(base[at+1:]) != 101010975 {
				t.Fatal("unexpected selected skin")
			}
			binary.LittleEndian.PutUint32(base[at+1:], weapon.Template)
		}
	}
	projected, e := ProjectDungeonWeaponVisual567(base, 1, weapon, 101010975, 690100000, false, true)
	if e != nil {
		t.Fatal(e)
	}
	out, e := ActorBasic567(projected)
	if e != nil {
		t.Fatal(e)
	}
	wp := 199 + int(binary.LittleEndian.Uint32(out[189:193]))
	n := int(out[wp])
	av, actual := -1, -1
	for j := 0; j < n; j++ {
		at := wp + 1 + 35*j
		switch out[at] {
		case 10:
			av = at
		case 12:
			actual = at
		}
	}
	if av < 0 || actual < 0 || n != int(wire[wp])+1 || binary.LittleEndian.Uint32(out[av+1:]) != 690100000 || binary.LittleEndian.Uint32(out[actual+1:]) != weapon.Template || out[actual+9] != 38 {
		t.Fatal("alias or actual weapon state not preserved")
	}
	restored := append([]byte(nil), out[:av]...)
	restored[wp]--
	restored = append(restored, out[av+35:]...)
	for j := 0; j < int(restored[wp]); j++ {
		at := wp + 1 + 35*j
		if restored[at] == 12 {
			binary.LittleEndian.PutUint32(restored[at+1:], 101010975)
		}
	}
	if !bytes.Equal(restored, wire) {
		t.Fatal("unrelated actor bytes changed")
	}
	for _, tc := range []struct {
		artifact, avatar bool
		alias            uint32
	}{{true, true, 690100000}, {false, false, 690100000}, {false, true, 0}} {
		v, e := ProjectDungeonWeaponVisual567(base, 1, weapon, 101010975, tc.alias, tc.artifact, tc.avatar)
		if e != nil || !bytes.Equal(v, backup) {
			t.Fatal("previous working route changed", tc, e)
		}
	}
}
