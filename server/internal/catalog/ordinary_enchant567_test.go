package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestOrdinaryEnchantOrbs567(t *testing.T) {
	base, path := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE and DNF_TEST_567_CACHE for 56.7.15 CN orbs")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(base)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	eq, err := NewPVFEquipmentLookup(a)
	check(err)
	e, err := ImportOrdinaryEnchant(a, eq)
	check(err)
	tickets, err := ImportUpgradeTicketCatalog(a)
	check(err)
	overlay, err := pvf.OpenInspectionCache(path)
	check(err)
	overlay.SetPermanentItems(true)
	err = BindActivities567(overlay, &Gameplay{Items: map[uint32]Item{}}, tickets, map[uint32]Item{})
	overlay.Close()
	check(err)
	if e.IsBead(490044472) || e.CardFame(490044830, 0) != 0 {
		t.Fatal("unexpected Romeo data before binding")
	}
	// A bad last orb or a missing new card must not partially enable the event.
	for _, id := range []uint32{490044480, 490044831} {
		saved := tickets.stackCache[id]
		tickets.stackCache[id] = Script{}
		if err := e.BindOrbs567(tickets); err == nil || e.IsBead(490044472) || e.CardFame(490044830, 0) != 0 || !e.IsBead(2600295) {
			t.Fatalf("invalid script %d disrupted ordinary enchantments or enabled partial overlay", id)
		}
		tickets.stackCache[id] = saved
	}
	check(e.BindOrbs567(tickets))
	if e.IsBead(490044830) || e.IsBead(490044831) || e.IsBead(490044478) {
		t.Fatal("card or box accepted as orb")
	}
	for _, tt := range []struct{ orb, target, card, fame uint32 }{
		{490044472, 100151223, 10407643, 221},
		{490044473, 100151223, 490044830, 221},
		{490044474, 100201180, 10417929, 221},
		{490044475, 100201180, 490044831, 221},
		{490044476, 100251248, 10425319, 221},
		{490044477, 100251248, 10425321, 221},
		{490044479, 100346086, 10421781, 278},
		{490044480, 100346086, 10421408, 278},
		{2600295, 100051414, 3601, 69}, // existing ordinary orb
	} {
		card, err := e.Roll(tt.orb, tt.target, 0, 11, 1, 115, "[at swordman]")
		if !e.IsBead(tt.orb) || err != nil || card != tt.card || e.CardFame(card, 0) != tt.fame {
			t.Fatalf("%+v => card %d fame %d, err %v", tt, card, e.CardFame(card, 0), err)
		}
		for _, bad := range []struct {
			target      uint32
			tier, level byte
		}{{400330837, 0, 115}, {tt.target, 255, 115}, {tt.target, 0, 0}} {
			if got, err := e.Roll(tt.orb, bad.target, bad.tier, 11, 1, bad.level, "[at swordman]"); err == nil || got != 0 {
				t.Fatalf("orb %d accepted %+v", tt.orb, bad)
			}
		}
	}
}
