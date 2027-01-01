package characters

import (
	"dnflocal/internal/catalog"
	"testing"
	"time"
)

func TestMarriageLocalRelationshipTransactions(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if e := s.OpenMarriage(ctx); e != nil {
		t.Fatal(e)
	}
	spouse, e := s.Create(ctx, "Partner", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	third, e := s.Create(ctx, "OtherPartner", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET level=115 WHERE id IN (?,?,?)", r.ID, spouse.ID, third.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET account='another-account' WHERE id=?", third.ID); e != nil {
		t.Fatal(e)
	}
	rules := &catalog.MarriageRules{MinimumLevel: 30, DailyLove: 1, MaxLove: 999, RingTickets: map[byte]catalog.MarriageCost{1: {Item: 10002611, Count: 1}}, LoveItems: map[uint32]uint32{10002901: 1, 490706238: 520}}
	now := time.Now()
	if e = s.ChangeMarriage(ctx, r.ID, third.ID, 1, rules, now, "cross", []byte{1}); e == nil {
		t.Fatal("cross-account offline marriage permitted")
	}
	if e = s.ChangeMarriage(ctx, r.ID, spouse.ID, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	if e = s.ChangeMarriage(ctx, r.ID, spouse.ID, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	if e = s.ChangeMarriage(ctx, r.ID, spouse.ID, 2, rules, now, "marry", []byte{2}); e != nil {
		t.Fatal(e)
	}
	rel, e := s.Marriage(ctx, spouse.ID)
	if e != nil || rel.State != 4 || rel.Partner(spouse.ID) != r.ID {
		t.Fatal(rel, e)
	}
	if e = s.MarriageDaily(ctx, r.ID, rules, "20260101"); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageDaily(ctx, r.ID, rules, "20260101"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,10002611,1),(?,?,490706238,2)", r.ID, 70, r.ID, 71); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageRing(ctx, r.ID, 70, 1, rules, "ring", []byte{3}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageRing(ctx, r.ID, 70, 1, rules, "ring", []byte{3}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageLove(ctx, r.ID, 71, rules, "love", []byte{4}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageLove(ctx, r.ID, 71, rules, "cap", []byte{5}); e == nil {
		t.Fatal("love cap exceeded")
	}
	rel, e = s.Marriage(ctx, r.ID)
	if e != nil || rel.Love != 521 || rel.Ring != 1 {
		t.Fatal(rel, e)
	}
	var q uint32
	if e = s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND slot=71", r.ID).Scan(&q); e != nil || q != 1 {
		t.Fatal(q, e)
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[material]", Stackable: true, StackLimit: 999}, id == MarriageTicket || id == 10002901
	}
	if e = s.MarriageDailyTickets(ctx, r.ID, "20260101", lookup); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageDailyTickets(ctx, spouse.ID, "20260101", lookup); e != nil {
		t.Fatal(e)
	}
	if e = s.ChargeMarriageDungeon(ctx, r.ID, third.ID, "wrongparty", []byte{6}); e == nil {
		t.Fatal("not spouse entered")
	}
	if e = s.ChargeMarriageDungeon(ctx, r.ID, spouse.ID, "party", []byte{6}); e != nil {
		t.Fatal(e)
	}
	if e = s.ChargeMarriageDungeon(ctx, r.ID, spouse.ID, "party", []byte{6}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageDailyTickets(ctx, r.ID, "20260101", lookup); e != nil {
		t.Fatal(e)
	}
	if e = s.db.QueryRow("SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE template=?", MarriageTicket).Scan(&q); e != nil || q != 0 {
		t.Fatal(q, e)
	}
	if e = s.ChangeMarriage(ctx, r.ID, spouse.ID, 7, rules, now, "divorce", []byte{7}); e != nil {
		t.Fatal(e)
	}
	rel, e = s.Marriage(ctx, spouse.ID)
	if e != nil || rel.ID != 0 {
		t.Fatal(rel, e)
	}
}
func TestMarriageRoomTreeAndFurniture(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if e := s.OpenMarriage(ctx); e != nil {
		t.Fatal(e)
	}
	r2, e := s.Create(ctx, "TreePartner", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	rules := &catalog.MarriageRules{MinimumLevel: 1}
	now := time.Now()
	if e = s.ChangeMarriage(ctx, r.ID, r2.ID, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	if e = s.ChangeMarriage(ctx, r.ID, r2.ID, 2, rules, now, "marry", []byte{2}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,10002766,1),(?,?,10002905,2)", r.ID, 70, r.ID, 71); e != nil {
		t.Fatal(e)
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[material]", Stackable: true, StackLimit: 999}, id == 10002901
	}
	if e = s.MarriageTreeAction(ctx, r.ID, 1042, 70, 10002766, now, "20260101", "plant", []byte{3}, lookup, MarriageStored{}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageTreeAction(ctx, r.ID, 1043, 71, 10002905, now, "20260101", "water1", []byte{4}, lookup, MarriageStored{}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageTreeAction(ctx, r.ID, 1043, 71, 10002905, now, "20260101", "water2", []byte{5}, lookup, MarriageStored{}); e != nil {
		t.Fatal(e)
	}
	h, e := s.MarriageHome(ctx, r2.ID, "20260101")
	if e != nil || h.Tree.Growth != 30 || h.Tree.Waters != 2 {
		t.Fatal(h, e)
	}
	if e = s.MarriageTreeAction(ctx, r.ID, 1044, 0, 0, now, "20260101", "harvest", []byte{6}, lookup, MarriageStored{Item: 10002901, Count: 2}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageTreeAction(ctx, r.ID, 1044, 0, 0, now, "20260101", "harvest", []byte{6}, lookup, MarriageStored{Item: 10002901, Count: 2}); e != nil {
		t.Fatal(e)
	}
	rel, e := s.Marriage(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO wedding_room_storage VALUES(?,0,10002684,2)", rel.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.MoveMarriageFurniture(ctx, r.ID, 1, 0, 10002684, 0, 3, 10002684, "place", []byte{7}); e != nil {
		t.Fatal(e)
	}
	h, e = s.MarriageHome(ctx, r2.ID, "20260101")
	if e != nil || len(h.Room) != 1 || len(h.Storage) != 1 || h.Storage[0].Count != 1 {
		t.Fatal(h, e)
	}
	if e = s.MoveMarriageFurniture(ctx, r2.ID, 0, 3, 10002684, 1, 0, 10002684, "remove", []byte{8}); e != nil {
		t.Fatal(e)
	}
	h, e = s.MarriageHome(ctx, r.ID, "20260101")
	if e != nil || len(h.Room) != 0 || h.Storage[0].Count != 2 {
		t.Fatal(h, e)
	}
}

func TestMarriageLoveFurniturePurchase(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if e := s.OpenMarriage(ctx); e != nil {
		t.Fatal(e)
	}
	spouse, e := s.Create(ctx, "ShopPartner", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	rules := &catalog.MarriageRules{MinimumLevel: 1, DailyLove: 20, MaxLove: 999}
	now := time.Now()
	if e = s.ChangeMarriage(ctx, r.ID, spouse.ID, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	if e = s.ChangeMarriage(ctx, r.ID, spouse.ID, 2, rules, now, "marry", []byte{2}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarriageDaily(ctx, r.ID, rules, "20260101"); e != nil {
		t.Fatal(e)
	}
	d := catalog.Item{ID: 10002684, Kind: "[material]", Stackable: true, StackLimit: 99}
	a, e := s.BuyMarriageItem(ctx, r.ID, d, 2, 5, "buy", []byte{3})
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.BuyMarriageItem(ctx, r.ID, d, 2, 5, "buy", []byte{3})
	if e != nil || a.Slot != b.Slot || a.Quantity != b.Quantity {
		t.Fatal(b, e)
	}
	rel, e := s.Marriage(ctx, r.ID)
	if e != nil || rel.Love != 10 {
		t.Fatal(rel, e)
	}
	h, e := s.MarriageHome(ctx, spouse.ID, "20260101")
	if e != nil || len(h.Storage) != 1 || h.Storage[0].Count != 2 {
		t.Fatal(h, e)
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil || len(items) != 0 {
		t.Fatal(items, e)
	}
	if _, e = s.BuyMarriageItem(ctx, r.ID, d, 3, 5, "over", []byte{4}); e == nil {
		t.Fatal("insufficient love accepted")
	}
}
