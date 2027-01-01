package main

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestWeaponSkin567WireCommonShape(t *testing.T) {
	const a, b = 101040575, 101010975
	packets, err := weaponSkinSnapshotPackets567(characters.WeaponSkinState567{Owned: []uint32{a, b}, Selected: a})
	if err != nil {
		t.Fatal(err)
	}
	if len(packets) != 2 || packets[0].ID != 1545 || packets[1].ID != 1546 {
		t.Fatal("skin snapshot notification IDs")
	}
	own, sel := packets[0].Body, packets[1].Body
	if len(own) != 24 || own[0] != 4 || binary.LittleEndian.Uint16(own[1:3]) != 2 || binary.LittleEndian.Uint32(own[3:7]) != b || binary.LittleEndian.Uint32(own[7:11]) != a || binary.LittleEndian.Uint16(own[11:13]) != 0 {
		t.Fatal("invalid ownership lists")
	}
	if len(sel) != 16 || sel[0] != 4 || binary.LittleEndian.Uint32(sel[1:5]) != a {
		t.Fatal("invalid selection")
	}
	req := make([]byte, 88)
	req[0] = 4
	binary.LittleEndian.PutUint32(req[8:12], a)
	id, handled, err := parseWeaponSkinSelect567(req)
	if !handled || err != nil || id != a {
		t.Fatal("wrong weapon select parse", err)
	}
	req[12] = 1
	if _, _, err = parseWeaponSkinSelect567(req); err == nil {
		t.Fatal("extra slot accepted")
	}
	req[12] = 0
	binary.LittleEndian.PutUint32(req[8:12], 0)
	id, handled, err = parseWeaponSkinSelect567(req)
	if !handled || err != nil || id != 0 {
		t.Fatal("weapon skin clear rejected")
	}
	req[0] = 2
	if _, handled, _ = parseWeaponSkinSelect567(req); handled {
		t.Fatal("damage-font category intercepted")
	}
	if _, err = weaponSkinSnapshotPackets567(characters.WeaponSkinState567{Owned: []uint32{a}, Selected: b}); err == nil {
		t.Fatal("unowned selection emitted")
	}
}

func TestWeaponSkin567DefaultDisabled(t *testing.T) {
	enabled, err := weaponSkinEnabled567(weaponSkinDefault567, "56.7.15.0", nil)
	if err != nil || enabled {
		t.Fatal("candidate unexpectedly enabled by default")
	}
	for _, tt := range []struct{ opt, build string }{{"true", "56.0.21.0"}, {"true", "56.7.15.0"}, {"invalid", "56.7.15.0"}} {
		if enabled, err = weaponSkinEnabled567(tt.opt, tt.build, nil); err == nil || enabled {
			t.Fatalf("unexpected opt-in %v", tt)
		}
	}
}

func TestWeaponSkinReapply567NativeOrder(t *testing.T) {
	const skin = 101040834
	state := characters.WeaponSkinState567{Owned: []uint32{skin}, Selected: skin}
	p := weaponSkinReapplyPackets567(state)
	if len(p) != 2 || p[0].ID != 1546 || p[1].ID != 1565 || p[1].Body[0] != 1 || binary.LittleEndian.Uint32(p[1].Body[9:]) != skin {
		t.Fatalf("bad reapply %+v", p)
	}
	state.Selected = 0
	if len(weaponSkinReapplyPackets567(state)) != 0 {
		t.Fatal("no skin must not reapply")
	}
}
