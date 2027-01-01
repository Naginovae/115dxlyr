package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestWeaponTownHybrid567AliasAndFallback(t *testing.T) {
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
	pos := 195 + int(binary.LittleEndian.Uint32(body[185:189]))
	binary.LittleEndian.PutUint32(body[pos+36+22:], 401600043)
	body[137] = 7
	binary.LittleEndian.PutUint32(body[151:], 126104)
	original := append([]byte(nil), body...)
	for _, tc := range []struct {
		skin, alias                      uint32
		preserve                         bool
		wantAvatar, wantLook, wantWeapon uint32
	}{
		{101040575, 690100002, true, 401500535, 690100002, 101040834},
		{101010975, 690100000, false, 401500535, 690100000, 101040834},
		{101040575, 0, true, 101040575, 0, 101040834},
		{101010975, 0, false, 101010975, 0, 101010975},
		{0, 0, false, 401500535, 401600043, 101040834},
	} {
		out, e := ProjectTownWeaponHybrid567(body, 1, weapon, tc.skin, tc.alias, tc.preserve)
		if e != nil {
			t.Fatal(e)
		}
		want := append([]byte(nil), original...)
		binary.LittleEndian.PutUint32(want[pos+37:], tc.wantAvatar)
		binary.LittleEndian.PutUint32(want[pos+36+22:], tc.wantLook)
		binary.LittleEndian.PutUint32(want[pos+72:], tc.wantWeapon)
		want[pos+71+9] = 38
		if !bytes.Equal(want, out) || !bytes.Equal(body, original) {
			t.Fatalf("skin %d alias %d changed unrelated profile", tc.skin, tc.alias)
		}
		if _, e = ActorBasic567(out); e != nil {
			t.Fatal(e)
		}
	}
	// A real but non-clone weapon avatar should be visually substituted.
	regular := append([]byte(nil), body...)
	binary.LittleEndian.PutUint32(regular[pos+36+22:], 0)
	out, e := ProjectTownWeaponHybrid567(regular, 1, weapon, 101040575, 690100002, true)
	if e != nil || binary.LittleEndian.Uint32(out[pos+37:]) != 690100002 {
		t.Fatal("regular avatar alias not rendered")
	}
	// Without a worn weapon avatar add exactly one display-only alias row.
	noAvatar, e := UserInfoBasic565WithEquipment(1, "Weapon", 0, 1, 115, []characters.Item{items[0], weapon})
	if e != nil {
		t.Fatal(e)
	}
	out, e = ProjectTownWeaponHybrid567(noAvatar, 1, weapon, 101010975, 690100000, false)
	if e != nil || out[pos] != 3 || out[pos+36] != 10 || binary.LittleEndian.Uint32(out[pos+37:]) != 690100000 || out[pos+71] != 12 || binary.LittleEndian.Uint32(out[pos+72:]) != weapon.Template {
		t.Fatal("display-only alias insertion failed")
	}
	if _, e = ActorBasic567(out); e != nil {
		t.Fatal(e)
	}
}
