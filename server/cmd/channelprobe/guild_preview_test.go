package main

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGuildQuery567RealMigratedFixture(t *testing.T) {
	source := os.Getenv("DNF_TEST_GUILD_MIGRATED_SAVE")
	if source == "" {
		t.Skip("no migrated save fixture")
	}
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "guild.sqlite")
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	guilds, e := s.AccountGuilds(ctx, "local-stage1")
	if e != nil {
		t.Fatal(e)
	}
	if len(guilds) == 0 {
		t.Skip("no migrated guilds")
	}
	rules := catalog.GuildRules{FoundingGold: 300000, WeeklyContribAim: 1100, WeeklyResetDay: time.Thursday}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	var packets []struct {
		kind byte
		op   uint16
		data []byte
	}
	send := func(kind byte, op uint16, data []byte) error {
		packets = append(packets, struct {
			kind byte
			op   uint16
			data []byte
		}{kind, op, data})
		return nil
	}
	p, e := s.GuildProfile(ctx, "local-stage1", guilds[0].CharacterID)
	if e != nil || p == nil {
		t.Fatal(e)
	}
	role := characters.Role{ID: guilds[0].CharacterID}
	got, e := handleGuildQuery567(ctx, s, role, 67, nil, 2, 33, rules, now, send, func(map[string]any) {})
	if e != nil || !got || len(packets) != 2 || packets[0].kind != 0 || packets[0].op != 127 || packets[1].kind != 1 || packets[1].op != 67 {
		t.Fatal("member list dispatch", got, e)
	}
	// On the captured source fixture with two members, this reproduces the
	// older operational C67 success log's 197-byte reply exactly in length.
	t.Logf("member list rows=%d response bytes=%d", len(p.Members), len(packets[1].data))
	got, e = handleGuildQuery567(ctx, s, role, 1499, []byte{1, 0, 1, 0, 0, 0, 0, 0}, 2, 33, rules, now, send, func(map[string]any) {})
	if e != nil || !got || len(packets) != 3 || packets[2].op != 1499 {
		t.Fatal("ranking dispatch", got, e)
	}
	t.Logf("ranking response bytes=%d", len(packets[2].data))
	got, e = handleGuildQuery567(ctx, s, role, 140, make([]byte, 16), 2, 33, rules, now, send, func(map[string]any) {})
	if e != nil || !got || len(packets) != 5 || packets[3].op != 127 || packets[4].op != 140 || len(packets[4].data) != len(packets[1].data)+8 || !bytes.Equal(packets[4].data[:len(packets[1].data)], packets[1].data) {
		t.Fatal("full roster dispatch", got, e)
	}
	if len(p.Members) == 2 && len(packets[4].data) != 205 {
		t.Fatal("actual two-member native length")
	}
	req := make([]byte, 16)
	req[0] = 1
	got, e = handleGuildQuery567(ctx, s, role, 1498, req, 2, 33, rules, now, send, func(map[string]any) {})
	if e != nil || !got || len(packets) != 6 || packets[5].op != 1498 || len(packets[5].data) != 117 {
		t.Fatal("rank detail dispatch", got, e)
	}
	b := packets[5].data
	id := binary.LittleEndian.Uint32(b[1:])
	rank := binary.LittleEndian.Uint32(b[13:])
	score := math.Float32frombits(binary.LittleEndian.Uint32(b[17:]))
	all, e := s.GuildRankings(ctx, now, rules.WeeklyResetDay)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, r := range all {
		if int64(id) == r.ID && rank == uint32(r.Rank) && score == r.Score {
			found = true
		}
	}
	if !found || binary.LittleEndian.Uint64(b[5:13]) != 0 {
		t.Fatal("current real rank or absent history", id, rank, score)
	}
	t.Logf("native S140 bytes=%d S1498 bytes=%d rank=%d current-score=%g", len(packets[4].data), len(b), rank, score)

	if len(packets[2].data) < 6 {
		t.Fatal("ranking missing")
	}
}
