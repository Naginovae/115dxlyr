package main

import (
	"dnflocal/internal/catalog"
	"testing"
)

func TestCNEquipmentAdditionalSlots(t *testing.T) {
	for kind, slot := range map[string]uint16{"[title name]": 13, "[support]": 22, "[magic stone]": 23, "[earring]": 25} {
		item := catalog.Item{Kind: kind}
		for candidate := uint16(0); candidate <= 26; candidate++ {
			for _, wear := range []bool{true, false} {
				from, to := uint16(15), candidate
				if !wear {
					from, to = to, from
				}
				err := checkEquipmentSlotFit(item, wear, from, to)
				if (err == nil) != (candidate == slot) {
					t.Fatalf("kind %s wear %v slot %d: %v", kind, wear, candidate, err)
				}
			}
		}
	}
}

func TestStage3AEquipmentSlotFit(t *testing.T) {
	weapon := catalog.Item{ID: 401040130, Kind: "[weapon]", Durability: 48}
	body := uint16(12)
	if err := checkEquipmentSlotFit(weapon, true, 0, body); err != nil {
		t.Fatalf("equipping weapon into slot 12 must pass: %v", err)
	}
	if err := checkEquipmentSlotFit(weapon, true, 0, body+1); err == nil {
		t.Fatal("equipping weapon into wrong body slot must still fail")
	}
	if err := checkEquipmentSlotFit(weapon, false, body, 0); err != nil {
		t.Fatalf("removing weapon from slot 12 must pass: %v", err)
	}
	if err := checkEquipmentSlotFit(weapon, false, body+1, 0); err == nil {
		t.Fatal("removing weapon from wrong body slot must still fail")
	}
	stackable := catalog.Item{ID: 401040130, Kind: "[weapon]", Stackable: true}
	if err := checkEquipmentSlotFit(stackable, true, 0, body); err == nil {
		t.Fatal("stackable item must not pass equipment fit")
	}
	if err := checkEquipmentSlotFit(catalog.Item{ID: 1, Kind: "[unknown]"}, true, 0, 1); err == nil {
		t.Fatal("unknown equipment kind must not pass equipment fit")
	}
}

func TestNameDecorationUsesNativeSlot30(t *testing.T) {
	item := catalog.Item{Kind: "[name tag]"}
	if e := checkEquipmentSlotFit(item, true, 9, 30); e != nil {
		t.Fatal(e)
	}
	if e := checkEquipmentSlotFit(item, false, 30, 9); e != nil {
		t.Fatal(e)
	}
	if e := checkEquipmentSlotFit(item, true, 9, 31); e == nil {
		t.Fatal("wrong decoration slot accepted")
	}
}
