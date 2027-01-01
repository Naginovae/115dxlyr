package main

import (
	"dnflocal/internal/characters"
	"testing"
)

func TestWeaponSkinEntryDefersSelectionUntilWornRegistration567(t *testing.T) {
	state := characters.WeaponSkinState567{Owned: []uint32{101010975}, Selected: 101010975}
	initial, err := weaponSkinEntryPackets567(state)
	if err != nil || len(initial) != 1 || initial[0].ID != 1545 {
		t.Fatal("initial selection must not be applied before real worn registration", initial, err)
	}
	later := weaponSkinReapplyPackets567(state)
	if len(later) != 2 || later[0].ID != 1546 || later[1].ID != 1565 {
		t.Fatal("registered weapon must still receive the native selection", later)
	}
	state.Selected = 0
	initial, err = weaponSkinEntryPackets567(state)
	if err != nil || len(initial) != 2 || initial[1].ID != 1546 {
		t.Fatal("empty selection must clear any previous role's skin", initial, err)
	}
}
