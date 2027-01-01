package catalog

import (
	"dnflocal/internal/pvf"
	"testing"
)

func TestWeaponSkin567ProfessionEligibility(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	text := func(s string) pvf.Token { return pvf.Token{Type: 6, Text: s} }
	num := func(n int32) pvf.Token { return pvf.Token{Type: 0, Value: n} }
	p := Profession{Job: "[swordman]", Source: Script{Cells: []pvf.Token{
		tag("[growtype 1]"), tag("[usable weapon sub type]"), num(1), num(-1), tag("[/usable weapon sub type]"),
		tag("[growtype 2]"), tag("[usable weapon sub type]"), num(1), num(-1), num(5), num(33), tag("[/usable weapon sub type]"),
		tag("[growtype 3]"), tag("[usable weapon sub type]"), num(1), num(-1), tag("[/usable weapon sub type]"),
	}}}
	beam := Item{ID: 10, Kind: "[weapon]", Source: Script{Cells: []pvf.Token{tag("[usable job]"), text("[swordman]"), text("[at swordman]"), tag("[/usable job]"), tag("[sub type]"), num(5), tag("[required job skill]"), text("[swordman]"), num(33), text("[at swordman]"), num(95), tag("[/required job skill]")}}}
	if !p.WeaponSkinEligible567(beam, 1, map[uint16]byte{33: 1}) {
		t.Fatal("eligible blade master refused")
	}
	if p.WeaponSkinEligible567(beam, 1, nil) {
		t.Fatal("missing light sword passive accepted")
	}
	if p.WeaponSkinEligible567(beam, 2, map[uint16]byte{33: 1}) {
		t.Fatal("incompatible growth accepted despite skill")
	}
	wrong := p
	wrong.Job = "[gunner]"
	if wrong.WeaponSkinEligible567(beam, 1, map[uint16]byte{33: 1}) {
		t.Fatal("cross profession accepted")
	}
	katana := Item{ID: 11, Kind: "[weapon]", Source: Script{Cells: []pvf.Token{tag("[usable job]"), text("[swordman]"), tag("[/usable job]"), tag("[sub type]"), num(1)}}}
	if !p.WeaponSkinEligible567(katana, 2, nil) {
		t.Fatal("ordinary katana rejected")
	}
	bad := katana
	bad.Kind = "[hat avatar]"
	if p.WeaponSkinEligible567(bad, 2, nil) {
		t.Fatal("avatar accepted as weapon")
	}
}
