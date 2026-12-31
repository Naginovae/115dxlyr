package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestWornFameAfterSwap(t *testing.T) {
	previous := fameByTemplate
	t.Cleanup(func() { fameByTemplate = previous })
	fameByTemplate = func(id uint32) (uint32, error) {
		if id == 999 {
			return 0, errors.New("unknown")
		}
		return id, nil
	}
	items := []characters.Item{{Space: 3, Slot: 12, Template: 1}, {Space: 0, Slot: 9, Template: 20}, {Space: 3, Slot: 14, Template: 2}, {Space: 3, Slot: 15, Template: 999}}
	if v, missing := wornFame(items); v != 3 || len(missing) != 1 || missing[0] != 999 {
		t.Fatalf("got %d, missing %v", v, missing)
	}
	// Only the new worn slots should contribute after a swap.
	items[0].Space, items[1].Space = 0, 3
	if v, _ := wornFame(items); v != 22 {
		t.Fatalf("after swap: %d", v)
	}
}

// This optional test opens only an isolated copy of a checkpointed local
// SQLite file. Nothing is granted or consumed in the original inventory.
func TestPermanentInventorySnapshot(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_CHECKPOINT"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("set DNF_TEST_CHECKPOINT and DNF_TEST_CATALOG_DIR for a private inventory test")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(save)
	check(err)
	tmp := filepath.Join(t.TempDir(), "copy.sqlite")
	check(os.WriteFile(tmp, data, 0600))
	store, err := characters.Open(tmp)
	check(err)
	defer store.Close()
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), a.Snapshot().Checksum)
	check(err)
	if !g.Source.PermanentItems {
		t.Fatal("catalog item policy is off")
	}
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	prevLookup, prevFame := itemByTemplate, fameByTemplate
	itemByTemplate = lookup.Item
	fameByTemplate = func(id uint32) (uint32, error) { return g.EquipmentFame(id, lookup) }
	gamewire.SetPermanentItems(true, g.TimedItems)
	t.Cleanup(func() { itemByTemplate, fameByTemplate = prevLookup, prevFame; gamewire.SetPermanentItems(false, nil) })
	for _, id := range []uint32{490720279, 490720280, 490720281, 490720282, 490720283, 490720284, 490720285, 490720286, 490720290} {
		row := gamewire.StoredItemRecord(characters.Item{Template: id, Quantity: 1})
		if binary.LittleEndian.Uint32(row[56:60]) != math.MaxInt32 {
			t.Fatalf("missing permanent item policy for reward %d", id)
		}
	}
	roles, err := store.List(t.Context())
	check(err)
	for _, r := range roles {
		items, err := store.Items(t.Context(), r.ID)
		check(err)
		for _, item := range items {
			if item.Template != 490720278 {
				continue
			}
			period := gamewire.StoredItemRecord(item)
			if binary.LittleEndian.Uint32(period[56:60]) != math.MaxInt32 {
				t.Fatal("expired package still uses zero period")
			}
			snapshot := gamewire.MainInventorySnapshotWithCurrency(items, 0, []gamewire.ItemRecord{gamewire.CurrencyRecord(1, 1, 1)})
			if pos := bytes.Index(snapshot, period[:]); pos < 5 || (pos-5)%len(period) != 0 {
				t.Fatal("renewed record missing from main inventory snapshot")
			}
			base, err := gamewire.UserInfoAddition565(uint16(r.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
			check(err)
			detail, err := equipmentDetailBody(base, r.ID, items, [2][]gamewire.Skill{}, 0)
			check(err)
			got := binary.LittleEndian.Uint32(detail[26:30])
			if got != 6 {
				t.Fatalf("expected six starter items, got %d fame", got)
			}
			t.Logf("role=%d fame=%d package=%d slot=%d qty=%d period=%d", r.ID, got, item.Template, item.Slot, item.Quantity, binary.LittleEndian.Uint32(period[56:60]))
			return
		}
	}
	t.Fatal("no forest concert package in checkpoint")
}
