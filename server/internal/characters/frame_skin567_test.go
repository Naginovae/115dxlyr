package characters

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestFrameSkin567MigratedOwnershipAndSelection(t *testing.T) {
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := Open(filepath.Join(t.TempDir(), "skins.sqlite"))
	check(e)
	defer s.Close()
	a, e := s.Create(ctx, "First", 0, make([]byte, 12))
	check(e)
	b, e := s.Create(ctx, "Other", 0, make([]byte, 12))
	check(e)
	c, e := s.Create(ctx, "Different", 0, make([]byte, 12))
	check(e)
	checkExec := func(q string, args ...any) { t.Helper(); _, e := s.db.ExecContext(ctx, q, args...); check(e) }
	checkExec(`UPDATE characters SET account='account-a' WHERE id IN (?,?)`, a.ID, b.ID)
	checkExec(`UPDATE characters SET account='account-b' WHERE id=?`, c.ID)
	checkExec(`CREATE TABLE legacy_character(character_id INTEGER,account_id INTEGER);
        CREATE TABLE legacy_character_skin(character_id INTEGER,skin_id INTEGER);
        CREATE TABLE legacy_account_skin(account_id INTEGER,skin_id INTEGER);
        CREATE TABLE legacy_character_skin_selection(character_id INTEGER,category INTEGER,skin_ids BLOB);
        CREATE TABLE legacy_character_skin_raid_frame(character_id INTEGER,skin_id INTEGER);`)
	checkExec(`INSERT INTO legacy_character VALUES(?,1),(?,1),(?,2)`, a.ID, b.ID, c.ID)
	checkExec(`INSERT INTO legacy_character_skin VALUES(?,420000040),(?,420000040),(?,61000),(?,470000000),(?,101040575),(?,62000)`, a.ID, a.ID, a.ID, a.ID, a.ID, c.ID)
	checkExec(`INSERT INTO legacy_account_skin VALUES(1,420000040),(1,51000),(1,470000000),(2,420000041)`)
	checkExec(`INSERT INTO legacy_character_skin_selection VALUES(?,0,?),(?,2,?),(?,0,?)`, a.ID, frameSkinBlob567([]uint32{420000040, 50000, 60000}), a.ID, frameSkinBlob567([]uint32{1}), c.ID, frameSkinBlob567([]uint32{420000041, 50000, 62000}))
	checkExec(`INSERT INTO legacy_character_skin_raid_frame VALUES(?,470000000)`, a.ID)
	defaults := [3]uint32{20000, 50000, 60000}
	raidDefault := uint32(80000)
	families := map[uint32]byte{20000: 0, 420000040: 0, 420000041: 0, 50000: 1, 51000: 1, 60000: 2, 61000: 2, 62000: 2, 80000: 3, 470000000: 3}
	family := func(id uint32) (byte, bool) { f, ok := families[id]; return f, ok }
	state, e := s.FrameSkins567(ctx, a.ID, defaults, raidDefault, family)
	check(e)
	if state.Selected != [3]uint32{420000040, 50000, 60000} || !slices.Equal(state.Raid, []uint32{470000000}) || !slices.Equal(state.Character, []uint32{20000, 50000, 60000, 61000, 80000}) || !slices.Equal(state.Account, []uint32{51000, 420000040, 470000000}) {
		t.Fatalf("bad migrated snapshot %+v", state)
	}
	other, e := s.FrameSkins567(ctx, b.ID, defaults, raidDefault, family)
	check(e)
	if other.Selected != defaults || !slices.Contains(other.Account, 420000040) || slices.Contains(other.Character, 61000) {
		t.Fatalf("account/role isolation %+v", other)
	}
	diff, e := s.FrameSkins567(ctx, c.ID, defaults, raidDefault, family)
	check(e)
	if diff.Selected != [3]uint32{420000041, 50000, 62000} || slices.Contains(diff.Account, 420000040) {
		t.Fatalf("cross-account leak %+v", diff)
	}
	var ids [20]uint32
	copy(ids[:], []uint32{420000040, 51000, 61000})
	after, e := s.SelectFrameSkins567(ctx, a.ID, defaults, raidDefault, family, 0, ids)
	check(e)
	if after.Selected != [3]uint32{420000040, 51000, 61000} {
		t.Fatal(after)
	}
	ids[2] = 62000
	if _, e = s.SelectFrameSkins567(ctx, a.ID, defaults, raidDefault, family, 0, ids); e == nil {
		t.Fatal("foreign frame accepted")
	}
	ids = [20]uint32{470000000}
	after, e = s.SelectFrameSkins567(ctx, a.ID, defaults, raidDefault, family, 4, ids)
	check(e)
	if !slices.Equal(after.Raid, []uint32{80000}) {
		t.Fatal(after)
	}
	after, e = s.FrameSkins567(ctx, a.ID, defaults, raidDefault, family)
	check(e)
	if after.Selected != [3]uint32{420000040, 51000, 61000} || !slices.Equal(after.Raid, []uint32{80000}) {
		t.Fatal(after)
	}
	var raw []byte
	check(s.db.QueryRowContext(ctx, `SELECT skin_ids FROM legacy_character_skin_selection WHERE character_id=? AND category=0`, a.ID).Scan(&raw))
	if !slices.Equal(raw, frameSkinBlob567([]uint32{420000040, 50000, 60000})) {
		t.Fatal("legacy selection changed")
	}
	// An ambiguous imported account binding may not leak account ownership.
	checkExec(`UPDATE legacy_character SET account_id=1 WHERE character_id=?`, c.ID)
	state, e = s.FrameSkins567(ctx, a.ID, defaults, raidDefault, family)
	check(e)
	if len(state.Account) != 0 {
		t.Fatal("ambiguous old account ownership", state)
	}
}
