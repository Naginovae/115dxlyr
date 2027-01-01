package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func devilFixture(t *testing.T, ids ...uint32) []byte {
	t.Helper()
	// C64, the same fixed option tail occurs seven times.
	row, err := hex.DecodeString("000000d18901000100000000000000000000000000ffff0000000002000000ffff0000000031000000ffff000000000c000000ffff00000000")
	if err != nil || len(row) != 57 {
		t.Fatal(err, len(row))
	}
	b := []byte{0, 0, byte(len(ids)), 0}
	for _, id := range ids {
		binary.LittleEndian.PutUint32(row[3:], id)
		b = append(b, row...)
	}
	return append(b, make([]byte, (-len(b))&7)...)
}

func TestDevilCart567(t *testing.T) {
	b := devilFixture(t, 100817, 100882, 100539, 100540, 100541, 100537, 100538)
	rows, err := devilCart(b)
	if err != nil || len(b) != 408 || len(rows) != 7 || rows[2].CommodityID != 100539 || rows[6].CommodityID != 100538 || rows[6].Quantity != 1 {
		t.Fatalf("bad cart %+v %v", rows, err)
	}
	for _, index := range []int{0, 1, 2, 3, 4, 15, 16, 61, 407} {
		bad := bytes.Clone(b)
		bad[index]++
		if _, e := devilCart(bad); e == nil {
			t.Fatalf("accepted modified byte %d", index)
		}
	}
	for n := 0; n < len(b); n++ {
		if _, e := devilCart(b[:n]); e == nil {
			t.Fatalf("accepted truncated %d", n)
		}
	}
}

func TestDevilPurchase567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires local catalog")
	}
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		cache = filepath.Join(dir, "scripts.db")
	}
	a, e := pvf.OpenScriptCache(cache)
	check(e)
	defer a.Close()
	overlay, e := pvf.OpenScriptCache(filepath.Join(dir, "season-shop-56715.db"))
	check(e)
	defer overlay.Close()
	shop, e := overlay.Tokens("etc/(r)cerashop.etc")
	check(e)
	rules, e := catalog.ImportDevilContracts(a, shop)
	check(e)
	if rules.Products[103156].Price != 3880 || rules.Limits[6] != 6 || rules.Limits[3] != 10 || rules.Helpers[3] != 2681925 || !rules.DoubleJars[7110] {
		t.Fatal("wrong script projection")
	}
	db := openCNShopTest(t, filepath.Join(t.TempDir(), "temp.db"), catalog.ShopContracts{ByItem: map[uint32]catalog.ShopContract{35: {Type: 22, Seconds: 86400}}})
	check(db.OpenDevilContracts(ctx, rules))
	r, e := db.Create(ctx, "Devil", 0, make([]byte, 12))
	check(e)
	sibling, e := db.Create(ctx, "Other", 0, make([]byte, 12))
	check(e)
	_, e = db.Cera(ctx, r.ID, 5120)
	check(e)
	now := time.Now()
	var acks []uint32
	var status []byte
	var balance uint32
	session := devilSession{store: db, log: func(map[string]any) {}, send: func(k byte, id uint16, b []byte) error {
		switch id {
		case 64:
			if k != 1 || len(b) != 37 || b[0] != 1 || binary.LittleEndian.Uint32(b[32:]) != 1 {
				t.Fatalf("invalid ack %x", b)
			}
			acks = append(acks, binary.LittleEndian.Uint32(b[6:]))
		case 53:
			balance = binary.LittleEndian.Uint32(b[1:])
		case 897:
			if k != 1 || len(b) != 80 || b[0] != 1 || b[1] != 1 {
				t.Fatal("wrong S897")
			}
			status = b
		default:
			t.Fatalf("unexpected packet %d", id)
		}
		return nil
	}}
	b := devilFixture(t, 100817, 100882, 100539, 100540, 100541, 100537, 100538)
	if !session.buy(r.ID, "run:9", b, characters.Wallet{}, true) {
		t.Fatal("handled=false")
	}
	if len(acks) != 7 || acks[0] != 100817 || acks[6] != 100538 || balance != 3880 || len(status) != 80 || status[31] != 1 {
		t.Fatalf("acks=%v balance=%d state=%x", acks, balance, status)
	}
	state, e := db.DevilState(ctx, r.ID, now)
	check(e)
	if state.Until[0] != 0 || state.Used[2] != 1 {
		t.Fatalf("unexpected grant %+v", state)
	}
	for slot := 1; slot < 8; slot++ {
		seconds := int64(state.Until[slot]) - now.Unix()
		if seconds < 7*86400 || seconds > 7*86400+3 || binary.LittleEndian.Uint32(status[9+slot*9:]) != state.Until[slot] {
			t.Fatal(slot, seconds)
		}
	}
	other, e := db.DevilState(ctx, sibling.ID, now)
	check(e)
	if other.Until != state.Until || other.Used[2] != 0 {
		t.Fatal("account or daily scope")
	}
	rows, e := devilCart(b)
	check(e)
	full, e := devilCart(devilFixture(t, 103156))
	check(e)
	for _, bad := range [][]characters.CeraPurchaseItem{{rows[0], rows[0]}, {rows[0], {CommodityID: 100003, Quantity: 1}}, {{CommodityID: 100817, Quantity: ^uint32(0)}}, {full[0], rows[6]}} {
		if _, _, _, e = db.BuyDevil(ctx, r.ID, "bad", bad, now); e == nil {
			t.Fatalf("accepted bad purchase %+v", bad)
		}
	}
	after, fee, replay, e := db.BuyDevil(ctx, r.ID, "run:10", full, now)
	check(e)
	if replay || after != 0 || fee != 3880 {
		t.Fatal(after, fee, replay)
	}
	after, fee, replay, e = db.BuyDevil(ctx, r.ID, "run:9", rows, now)
	check(e)
	if !replay || after != 0 || fee != 1240 {
		t.Fatal("duplicate processed", after, fee, replay)
	}
	if _, _, _, e = db.BuyDevil(ctx, r.ID, "run:11", rows, now); e == nil {
		t.Fatal("insufficient funds")
	}
	updated, e := db.DevilState(ctx, r.ID, now)
	check(e)
	if updated.Until[0] != uint32(now.Unix()+30*86400) || updated.Until[6] != state.Until[6]+30*86400 {
		t.Fatal("wrong renewal", updated)
	}
	if !session.refresh(r.ID, true) {
		t.Fatal("refresh")
	}
	mail, e := db.PendingCNMail(ctx, r.ID, true)
	check(e)
	if len(mail) != 4 || mail[0].Attachment.Template != 2681922 {
		t.Fatal("helper mail", mail)
	}
	if e = db.UseDevilService(ctx, r.ID, 6, now, nil); e == nil {
		t.Fatal("repair without damage")
	}
	for i := 0; i < 10; i++ {
		check(db.UseDevilService(ctx, r.ID, 3, now, nil))
	}
	if e = db.UseDevilService(ctx, r.ID, 3, now, nil); e == nil {
		t.Fatal("excess buff")
	}
	next, e := db.DevilState(ctx, r.ID, now.Add(24*time.Hour))
	check(e)
	if next.Used[3] != 0 || next.Used[2] != 0 {
		t.Fatal("day did not reset")
	}
	expired, e := db.DevilState(ctx, r.ID, now.Add(38*24*time.Hour))
	check(e)
	if expired != (characters.DevilState{}) {
		t.Fatal("expiry failed")
	}
	item, e := db.GrantBagItem(ctx, r.ID, "old", 2682006, 1, 99, "[cera package]")
	check(e)
	_, e = db.UseDevilItem(ctx, r.ID, item.Slot, 2682006)
	check(e)
	if _, e = db.UseDevilItem(ctx, r.ID, item.Slot, 2682006); e == nil {
		t.Fatal("stale slot accepted")
	}
	last, e := db.DevilState(ctx, r.ID, time.Now())
	check(e)
	if last.Until[0] != updated.Until[0]+60*86400 || last.Used[6] != 0 {
		t.Fatal("legacy package or repair rollback failed")
	}
	if db.DevilQuestLoot(ctx, r.ID) != 2 {
		t.Fatal("quest assistant not applied")
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	check(e)
	for id := range rules.DoubleJars {
		def, ok := tickets.StackableDef(id)
		if !ok {
			t.Fatalf("missing jar %d", id)
		}
		table, e := devilJarTable(def)
		if e != nil || len(table) == 0 {
			t.Fatal(id, e)
		}
	}
	jar, e := db.GrantBagItem(ctx, r.ID, "doublejar", 7110, 2, 99, "[upgradable legacy]")
	check(e)
	session.lookup = func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[amulet]", Durability: 20}, true
	}
	session.send = func(k byte, op uint16, b []byte) error {
		if op == 27 && (k != 1 || len(b) != 224 || b[0] != 1 || binary.LittleEndian.Uint32(b[215:]) != 1) {
			t.Fatalf("bad C27 %x", b)
		}
		return nil
	}
	var p [8]byte
	binary.LittleEndian.PutUint16(p[2:], jar.Slot)
	for _, seq := range []uint16{500, 500} {
		if handled, ok := session.jar(r, p[:], seq, true, tickets, rules); !handled || !ok {
			t.Fatal("C27 not handled")
		}
	}
	bag, e := db.Items(ctx, r.ID)
	check(e)
	last, e = db.DevilState(ctx, r.ID, time.Now())
	check(e)
	remaining, ok := findSlotItem(bag, 0, jar.Slot)
	if !ok || remaining.Quantity != 1 || last.Used[1] != 1 || len(bag) != 3 {
		t.Fatal("jar double or replay", remaining, last, len(bag))
	}
}
