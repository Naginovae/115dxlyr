package characters

import (
	"dnflocal/internal/catalog"
	"testing"
)

func TestOrderOmenAtomicCommit(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE legacy_character_endkeeper_progress(character_id INTEGER PRIMARY KEY,coupon1 INTEGER,coupon2 INTEGER,coupon3 INTEGER,coupon4 INTEGER,free_entry_clears INTEGER,first_omen_obtained INTEGER); INSERT INTO legacy_character_endkeeper_progress VALUES(?,0,0,0,0,29,0)`, role); err != nil {
		t.Fatal(err)
	}
	before, err := s.LoadOrderOmen(ctx, role)
	if err != nil || before.Clears != 29 {
		t.Fatal(before, err)
	}
	after := before
	after.Clears++
	after.First = true
	after.Held[0] = 10416150
	dec := catalog.OrderOmenDecision{Before: before, After: after}
	if _, err = s.RecordOrderOmenDrops(ctx, role, "run", 8192, []MailAttachment{{Template: 10362432, Kind: "[material]", Count: 0}}, &dec); err == nil {
		t.Fatal("invalid loot saved")
	}
	got, err := s.LoadOrderOmen(ctx, role)
	if err != nil || got != before {
		t.Fatal(got, err)
	}
	items := []MailAttachment{{Template: 10362432, Kind: "[material]", Count: 2}}
	if _, err = s.RecordOrderOmenDrops(ctx, role, "run", 8192, items, &dec); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RecordOrderOmenDrops(ctx, role, "run", 8192, items, &dec); err == nil {
		t.Fatal("duplicate accepted")
	}
	got, err = s.LoadOrderOmen(ctx, role)
	if err != nil || got != after {
		t.Fatal(got, err)
	}
	if _, err = s.CollectOrderDrop(ctx, role, "run", 8192); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CollectOrderDrop(ctx, role, "run", 8192); err == nil {
		t.Fatal("duplicate pickup")
	}
}

func TestOrderOmenCouponGrantAndOpen(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	before := catalog.OrderOmenProgress{Held: [4]uint32{10416150, 10417545}, Clears: 30, First: true}
	_, err := s.db.ExecContext(ctx, `INSERT INTO order_omen_progress VALUES(?,10416150,10417545,0,0,30,1)`, role)
	if err != nil {
		t.Fatal(err)
	}
	dec := catalog.OrderOmenDecision{Before: before, After: catalog.OrderOmenProgress{Clears: 31, First: true}, Rewards: before.Held}
	items := []MailAttachment{{Template: 10362432, Kind: "[material]", Count: 2}}
	grants, err := s.RecordOrderOmenDrops(ctx, role, "coupons", 8192, items, &dec)
	if err != nil || len(grants) != 2 || grants[0].Template != 10416150 || grants[1].Template != 10417545 {
		t.Fatal(grants, err)
	}
	if _, err = s.RecordOrderOmenDrops(ctx, role, "coupons", 8192, items, &dec); err == nil {
		t.Fatal("duplicate coupon grant")
	}
	_, granted, err := s.UseBooster(ctx, BoosterUse{Role: role, Slot: grants[0].Slot, Template: 10416150, Count: 1, Origin: "coupon-open", Rewards: []BoosterReward{{Template: 10362432, Count: 2, Stackable: true, SlotMin: 121, SlotMax: 176}}})
	if err != nil || len(granted) != 1 {
		t.Fatal(granted, err)
	}
	if _, _, err = s.UseBooster(ctx, BoosterUse{Role: role, Slot: grants[0].Slot, Template: 10416150, Count: 1, Origin: "coupon-open-again", Rewards: []BoosterReward{{Template: 10362432, Count: 2, Stackable: true, SlotMin: 121, SlotMax: 176}}}); err == nil {
		t.Fatal("duplicate coupon open")
	}
}
