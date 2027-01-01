package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestWeaponSingleVisual567Stage29(t *testing.T) {
	const skin uint32 = 101040575
	weapon := characters.Item{Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}
	binary.LittleEndian.PutUint16(weapon.State[:2], 12)
	binary.LittleEndian.PutUint32(weapon.State[2:6], weapon.Template)
	weapon.State[10] = 0xf0 | 13 // masked low five bits as in native C# (29)
	weapon.State[10] = 0xe0 | 13
	weapon.State[87] = 8
	binary.LittleEndian.PutUint32(weapon.State[208:], 490043407)
	origState := append([]byte(nil), weapon.State...)
	items := []characters.Item{{Space: 3, Slot: 10, Template: 401500535}, weapon, {Space: 3, Slot: 14, Template: 100050000}}
	body, e := UserInfoBasic565WithEquipment(1, "Weapon", 0, 1, 115, items)
	if e != nil {
		t.Fatal(e)
	}
	pos := 195 + int(binary.LittleEndian.Uint32(body[185:189]))
	binary.LittleEndian.PutUint32(body[pos+1+22:pos+1+26], 401600043)
	body[137] = 7
	original := append([]byte(nil), body...)
	got, e := ProjectWeaponSingleVisual567(body, 1, weapon, skin)
	if e != nil {
		t.Fatal(e)
	}
	want := append([]byte(nil), body[:pos+1]...)
	want[pos] = 2
	want = append(want, body[pos+1+35:]...)
	binary.LittleEndian.PutUint32(want[pos+2:], skin)
	want[pos+1+9] = 26
	if !bytes.Equal(got, want) || !bytes.Equal(body, original) || !bytes.Equal(weapon.State, origState) {
		t.Fatal("single visual changed unrelated bytes or live state")
	}
	if _, e = ActorBasic567(got); e != nil {
		t.Fatal(e)
	}
	gotAgain, e := ProjectWeaponSingleVisual567(got, 1, weapon, skin)
	if e != nil || !bytes.Equal(got, gotAgain) {
		t.Fatal("single visual not idempotent")
	}
	restored, e := ProjectWeaponSingleVisual567(body, 1, weapon, 0)
	if e != nil {
		t.Fatal(e)
	}
	want = append([]byte(nil), original...)
	want[pos+1+35+9] = 26
	if !bytes.Equal(restored, want) {
		t.Fatal("clear failed to restore avatar priority/actual weapon")
	}
	if _, e = ProjectWeaponSingleVisual567(body, 2, weapon, skin); e == nil {
		t.Fatal("foreign actor accepted")
	}
	// Battle visible list drops nonvisual slots but does not affect real inventory.
	dungeon, e := DungeonVisibleAppearance565(body)
	if e != nil {
		t.Fatal(e)
	}
	projected, e := ProjectWeaponSingleVisual567(dungeon, 1, weapon, skin)
	if e != nil || projected[pos] != 1 || projected[pos+1] != 12 || binary.LittleEndian.Uint32(projected[pos+2:]) != skin || projected[pos+10] != 26 {
		t.Fatalf("dungeon projection failed: %v", e)
	}
	rec := StoredItemRecord(weapon)
	if rec[87] != 8 || rec[10]&31 != 13 || binary.LittleEndian.Uint32(rec[208:]) != 490043407 {
		t.Fatal("actual weapon stats lost")
	}
}
