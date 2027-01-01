package characters

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestOathClaims567ActualAccount(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("actual PVF and save checkpoint required")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadOathClaims567(a)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "copy.db")
	data, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, data, 0600); e != nil {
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
	role := roles[0].ID
	now := time.Date(2026, 12, 31, 18, 0, 0, 0, time.FixedZone("CN", 8*3600))
	before, e := s.OathProgress567(ctx, now)
	if e != nil {
		t.Fatal(e)
	}
	if before.Claimed != 0 || before.Acquisitions != 0 || len(before.History) != 0 {
		t.Fatal("unexpected actual starting claim state", before)
	}
	if rules.EarnedAcquisitions(roles[0].Level, before.XP) == 0 {
		t.Fatal("no earned acquisition", before.XP)
	}
	for i, stage := range []uint32{40, 60, 80} {
		reward, _ := rules.Stage(stage)
		next, grants, e := s.ClaimOathSeason567(ctx, role, 2416, stage, "stage", rules, now)
		if e != nil || len(grants) != 1 || grants[0].Template != reward.Item.ID || next.Claimed != uint32((1<<(i+1))-1) || next.XP != before.XP {
			t.Fatal(stage, next, grants, e)
		}
		if _, _, e = s.ClaimOathSeason567(ctx, roles[1].ID, 2416, stage, "stage-second", rules, now); e == nil {
			t.Fatal("duplicate account stage succeeded")
		}
	}
	var index uint32
	found := false
	for i := 0; i < rules.EquipmentCount(); i++ {
		def, _ := rules.Equipment(uint32(i))
		var n int
		if e = s.db.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE character_id=? AND template=?", role, def.ID).Scan(&n); e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			index = uint32(i)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no available real acquisition")
	}
	def, _ := rules.Equipment(index)
	next, grants, e := s.ClaimOathSeason567(ctx, role, 2405, index, "acquisition", rules, now)
	if e != nil || len(grants) != 1 || grants[0].Template != def.ID || next.Acquisitions != 1 || len(next.History) != 1 || next.History[0].Item != def.ID || next.History[0].CreatedAt != uint32(now.Unix()) || next.Claimed != 7 {
		t.Fatal(next, grants, e)
	}
	if _, _, e = s.ClaimOathSeason567(ctx, role, 2405, index, "different-request", rules, now); e == nil {
		t.Fatal("duplicate owned oath")
	}
	// Removing the simulated item must not revive the same packet receipt.
	if _, e = s.db.ExecContext(ctx, "DELETE FROM items WHERE id=?", grants[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.ClaimOathSeason567(ctx, role, 2405, index, "acquisition", rules, now); e == nil {
		t.Fatal("old operation replay succeeded")
	}
	// Fill an isolated role's equipment inventory, then ensure no acquisition is spent.
	full := roles[1].ID
	for i := 9; i <= 64; i++ {
		if _, e = s.db.ExecContext(ctx, "INSERT OR IGNORE INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,?,777,1,?)", full, i, fmt.Sprintf("synthetic-full-%d", i)); e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e = s.ClaimOathSeason567(ctx, full, 2405, index, "full-bag", rules, now); e == nil {
		t.Fatal("full bag acquired")
	}
	actual, e := s.OathProgress567(ctx, now)
	if e != nil || actual.Claimed != 7 || actual.Acquisitions != 1 || len(actual.History) != 1 || actual.XP != before.XP {
		t.Fatal(actual, e)
	}
	// Verify persisted claim state survives process reopening.
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	actual, e = s.OathProgress567(ctx, now)
	if e != nil || actual.Claimed != 7 || actual.Acquisitions != 1 {
		t.Fatal(actual, e)
	}
	t.Logf("real XP %d, 3 source rewards and one source oath committed only on test copy; duplicate claims/replay and full bag rejected", actual.XP)
}
