package characters

import (
	"errors"
	"testing"
	"time"
)

func TestGuildMembershipExitReceiptAndHallIsolation(t *testing.T) {
	ctx, s, a, b, _ := guildFixture(t)
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	account := "local-stage1"
	id, e := s.FoundGuild(ctx, account, a.ID, GuildFoundingPlan{RequestID: "hall-found", Name: "Hall", Fee: 300000, PermitApproved: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RequestGuildJoin(ctx, account, b.ID, id, "", now); e != nil {
		t.Fatal(e)
	}
	if e = s.DecideGuildJoin(ctx, account, a.ID, b.ID, "approve", true, now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("CREATE TABLE legacy_cn110_guild_benefit_r30(guild_id INTEGER,character_id INTEGER,benefit_id INTEGER,count_val INTEGER,expire_at INTEGER)"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO legacy_cn110_guild_benefit_r30 VALUES(?,?,123,1,0)", id, b.ID); e != nil {
		t.Fatal(e)
	}
	d, e := s.GuildHallDisplay(ctx, account, b.ID, now)
	if e != nil || len(d.Benefits) != 1 {
		t.Fatal(d, e)
	}
	d, e = s.GuildHallDisplay(ctx, account, a.ID, now)
	if e != nil || len(d.Benefits) != 0 {
		t.Fatal("foreign benefit leaked", d, e)
	}
	x, e := s.ExitGuildMember(ctx, account, b.ID, "", "leave", now)
	if e != nil || !x.Self || x.TargetID != b.ID {
		t.Fatal(x, e)
	}
	y, e := s.ExitGuildMember(ctx, account, b.ID, "", "leave", now)
	if e != nil || x != y {
		t.Fatal(y, e)
	}
	if _, e = s.ExitGuildMember(ctx, account, b.ID, "Another", "leave", now); !errors.Is(e, ErrGuildConflict) {
		t.Fatal(e)
	}
	next := now.Add(24 * time.Hour)
	if _, e = s.RequestGuildJoin(ctx, account, b.ID, id, "", next); e != nil {
		t.Fatal(e)
	}
	if e = s.DecideGuildJoin(ctx, account, a.ID, b.ID, "approve-next", true, next); e != nil {
		t.Fatal(e)
	}
	d, e = s.GuildHallDisplay(ctx, account, b.ID, next)
	if e != nil || len(d.Benefits) != 0 {
		t.Fatal("legacy benefit resurrected", d, e)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM legacy_cn110_guild_benefit_r30").Scan(&n); e != nil || n != 1 {
		t.Fatal("source rows changed", n, e)
	}
}
func TestGuildDisbandProtectsLegacyCargo(t *testing.T) {
	ctx, s, a, _, _ := guildFixture(t)
	now := time.Now()
	id, e := s.FoundGuild(ctx, "local-stage1", a.ID, GuildFoundingPlan{RequestID: "cargo-found", Name: "Cargo", Fee: 300000, PermitApproved: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("CREATE TABLE legacy_cn110_guild_storage_item_r152(guild_id INTEGER,item_id INTEGER)"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO legacy_cn110_guild_storage_item_r152 VALUES(?,101)", id); e != nil {
		t.Fatal(e)
	}
	if e = s.DisbandGuild(ctx, "local-stage1", a.ID, id, "disband"); !errors.Is(e, ErrGuildConflict) {
		t.Fatal(e)
	}
	p, e := s.GuildProfile(ctx, "local-stage1", a.ID)
	if e != nil || p == nil {
		t.Fatal("guild became inaccessible", e)
	}
}
