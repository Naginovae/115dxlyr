package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGuildProgressAttendanceAndNPCReal(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("actual cache unavailable")
	}
	ar, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.ImportGuildProgressRules(ar)
	if e != nil {
		t.Fatal(e)
	}
	ctx, s, a, b, _ := guildFixture(t)
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	const account = "local-stage1"
	id, e := s.FoundGuild(ctx, account, a.ID, GuildFoundingPlan{RequestID: "found-progress", Name: "Progress", Fee: 300000, PermitApproved: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RequestGuildJoin(ctx, account, b.ID, id, "", now); e != nil {
		t.Fatal(e)
	}
	if e = s.DecideGuildJoin(ctx, account, a.ID, b.ID, "approve", true, now); e != nil {
		t.Fatal(e)
	}
	grant, e := s.RecordGuildAttendance(ctx, account, b.ID, rules, now)
	if e != nil || !grant.Applied || grant.Coins != 50 {
		t.Fatal(grant, e)
	}
	replay, e := s.RecordGuildAttendance(ctx, account, b.ID, rules, now)
	if e != nil || replay.Applied {
		t.Fatal(replay, e)
	}
	g, e := s.RecordGuildClear(ctx, account, b.ID, rules, "raid", "r1", now)
	if e != nil || !g.Applied {
		t.Fatal(g, e)
	}
	g, e = s.RecordGuildClear(ctx, account, b.ID, rules, "raid", "r1", now)
	if e != nil || g.Applied {
		t.Fatal(g, e)
	}
	var n int
	if e = s.db.QueryRow("SELECT SUM(quantity) FROM stackable_items WHERE character_id=? AND template=?", b.ID, catalog.GuildCoinID).Scan(&n); e != nil || n != 250 {
		t.Fatal(n, e)
	}
	if _, e = s.db.Exec("UPDATE guild_hall_v7 SET funds=3000000,crystal=5000,exp=10000000 WHERE guild_id=?", id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.GuildNPCAction(ctx, account, b.ID, rules, 400001060, 1, 0, "denied", now); e != ErrGuildPermission {
		t.Fatal(e)
	}
	upgrade, e := s.GuildNPCAction(ctx, account, a.ID, rules, 400001060, 1, 0, "upgrade", now)
	if e != nil {
		t.Fatal(upgrade, e)
	}
	if replay, e := s.GuildNPCAction(ctx, account, a.ID, rules, 400001060, 1, 0, "upgrade", now); e != nil || replay != upgrade {
		t.Fatal(replay, e)
	}
	if _, e = s.GuildNPCAction(ctx, account, a.ID, rules, 400001061, 1, 0, "busy", now); e != ErrGuildNPCBusy {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE guild_buff_v7 SET stat_until=? WHERE guild_id=?", now.Add(time.Hour).Unix(), id); e != nil {
		t.Fatal(e)
	}
	paidBuff, paid, e := s.GuildFourStatBonus(ctx, account, b.ID, rules, now)
	if e != nil || paidBuff != rules.StoneBuff[0] || paid != rules.StoneStats[0]+60 {
		t.Fatal(paidBuff, paid, e)
	}
	buff, bonus, e := s.GuildFourStatBonus(ctx, account, b.ID, rules, now.Add(2*time.Hour))
	if e != nil || buff != rules.StoneBuff[0] || bonus != rules.StoneStats[0] {
		t.Fatal(buff, bonus, e)
	}
	buff, bonus, e = s.GuildFourStatBonus(ctx, account, b.ID, rules, time.Unix(upgrade.Finish+1, 0))
	if e != nil || buff != rules.StoneBuff[1] || bonus != rules.StoneStats[1] {
		t.Fatal(buff, bonus, e)
	}
	if _, e = s.ExitGuildMember(ctx, account, b.ID, "", "exit", now); e != nil {
		t.Fatal(e)
	}
	buff, bonus, e = s.GuildFourStatBonus(ctx, account, b.ID, rules, now)
	if e != nil || buff != 0 || bonus != 0 {
		t.Fatal(buff, bonus, e)
	}
}

func TestGuildProgressMigratedReceipts(t *testing.T) {
	path := os.Getenv("DNF_TEST_GUILD_MIGRATED_SAVE")
	if path == "" {
		t.Skip("no migrated save")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(dst, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		tx, e := guildTx(ctx, s.db)
		if e != nil {
			t.Fatal(e)
		}
		if e = guildProgressState(ctx, tx); e != nil {
			tx.Rollback()
			t.Fatal(e)
		}
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
	}
	for old, cur := range map[string]string{"legacy_cn110_guild_contrib_receipt_r30": "guild_contrib_receipt_v7", "legacy_cn110_guild_sign_receipt_r100": "guild_sign_receipt_v7", "legacy_cn110_guild_visit_r300": "guild_visit_v7", "legacy_cn110_guild_mileage_log_r30": "guild_mileage_log_v7"} {
		var a, b int
		if e = s.db.QueryRow("SELECT count(*) FROM " + old).Scan(&a); e != nil {
			t.Fatal(e)
		}
		if e = s.db.QueryRow("SELECT count(*) FROM " + cur).Scan(&b); e != nil || a != b {
			t.Fatal(old, a, b, e)
		}
		t.Log(old, a)
	}
}
