package characters

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func guildFixture(t *testing.T) (context.Context, *Store, Role, Role, Role) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "guild.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	a, err := s.Create(ctx, "GuildLeader", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "GuildMember", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE characters SET account='other-account' WHERE id=?", c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("CREATE TABLE IF NOT EXISTS wallets(character_id INTEGER PRIMARY KEY,gold INTEGER NOT NULL DEFAULT 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("INSERT INTO wallets(character_id,gold) VALUES(?,500000) ON CONFLICT(character_id) DO UPDATE SET gold=excluded.gold", a.ID); err != nil {
		t.Fatal(err)
	}
	return ctx, s, a, b, c
}
func TestGuildFoundingMembershipAndReplay(t *testing.T) {
	ctx, s, a, b, c := guildFixture(t)
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	account := "local-stage1"
	plan := GuildFoundingPlan{RequestID: "found-1", Name: "\u6d4b\u8bd5\u516c\u4f1a", Fee: 300000, PermitApproved: true}
	invalid := plan
	invalid.PermitApproved = false
	if _, err := s.FoundGuild(ctx, account, a.ID, invalid, now); !errors.Is(err, ErrGuildInvalid) {
		t.Fatal(err)
	}
	if _, err := s.FoundGuild(ctx, "other-account", a.ID, plan, now); !errors.Is(err, ErrGuildPermission) {
		t.Fatal(err)
	}
	id, err := s.FoundGuild(ctx, account, a.ID, plan, now)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.FoundGuild(ctx, account, a.ID, plan, now); err != nil || again != id {
		t.Fatal(again, err)
	}
	changed := plan
	changed.Name = "New"
	if _, err = s.FoundGuild(ctx, account, a.ID, changed, now); !errors.Is(err, ErrGuildConflict) {
		t.Fatal(err)
	}
	var gold int
	if err = s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", a.ID).Scan(&gold); err != nil || gold != 200000 {
		t.Fatal(gold, err)
	}
	p, err := s.GuildProfile(ctx, account, a.ID)
	if err != nil || p == nil || p.Member.Rank != 1 || len(p.NPCs) != 5 || len(p.Ranks) != 5 || p.GuildPersistentFourStats(now) != 120 {
		t.Fatal(p, err)
	}
	if _, err = s.GuildProfile(ctx, "other-account", a.ID); !errors.Is(err, ErrGuildPermission) {
		t.Fatal(err)
	}
	if joined, err := s.RequestGuildJoin(ctx, account, b.ID, id, "", now); err != nil || joined {
		t.Fatal(joined, err)
	}
	if _, err := s.RequestGuildJoin(ctx, account, b.ID, id, "", now); err != nil {
		t.Fatal(err)
	}
	if err = s.DecideGuildJoin(ctx, "other-account", c.ID, b.ID, "decision-1", true, now); !errors.Is(err, ErrGuildPermission) {
		t.Fatal(err)
	}
	if err = s.DecideGuildJoin(ctx, account, a.ID, b.ID, "decision-1", true, now); err != nil {
		t.Fatal(err)
	}
	if err = s.DecideGuildJoin(ctx, account, a.ID, b.ID, "decision-1", true, now); err != nil {
		t.Fatal(err)
	}
	if err = s.DecideGuildJoin(ctx, account, a.ID, b.ID, "decision-1", false, now); !errors.Is(err, ErrGuildConflict) {
		t.Fatal(err)
	}
	p, err = s.GuildProfile(ctx, account, b.ID)
	if err != nil || p.Member.Rank != 5 || len(p.Members) != 2 {
		t.Fatal(p, err)
	}
	aa, err := s.AccountGuilds(ctx, account)
	if err != nil || len(aa) != 2 {
		t.Fatal(aa, err)
	}
	other, err := s.AccountGuilds(ctx, "other-account")
	if err != nil || len(other) != 0 {
		t.Fatal(other, err)
	}
	if err = s.LeaveGuild(ctx, account, a.ID, "leave-leader", now); !errors.Is(err, ErrGuildPermission) {
		t.Fatal(err)
	}
	if err = s.LeaveGuild(ctx, account, b.ID, "leave-1", now); err != nil {
		t.Fatal(err)
	}
	if err = s.LeaveGuild(ctx, account, b.ID, "leave-1", now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RequestGuildJoin(ctx, account, b.ID, id, "", now); !errors.Is(err, ErrGuildCooldown) {
		t.Fatal(err)
	}
	next := now.Add(24 * time.Hour)
	if _, err = s.RequestGuildJoin(ctx, account, b.ID, id, "", next); err != nil {
		t.Fatal(err)
	}
	if err = s.DisbandGuild(ctx, account, b.ID, id, "no-permission"); !errors.Is(err, ErrGuildPermission) {
		t.Fatal(err)
	}
	if err = s.DisbandGuild(ctx, account, a.ID, id+1, "wrong-id"); !errors.Is(err, ErrGuildPermission) {
		t.Fatal(err)
	}
	if err = s.DisbandGuild(ctx, account, a.ID, id, "disband-1"); err != nil {
		t.Fatal(err)
	}
	if err = s.DisbandGuild(ctx, account, a.ID, id, "disband-1"); err != nil {
		t.Fatal(err)
	}
	p, err = s.GuildProfile(ctx, account, a.ID)
	if err != nil || p != nil {
		t.Fatal(p, err)
	}
	if err = s.PrepareGuilds(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow("SELECT count(*) FROM guilds_v7").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
func TestGuildInsufficientGoldRollsBack(t *testing.T) {
	ctx, s, a, _, _ := guildFixture(t)
	if _, err := s.FoundGuild(ctx, "local-stage1", a.ID, GuildFoundingPlan{RequestID: "too-expensive", Name: "Test", Fee: 900000, PermitApproved: true}, time.Now()); !errors.Is(err, ErrGuildFunds) {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", a.ID).Scan(&n); err != nil || n != 500000 {
		t.Fatal(n, err)
	}
}
func TestGuildPersistentStatsNoDoubleCount(t *testing.T) {
	now := time.Now()
	p := GuildProfile{Guild: Guild{ID: 1, StatUntil: now.Add(time.Hour).Unix()}, Member: GuildMember{GuildID: 1}, NPCs: []GuildNPC{{Name: "stone", Level: 5}, {Name: "coach", Level: 4, Contract: now.Add(time.Hour).Unix()}}}
	if got := p.GuildPersistentFourStats(now); got != 180 {
		t.Fatal(got)
	}
	if got := p.GuildPersistentFourStats(now.Add(2 * time.Hour)); got != 120 {
		t.Fatal(got)
	}
	p.Member.GuildID = 2
	if got := p.GuildPersistentFourStats(now); got != 0 {
		t.Fatal(got)
	}
}

// Opt-in tests make a private copy. No player data or original path is checked
// into the repository, and no changes are made to the original database.
func TestGuildRealMigratedSave(t *testing.T) {
	source := os.Getenv("DNF_TEST_GUILD_MIGRATED_SAVE")
	if source == "" {
		t.Skip("no migrated save fixture")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "imported.sqlite")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	var originalGuilds, originalMembers int
	if err = s.db.QueryRow("SELECT count(*) FROM legacy_cn110_guild_r28").Scan(&originalGuilds); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM legacy_cn110_guild_member_r28").Scan(&originalMembers); err != nil {
		t.Fatal(err)
	}
	if err = s.PrepareGuilds(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.PrepareGuilds(ctx); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"guilds_v7": originalGuilds, "guild_members_v7": originalMembers, "legacy_cn110_guild_r28": originalGuilds, "legacy_cn110_guild_member_r28": originalMembers} {
		var n int
		if err = s.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != want {
			t.Fatal(table, n, want, err)
		}
	}
	var mismatches int
	if err = s.db.QueryRow(`SELECT count(*) FROM legacy_cn110_guild_hall_r30 old JOIN guild_hall_v7 cur USING(guild_id) WHERE old.exp<>cur.exp OR old.funds<>cur.funds OR old.crystal<>cur.crystal`).Scan(&mismatches); err != nil || mismatches != 0 {
		t.Fatal("hall mismatch", mismatches, err)
	}
	rows, err := s.db.Query("SELECT m.character_id,c.account FROM guild_members_v7 m JOIN characters c ON c.id=m.character_id")
	if err != nil {
		t.Fatal(err)
	}
	type member struct {
		id      int64
		account string
	}
	var members []member
	for rows.Next() {
		var m member
		if err = rows.Scan(&m.id, &m.account); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		members = append(members, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		p, err := s.GuildProfile(ctx, m.account, m.id)
		if err != nil || p == nil || p.Member.CharacterID != m.id {
			t.Fatal("profile unavailable", err)
		}
	}
	var leader int64
	var account string
	var id int64
	err = s.db.QueryRow("SELECT g.leader,c.account,g.id FROM guilds_v7 g JOIN characters c ON c.id=g.leader LIMIT 1").Scan(&leader, &account, &id)
	if err == sql.ErrNoRows {
		t.Skip("no legacy guild")
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DisbandGuild(ctx, account, leader, id, "fixture-disband"); err != nil {
		t.Fatal(err)
	}
	if err = s.PrepareGuilds(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = s.db.QueryRow("SELECT count(*) FROM guilds_v7 WHERE id=?", id).Scan(&n); err != nil || n != 0 {
		t.Fatal("disband resurrected", n, err)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM legacy_cn110_guild_r28").Scan(&n); err != nil || n != originalGuilds {
		t.Fatal("legacy source changed", n, err)
	}
	t.Logf("%d/%d preserved guilds/members imported with hall fields and profile integrity", originalGuilds, originalMembers)
}
