package main

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"os"
	"testing"
)

// Exact current native N1545 category4 reader: u8 page, u16 count,
// four bytes per character weapon, then u16 account count. Other pages
// use 8-byte rows. The old 8-byte character writer parsed accountCount
// from the fourth ID when the sixth skin was registered.
func TestWeaponSkinStage55NativeOwnedWidth567(t *testing.T) {
	ids := []uint32{101010975, 101010993, 101040561, 101040575, 101040594, 101040596}
	state := characters.WeaponSkinState567{Owned: ids, Selected: 101040575}
	if path := os.Getenv("DNF_STAGE55_OWNED_FIXTURE"); path != "" {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if len(b) != 64 || b[0] != 4 || binary.LittleEndian.Uint16(b[1:3]) != 6 {
			t.Fatalf("not actual old packet %x", b)
		}
		if n := binary.LittleEndian.Uint16(b[27:29]); n < 1000 {
			t.Fatalf("old malformed account count %d", n)
		}
	}
	for _, n := range []int{0, 1, 2, 5, 6} {
		p, e := weaponSkinSnapshotPackets567(characters.WeaponSkinState567{Owned: ids[:n]})
		if e != nil {
			t.Fatal(e)
		}
		b := p[0].Body
		if len(b) != (5+4*n+5+7)&^7 || binary.LittleEndian.Uint16(b[1:3]) != uint16(n) {
			t.Fatalf("invalid %d packet %x", n, b)
		}
		for j := 0; j < n; j++ {
			if got := binary.LittleEndian.Uint32(b[3+j*4:]); got != ids[j] {
				t.Fatalf("skin %d lost %d", j, got)
			}
		}
		at := 3 + 4*n
		if binary.LittleEndian.Uint16(b[at:]) != 0 {
			t.Fatalf("unexpected account list for %d", n)
		}
		for _, x := range b[at+2:] {
			if x != 0 {
				t.Fatal("unexpected trailer")
			}
		}
	}
	p, e := weaponSkinEntryPackets567(state)
	if e != nil || len(p) != 1 || p[0].ID != 1545 || len(p[0].Body) != 40 {
		t.Fatalf("entry new six-skin state invalid %+v %v", p, e)
	}
	if state.Selected != 101040575 {
		t.Fatal("existing selection changed")
	}
}
