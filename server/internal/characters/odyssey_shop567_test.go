package characters

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestOdysseyShop567Envelope(t *testing.T) {
	b := make([]byte, 24)
	binary.LittleEndian.PutUint32(b, 10417797)
	binary.LittleEndian.PutUint32(b[4:], 1)
	binary.LittleEndian.PutUint32(b[8:], catalog.OdysseyShopID567)
	b[16] = 4
	if _, err := DecodeOdysseyBuy567(b); err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(b[12:], catalog.OdysseyShopNPC567)
	b[16] = 36
	if _, err := DecodeOdysseyBuy567(b); err != nil {
		t.Fatal(err)
	}
	for _, pos := range []int{4, 8, 12, 16, 22} {
		b[pos] ^= 1
		if _, err := DecodeOdysseyBuy567(b); err == nil {
			t.Fatal("accepted altered byte", pos)
		}
		b[pos] ^= 1
	}
}

func TestOdysseyShop567ExchangeAtomicity(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
		if _, err := os.Stat(cache); os.IsNotExist(err) {
			t.Skip("requires CN script cache")
		}
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	all, err := catalog.LoadShops(filepath.Join(filepath.Dir(cache), "shops.json"), a.Snapshot().Checksum)
	if err != nil {
		t.Fatal(err)
	}
	shop, err := catalog.LoadOdysseyShop567(a, all)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "odyssey.sqlite")
	s, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(s.OpenGameplay(ctx))
	check(s.OpenQuests(ctx))
	check(s.OpenOdyssey567(ctx))
	exec := func(sql string, args ...any) { t.Helper(); _, e := s.db.ExecContext(ctx, sql, args...); check(e) }
	options := []byte{0, 0, 0, 0, 255, 0, 1, 0, 2, 0, 0, 0}
	r, err := s.Create(ctx, "OdyShop", 16, options)
	check(err)
	plain, err := s.Create(ctx, "Other", 16, make([]byte, 12))
	check(err)
	exec("INSERT INTO wallets(character_id,gold) VALUES(?,12345)", r.ID)
	exec("INSERT INTO stackable_items VALUES(?,65,10418036,55),(?,66,10418036,25),(?,67,10418035,9),(?,65,10418036,100)", r.ID, r.ID, r.ID, plain.ID)
	assertQuantity := func(template, want uint32) {
		t.Helper()
		var got uint32
		check(s.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", r.ID, template).Scan(&got))
		if got != want {
			t.Fatalf("item %d got %d want %d", template, got, want)
		}
	}
	req := BuyRequest{Shop: catalog.OdysseyShopID567, NPC: catalog.OdysseyShopNPC567, PacketType: 36, Quantity: 1, Template: 10417797}
	if _, _, err = s.BuyOdyssey567(ctx, plain.ID, shop, req); !errors.Is(err, ErrOdysseyShopRole567) {
		t.Fatal("ordinary role", err)
	}
	buy := func(slot, template, count uint32) error {
		t.Helper()
		req.Slot, req.Template, req.Quantity = slot, template, count
		_, gold, e := s.BuyOdyssey567(ctx, r.ID, shop, req)
		if e == nil && gold != 12345 {
			t.Fatal("changed character gold", gold)
		}
		return e
	}
	check(buy(0, 10417797, 1))
	assertQuantity(10418036, 20)
	check(buy(13, 10419351, 1))
	assertQuantity(10417797, 0)
	assertQuantity(10419351, 1)
	if buy(13, 10419351, 1) == nil || buy(0, 10417798, 1) == nil {
		t.Fatal("invalid refund or slot mismatch")
	}
	if buy(4, 10419343, 3) == nil {
		t.Fatal("ignored missing silver")
	}
	assertQuantity(10418036, 20)
	for slot := 65; slot <= 96; slot++ {
		exec("INSERT OR IGNORE INTO stackable_items VALUES(?,?,777,1)", r.ID, slot)
	}
	if buy(4, 10419343, 1) == nil {
		t.Fatal("full bag accepted")
	}
	assertQuantity(10418036, 20)
	if n, e := s.OdysseyStaminaBought567(ctx, r.ID); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	check(buy(4, 10419343, 2)) // Debiting the final stack makes room.
	assertQuantity(10418036, 0)
	assertQuantity(10419343, 2)
	exec("DELETE FROM stackable_items WHERE character_id=? AND template=777", r.ID)
	exec("INSERT INTO odyssey_graduates567(character_id,original_options,source,graduated_at) VALUES(?,?,?,1)", r.ID, options, a.Snapshot().Checksum)
	exec("UPDATE characters SET options=zeroblob(12) WHERE id=?", r.ID)
	check(s.Close())
	s, err = Open(file)
	check(err)
	check(s.OpenOdyssey567(ctx))
	if ok, e := s.OdysseyShopEligible567(ctx, r.ID); e != nil || !ok {
		t.Fatal("graduate lost access", e)
	}
	check(buy(5, 10419343, 1))
	if e := buy(4, 10419343, 1); !errors.Is(e, ErrOdysseyShopLimit567) {
		t.Fatal("quota not shared", e)
	}
	if n, e := s.OdysseyStaminaBought567(ctx, r.ID); e != nil || n != 3 {
		t.Fatal(n, e)
	}
	if n, e := s.OdysseyStaminaBought567(ctx, plain.ID); e != nil || n != 0 {
		t.Fatal("quota leaked", n, e)
	}
	assertQuantity(10419343, 3)
	assertQuantity(10418035, 4)
	check(buy(10, 10418028, 2))
	check(buy(12, 10418029, 1))
	assertQuantity(10418035, 0)
	assertQuantity(10418028, 6)
	assertQuantity(10418029, 2)
}
