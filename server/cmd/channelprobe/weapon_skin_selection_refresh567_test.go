package main

import (
	"dnflocal/internal/characters"
	"testing"
)

func TestWeaponSkinSelectionRefresh567(t *testing.T) {
	worn := []characters.Item{{Space: 3, Slot: 10, Template: 401500535}, {Space: 3, Slot: 12, Template: 101040834}}
	for _, p := range [][2]uint32{{0, 101040575}, {101040575, 0}, {101040575, 101040561}} {
		if !weaponSkinNeedsAppearance567(p[0], p[1], worn) || !weaponSkinNeedsAppearance567(p[0], p[1], worn[1:]) {
			t.Fatal("actual skin selection change not projected")
		}
		if weaponSkinNeedsAppearance567(p[0], p[1], worn[:1]) {
			t.Fatal("weaponless role caused appearance reload")
		}
	}
	for _, p := range [][2]uint32{{101040561, 101040561}, {0, 0}} {
		if weaponSkinNeedsAppearance567(p[0], p[1], worn) {
			t.Fatal("identical selection caused full appearance reload")
		}
	}
}
