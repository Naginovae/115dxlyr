package main

import (
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Replay two observed choices against a separate, checkpointed inventory.
// The configured path is only read. Never write to the supplied checkpoint.
func TestForestChoicesCheckpoint(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_FOREST_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("supply a checkpoint with the unopened weapon and support boxes")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	raw, e := os.ReadFile(save)
	check(e)
	clone := filepath.Join(t.TempDir(), "role.sqlite")
	check(os.WriteFile(clone, raw, 0600))
	store, e := characters.Open(clone)
	check(e)
	defer store.Close()
	// Run the normal schema upgrade on the disposable copy. Older saves
	// predate the pet table read by Items and the inventory tier table.
	check(store.OpenGameplay(t.Context()))
	idx, e := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	check(e)
	defer idx.Close()
	idx.SetMaxOpenConns(1)
	testItemLifetimeMode(t, true)
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	check(e)
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	check(e)
	lookup, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	roles, e := store.List(t.Context())
	check(e)
	for _, r := range roles {
		before, e := store.Items(t.Context(), r.ID)
		check(e)
		weapon, ok := findSlotItem(before, 0, 70)
		if !ok || weapon.Template != 490720283 || weapon.Quantity != 1 {
			continue
		}
		support, ok := findSlotItem(before, 0, 73)
		if !ok || support.Template != 490720286 || support.Quantity != 1 {
			continue
		}
		for _, c := range []struct {
			request          string
			box              characters.Item
			reward, quantity uint32
			space            byte
		}{
			{"49000100000000001fcc3f1d00000000", support, 490720287, 2, 0},
			{"46000100000001001bc8971800000000", weapon, 412600347, 1, 1},
		} {
			data, e := hex.DecodeString(c.request)
			check(e)
			if d, ok := tickets.StackableDef(c.box.Template); !isSingleSelection(data, d, ok) {
				t.Fatalf("box %d not dispatched", c.box.Template)
			}
			used, rows, e := openSingleSelection(store, r, c.box.Template, data, idx, tickets, lookup)
			check(e)
			if used.Quantity != 0 || len(rows) != 1 || rows[0].Template != c.reward || rows[0].Count != c.quantity {
				t.Fatalf("unexpected grant: %+v %+v", used, rows)
			}
			if len(gamewire.UsedBooster(c.box.Slot, c.box.Template, rows)) == 0 {
				t.Fatal("missing ACK")
			}
			after, e := store.Items(t.Context(), r.ID)
			check(e)
			found, ok := findSlotItem(after, c.space, rows[0].Slot)
			if !ok || found.Template != c.reward || c.space == 0 && found.Quantity != c.quantity {
				t.Fatalf("reward not found %+v", found)
			}
			if _, _, e = openSingleSelection(store, r, c.box.Template, data, idx, tickets, lookup); e == nil {
				t.Fatal("consumed box accepted twice")
			}
			t.Logf("box %d -> template %d x%d space %d slot %d", c.box.Template, c.reward, c.quantity, c.space, rows[0].Slot)
		}
		return
	}
	t.Fatal("no matching unopened boxes in fixture")
}
