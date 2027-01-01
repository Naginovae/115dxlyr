package tutorial

import (
	"testing"
	"time"
)

func TestWorldBossLife567BudgetAndGrace(t *testing.T) {
	s := lifeTestSession(t)
	s.Raid = true
	s.Loaded = false
	s.SetWorldBossLife("worldboss-life", 64)
	s.Loaded = true
	if _, e := s.Store.GrantBagItem(t.Context(), s.Role, "worldboss-coins", 1, 65, 999, "[etc]"); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	req := []byte{1, 0, 0, 0, 0, 0, 0, 0}
	death := make([]byte, 16)
	for i := uint16(1); i <= 64; i++ {
		at := now.Add(time.Duration(i) * time.Second)
		if _, e := s.HandleLifeAt(40, 2*i, death, at); e != nil || !s.PlayerDead() || !s.LegionDefeatAt().Equal(at.Add(10*time.Second)) {
			t.Fatal(i, e, s.LegionDefeatAt())
		}
		if p, e := s.HandleLifeAt(41, 2*i+1, req, at.Add(time.Millisecond)); e != nil || len(p) != 3 || s.PlayerDead() || s.RaidCoinsUsed() != int(i) || !s.LegionDefeatAt().IsZero() {
			t.Fatal(i, e, p)
		}
	}
	if _, e := s.HandleLifeAt(40, 130, death, now.Add(65*time.Second)); e != nil {
		t.Fatal(e)
	}
	if p, e := s.HandleLifeAt(41, 131, req, now.Add(66*time.Second)); e != nil || len(p) == 0 || p[0].Body[0] != 0 || !s.PlayerDead() || s.RaidCoinsUsed() != 64 {
		t.Fatal("64 coin limit failed", p, e)
	}
}
