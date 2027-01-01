package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestWeaponSkin567VisualProjectionOnly(t *testing.T) {
	const skin uint32 = 101040575
	items := []characters.Item{{Space: 3, Slot: 10, Template: 490000000}, {Space: 3, Slot: 12, Template: 101010001, State: make([]byte, 212)}, {Space: 3, Slot: 14, Template: 100050000}}
	items[1].State[197] = 3 // recovered opaque state belongs to actual weapon
	base, err := UserInfoBasic565WithEquipment(1, "Weapon", 0, 1, 115, items)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := append([]byte(nil), base...)
	out, err := WithWeaponSkinAppearance565(base, 1, skin)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(base, snapshot) {
		t.Fatal("modified original appearance buffer")
	}
	at := 196 + int(binary.LittleEndian.Uint32(base[185:189]))
	want := append([]byte(nil), snapshot...)
	for n := 0; n < 3; n++ {
		if want[at] == 10 || want[at] == 12 {
			binary.LittleEndian.PutUint32(want[at+1:at+5], skin)
		}
		at += 35
	}
	if !bytes.Equal(want, out) {
		t.Fatal("unexpected changes outside weapon appearance IDs")
	}
	cleared, err := WithWeaponSkinAppearance565(base, 1, 0)
	if err != nil || !bytes.Equal(cleared, snapshot) {
		t.Fatal("unequipped weapon did not restore native model")
	}
	if _, err = WithWeaponSkinAppearance565(base, 2, skin); err == nil {
		t.Fatal("cross role projection accepted")
	}
	if items[1].Template != 101010001 || items[1].State[197] != 3 {
		t.Fatal("weapon instance or engraving state changed")
	}
	if _, err = ActorBasic567(out); err != nil {
		t.Fatal("appearance no longer compatible with native 567 wrapper", err)
	}
}
