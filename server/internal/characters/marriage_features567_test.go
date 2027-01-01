package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActualWeddingCeremonyCapsule567(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("real current source and copied old save")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportMarriage(a)
	if e != nil {
		t.Fatal(e)
	}
	cr, e := catalog.ImportWeddingCeremony567(a)
	if e != nil || cr.Types[0].Gold != 500000 || cr.Types[1].Gold != 2000000 || cr.Types[2].Gold != 0 || cr.Minutes[2] != 900 {
		t.Fatal(cr, e)
	}
	if e = catalog.ValidateWeddingCapsule567(a); e != nil {
		t.Fatal(e)
	}
	cat, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	if e = s.OpenMarriage(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenMarriageFeatures567(ctx); e != nil {
		t.Fatal(e)
	}
	r, e := s.List(ctx)
	if e != nil || len(r) != 71 {
		t.Fatal(e)
	}
	x, y := r[0].ID, r[1].ID
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.FixedZone("CN", 8*3600))
	if e = s.ChangeMarriage(ctx, x, y, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE wallets SET gold=10000000 WHERE character_id=?", x); e != nil {
		t.Fatal(e)
	}
	if e = s.OfferWedding567(ctx, x, y, 2, 0, cr, now, "free", []byte{2}, true); e == nil {
		t.Fatal("unknown fee type accepted")
	}
	// Real luxury ticket: a separate pair exercises atomic reserve, cancel/refund,
	// retry and successful attendance without affecting the existing ordinary tests.
	a1, a2 := r[2].ID, r[3].ID
	if e = s.ChangeMarriage(ctx, a1, a2, 1, rules, now, "lux-engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	used, e := usedBagSlots(ctx, tx, a1)
	if e != nil {
		t.Fatal(e)
	}
	aTicket, e := placeStackable(ctx, tx, a1, 2683401, 2, 1000, 121, 176, used)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	count := func() uint32 {
		var n uint32
		if e := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=2683401`, a1).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	n0 := count()
	gold0, e := s.Gold(ctx, a1)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.OfferWedding567(ctx, a1, a2, 2, 0, cr, now, "lux-offer", []byte{1}, true); e != nil || count() != n0 {
		t.Fatal(e, count())
	}
	lux, e := s.AcceptWedding567(ctx, a2, a1, true, 2, 0, 25, []uint32{6}, cr, now, "lux-accept", []byte{2}, true)
	if e != nil || lux.Escrow != 0 || lux.EscrowTicket != 2683401 || count() != n0-1 {
		t.Fatal(lux, count(), e)
	}
	if _, e = s.AcceptWedding567(ctx, a2, a1, true, 2, 0, 25, []uint32{6}, cr, now, "lux-accept", []byte{2}, true); e != nil || count() != n0-1 {
		t.Fatal(e, count())
	}
	if lux, e = s.FinishWedding567(ctx, a1, lux, false, now.Add(300*time.Second), true); e != nil || lux.State != 3 || lux.EscrowTicket != 0 || count() != n0 {
		t.Fatal(lux, e, count())
	}
	var slotCount uint32
	if e = s.db.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=2683401`, a1, aTicket.Slot).Scan(&slotCount); e != nil || slotCount != aTicket.Quantity {
		t.Fatal(slotCount, e)
	}
	if _, e = s.FinishWedding567(ctx, a2, lux, false, now.Add(310*time.Second), true); e != nil || count() != n0 {
		t.Fatal(e, count())
	}
	if e = s.OfferWedding567(ctx, a1, a2, 2, 0, cr, now.Add(310*time.Second), "lux2-offer", []byte{1}, true); e != nil {
		t.Fatal(e)
	}
	lux, e = s.AcceptWedding567(ctx, a2, a1, true, 2, 0, 25, []uint32{6}, cr, now.Add(310*time.Second), "lux2-accept", []byte{2}, true)
	if e != nil {
		t.Fatal(e)
	}
	if lux, e = s.FinishWedding567(ctx, a1, lux, true, now.Add(610*time.Second), true); e != nil || lux.State != 2 || count() != n0-1 {
		t.Fatal(lux, e, count())
	}
	rel2, e := s.Marriage(ctx, a1)
	if e != nil || rel2.Love != 100 {
		t.Fatal(rel2, e)
	}
	gold1, e := s.Gold(ctx, a1)
	if e != nil || gold0 != gold1 {
		t.Fatal(gold0, gold1, e)
	}
	if e = s.OfferWedding567(ctx, x, y, 0, 0, cr, now, "tentative", []byte{2}, false); e == nil {
		t.Fatal("unknown transport accepted")
	}
	if e = s.OfferWedding567(ctx, x, y, 0, 0, cr, now, "tentative", []byte{2}, true); e != nil {
		t.Fatal(e)
	}
	gold, e := s.Gold(ctx, x)
	if e != nil || gold != 10000000 {
		t.Fatal(gold, e)
	}
	if _, e = s.AcceptWedding567(ctx, x, y, true, 0, 0, 25, []uint32{6, 7}, cr, now, "wrong", []byte{3}, true); e == nil {
		t.Fatal("proposer accepted own request")
	}
	v, e := s.AcceptWedding567(ctx, y, x, true, 0, 0, 25, []uint32{6, 7}, cr, now, "accept", []byte{3}, true)
	if e != nil || v.State != 1 || v.Hall != 6 || v.Escrow != 500000 || v.StartAt != now.Unix()+300 {
		t.Fatal(v, e)
	}
	if _, e = s.AcceptWedding567(ctx, y, x, true, 0, 0, 25, []uint32{6, 7}, cr, now, "accept", []byte{3}, true); e != nil {
		t.Fatal(e)
	}
	gold, e = s.Gold(ctx, x)
	if e != nil || gold != 9500000 {
		t.Fatal(gold, e)
	}
	if e = s.ChangeMarriage(ctx, x, y, 2, rules, now, "direct", []byte{2}); e == nil {
		t.Fatal("bypassed paid reservation")
	}
	if _, e = s.FinishWedding567(ctx, x, v, true, now, true); e == nil {
		t.Fatal("finished before due")
	}
	finish := now.Add(300 * time.Second)
	if v, e = s.FinishWedding567(ctx, x, v, false, finish, true); e != nil || v.State != 3 {
		t.Fatal(v, e)
	}
	if _, e = s.FinishWedding567(ctx, y, v, false, finish, true); e != nil {
		t.Fatal(e)
	}
	gold, e = s.Gold(ctx, x)
	if e != nil || gold != 10000000 {
		t.Fatal("refund once", gold, e)
	}
	if e = s.OfferWedding567(ctx, x, y, 1, 1, cr, finish, "second", []byte{1}, true); e != nil {
		t.Fatal(e)
	}
	v, e = s.AcceptWedding567(ctx, y, x, true, 1, 1, 25, []uint32{6}, cr, finish, "second-accept", []byte{2}, true)
	if e != nil {
		t.Fatal(e)
	}
	if v, e = s.FinishWedding567(ctx, x, v, true, finish.Add(600*time.Second), true); e != nil || v.State != 2 {
		t.Fatal(v, e)
	}
	rel, e := s.Marriage(ctx, y)
	if e != nil || rel.State != 4 || rel.Love != 30 {
		t.Fatal(rel, e)
	}
	gold, e = s.Gold(ctx, x)
	if e != nil || gold != 8000000 {
		t.Fatal(gold, e)
	}
	c, e := s.WeddingCapsule567(ctx, x, now)
	if e != nil || c.Gauge != 0 {
		t.Fatal(c, e)
	}
	if _, e = s.WeddingCapsuleAction567(ctx, x, 1046, now, "make", []byte{1}, cat.StackableDef, true); e == nil {
		t.Fatal("unearned gauge used")
	}
	// Isolated seeded earned-gauge fixture; production never fabricates gauge.
	if _, e = s.db.Exec("UPDATE wedding_capsule_567 SET gauge=2 WHERE couple_id=? AND character_id=?", rel.ID, x); e != nil {
		t.Fatal(e)
	}
	if c, e = s.WeddingCapsuleAction567(ctx, x, 1046, now, "make", []byte{1}, cat.StackableDef, true); e != nil || c.Gauge != 0 || c.Owned != 1 {
		t.Fatal(c, e)
	}
	if c, e = s.WeddingCapsuleAction567(ctx, x, 1047, now, "give", []byte{1}, cat.StackableDef, true); e != nil || c.Owned != 0 {
		t.Fatal(c, e)
	}
	if c, e = s.WeddingCapsuleAction567(ctx, y, 1048, now, "take", []byte{1}, cat.StackableDef, true); e != nil || c.Taken != 1 || c.Pending != 0 {
		t.Fatal(c, e)
	}
	if _, e = s.WeddingCapsuleAction567(ctx, y, 1048, now, "take", []byte{1}, cat.StackableDef, true); e != nil {
		t.Fatal(e)
	}
	var qty uint32
	if e = s.db.QueryRow("SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", y, WeddingCapsuleItem567).Scan(&qty); e != nil || qty != 1 {
		t.Fatal("capsule claim twice", qty, e)
	}
	t.Log("real ceremony prices and booking/refund/dual attend, capsule state source guard and once-only claim")
}
