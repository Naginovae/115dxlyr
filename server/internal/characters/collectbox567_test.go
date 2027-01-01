package characters

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func testCollectBoxRules567() *catalog.CollectBox567 {
	return &catalog.CollectBox567{Boxes: map[byte]map[uint32]uint32{1: {1001: 1, 1002: 2}, 2: {1003: 2}}, Buffs: map[uint32]catalog.CollectBoxBuff567{1: {Fame: 30}, 2: {Fame: 55}}}
}
func openCollectBoxStore567(t *testing.T) (*Store, Role, Role, Role) {
	t.Helper()
	ctx := context.Background()
	s, e := Open(filepath.Join(t.TempDir(), "save.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	a, e := s.Create(ctx, "CollectA", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Create(ctx, "CollectB", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	other, e := s.Create(ctx, "CollectOther", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`UPDATE characters SET account='other-account' WHERE id=?`, other.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenCollectBox567(ctx, testCollectBoxRules567()); e != nil {
		t.Fatal(e)
	}
	return s, a, b, other
}
func TestCollectBoxAtomicRoundtrip567(t *testing.T) {
	ctx := context.Background()
	s, a, b, other := openCollectBoxStore567(t)
	rules := testCollectBoxRules567()
	def := catalog.Item{ID: 1001, Stackable: true, Kind: "[waste]", StackLimit: 3}
	snap, e := s.SelectCollectBox567(ctx, a.ID, 1, rules)
	if e != nil || snap.ExpiresAt != CollectBoxPermanentExpiry567 {
		t.Fatal(snap, e)
	}
	if _, e = s.db.Exec(`INSERT INTO stackable_items VALUES(?,?,?,?)`, a.ID, 65, def.ID, 2); e != nil {
		t.Fatal(e)
	}
	failed := errors.New("preflight failed")
	if _, _, _, e = s.PlaceCollectBox567(ctx, a.ID, 1, 65, def, rules, snap.Revision, time.Now(), func(CollectBoxSnapshot567, Item, bool) error { return failed }); !errors.Is(e, failed) {
		t.Fatal(e)
	}
	current, e := s.CollectBox567(ctx, a.ID, rules)
	if e != nil || len(current.Items) != 0 || current.Revision != snap.Revision {
		t.Fatal(current, e)
	}
	after, row, present, e := s.PlaceCollectBox567(ctx, a.ID, 1, 65, def, rules, snap.Revision, time.Now(), nil)
	if e != nil || !present || row.Quantity != 1 || len(after.Items) != 1 {
		t.Fatalf("place: %+v %+v %v %v", after, row, present, e)
	}
	if _, _, _, e = s.PlaceCollectBox567(ctx, a.ID, 1, 65, def, rules, snap.Revision, time.Now(), nil); e == nil {
		t.Fatal("stale replay accepted")
	}
	if _, _, _, e = s.PlaceCollectBox567(ctx, a.ID, 1, 65, def, rules, after.Revision, time.Now(), nil); e == nil {
		t.Fatal("duplicate template accepted")
	}
	share, e := s.CollectBox567(ctx, b.ID, rules)
	if e != nil || share.Box != 1 || len(share.Items) != 1 {
		t.Fatal(share, e)
	}
	outsider, e := s.SelectCollectBox567(ctx, other.ID, 1, rules)
	if e != nil || len(outsider.Items) != 0 {
		t.Fatal(outsider, e)
	}
	if _, _, e = s.TakeCollectBox567(ctx, other.ID, 1, def, rules, outsider.Revision, nil); e == nil {
		t.Fatal("other account withdrew orb")
	}
	if _, _, e = s.TakeCollectBox567(ctx, b.ID, 1, def, rules, share.Revision, func(CollectBoxSnapshot567, Item, bool) error { return failed }); !errors.Is(e, failed) {
		t.Fatal(e)
	}
	check, e := s.CollectBox567(ctx, b.ID, rules)
	if e != nil || len(check.Items) != 1 {
		t.Fatal(check, e)
	}
	taken, row, e := s.TakeCollectBox567(ctx, b.ID, 1, def, rules, share.Revision, nil)
	if e != nil || len(taken.Items) != 0 || row.Quantity != 1 {
		t.Fatal(taken, row, e)
	}
	var sum int
	if e = s.db.QueryRow(`SELECT sum(quantity) FROM stackable_items WHERE template=?`, def.ID).Scan(&sum); e != nil || sum != 2 {
		t.Fatal(sum, e)
	}
	if _, _, e = s.TakeCollectBox567(ctx, b.ID, 1, def, rules, share.Revision, nil); e == nil {
		t.Fatal("duplicate take accepted")
	}
}
func TestCollectBoxFullBagAndExpiry567(t *testing.T) {
	ctx := context.Background()
	s, a, b, _ := openCollectBoxStore567(t)
	rules := testCollectBoxRules567()
	def := catalog.Item{ID: 1001, Stackable: true, Kind: "[waste]", StackLimit: 3}
	snap, e := s.SelectCollectBox567(ctx, a.ID, 1, rules)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO stackable_items VALUES(?,?,?,?)`, a.ID, 65, def.ID, 1); e != nil {
		t.Fatal(e)
	}
	placed, _, present, e := s.PlaceCollectBox567(ctx, a.ID, 1, 65, def, rules, snap.Revision, time.Now(), nil)
	if e != nil || present {
		t.Fatal(placed, present, e)
	}
	for slot := 65; slot < 97; slot++ {
		if _, e = s.db.Exec(`INSERT INTO stackable_items VALUES(?,?,?,?)`, b.ID, slot, 9999, 1); e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e = s.TakeCollectBox567(ctx, b.ID, 1, def, rules, placed.Revision, nil); e == nil {
		t.Fatal("full bag accepted")
	}
	if _, e = s.db.Exec(`UPDATE account_collectbox_expiry567 SET expires_at=? WHERE account=? AND box_id=1`, time.Now().Add(-time.Hour).Unix(), placed.Account); e != nil {
		t.Fatal(e)
	}
	expired, e := s.CollectBox567(ctx, a.ID, rules)
	if e != nil || expired.Active(time.Now()) || len(expired.Items) != 1 {
		t.Fatal(expired, e)
	}
	// an expired box is not allowed to consume another orb, but the owner may recover held material.
	if _, e = s.db.Exec(`INSERT INTO stackable_items VALUES(?,?,?,?)`, a.ID, 65, 1002, 1); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e = s.PlaceCollectBox567(ctx, a.ID, 1, 65, catalog.Item{ID: 1002, Stackable: true, Kind: "[waste]"}, rules, expired.Revision, time.Now(), nil); e == nil {
		t.Fatal("expired box consumed orb")
	}
	if _, _, e = s.TakeCollectBox567(ctx, a.ID, 1, def, rules, expired.Revision, nil); e != nil {
		t.Fatal(e)
	}
}
func TestCollectBoxRealMigration567(t *testing.T) {
	src := os.Getenv("DNF_TEST_COLLECTBOX_LEGACY")
	scripts := os.Getenv("DNF_TEST_COLLECTBOX_SCRIPTS")
	if src == "" || scripts == "" {
		t.Skip("local migration fixture required")
	}
	ctx := context.Background()
	a, e := pvf.OpenScriptCache(scripts)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadCollectBox567(a)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(src)
	if e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(t.TempDir(), "fixture.sqlite")
	if e = os.WriteFile(dest, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	if e = s.OpenCollectBox567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	snap, e := s.CollectBox567(ctx, 1, rules)
	if e != nil || snap.Box != 20 || snap.Revision != 16 || len(snap.Items) != 10 || snap.ExpiresAt != CollectBoxPermanentExpiry567 {
		t.Fatal(snap, e)
	}
	fame, _, e := rules.Project(snap.Box, snap.Items)
	if e != nil || fame != 425 {
		t.Fatal(fame, e)
	}
	var matches, expiry, orig int
	if e = s.db.QueryRow(`SELECT count(*) FROM account_collectbox_item567 n JOIN legacy_account_collectbox_item o ON n.box_id=o.box_id AND n.template=o.item_id AND n.source_instance=o.source_instance AND n.source_slot=o.source_slot AND n.state=o.state`).Scan(&matches); e != nil || matches != 10 {
		t.Fatal(matches, e)
	}
	if e = s.db.QueryRow(`SELECT count(*) FROM account_collectbox_expiry567 WHERE expires_at=?`, CollectBoxPermanentExpiry567).Scan(&expiry); e != nil || expiry != 21 {
		t.Fatal(expiry, e)
	}
	if e = s.db.QueryRow(`SELECT count(*) FROM legacy_account_collectbox_item`).Scan(&orig); e != nil || orig != 10 {
		t.Fatal(orig, e)
	}
	// Remove a migrated item, reopen, and run migration again. It must not
	// re-grant the original orb or overwrite current revision/selection.
	def := catalog.Item{ID: snap.Items[0], Stackable: true, Kind: "[waste]"}
	after, _, e := s.TakeCollectBox567(ctx, 1, 20, def, rules, snap.Revision, nil)
	if e != nil || len(after.Items) != 9 {
		t.Fatal(after, e)
	}
	s.Close()
	s, e = Open(dest)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.OpenCollectBox567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	again, e := s.CollectBox567(ctx, 2, rules)
	if e != nil || again.Revision != after.Revision || len(again.Items) != 9 {
		t.Fatal(again, e)
	}
}
