package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// Optional regression against a read-only checkpoint of the six failing C160s.
// All state changes happen in a fresh private copy, never on the source save.
func TestRoadBoxReplay567(t *testing.T) {
	path := os.Getenv("DNF_TEST_ROAD_BOX_COPY")
	if path == "" {
		t.Skip("requires the pre-open checkpoint")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	original, err := os.ReadFile(path)
	check(err)
	tmp := filepath.Join(t.TempDir(), "replay.sqlite")
	check(os.WriteFile(tmp, original, 0600))
	store, err := characters.Open(tmp)
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	data := os.Getenv("DNF_TEST_567_BASE")
	a, err := pvf.OpenScriptCache(filepath.Join(data, "primeval-56515.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	loot, err := catalog.ImportPrimevalRoadLoot(a)
	check(err)
	road := &catalog.PrimevalRoad{Loot: loot}
	scripts := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if scripts == "" {
		scripts = filepath.Join(data, "scripts.db")
	}
	base, err := pvf.OpenScriptCache(scripts)
	check(err)
	defer base.Close()
	base.SetPermanentItems(true)
	contracts, err := catalog.ImportShopContracts(base)
	check(err)
	check(store.OpenShopContracts(ctx, contracts))
	roles, err := store.List(ctx)
	check(err)
	var role characters.Role
	for _, r := range roles {
		if r.ID == 1 {
			role = r
		}
	}
	before, err := store.NormalizeReviveCoins(ctx, 1)
	check(err)
	for _, test := range []struct {
		id      uint32
		request string
		n       int
	}{
		{490044362, "440001000000000076a5e6177a91dc1731c9ef1700000000", 3},
		{490044342, "43000100000000002e7c351dc0c205060000000000000000", 2},
		{490044343, "4900010000000000", 1},
		{490044344, "4a00010000000000c67b351d00000000", 1},
		{490044367, "4800010000000000", 4},
		{490044366, "4700010000000000", 1},
	} {
		p, err := hex.DecodeString(test.request)
		check(err)
		open := func() ([]characters.BoosterGranted, error) {
			var got []characters.BoosterGranted
			var e error
			if roadSelection(road, test.id) {
				_, got, e = openRoadSelection(road, store, role, test.id, p)
			} else if roadPackage(road, test.id) {
				_, got, e = openRoadFixed(road, store, role, binary.LittleEndian.Uint16(p), test.id)
			} else {
				t.Fatal("no handler", test.id)
			}
			return got, e
		}
		granted, err := open()
		if err != nil || len(granted) != test.n {
			t.Fatalf("box %d: %v, %v", test.id, granted, err)
		}
		if _, err := open(); err == nil {
			t.Fatalf("replayed box %d", test.id)
		}
		t.Log(test.id, granted)
	}
	after, err := store.NormalizeReviveCoins(ctx, 1)
	check(err)
	if after != before+10 {
		t.Fatal("revive balance", before, after)
	}
	active, err := store.ShopContracts(ctx, 1)
	check(err)
	if len(active) != 4 {
		t.Fatal(active)
	}
	for _, r := range active {
		if r.Remaining < 15*86400-10 || r.Remaining > 15*86400 {
			t.Fatal("contract duration", r)
		}
	}
	items, err := store.Items(ctx, 1)
	check(err)
	for _, it := range items {
		switch it.Template {
		case 490044348:
			req := make([]byte, 80)
			binary.LittleEndian.PutUint16(req, it.Slot)
			// 56.7.15 emits action 356 for the inner golden set box.
			binary.LittleEndian.PutUint32(req[7:], 356)
			req[63] = 1
			if _, err := roadSet507(road, store, role, req, false); err == nil {
				t.Fatal("not in town")
			}
			out, err := roadSet507(road, store, role, req, true)
			check(err)
			if len(out) != 16 || out[0] != 1 || out[8] != 1 || binary.LittleEndian.Uint32(out[4:]) != 356 {
				t.Fatal(out)
			}
		case 490044358:
			_, grants, err := openRoadFixed(road, store, role, it.Slot, it.Template)
			check(err)
			if len(grants) != 3 {
				t.Fatal(grants)
			}
		}
	}
	items, err = store.Items(ctx, 1)
	check(err)
	_, err = creatureSnapshot(items)
	check(err)
}
