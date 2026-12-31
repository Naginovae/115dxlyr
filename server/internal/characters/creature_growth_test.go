package characters

import (
	"testing"
	"time"
)

func TestCreatureFatigueExperience(t *testing.T) {
	ctx := t.Context()
	s, r, _ := creatureFixture(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	levels := make([]uint32, 50)
	for i := range levels {
		levels[i] = uint32(i+1) * 3
	}
	if err := s.SetCreatureThresholds(levels); err != nil {
		t.Fatal(err)
	}
	levels[1] = levels[0]
	if err := s.SetCreatureThresholds(levels); err == nil {
		t.Fatal("non-increasing thresholds")
	}
	if err := s.SetCreatureThresholds(levels[:49]); err == nil {
		t.Fatal("truncated thresholds")
	}
	if none, err := s.ActiveCreature(ctx, r.ID); err != nil || none.ID != 0 || none.Creature != nil {
		t.Fatal(none, err)
	}
	if err := grantPetSample(ctx, s, r.ID, 400991307, "active"); err != nil {
		t.Fatal(err)
	}
	if err := grantPetSample(ctx, s, r.ID, 400991371, "cosmetic"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EquipmentSlotFlags(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO character_equipment_slots VALUES(?,?)", r.ID, SlotCreatureAppearance)
	exec("UPDATE characters SET fatigue=12 WHERE id=?", r.ID)
	for _, m := range []BagMove{
		{FromSpace: 7, FromSlot: 0, FromID: 400991307, ToSpace: 3, ToSlot: 26},
		{FromSpace: 7, FromSlot: 1, FromID: 400991371, ToSpace: 3, ToSlot: 33},
	} {
		if err := s.MoveCreature(ctx, r.ID, m, petSampleLookup); err != nil {
			t.Fatal(err)
		}
	}
	check := func(wantXP uint32, wantLevel byte) {
		t.Helper()
		active, err := s.ActiveCreature(ctx, r.ID)
		if err != nil || active.Creature == nil || active.Creature.Experience != wantXP || active.Creature.Level != wantLevel {
			t.Fatalf("xp=%d lv=%d, got %+v err=%v", wantXP, wantLevel, active.Creature, err)
		}
		all, err := s.Items(ctx, r.ID)
		if err != nil || len(all) != 2 || *all[0].Creature != *active.Creature || all[1].Creature.Experience != 0 {
			t.Fatal("appearance pet or state mismatch", err)
		}
	}
	check(0, 1)
	if _, _, charged, err := s.SpendFatigue(ctx, r.ID, "denied", 13); err == nil || charged {
		t.Fatal("fatigue exhausted")
	}
	if _, err := s.ChargeDungeonEntry(ctx, r.ID, "ticket", 5, []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: 1001, Name: "票"}}}}); err == nil {
		t.Fatal("accepted missing ticket")
	}
	check(0, 1)
	// A failed pet write must also roll back the original fatigue event.
	exec("CREATE TRIGGER fail_xp BEFORE UPDATE ON item_creature BEGIN SELECT raise(ABORT,'no write'); END")
	if _, _, charged, err := s.SpendFatigue(ctx, r.ID, "room", 3); err == nil || charged {
		t.Fatal("xp failure did not abort charge")
	}
	exec("DROP TRIGGER fail_xp")
	for i := 0; i < 2; i++ {
		if used, _, charged, err := s.SpendFatigue(ctx, r.ID, "room", 3); err != nil || charged != (i == 0) || used != 3 {
			t.Fatal(used, charged, err)
		}
		check(3, 2)
	}
	for i := 0; i < 2; i++ {
		if receipt, err := s.ChargeDungeonEntry(ctx, r.ID, "first", 2, nil); err != nil || receipt.Charged != (i == 0) {
			t.Fatal(receipt, err)
		}
		check(5, 2)
	}
	for i := 0; i < 2; i++ {
		if receipt, err := s.ChargeLegionEntry(ctx, r.ID, "legion", 2, nil, LegionAdmission{Content: 101, Limit: 1, Week: "weekly"}); err != nil || receipt.Charged != (i == 0) {
			t.Fatal(receipt, err)
		}
		check(7, 3)
	}
	admission := ConquestAdmission{Content: 24, CounterDungeon: 123, WeeklyEntries: 2, Fatigue: 4}
	if err := s.CheckConquestEntry(ctx, r.ID, admission, time.Now()); err != nil {
		t.Fatal(err)
	}
	check(7, 3)
	for i := 0; i < 2; i++ {
		if receipt, err := s.ChargeConquestEntry(ctx, r.ID, "conquest", admission, time.Now()); err != nil || receipt.Charged != (i == 0) {
			t.Fatal(receipt, err)
		}
		check(11, 4)
	}
	if receipt, err := s.ChargeDungeonEntry(ctx, r.ID, "last", 8, nil); err != nil || receipt.Spent != 1 {
		t.Fatal(receipt, err)
	}
	check(12, 5)
	exec("UPDATE characters SET fatigue=30 WHERE id=?", r.ID)
	exec("UPDATE item_creature SET satiety=0")
	if _, _, charged, err := s.SpendFatigue(ctx, r.ID, "starving", 1); err != nil || !charged {
		t.Fatal(err)
	}
	check(12, 5)
	exec("UPDATE item_creature SET satiety=100,experience=146,level=49 WHERE item_id=(SELECT id FROM items WHERE space=3 AND slot=26)")
	if _, _, charged, err := s.SpendFatigue(ctx, r.ID, "max", 5); err != nil || !charged {
		t.Fatal(err)
	}
	check(150, 50)
	if _, _, charged, err := s.SpendFatigue(ctx, r.ID, "maxed", 1); err != nil || !charged {
		t.Fatal(err)
	}
	check(150, 50)
}
