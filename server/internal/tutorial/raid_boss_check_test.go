package tutorial

import (
	"bytes"
	"encoding/hex"
	"testing"

	"dnflocal/internal/catalog"
)

func TestVenusFinalBossCheckAfterDeath(t *testing.T) {
	// Consecutive C39 and C117 from the last Venus master encounter.
	death, err := hex.DecodeString("0010000002000000000000000000000000001254093e0000000010f034000111010200fb6f4c5c050000000e0061063304000000007f2b0191000000447b127c00000000f9063604f70633040c00090012000000000000000000ffffffff0000cc9139cc00000000")
	if err != nil {
		t.Fatal(err)
	}
	check, err := hex.DecodeString("0200001000000000000000000091000000447b127c00000000f9063604f70633040c00090012000000000000000000ffffffff0000000000")
	if err != nil {
		t.Fatal(err)
	}
	s := Session{
		Active: true, Loaded: true, Normal: true, Raid: true, Actor: 2, Role: 2,
		Dungeon: catalog.Dungeon{ID: 100003924, NoExperience: true, NoFatigue: true},
		Room: catalog.Room{ID: 100011989, Monsters: []catalog.Monster{
			{Row: 0, Rank: 3, Team: 100, Level: 145, Template: 109016985},
		}},
	}
	reject := func(label string, scene Session, body []byte) {
		t.Helper()
		if out, err := scene.Handle(117, body); err == nil || len(out) != 0 || scene.BossCheckRequested || scene.BossTarget != 0 || scene.Completed {
			t.Fatalf("%s: unexpected boss confirmation %v %v", label, out, err)
		}
	}
	reject("before kill", s, check)
	if _, err := s.Handle(39, death); err != nil || !s.RaidRoomCleared || !s.Dead[4096] {
		t.Fatal("boss death not confirmed", err)
	}
	reject("truncated", s, check[:55])
	reject("oversize", s, append(bytes.Clone(check), 0))
	reject("wrong actor", s, append([]byte{3}, check[1:]...))
	reject("wrong target", s, append([]byte{2, 0, 1}, check[3:]...))
	other := s
	other.Raid = false
	reject("story", other, check)
	other = s
	other.Dead = nil
	reject("missing death", other, check)
	other = s
	other.Room.DynamicBoss = 109016982
	reject("unrelated monster", other, check)
	for range 2 {
		out, err := s.Handle(117, check)
		if err != nil || len(out) != 1 || out[0].Kind != 0 || out[0].ID != 115 || !bytes.Equal(out[0].Body, []byte{1, 1, 0, 16}) {
			t.Fatalf("boss acknowledgement %v %v", out, err)
		}
		if !s.RaidRoomCleared || s.Completed || !s.BossCheckRequested || s.BossTarget != 4096 {
			t.Fatal("C117 changed combat outcome")
		}
	}
}
