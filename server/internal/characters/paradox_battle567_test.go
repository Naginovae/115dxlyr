package characters

import (
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestParadoxBattle567Transactional(t *testing.T) {
	s, r := dungeonEntryStore(t, 156)
	ctx := t.Context()
	other, e := s.Create(ctx, "ParadoxOther", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET level=115 WHERE id IN (?,?)", r, other.ID); e != nil {
		t.Fatal(e)
	}
	cat, e := catalog.LoadParadoxBattles567(catalog.ParadoxSource567)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	b, e := s.ParadoxBoard567(ctx, r, cat.Board, nil, now, nil)
	if e != nil {
		t.Fatal(e)
	}
	valid := func(p catalog.ParadoxPrize567) error {
		if p.Dungeon == 0 {
			return fmt.Errorf("bad scene")
		}
		return nil
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[booster]", Stackable: true, StackLimit: 9999}, true
	}
	if _, e = s.AdmitParadoxBattle567(ctx, r, cat, 1, 3, valid); e == nil {
		t.Fatal("out of order main")
	}
	if _, e = s.AdmitParadoxBattle567(ctx, r, cat, 0, 3, func(catalog.ParadoxPrize567) error { return fmt.Errorf("bad map") }); e == nil {
		t.Fatal("bad scene charged")
	}
	paid, e := s.AdmitParadoxBattle567(ctx, r, cat, 0, 3, valid)
	if e != nil || paid.Prize.Dungeon != 100005015 || paid.Prize.Item != 10417853 {
		t.Fatal(paid, e)
	}
	retry, e := s.AdmitParadoxBattle567(ctx, r, cat, 0, 3, valid)
	if e != nil || retry.Token != paid.Token {
		t.Fatal("paid replay", retry, e)
	}
	if _, e = s.AdmitParadoxBattle567(ctx, other.ID, cat, 0, 3, valid); e == nil {
		t.Fatal("foreign account role resumed")
	}
	b, e = s.ParadoxBoard567(ctx, r, cat.Board, nil, now, nil)
	if e != nil || b.Center != 0 {
		t.Fatal("ticket not exactly once", b, e)
	}
	if _, e = s.SettleParadoxBattle567(ctx, r, cat, paid.Token, false, true, paid.Prize.Dungeon, now, lookup); e == nil {
		t.Fatal("unloaded kill accepted")
	}
	if _, e = s.SettleParadoxBattle567(ctx, r, cat, paid.Token, true, true, paid.Prize.Dungeon+1, now, lookup); e == nil {
		t.Fatal("wrong dungeon accepted")
	}
	if _, e = s.SettleParadoxBattle567(ctx, r, cat, paid.Token, true, true, paid.Prize.Dungeon, now, func(uint32) (catalog.Item, bool) { return catalog.Item{}, false }); e == nil {
		t.Fatal("missing reward accepted")
	}
	out, e := s.SettleParadoxBattle567(ctx, r, cat, paid.Token, true, true, paid.Prize.Dungeon, now, lookup)
	if e != nil || out.Board.Cleared&(1<<3) == 0 || out.Mailed {
		t.Fatal(out, e)
	}
	again, e := s.SettleParadoxBattle567(ctx, r, cat, paid.Token, true, true, paid.Prize.Dungeon, now, lookup)
	if e != nil || !again.Replay {
		t.Fatal("settlement replay", again, e)
	}
	var qty uint32
	if e = s.db.QueryRow("SELECT sum(quantity) FROM stackable_items WHERE character_id=? AND template=?", r, paid.Prize.Item).Scan(&qty); e != nil || qty != paid.Prize.Quantity {
		t.Fatal(qty, e)
	}
	// Next four central stages consume one newly refilled ticket each day;
	// after five clears this account advances with no fake cleared nodes.
	for i := byte(1); i < 5; i++ {
		now = now.Add(24 * time.Hour)
		if _, e = s.ParadoxBoard567(ctx, r, cat.Board, nil, now, nil); e != nil {
			t.Fatal(e)
		}
		p, e := s.AdmitParadoxBattle567(ctx, r, cat, i, 3, valid)
		if e != nil {
			t.Fatal(e)
		}
		out, e = s.SettleParadoxBattle567(ctx, r, cat, p.Token, true, true, p.Prize.Dungeon, now, lookup)
		if e != nil {
			t.Fatal(e)
		}
	}
	if out.Board.Region != 1 || out.Board.Cleared != 0 || out.Board.Visible != paradoxCenterMask567 {
		t.Fatal("advance state", out.Board)
	}
	// Force bag full with valid test items, so original fallback mail is one
	// durable reward, preserving the board transaction.
	b = out.Board
	b.Center = 1
	raw, _ := json.Marshal(b)
	if _, e = s.db.Exec("UPDATE paradox_board_567 SET state=?", raw); e != nil {
		t.Fatal(e)
	}
	for i := 65; i <= 120; i++ {
		if _, e = s.db.Exec("INSERT OR REPLACE INTO stackable_items VALUES(?,?,?,1)", r, i, 999999); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.db.Exec("DELETE FROM stackable_items WHERE character_id=? AND template=10417853", r); e != nil {
		t.Fatal(e)
	}
	p, e := s.AdmitParadoxBattle567(ctx, r, cat, 0, 3, valid)
	if e != nil {
		t.Fatal(e)
	}
	out, e = s.SettleParadoxBattle567(ctx, r, cat, p.Token, true, true, p.Prize.Dungeon, now, lookup)
	if e != nil || !out.Mailed {
		t.Fatal("mail fallback", out, e)
	}
	mails, e := s.PendingCNMail(ctx, r, true)
	if e != nil || len(mails) != 1 || mails[0].Attachment.Template != p.Prize.Item || mails[0].Attachment.Count != p.Prize.Quantity {
		t.Fatal(mails, e)
	}
}
