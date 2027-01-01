package main

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func guildPreviewRulesFixture() catalog.GuildRules {
	r := catalog.GuildRules{FoundingGold: 300000, WeeklyContribAim: 1100, WeeklyResetDay: time.Thursday}
	for i := range r.LevelExp {
		for j := range r.LevelExp[i] {
			r.LevelExp[i][j] = uint32((j + 1) * 1000)
		}
	}
	return r
}
func guildReqString(b []byte, s string) []byte {
	return append(binary.LittleEndian.AppendUint32(b, uint32(len(s))), s...)
}
func guildPad(b []byte) []byte { return append(b, make([]byte, (-len(b))&7)...) }
func TestGuildMembershipPreviewFlow(t *testing.T) {
	ctx := context.Background()
	store, e := characters.Open(filepath.Join(t.TempDir(), "guild.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = store.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	owner, e := store.Create(ctx, "Leader", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	member, e := store.Create(ctx, "Member", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	other, e := store.Create(ctx, "Other", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.CollectGold(ctx, owner.ID, "test-gold", 500000); e != nil {
		t.Fatal(e)
	}
	rules := guildPreviewRulesFixture()
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	sessions := map[int64]*guildMembershipPreview{owner.ID: {}, member.ID: {}, other.ID: {}}
	var packets []guildPreviewPacket
	send := func(kind byte, op uint16, b []byte) error {
		packets = append(packets, guildPreviewPacket{kind, op, bytes.Clone(b)})
		return nil
	}
	run := func(r characters.Role, op uint16, b []byte, key string) []guildPreviewPacket {
		t.Helper()
		packets = nil
		ok, e := sessions[r.ID].handle(ctx, store, r, op, guildPad(b), key, 2, rules, now, send)
		if e != nil || !ok {
			t.Fatalf("op=%d: handled=%v err=%v", op, ok, e)
		}
		return packets
	}
	require := func(out []guildPreviewPacket, kind byte, op uint16, first byte) {
		t.Helper()
		for _, p := range out {
			if p.kind == kind && p.op == op && len(p.body) > 0 && p.body[0] == first {
				return
			}
		}
		t.Fatalf("missing kind=%d op=%d first=%d in %+v", kind, op, first, out)
	}
	require(run(owner, 68, nil, "no-permit"), 1, 68, 0)
	run(owner, 158, nil, "open")
	require(run(owner, 156, guildReqString(nil, "Guild"), "name"), 1, 156, 1)
	require(run(owner, 731, guildReqString(nil, "About"), "promote"), 1, 731, 1)
	require(run(owner, 733, guildReqString([]byte{1}, "Guild"), "permit"), 0, 673, 1)
	first := run(owner, 68, nil, "found")
	require(first, 1, 68, 1)
	require(first, 0, 127, 1)
	require(first, 0, 283, byte(owner.ID))
	require(first, 0, 1811, byte(uint64(400001060)%256))
	replay := run(owner, 68, nil, "found")
	if fmt.Sprint(first) != fmt.Sprint(replay) {
		t.Fatal("creation reply mismatch")
	}
	gold, e := store.Gold(ctx, owner.ID)
	if e != nil || gold != 200000 {
		t.Fatal(gold, e)
	}
	p, e := store.GuildProfile(ctx, "local-stage1", owner.ID)
	if e != nil || p == nil {
		t.Fatal(p, e)
	}
	id := uint32(p.Guild.ID)
	require(run(member, 1445, make([]byte, 6), "search"), 1, 1445, 1)
	require(run(member, 737, binary.LittleEndian.AppendUint32(guildReqString(nil, "Guild"), id), "detail"), 1, 737, 1)
	body := binary.LittleEndian.AppendUint32(guildReqString(guildReqString(nil, "Guild"), "Apply"), id)
	require(run(member, 348, body, "apply"), 1, 348, 1)
	require(run(member, 365, nil, "pending"), 0, 308, 1)
	require(run(member, 736, nil, "account"), 1, 736, 1)
	require(run(owner, 352, nil, "apps"), 1, 352, 1)
	approval := binary.LittleEndian.AppendUint32(nil, uint32(member.ID))
	approval = append(approval, 2)
	require(run(other, 350, approval, "denied-officer"), 1, 350, 0)
	require(run(owner, 350, approval, "approve"), 1, 350, 1)
	require(run(owner, 350, approval, "approve"), 1, 350, 1)
	m, e := store.GuildProfile(ctx, "local-stage1", member.ID)
	if e != nil || m == nil || m.Member.Rank != 5 || len(m.Members) != 2 {
		t.Fatal(m, e)
	}
	packets = nil
	if e = sessions[member.ID].sync(ctx, store, member, 2, rules, now, send); e != nil {
		t.Fatal(e)
	}
	require(packets, 0, 127, 5)
	require(packets, 0, 70, 5) // guild name's length prefix
	require(run(member, 153, guildReqString([]byte{1}, ""), "leave"), 1, 153, 1)
	require(run(member, 153, guildReqString([]byte{1}, ""), "leave"), 1, 153, 1)
	require(run(member, 348, body, "immediate-reapply"), 1, 348, 0)
	now = now.Add(24 * time.Hour)
	require(run(member, 348, body, "nextday-reapply"), 1, 348, 1)
	require(run(member, 349, binary.LittleEndian.AppendUint32(nil, id), "cancel"), 1, 349, 1)
	require(run(member, 365, nil, "pending-cancelled"), 0, 308, 0)
	require(run(other, 348, body, "apply-other"), 1, 348, 1)
	require(run(owner, 351, binary.LittleEndian.AppendUint32(nil, uint32(other.ID)), "deny-other"), 1, 351, 1)
	require(run(other, 365, nil, "pending-denied"), 0, 308, 0)
	require(run(member, 348, body, "apply-2"), 1, 348, 1)
	require(run(owner, 350, approval, "approve-2"), 1, 350, 1)
	require(run(owner, 153, guildReqString([]byte{2}, "Member"), "kick"), 1, 153, 1)
	m, e = store.GuildProfile(ctx, "local-stage1", member.ID)
	if e != nil || m != nil {
		t.Fatal(m, e)
	}
	require(run(owner, 303, nil, "disband"), 1, 303, 1)
	require(run(owner, 303, nil, "disband"), 1, 303, 1)
	p, e = store.GuildProfile(ctx, "local-stage1", owner.ID)
	if e != nil || p != nil {
		t.Fatal(p, e)
	}
	rows, e := store.SearchGuilds(ctx, "local-stage1", owner.ID, "Guild")
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
}
func TestGuildMembershipPreviewRealInfo(t *testing.T) {
	source, cache := os.Getenv("DNF_TEST_GUILD_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if source == "" || cache == "" {
		t.Skip("no native fixture")
	}
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "copied.sqlite")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.ImportGuildRules(a)
	if e != nil {
		t.Fatal(e)
	}
	guilds, e := store.AccountGuilds(context.Background(), "local-stage1")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	for _, g := range guilds {
		role := characters.Role{ID: g.CharacterID, Name: g.CharacterName}
		p, head, hall, e := guildReadProfilePackets(context.Background(), store, role, 2, rules, now)
		if e != nil {
			t.Fatal(e)
		}
		if p == nil || len(head) != 3 || head[0].op != 283 || head[1].op != 127 || head[2].op != 70 || len(hall) < 3 || hall[0].op != 1811 || len(hall[0].body) != 128 || hall[1].op != 1813 || len(hall[1].body) != 1080 {
			t.Fatal("profile layout mismatch")
		}
		if len(head[2].body) != 290 && len(head[2].body) != 292 {
			t.Fatalf("N70 length %d differs from old actual success fixture", len(head[2].body))
		}
		t.Logf("N70=%d N283=%d N1811=%d N1813=%d", len(head[2].body), len(head[0].body), len(hall[0].body), len(hall[1].body))
	}
}
