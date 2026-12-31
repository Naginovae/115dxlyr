package catalog

import (
	"os"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestRoadSearchCatalog(t *testing.T) {
	eventPath, basePath := os.Getenv("DNF_TEST_565_CACHE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if eventPath == "" || basePath == "" {
		t.Skip("set DNF_TEST_565_CACHE and DNF_TEST_SCRIPT_CACHE for CN road rewards")
	}
	a, err := pvf.OpenInspectionCache(eventPath)
	if err != nil {
		t.Fatal(err)
	}
	a.SetPermanentItems(true)
	loot, err := ImportPrimevalRoadLoot(a)
	a.Close()
	if err != nil || loot.Search == nil {
		t.Fatalf("missing search panel data: %v", err)
	}
	if len(loot.Items) == 0 || loot.Search.Missions[1].Count != 50 || loot.Search.Missions[4].Goal != 3 {
		t.Fatal("mission import")
	}
	base, err := pvf.OpenScriptCache(basePath)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	base.SetPermanentItems(true)
	amp, err := ImportAmplification(base)
	if err != nil {
		t.Fatal(err)
	}
	tickets, err := ImportUpgradeTicketCatalog(base)
	if err != nil {
		t.Fatal(err)
	}
	if err = BindRoadSearchUpgrades(&PrimevalRoad{Loot: loot}, &amp, tickets); err != nil {
		t.Fatal(err)
	}
	book, ok, err := amp.Find(roadSearchBook)
	if err != nil || !ok || book.Item != roadSearchBook || book.Kind != AmplifyKindRandom {
		t.Fatal(book, err)
	}
	script, err := amp.BookScript(book.Item)
	if err != nil {
		t.Fatal(err)
	}
	levels, err := RandomLevels(script)
	if err != nil || len(levels) != 1 || levels[0] != (AmplifyLevel{Level: 7, Weight: 100}) {
		t.Fatal(levels, err)
	}
	script, err = tickets.StackableScript(roadSearchTicket)
	if err != nil {
		t.Fatal(err)
	}
	if err = tickets.CheckStackableEligibility(script, 115, "[swordman]", 1, nil, time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{roadSearchBook, roadSearchTicket, 490044321, 490044370} {
		def, ok := tickets.StackableDef(id)
		if !ok || def.ID != id || def.Kind != loot.Items[id].Kind {
			t.Fatal("unusable search reward", id)
		}
	}
}
