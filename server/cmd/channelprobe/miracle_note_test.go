package main

import (
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

// Use an empty temporary store and the same handlers used after claiming mail.
func TestMiracleNoteOpenAllFixedBoxes(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires CN script cache")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	archive, err := pvf.OpenScriptCache(path)
	check(err)
	defer archive.Close()
	archive.SetPermanentItems(true)
	plan, err := catalog.ImportMiracleNote(archive)
	check(err)
	tickets, err := catalog.ImportUpgradeTicketCatalog(archive)
	check(err)
	contracts, err := catalog.ImportShopContracts(archive)
	check(err)
	boxes := map[uint32]catalog.Item{}
	check(plan.BindBoxes(boxes))
	targets := map[uint32][]uint32{
		490041637: {400330860}, 490041638: {10362432}, 490041642: {2660239},
		490041646: {10413522}, 490041648: {10403609}, 490041690: {45, 33, 10000389, 2660410},
		490041699: {10362432}, 490041705: {15}, 490041969: {490040248}, 490041970: {24},
	}
	if len(boxes) != len(targets) {
		t.Fatal("incomplete box list")
	}
	var ids []uint32
	var seeds []upgradeTicketTestSeed
	for id := range targets {
		seeds = append(seeds, upgradeTicketTestSeed{"INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(1,?,?,1)", []any{65 + len(ids), id}})
		ids = append(ids, id)
	}
	s := openUpgradeTicketTestStore(t, seeds...)
	check(s.OpenShopContracts(t.Context(), contracts))
	r, err := s.Create(t.Context(), "Note", 0, make([]byte, 12))
	check(err)
	if r.ID != 1 {
		t.Fatal("unexpected test role", r.ID)
	}
	r.Level = 115
	for i, id := range ids {
		_, got, err := openActivityBox(s, r, uint16(65+i), 1, boxes[id], tickets)
		if err != nil || len(got) != len(targets[id]) {
			t.Errorf("open %d: %v %v", id, got, err)
			continue
		}
		for j, entry := range got {
			if entry.Template != targets[id][j] {
				t.Errorf("unexpected item in %d: %v", id, entry)
			}
		}
	}
}
