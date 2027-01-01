package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Read the actual migrated snapshot without fabricating test levels/items in
// it. Copy first because Store.Open may run unrelated schema migrations.
func TestProficiency567MigratedSave(t *testing.T) {
	save, cache := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if save == "" || cache == "" {
		t.Skip("set migrated save and script cache")
	}
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, e := pvf.OpenScriptCache(cache)
	check(e)
	defer a.Close()
	rules, e := catalog.ImportProficiency567(a)
	check(e)
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	in, e := os.Open(save)
	check(e)
	out, e := os.Create(path)
	check(e)
	_, e = io.Copy(out, in)
	check(e)
	check(out.Close())
	check(in.Close())
	s, e := Open(path)
	check(e)
	defer s.Close()
	roles, e := s.List(ctx)
	check(e)
	records := 0
	for _, role := range roles {
		var n int
		var lv uint32
		var xp uint64
		check(s.db.QueryRowContext(ctx, `SELECT count(*),coalesce(max(level),0),coalesce(max(experience),0) FROM legacy_character_proficiency WHERE character_id=?`, role.ID).Scan(&n, &lv, &xp))
		if n > 0 {
			records++
			if n != 1 {
				t.Fatal("legacy conflict")
			}
		} else {
			lv = 1
		}
		state, e := s.Proficiency567(ctx, role.ID, rules)
		check(e)
		if state.Level != lv || state.Experience != xp {
			t.Fatalf("saved proficiency mismatch for role %d", role.ID)
		}
	}
	var written bool
	check(s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='character_proficiency_567')").Scan(&written))
	if written {
		t.Fatal("read-only restore fabricated native proficiency rows/table")
	}
	t.Logf("checked %d migrated roles, %d original proficiency rows; no native rows written", len(roles), records)
}
