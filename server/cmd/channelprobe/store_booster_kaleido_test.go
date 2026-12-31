package main

import (
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestCeraKaleidoActivityBox(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires CN script cache")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(path)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	contracts, err := catalog.ImportShopContracts(a)
	check(err)
	const id = 490043326
	box, ok := tickets.StackableDef(id)
	if !ok || len(catalog.SectionTokens(box.Source, "[cera]")) == 0 {
		t.Fatal("missing CN attendance box")
	}
	s := openUpgradeTicketTestStore(t, upgradeTicketTestSeed{
		"INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(1,80,?,1)", []any{id},
	})
	ctx := t.Context()
	check(s.OpenShopContracts(ctx, contracts))
	r, err := s.Create(ctx, "Kaleido", 0, make([]byte, 12))
	check(err)
	if s.IsShopContract(15) {
		t.Fatal("physical item classified as a contract")
	}
	// An unrelated cash reward with no contract rule must still be rejected.
	bad := [][]catalog.BoosterEntry{{{Template: 24, Weight: 1000, Count: 1}}}
	if _, _, err = openStackableGroups(s, r, 80, 1, tickets, box, bad); err == nil {
		t.Fatal("unverified premium reward accepted")
	}
	used, got, err := openActivityBox(s, r, 80, 1, box, tickets)
	check(err)
	if used.Quantity != 0 || len(got) != 1 || got[0].Template != 15 || got[0].Count != 2 || got[0].Slot < 65 || got[0].Slot > 120 {
		t.Fatalf("unexpected bag delivery: %+v %+v", used, got)
	}
	if _, _, err = openActivityBox(s, r, 80, 1, box, tickets); err == nil {
		t.Fatal("replayed opening")
	}
	active, err := s.ShopContracts(ctx, r.ID)
	check(err)
	if len(active) != 0 {
		t.Fatalf("unexpected premium effect: %+v", active)
	}
}
