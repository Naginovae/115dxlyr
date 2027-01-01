package characters

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func eventExchangeFixture567(t *testing.T) *catalog.EventExchangeRules567 {
	t.Helper()
	path := os.Getenv("DNF_TEST_EVENT_EXCHANGE_567")
	if path == "" {
		t.Skip("actual source shop DB missing")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportEventExchange567(a)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestEventExchangeAccountQuotaAndReplay567(t *testing.T) {
	rules := eventExchangeFixture567(t)
	ctx, s, a, b, c := guildFixture(t)
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, id := range []uint32{490044371, 490043850} {
		if e := rules.MarkReady(id); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.db.Exec("UPDATE characters SET level=115 WHERE id IN(?,?,?)", a.ID, b.ID, c.ID); e != nil {
		t.Fatal(e)
	}
	a.Level, b.Level, c.Level = 115, 115, 115
	if _, e := s.db.Exec("INSERT INTO stackable_items VALUES(?,121,?,30),(?,121,?,30),(?,122,?,100)", a.ID, catalog.PrimevalExchangeCoin567, b.ID, catalog.PrimevalExchangeCoin567, a.ID, catalog.DestinyExchangeCoin567); e != nil {
		t.Fatal(e)
	}
	if e := s.PrepareEventAccountInventory567(ctx, a.ID); e != nil {
		t.Fatal(e)
	}
	if e := s.PrepareEventAccountInventory567(ctx, b.ID); e != nil {
		t.Fatal(e)
	}
	if e := s.PrepareEventAccountInventory567(ctx, c.ID); e != nil {
		t.Fatal(e)
	}
	balance := func(role int64, id uint32) uint32 {
		rows, _, e := s.EventAccountInventory567(ctx, role)
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range rows {
			if v.Template == id {
				return v.Quantity
			}
		}
		return 0
	}
	if balance(a.ID, catalog.PrimevalExchangeCoin567) != 60 || balance(b.ID, catalog.PrimevalExchangeCoin567) != 60 || balance(c.ID, catalog.PrimevalExchangeCoin567) != 0 {
		t.Fatal("account balance mismatch")
	}
	req := BuyRequest{Template: 490044371, Quantity: 1, Shop: catalog.PrimevalExchangeSeria567, NPC: 400001886, Slot: 0, PacketType: 36}
	x, e := s.BuyEventExchange567(ctx, a, rules, req, "a", now)
	if e != nil || x.Replay {
		t.Fatal(x, e)
	}
	x, e = s.BuyEventExchange567(ctx, a, rules, req, "a", now)
	if e != nil || !x.Replay {
		t.Fatal(x, e)
	}
	req.Shop, req.NPC = catalog.PrimevalExchangeTown567, 400001890
	if _, e = s.BuyEventExchange567(ctx, b, rules, req, "b", now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BuyEventExchange567(ctx, a, rules, req, "c", now); e != ErrSeasonQuota567 {
		t.Fatal("cross-shop account cap", e)
	}
	if balance(a.ID, catalog.PrimevalExchangeCoin567) != 20 {
		t.Fatal("quota or replay spent extra")
	}
	if _, e = s.BuyEventExchange567(ctx, c, rules, req, "other", now); e == nil {
		t.Fatal("foreign account spent coins")
	}
	if _, e = s.BuyEventExchange567(ctx, b, rules, req, "next", now.Add(7*24*time.Hour)); e != nil {
		t.Fatal("weekly failed", e)
	}
	if balance(a.ID, catalog.PrimevalExchangeCoin567) != 0 || balance(a.ID, catalog.DestinyExchangeCoin567) != 100 {
		t.Fatal("cross currency spent")
	}
	denied := BuyRequest{Template: 490043856, Quantity: 1, Shop: catalog.DestinyExchangeShop567, NPC: 400001876, Slot: 1, PacketType: 36}
	if _, e = s.BuyEventExchange567(ctx, a, rules, denied, "unsupported", now); e == nil || balance(a.ID, catalog.DestinyExchangeCoin567) != 100 {
		t.Fatal("unavailable product charged")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	used, e := usedBagSlots(ctx, tx, b.ID)
	if e != nil {
		t.Fatal(e)
	}
	row, e := placeStackable(ctx, tx, b.ID, catalog.PrimevalExchangeCoin567, 30, 0, 121, 176, used)
	if e != nil || row.Space != 44 {
		tx.Rollback()
		t.Fatal(row, e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	if balance(a.ID, catalog.PrimevalExchangeCoin567) != 30 {
		t.Fatal("grant not account-wide")
	}
}
func TestEventInventoryMigratedLegacy44Exact(t *testing.T) {
	p := os.Getenv("DNF_TEST_GUILD_MIGRATED_SAVE")
	if p == "" {
		t.Skip("no actual migrated copy")
	}
	raw, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(dst, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	var role int64
	if e = s.db.QueryRow("SELECT c.id FROM characters c JOIN legacy_character l ON l.character_id=c.id JOIN legacy_account_inventory_item i ON i.account_id=l.account_id LIMIT 1").Scan(&role); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if e = s.PrepareEventAccountInventory567(ctx, role); e != nil {
			t.Fatal(e)
		}
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM legacy_account_inventory_item").Scan(&n); e != nil {
		t.Fatal(e)
	}
	rows, _, e := s.EventAccountInventory567(ctx, role)
	if e != nil {
		t.Fatal(e)
	}
	actual := 0
	for _, x := range rows {
		if catalog.EventExchangeCurrency567(x.Template) {
			continue
		}
		var old []byte
		if e = s.db.QueryRow("SELECT state FROM legacy_account_inventory_item WHERE item_id=? AND slot=?", x.Template, x.Slot).Scan(&old); e != nil || !bytes.Equal(old, x.State) {
			t.Fatal("legacy raw mismatch", e)
		}
		actual++
	}
	if actual != n || n != 2 {
		t.Fatal(n, actual)
	}
	t.Logf("restored %d untouched space44 rows", n)
}
func TestEventExchangeBoxes567(t *testing.T) {
	r := eventExchangeFixture567(t)
	ctx, s, a, _, _ := guildFixture(t)
	if _, e := s.db.Exec("UPDATE characters SET level=115 WHERE id=?", a.ID); e != nil {
		t.Fatal(e)
	}
	for _, id := range []uint32{490043850, 490044461, 490043858} {
		if e := r.MarkReady(id); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.db.Exec("INSERT INTO stackable_items VALUES(?,65,490043850,2),(?,66,490044461,1),(?,67,490043858,1)", a.ID, a.ID, a.ID); e != nil {
		t.Fatal(e)
	}
	box, g, e := s.OpenEventExchangeBox567(ctx, a.ID, r, 65, 490043850, 1, 0, "fixed")
	if e != nil || box.Quantity != 1 || len(g) != 1 || g[0].Template != 490043214 {
		t.Fatal(box, g, e)
	}
	_, g, e = s.OpenEventExchangeBox567(ctx, a.ID, r, 65, 490043850, 1, 0, "fixed")
	if e != nil || len(g) != 1 {
		t.Fatal(g, e)
	}
	if _, _, e = s.OpenEventExchangeBox567(ctx, a.ID, r, 67, 490043858, 1, 1, "bad"); e == nil {
		t.Fatal("invalid choice")
	}
	box, g, e = s.OpenEventExchangeBox567(ctx, a.ID, r, 66, 490044461, 1, 0, "title")
	if e != nil || box.Quantity != 0 || len(g) != 1 {
		t.Fatal(box, g, e)
	}
}
