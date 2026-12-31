package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestEventMedicines567(t *testing.T) {
	path := os.Getenv("DNF_TEST_567_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_567_CACHE to events-56715.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	m, err := loadShopMedicines(nil, catalog.CeraShop{})
	if err != nil {
		t.Fatal(err)
	}
	const sixty, thirty = 490044466, 490044731
	m.client[thirty] = catalog.ShopMedicine{Template: thirty}
	if err := m.install567(a); err == nil || m.handles(sixty) || m.client[thirty].Template != thirty {
		t.Fatal("partial or conflicting bind")
	}
	delete(m.client, thirty)
	if err = m.install567(a); err != nil {
		t.Fatal(err)
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	for id, amount := range map[uint32]uint16{sixty: 60, thirty: 30} {
		r := m.fatigue.Items[id]
		if !m.handles(id) || r.Amount != amount || r.Expires != "" || r.DailyUses != 1 || r.MinimumLevel != 50 || !r.Dungeon || !r.Village || r.CooldownMS != 10000 {
			t.Fatalf("invalid %d projection: %+v", id, r)
		}
	}

	ctx := t.Context()
	save := filepath.Join(t.TempDir(), "legacy.sqlite")
	open := func() *characters.Store {
		s, err := characters.Open(save, characters.Policy{
			InitialFatigue: 156, DailyFatigueReset: &characters.FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if err = s.OpenGameplay(ctx); err != nil {
			t.Fatal(err)
		}
		if err = s.OpenFatiguePotions(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	role, err := s.Create(ctx, "Medicines", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	seed := func(query string) {
		t.Helper()
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		raw, err := sql.Open("sqlite", save)
		if err != nil {
			t.Fatal(err)
		}
		_, err = raw.Exec(query, role.ID)
		raw.Close()
		if err != nil {
			t.Fatal(err)
		}
		s = open()
	}
	grant := func(id uint32) uint16 {
		it, err := s.GrantBagItem(ctx, role.ID, fmt.Sprint(id), id, 2, 100, "[expert town potion]")
		if err != nil {
			t.Fatal(err)
		}
		return it.Slot
	}
	x, y := grant(sixty), grant(thirty)
	use44 := func(slot uint16, id uint32, at time.Time) ([]entryPacket, uint16, uint16, error) {
		return m.use44(s, role.ID, shopMedicine44(slot, id), false, nil, 0, at)
	}
	use507 := func(slot uint16) ([]entryPacket, uint16, uint16, error) {
		return m.use507(s, role.ID, shopMedicine507(slot), catalog.FatiguePotions{}, true)
	}
	seed("UPDATE characters SET level=50 WHERE id=?")
	if _, _, _, err := use507(y); !errors.Is(err, characters.ErrFatigueFull) {
		t.Fatalf("full fatigue: %v", err)
	}
	if _, _, _, err := s.SpendFatigue(ctx, role.ID, "almost", 29); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := use507(y); !errors.Is(err, characters.ErrFatigueFull) {
		t.Fatalf("30 points would overflow: %v", err)
	}
	if _, _, _, err := s.SpendFatigue(ctx, role.ID, "room", 60); err != nil {
		t.Fatal(err)
	}
	seed("UPDATE characters SET level=49 WHERE id=?")
	if _, _, _, err := use507(y); err == nil {
		t.Fatal("allowed use before level 50")
	}
	seed("UPDATE characters SET level=50 WHERE id=?")
	check := func(cmd, spent uint16, out []entryPacket, used, limit uint16, err error) {
		t.Helper()
		if err != nil || used != spent || limit != 156 || len(out) != 3 || out[0].ID != cmd || out[1].ID != 14 || out[2].ID != 36 || !bytes.Equal(out[2].Body, gamewire.FatigueState(spent, 156)) {
			t.Fatalf("command %d: %d/%d %v %v", cmd, used, limit, out, err)
		}
	}
	out, used, limit, err := use507(y)
	check(507, 59, out, used, limit, err)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if _, _, _, err := use44(y, thirty, time.Now()); !errors.Is(err, characters.ErrFatigueDaily) {
		t.Fatalf("daily cap after reopening save: %v", err)
	}
	if _, _, _, err := use44(x, sixty, time.Now()); !errors.Is(err, characters.ErrFatigueFull) {
		t.Fatalf("60 points would overflow: %v", err)
	}
	if _, _, _, err := s.SpendFatigue(ctx, role.ID, "boundary", 1); err != nil {
		t.Fatal(err)
	}
	out, used, limit, err = use44(x, sixty, time.Now())
	check(44, 0, out, used, limit, err)
	if _, _, _, err := s.SpendFatigue(ctx, role.ID, "room2", 100); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := use507(x); !errors.Is(err, characters.ErrFatigueDaily) {
		t.Fatalf("daily cap for 60: %v", err)
	}
	items, err := s.Items(ctx, role.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range []uint16{x, y} {
		if item, ok := findSlotItem(items, 0, slot); !ok || item.Quantity != 1 {
			t.Fatalf("slot %d lost items on refusal: %+v", slot, item)
		}
	}

	// Check the daily reset independently from the wall clock, including
	// consumption after the original event deadline in permanent mode.
	next := time.Now().AddDate(1, 0, 0)
	if err := s.RefreshDailyFatigue(ctx, next); err != nil {
		t.Fatal(err)
	}
	seed("UPDATE characters SET fatigue_used=110 WHERE id=?")
	out, used, limit, err = use44(x, sixty, next)
	check(44, 50, out, used, limit, err)
	out, used, limit, err = use44(y, thirty, next)
	check(44, 20, out, used, limit, err)
}
