package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// These are read-only stage29 real wire fixtures; source contains no user
// save files. Set DNF_STAGE29_FIXTURES to the captured fixture directory.
func TestWeaponSingleVisual567ActualStage29Fixtures(t *testing.T) {
	dir := os.Getenv("DNF_STAGE29_FIXTURES")
	if dir == "" {
		t.Skip("no local stage29 capture")
	}
	weapon := characters.Item{Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}
	binary.LittleEndian.PutUint32(weapon.State[2:6], weapon.Template)
	weapon.State[10] = 19
	weapon.State[87] = 8
	binary.LittleEndian.PutUint32(weapon.State[208:], 490043407)
	for _, seq := range []string{"000059", "000147", "001318", "001323"} {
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
				t.Fatal("fixture envelope mismatch")
			}
			base := append([]byte(nil), wire[:183]...)
			base = append(base, wire[187:]...)
			out, e := ProjectWeaponSingleVisual567(base, 1, weapon, 101040575)
			if e != nil {
				t.Fatal(e)
			}
			out, e = WithWeaponImprintTown567(out, 1, 7)
			if e != nil {
				t.Fatal(e)
			}
			out, e = ActorBasic567(out)
			if e != nil {
				t.Fatal(e)
			}
			pos := 199 + int(binary.LittleEndian.Uint32(out[189:193]))
			oldCount := wire[pos]
			if out[pos] != oldCount-1 || out[137] != 7 {
				t.Fatal("no single weapon projection/imprint")
			}
			found := false
			for i := 0; i < int(out[pos]); i++ {
				row := out[pos+1+i*35 : pos+1+(i+1)*35]
				if row[0] == 10 {
					t.Fatal("duplicate avatar remains")
				}
				if row[0] == 12 {
					found = true
					if binary.LittleEndian.Uint32(row[1:5]) != 101040575 || row[9] != 38 {
						t.Fatal("skin or real +19 missing")
					}
				}
			}
			if !found || !bytes.Equal(out[pos+1+int(out[pos])*35:], wire[pos+1+int(oldCount)*35:]) {
				t.Fatal("tail or slot12 corrupted")
			}
		})
	}
}
