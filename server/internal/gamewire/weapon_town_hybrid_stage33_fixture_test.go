package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Stage33 confirmed actual weapon (slot12) rendering instead of selected skin.
// Add the exact generated native alias as a display-only slot10 and prove no
// other actor field, actual weapon row, or tail changes in the real capture.
func TestWeaponTownHybrid567ActualStage33Fixtures(t *testing.T) {
	dir := os.Getenv("DNF_STAGE33_FIXTURES")
	if dir == "" {
		t.Skip("no stage33 capture")
	}
	weapon := characters.Item{Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}
	binary.LittleEndian.PutUint32(weapon.State[2:], weapon.Template)
	weapon.State[10] = 19
	weapon.State[87] = 8
	binary.LittleEndian.PutUint32(weapon.State[208:], 490043407)
	for _, seq := range []string{"000012", "000196", "000290"} {
		t.Run(seq, func(t *testing.T) {
			files, e := filepath.Glob(filepath.Join(dir, "*-send-"+seq+"-kind-0-id-2.bin"))
			if e != nil || len(files) != 1 {
				t.Fatalf("capture %s: %v %d files", seq, e, len(files))
			}
			wire, e := os.ReadFile(files[0])
			if e != nil {
				t.Fatal(e)
			}
			if len(wire) < 200 || wire[0] != 0 || binary.LittleEndian.Uint16(wire[187:189]) != 1 {
				t.Fatal("invalid mode0 fixture")
			}
			canonical := append([]byte(nil), wire[:183]...)
			canonical = append(canonical, wire[187:]...)
			out, e := ProjectTownWeaponHybrid567(canonical, 1, weapon, 101040575, 690100002, true)
			if e != nil {
				t.Fatal(e)
			}
			out, e = ActorBasic567(out)
			if e != nil {
				t.Fatal(e)
			}
			pos := 199 + int(binary.LittleEndian.Uint32(out[189:193]))
			if out[pos] != wire[pos]+1 || out[137] != 7 || binary.LittleEndian.Uint32(out[151:155]) != 126104 {
				t.Fatal("count, fame or engraving lost")
			}
			at := -1
			for i := 0; i < int(out[pos]); i++ {
				off := pos + 1 + 35*i
				if out[off] == 10 {
					at = off
					if binary.LittleEndian.Uint32(out[off+1:]) != 690100002 {
						t.Fatal("incorrect alias")
					}
				}
				if out[off] == 12 && (binary.LittleEndian.Uint32(out[off+1:]) != weapon.Template || out[off+9] != 38) {
					t.Fatal("real weapon or +19 lost")
				}
			}
			if at < 0 {
				t.Fatal("alias missing")
			}
			restored := append([]byte(nil), out[:at]...)
			restored[pos]--
			restored = append(restored, out[at+35:]...)
			if !bytes.Equal(restored, wire) {
				t.Fatal("unrelated actor bytes changed")
			}
		})
	}
}
