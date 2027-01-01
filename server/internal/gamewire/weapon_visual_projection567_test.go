package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestProjectTownWeaponSkin565ClonePriority(t *testing.T) {
	const skin uint32 = 101040575
	items := []characters.Item{{Space: 3, Slot: 10, Template: 401500535}, {Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}, {Space: 3, Slot: 14, Template: 100050000}}
	binary.LittleEndian.PutUint32(items[1].State[208:], 490043407)
	body, err := UserInfoBasic565WithEquipment(1, "Weapon", 0, 1, 115, items)
	if err != nil {
		t.Fatal(err)
	}
	off := 196 + int(binary.LittleEndian.Uint32(body[185:189]))
	binary.LittleEndian.PutUint32(body[off+22:off+26], 401600043)
	original := append([]byte(nil), body...)
	want := append([]byte(nil), body...)
	binary.LittleEndian.PutUint32(want[off+1:off+5], skin)
	binary.LittleEndian.PutUint32(want[off+22:off+26], 0)
	out, err := ProjectTownWeaponSkin565(body, 1, skin, true)
	if err != nil || !bytes.Equal(want, out) || !bytes.Equal(original, body) {
		t.Fatalf("same-group imprint projection failed: %v", err)
	}
	if _, err = ActorBasic567(out); err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(want[off+36:off+40], skin)
	out, err = ProjectTownWeaponSkin565(body, 1, skin, false)
	if err != nil || !bytes.Equal(want, out) {
		t.Fatalf("cross-group projection failed: %v", err)
	}
	if _, err = ProjectTownWeaponSkin565(body, 2, skin, false); err == nil {
		t.Fatal("cross actor projection accepted")
	}
	if items[1].Template != 101040834 || binary.LittleEndian.Uint32(items[1].State[208:]) != 490043407 {
		t.Fatal("inventory changed")
	}
}

func TestWeaponSkinRosterItems567ProjectionOnly(t *testing.T) {
	items := []characters.Item{{Space: 3, Slot: 10, Template: 401500535}, {Space: 3, Slot: 12, Template: 101040834, State: make([]byte, 212)}, {Space: 3, Slot: 14, Template: 100050000}, {Space: 1, Slot: 10, Template: 420000001}}
	out := WeaponSkinRosterItems567(items, 101040575)
	if len(out) != 3 || out[0].Template != 101040575 || out[1].Template != 100050000 || out[2].Template != 420000001 || len(items) != 4 || items[0].Template != 401500535 || items[1].Template != 101040834 {
		t.Fatal("roster projection damaged actual item list")
	}
	if len(WeaponSkinRosterItems567(items[:1], 101040575)) != 1 {
		t.Fatal("weaponless role modified")
	}
}

func TestProjectTownWeaponSkin565NoAvatar(t *testing.T) {
	items := []characters.Item{{Space: 3, Slot: 12, Template: 101040834}}
	body, err := UserInfoBasic565WithEquipment(1, "Weapon", 0, 1, 115, items)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ProjectTownWeaponSkin565(body, 1, 101040575, true)
	if err != nil {
		t.Fatal(err)
	}
	at := 196 + int(binary.LittleEndian.Uint32(body[185:189]))
	if binary.LittleEndian.Uint32(out[at+1:at+5]) != 101040575 {
		t.Fatal("no avatar skin disappeared")
	}
}
