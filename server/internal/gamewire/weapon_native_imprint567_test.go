package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestWeaponNativeImprint567SingleModel(t *testing.T) {
	weapon := characters.Item{Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}
	binary.LittleEndian.PutUint32(weapon.State[2:], weapon.Template)
	weapon.State[10] = 19
	weapon.State[87] = 8
	binary.LittleEndian.PutUint32(weapon.State[208:], 490043407)
	items := []characters.Item{{Space: 3, Slot: 0, Template: 401550200}, {Space: 3, Slot: 10, Template: 401500535}, weapon}
	body, e := UserInfoBasic565WithEquipment(1, "Weapon", 0, 1, 115, items)
	if e != nil {
		t.Fatal(e)
	}
	original := append([]byte(nil), body...)
	pos := 195 + int(binary.LittleEndian.Uint32(body[185:189]))
	for _, skin := range []uint32{101040575, 101010975, 101040561} {
		out, e := ProjectWeaponSingleVisualNative567(body, 1, weapon, skin, true)
		if e != nil {
			t.Fatal(e)
		}
		out, e = WithWeaponImprintTown567(out, 1, 7)
		if e != nil {
			t.Fatal(e)
		}
		if out[pos] != 2 || out[pos+1] != 0 || out[pos+36] != 12 || binary.LittleEndian.Uint32(out[pos+37:]) != weapon.Template || out[pos+45] != 38 || out[137] != 7 || !bytes.Equal(original, body) {
			t.Fatal("same/cross group lost true weapon, imprint, or outfit")
		}
		if _, e = ActorBasic567(out); e != nil {
			t.Fatal(e)
		}
	}
}

func TestWeaponNativeImprint567ActualStage31Fixtures(t *testing.T) {
	dir := os.Getenv("DNF_STAGE31_FIXTURES")
	if dir == "" {
		t.Skip("no local stage31 capture")
	}
	weapon := characters.Item{Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}
	binary.LittleEndian.PutUint32(weapon.State[2:], weapon.Template)
	weapon.State[10] = 19
	weapon.State[87] = 8
	binary.LittleEndian.PutUint32(weapon.State[208:], 490043407)
	for _, tc := range []struct {
		seq  string
		skin uint32
	}{{"000346", 101010975}, {"000400", 101040575}, {"000406", 101040561}} {
		t.Run(tc.seq, func(t *testing.T) {
			files, e := filepath.Glob(filepath.Join(dir, "*-send-"+tc.seq+"-kind-0-id-2.bin"))
			if e != nil || len(files) != 1 {
				t.Fatalf("capture %s: %v %d files", tc.seq, e, len(files))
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
			out, e := ProjectWeaponSingleVisualNative567(canonical, 1, weapon, tc.skin, true)
			if e != nil {
				t.Fatal(e)
			}
			out, e = ActorBasic567(out)
			if e != nil {
				t.Fatal(e)
			}
			pos := 199 + int(binary.LittleEndian.Uint32(wire[189:193]))
			want := append([]byte(nil), wire...)
			count := int(wire[pos])
			found := false
			for i := 0; i < count; i++ {
				at := pos + 1 + 35*i
				if wire[at] == 10 {
					t.Fatal("fixture has duplicate weapon avatar")
				}
				if wire[at] == 12 {
					found = true
					binary.LittleEndian.PutUint32(want[at+1:], weapon.Template)
				}
			}
			if !found || !bytes.Equal(want, out) || out[137] != 7 {
				t.Fatal("unrelated avatar or state lost")
			}
		})
	}
}
