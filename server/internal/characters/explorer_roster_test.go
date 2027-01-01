package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExplorerRosterActualSnapshot(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("actual source and legacy copy")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportExplorerWallet(a)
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
	roles, e := s.List(ctx)
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	actor := roles[0].ID
	now := time.Date(2026, 12, 31, 11, 0, 0, 0, time.FixedZone("CN", 8*3600))
	if e = s.RestoreExplorerWallet(ctx, actor, rules, now); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreExplorerRoster(ctx, actor); e != nil {
		t.Fatal(e)
	}
	out, e := s.ExplorerRoster(ctx, actor, nil)
	if e != nil || len(out.Registered) != 0 || len(out.Attained) == 0 {
		t.Fatal(len(out.Registered), len(out.Attained), e)
	}
	var candidate Role
	for _, v := range roles {
		if v.Growth > 0 && v.Awakening >= 2 {
			candidate = v
			break
		}
	}
	if candidate.ID == 0 {
		t.Fatal("actual candidate absent")
	}
	k := ExplorerClass{candidate.Profession, candidate.Growth, 2}
	out, e = s.ExplorerRoster(ctx, actor, &k)
	if e != nil || len(out.Candidates) == 0 {
		t.Fatal(e)
	}
	if e = s.SetExplorerRoster(ctx, actor, candidate.ID, k, "add", false); e == nil {
		t.Fatal("unknown transport changed roster")
	}
	if e = s.SetExplorerRoster(ctx, actor, candidate.ID, k, "add", true); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreExplorerRoster(ctx, actor); e != nil {
		t.Fatal(e)
	}
	out, e = s.ExplorerRoster(ctx, roles[1].ID, nil)
	if e != nil || len(out.Registered) != 1 || out.Registered[0].ID != candidate.ID {
		t.Fatal(out.Registered, e)
	}
	if e = s.SetExplorerRoster(ctx, actor, 0, k, "remove", true); e != nil {
		t.Fatal(e)
	}
	if e = s.SetExplorerRoster(ctx, actor, candidate.ID, k, "add", true); e != nil {
		t.Fatal(e)
	}
	out, e = s.ExplorerRoster(ctx, actor, nil)
	if e != nil || len(out.Registered) != 0 {
		t.Fatal("stale replay", out.Registered, e)
	}
	// Another actual role moved to isolated synthetic account must not become a candidate.
	var foreign Role
	for _, v := range roles {
		if v.ID != actor && v.ID != roles[1].ID && v.Growth > 0 && v.Awakening >= 2 {
			foreign = v
			break
		}
	}
	if foreign.ID == 0 {
		t.Fatal("second candidate absent")
	}
	if _, e = s.db.Exec("UPDATE characters SET account='other-test-account' WHERE id=?", foreign.ID); e != nil {
		t.Fatal(e)
	}
	fk := ExplorerClass{foreign.Profession, foreign.Growth, 2}
	if e = s.SetExplorerRoster(ctx, actor, foreign.ID, fk, "external", true); e == nil {
		t.Fatal("foreign account registered")
	}
	out, e = s.ExplorerRoster(ctx, actor, &fk)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range out.Candidates {
		if v.ID == foreign.ID {
			t.Fatal("foreign roster disclosed")
		}
	}
	// Account earnings reflect real new high-water advances exactly once.
	before, e := s.ExplorerWalletState(ctx, actor, rules)
	if e != nil {
		t.Fatal(e)
	}
	var prior uint64
	if e = s.db.QueryRow("SELECT experience FROM explorer_native_contribution WHERE character_id=?", actor).Scan(&prior); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE experience SET total=? WHERE character_id=?", prior+15000000, actor); e != nil {
		t.Fatal(e)
	}
	if e = s.RefreshExplorerWallet(ctx, actor, rules, now); e != nil {
		t.Fatal(e)
	}
	after, e := s.ExplorerWalletState(ctx, actor, rules)
	if e != nil || after.Earned != before.Earned+15000000 {
		t.Fatal(before.Earned, after.Earned, e)
	}
	if e = s.RefreshExplorerWallet(ctx, actor, rules, now); e != nil {
		t.Fatal(e)
	}
	again, e := s.ExplorerWalletState(ctx, actor, rules)
	if e != nil || again.Earned != after.Earned {
		t.Fatal("double credit", e)
	}
	t.Logf("actual 71-role snapshot: %d attained classes, zero phantom registrations, independent account candidates/receipt; real XP high-water exact", len(out.Attained))
}
