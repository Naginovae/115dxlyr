package gamewire

import (
	"bytes"
	"testing"
)

func TestWeaponImprintTown567RealStateOffset(t *testing.T) {
	body, err := UserInfoBasic565(1, "Weapon", 0, 1, 115)
	if err != nil {
		t.Fatal(err)
	}
	// Preserve the two adjacent, independently sourced artifact fields.
	body[5+133], body[5+134] = 1, 14
	orig := append([]byte(nil), body...)
	for ticket, code := range map[uint32]byte{0: 0, 490028417: 2, 490035586: 0, 490038614: 5, 490040532: 6, 490043407: 7} {
		if WeaponImprintTownCode567(ticket) != code {
			t.Fatalf("bad imprint %d", ticket)
		}
		out, e := WithWeaponImprintTown567(body, 1, code)
		if e != nil {
			t.Fatal(e)
		}
		want := append([]byte(nil), orig...)
		want[137] = code
		if !bytes.Equal(out, want) || !bytes.Equal(body, orig) {
			t.Fatal("unexpected state mutation")
		}
		wire, e := ActorBasic567(out)
		if e != nil || wire[137] != code || wire[138] != 1 || wire[139] != 14 {
			t.Fatalf("imprint offset changed in 567 wrapper: %v", e)
		}
	}
	if _, e := WithWeaponImprintTown567(body, 2, 7); e == nil {
		t.Fatal("foreign actor accepted")
	}
	if _, e := WithWeaponImprintTown567(body, 1, 4); e == nil {
		t.Fatal("unsupported effect accepted")
	}
}
