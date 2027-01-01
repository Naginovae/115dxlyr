package characters

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestProficiency567AtomicReplayAndCap(t *testing.T) {
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := Open(filepath.Join(t.TempDir(), "proficiency.db"))
	check(e)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	a, e := s.Create(ctx, "HonorA", 0, make([]byte, 12))
	check(e)
	b, e := s.Create(ctx, "HonorB", 0, make([]byte, 12))
	check(e)
	rules := catalog.Proficiency567{Requirements: []uint64{100, 120, 150}, MaxLevelExperience: 42}
	const id = 10327268
	resolve := func(template uint32) (catalog.ProficiencyCapsule567, bool) {
		return catalog.ProficiencyCapsule567{Template: template, Experience: 100, Minimum: -1, Maximum: 115}, template == id
	}
	capsule, e := s.GrantBagItem(ctx, a.ID, "capsules", id, 2, 0, "[etc]")
	check(e)
	req := make([]byte, 16)
	binary.LittleEndian.PutUint16(req, capsule.Slot)
	req[2] = 2
	// Force a late inventory mutation failure after progress and receipt writes.
	_, e = s.db.ExecContext(ctx, `CREATE TRIGGER block_honor_capsule BEFORE DELETE ON stackable_items BEGIN SELECT RAISE(ABORT,'rollback'); END;`)
	check(e)
	if _, e = s.UseProficiency567(ctx, a.ID, "p1", req, rules, resolve); e == nil {
		t.Fatal("failed source deletion was accepted")
	}
	state, e := s.Proficiency567(ctx, a.ID, rules)
	check(e)
	if state != (catalog.ProficiencyState567{Level: 1}) {
		t.Fatal("experience survived rollback")
	}
	var qty, receipts int
	check(s.db.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=?`, a.ID, capsule.Slot).Scan(&qty))
	check(s.db.QueryRowContext(ctx, "SELECT count(*) FROM item_use_replay").Scan(&receipts))
	if qty != 2 || receipts != 0 {
		t.Fatal("capsule/receipt mutated during rollback")
	}
	_, e = s.db.ExecContext(ctx, "DROP TRIGGER block_honor_capsule")
	check(e)
	first, e := s.UseProficiency567(ctx, a.ID, "p1", req, rules, resolve)
	check(e)
	if first.Replayed || first.Source.Quantity != 0 || first.State != (catalog.ProficiencyState567{Level: 2, Experience: 80}) || len(first.Response) != 16 || first.Response[0] != 1 || first.Response[3] != 0x1a {
		t.Fatalf("first capsule use %+v", first)
	}
	replay, e := s.UseProficiency567(ctx, a.ID, "p1", req, rules, resolve)
	check(e)
	if !replay.Replayed || replay.State != first.State || replay.Source.Template != 0 {
		t.Fatalf("replay %+v", replay)
	}
	req[2] = 1
	if _, e = s.UseProficiency567(ctx, a.ID, "p1", req, rules, resolve); e == nil {
		t.Fatal("changed replay accepted")
	}
	_, e = s.GrantBagItem(ctx, a.ID, "more", id, 3, 0, "[etc]")
	check(e)
	second, e := s.UseProficiency567(ctx, a.ID, "p2", req, rules, resolve)
	check(e)
	if second.State != (catalog.ProficiencyState567{Level: 3, Experience: 30}) {
		t.Fatalf("second %+v", second)
	}
	third, e := s.UseProficiency567(ctx, a.ID, "p3", req, rules, resolve)
	check(e)
	if third.State != (catalog.ProficiencyState567{Level: 3, Experience: 42}) || third.Source.Quantity != 1 {
		t.Fatalf("cap %+v", third)
	}
	if _, e = s.UseProficiency567(ctx, a.ID, "p4", req, rules, resolve); e == nil {
		t.Fatal("max-level full capsule consumed")
	}
	check(s.db.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=?`, a.ID, capsule.Slot).Scan(&qty))
	if qty != 1 {
		t.Fatal("max-level rejection lost capsule")
	}
	other, e := s.Proficiency567(ctx, b.ID, rules)
	check(e)
	if other.Level != 1 || other.Experience != 0 {
		t.Fatal("other character changed")
	}
	xp, e := s.TotalExperience(ctx, a.ID)
	check(e)
	if xp != 0 {
		t.Fatal("ordinary character XP changed")
	}
	var level int
	check(s.db.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=?", a.ID).Scan(&level))
	if level != 1 {
		t.Fatal("ordinary character level changed")
	}
}

func TestProficiency567LegacyReadAndPromotion(t *testing.T) {
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := Open(filepath.Join(t.TempDir(), "legacy-proficiency.db"))
	check(e)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	a, e := s.Create(ctx, "HonorOld", 0, make([]byte, 12))
	check(e)
	rules := catalog.Proficiency567{Requirements: []uint64{100, 120, 150}, MaxLevelExperience: 42}
	_, e = s.db.ExecContext(ctx, "CREATE TABLE legacy_character_proficiency(character_id INTEGER,level INTEGER,experience INTEGER)")
	check(e)
	_, e = s.db.ExecContext(ctx, "INSERT INTO legacy_character_proficiency VALUES(?,2,5)", a.ID)
	check(e)
	state, e := s.Proficiency567(ctx, a.ID, rules)
	check(e)
	if state != (catalog.ProficiencyState567{Level: 2, Experience: 5}) {
		t.Fatal("legacy state lost")
	}
	var exists bool
	check(s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='character_proficiency_567')").Scan(&exists))
	if exists {
		t.Fatal("read created native row/table")
	}
	item, e := s.GrantBagItem(ctx, a.ID, "legacy capsule", 10327268, 1, 0, "[etc]")
	check(e)
	req := make([]byte, 16)
	binary.LittleEndian.PutUint16(req, item.Slot)
	req[2] = 1
	resolve := func(template uint32) (catalog.ProficiencyCapsule567, bool) {
		return catalog.ProficiencyCapsule567{Template: template, Experience: 150, Minimum: -1, Maximum: 115}, template == 10327268
	}
	result, e := s.UseProficiency567(ctx, a.ID, "promotion", req, rules, resolve)
	check(e)
	if result.State != (catalog.ProficiencyState567{Level: 3, Experience: 5}) {
		t.Fatal("legacy progress not promoted")
	}
	var oldLv, oldXP int
	check(s.db.QueryRowContext(ctx, "SELECT level,experience FROM legacy_character_proficiency WHERE character_id=?", a.ID).Scan(&oldLv, &oldXP))
	if oldLv != 2 || oldXP != 5 {
		t.Fatal("legacy record destroyed")
	}
}
