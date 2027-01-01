package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDailyCashFatigue50Stage65Actual(t *testing.T) {
	source := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	backup := os.Getenv("DNF_TEST_DAILY_FATIGUE_SAVE")
	capture := os.Getenv("DNF_TEST_DAILY_FATIGUE_CAPTURE")
	if source == "" || backup == "" || capture == "" {
		t.Skip("actual stage65 source, save, capture required")
	}
	a, e := pvf.OpenScriptCache(source)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	raw, e := catalog.ReadScript(a, "stackable/cash/chn_490709073.stk")
	if e != nil {
		t.Fatal(e)
	}
	p, e := catalog.ParseFatiguePotion(catalog.DailyCashFatigue50, raw)
	if e != nil || !p.DailyDelete || p.MaxRemainingExclusive != 106 || p.Amount != 50 || p.CooldownMS != 1000 || p.DailyUses != 0 || !p.Village || !p.Dungeon {
		t.Fatal(p, e)
	}
	if _, e = catalog.ParseFatiguePotion(490709074, raw); e == nil {
		t.Fatal("unknown item borrowed daily effect")
	}
	a.SetPermanentItems(true)
	m, e := loadShopMedicines(a, catalog.CeraShop{})
	if e != nil {
		t.Fatal(e)
	}
	actual, e := os.ReadFile(filepath.Join(capture, "game-1798735756496110500-request-363-id-507.bin.decrypted"))
	if e != nil || len(actual) != 80 || binary.LittleEndian.Uint16(actual) != 108 || binary.LittleEndian.Uint32(actual[7:]) != gamewire.FatigueAction55 {
		t.Fatal(actual, e)
	}
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.FixedZone("CN", 8*3600))
	restore := func(name string) (string, *characters.Store) {
		t.Helper()
		b, e := os.ReadFile(backup)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(t.TempDir(), name+".sqlite")
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		s, e := characters.Open(path, characters.Policy{DailyFatigueReset: &characters.FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480}})
		if e != nil {
			t.Fatal(e)
		}
		return path, s
	}
	path, s := restore("use")
	defer func() { s.Close() }()
	if e = s.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenFatiguePotions(t.Context()); e != nil {
		t.Fatal(e)
	}
	open := func() *characters.Store {
		v, e := characters.Open(path, characters.Policy{DailyFatigueReset: &characters.FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480}})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	seed := func(query string) {
		if e := s.Close(); e != nil {
			t.Fatal(e)
		}
		db, e := sql.Open("sqlite", path)
		if e != nil {
			t.Fatal(e)
		}
		_, e = db.Exec(query)
		db.Close()
		if e != nil {
			t.Fatal(e)
		}
		s = open()
	}
	qty := func() int {
		items, e := s.Items(t.Context(), 1)
		if e != nil {
			t.Fatal(e)
		}
		n := 0
		for _, it := range items {
			if it.Space == 0 && it.Template == 490709073 {
				n += int(it.Quantity)
			}
		}
		return n
	}
	used, limit, e := s.FatigueState(t.Context(), 1)
	if e != nil || used != 156 || limit != 188 || qty() != 1 {
		t.Fatal(used, limit, qty(), e)
	}
	seed("UPDATE characters SET fatigue_used=82 WHERE id=1")
	if _, _, _, e = m.use507At(s, 1, actual, catalog.FatiguePotions{}, false, now, "threshold"); !errors.Is(e, characters.ErrFatigueFull) || qty() != 1 {
		t.Fatal("remaining106 must refuse and preserve", e)
	}
	seed("UPDATE characters SET fatigue_used=156 WHERE id=1")
	packets, used, limit, e := m.use507At(s, 1, actual, catalog.FatiguePotions{}, false, now, "actual-507")
	if e != nil || used != 106 || limit != 188 || qty() != 0 {
		t.Fatal(packets, used, limit, qty(), e)
	}
	if len(packets) != 3 || packets[0].ID != 507 || len(packets[0].Body) != 16 || packets[0].Body[0] != 1 || binary.LittleEndian.Uint16(packets[0].Body[1:]) != 108 || binary.LittleEndian.Uint32(packets[0].Body[4:]) != 58 || packets[0].Body[8] != 1 || packets[1].ID != 14 || packets[2].ID != 36 || binary.LittleEndian.Uint16(packets[2].Body) != 106 || binary.LittleEndian.Uint16(packets[2].Body[2:]) != 188 {
		t.Fatal("bad native ACK/N14/N36", packets)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = characters.Open(path, characters.Policy{DailyFatigueReset: &characters.FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480}})
	if e != nil {
		t.Fatal(e)
	}
	if used, limit, e = s.FatigueState(t.Context(), 1); e != nil || used != 106 || limit != 188 {
		t.Fatal("lost durable fatigue", used, limit, e)
	}
	// Replay after moving a *different* item to the old source slot:
	// the receipt must never consume the next item's quantity.
	seed("INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(1,108,490044466,1)")
	packets, used, limit, e = m.use507At(s, 1, actual, catalog.FatiguePotions{}, false, now.Add(time.Second), "actual-507")
	if e != nil || used != 106 || limit != 188 || len(packets) != 3 {
		t.Fatal("replay failed", used, limit, e)
	}
	items, e := s.Items(t.Context(), 1)
	if e != nil {
		t.Fatal(e)
	}
	other := false
	for _, it := range items {
		if it.Space == 0 && it.Slot == 108 && it.Template == 490044466 && it.Quantity == 1 {
			other = true
		}
	}
	if !other {
		t.Fatal("replay consumed next item")
	}
	// Correlated request key cannot be reused with another slot.
	changed := append([]byte(nil), actual...)
	binary.LittleEndian.PutUint16(changed, 109)
	if _, _, _, e = m.use507At(s, 1, changed, catalog.FatiguePotions{}, false, now.Add(time.Second), "actual-507"); e == nil {
		t.Fatal("mismatched receipt replay")
	}
	// Confirm the actual game-day expiry boundary on a separate untouched
	// copy, not by editing the user's installed game.
	_, exp := restore("expire")
	defer exp.Close()
	amount := func() int {
		items, e := exp.Items(t.Context(), 1)
		if e != nil {
			t.Fatal(e)
		}
		n := 0
		for _, it := range items {
			if it.Space == 0 && it.Template == 490709073 {
				n += int(it.Quantity)
			}
		}
		return n
	}
	if e = exp.RefreshDailyFatigue(t.Context(), now.Add(4*time.Hour+59*time.Minute)); e != nil || amount() != 1 {
		t.Fatal("deleted before 06:00", e)
	}
	if e = exp.RefreshDailyFatigue(t.Context(), now.Add(5*time.Hour)); e != nil || amount() != 0 {
		t.Fatal("expired item not cleared at 06:00", e)
	}
	if _, _, _, e = m.use507At(exp, 1, actual, catalog.FatiguePotions{}, false, now.Add(5*time.Hour), "expired"); e == nil {
		t.Fatal("expired potion used")
	}
	t.Log("actual slot108 C507: 32/188 → 82/188; threshold106 refused; inventory/balance saved, replay leaves new item unchanged; 06:00 exact source expiry")
}
