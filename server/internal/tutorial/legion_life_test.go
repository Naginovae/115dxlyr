package tutorial

import (
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestLegionLifeCoinsAndWipe(t *testing.T) {
	s := lifeTestSession(t)
	// The scripted operation allowance supersedes the generic map flag.
	s.Room.Source.Cells = append(s.Room.Source.Cells, pvf.Token{Type: 3, Text: "[disable rebirth]"})
	s.Raid = true
	s.Loaded = false
	s.SetLegionLife("run-1-encounter-1", 2, true)
	s.Loaded = true
	if _, err := s.Store.GrantBagItem(t.Context(), s.Role, "coins", 1, 3, 999, "[etc]"); err != nil {
		t.Fatal(err)
	}
	death := make([]byte, 16)
	req := []byte{1, 0, 0, 0, 0, 0, 0, 0}
	handle := func(op, seq uint16, p []byte) []Packet {
		t.Helper()
		packets, err := s.HandleLife(op, seq, p)
		if err != nil {
			t.Fatal(err)
		}
		return packets
	}
	for i := uint16(1); i <= 2; i++ {
		handle(40, 2*i, death)
		if !s.PlayerDead() || !s.LegionDefeatAt().IsZero() {
			t.Fatal("coin allowance ignored")
		}
		packets := handle(41, 2*i+1, req)
		if len(packets) != 3 || packets[0].ID != 32 || packets[1].ID != 41 || packets[2].ID != 14 || s.PlayerDead() || s.legion.used != int(i) || packets[2].Body[9] != byte(3-i) {
			t.Fatal("incorrect coin charge", i, packets)
		}
		if p := handle(41, 2*i+1, req); len(p) != 1 || p[0].ID != 41 || s.legion.used != int(i) {
			t.Fatal("duplicate revive granted another heal or charged a coin")
		}
	}
	now := time.Now()
	handle(40, 6, death)
	at := s.LegionDefeatAt()
	if at.Before(now.Add(10*time.Second)) || at.After(time.Now().Add(10*time.Second)) {
		t.Fatal("missing recovery wait")
	}
	handle(40, 7, death)
	if p := handle(41, 8, req); p[0].Body[0] != 0 || !s.PlayerDead() || s.LegionDefeatAt() != at {
		t.Fatal("exhausted or extended attempt")
	}
	s.Exit()
	if !s.LegionDefeatAt().IsZero() {
		t.Fatal("return left a live timer")
	}
	// The new attempt starts from death generation one with a fresh receipt.
	next := Session{Store: s.Store, Role: s.Role, Actor: s.Actor, Room: s.Room, Dungeon: s.Dungeon, Active: true, Raid: true, Normal: true}
	s = &next
	s.SetLegionLife("run-1-encounter-2", 2, false)
	s.Loaded = true
	handle(40, 9, death)
	if p := handle(41, 10, req); len(p) != 3 || p[2].Body[9] != 0 || s.PlayerDead() {
		t.Fatal("retry failed to charge last coin")
	}
	handle(40, 11, death)
	if p := handle(41, 12, req); p[0].Body[0] != 0 || !s.PlayerDead() || s.legion.used != 1 || !s.LegionDefeatAt().IsZero() {
		t.Fatal("empty bag consumed an allowance")
	}
}

func TestLegionDeathBeforeLastHit(t *testing.T) {
	s := lifeTestSession(t)
	s.Raid, s.Loaded = true, false
	s.Room.Monsters = []catalog.Monster{{Row: 0, Rank: 3, Team: 100, Template: 109016985}}
	s.Dungeon.NoExperience, s.Dungeon.NoFatigue = true, true
	s.SetLegionLife("run-2-encounter-1", 0, false)
	s.Loaded = true
	now := time.Now()
	if _, err := s.HandleLife(40, 1, make([]byte, 16)); err != nil || s.LegionDefeatAt().Before(now) || s.LegionDefeatAt().After(time.Now().Add(time.Second)) {
		t.Fatal("missing wipe deadline", err)
	}
	hit := make([]byte, 64)
	hit[1], hit[4] = 16, byte(s.Actor)
	packets, err := s.Handle(39, hit)
	if err != nil || !s.RaidRoomCleared || s.PlayerDead() || !s.LegionDefeatAt().IsZero() || len(packets) == 0 || packets[len(packets)-1].ID != 32 {
		t.Fatal("last hit did not clear ghost", err, packets)
	}
	if p, err := s.HandleLife(40, 2, make([]byte, 16)); err == nil || len(p) > 0 || s.PlayerDead() {
		t.Fatal("late death undid clear")
	}
}
