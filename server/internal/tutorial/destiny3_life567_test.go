package tutorial

import (
	"dnflocal/internal/catalog"
	"encoding/binary"
	"testing"
	"time"
)

func TestDestiny3EventLife567(t *testing.T) {
	s := lifeTestSession(t)
	s.Dungeon.ID = catalog.Destiny3DungeonID
	s.Loaded = false
	if e := s.EnableDestiny3Life567(2); e != nil {
		t.Fatal(e)
	}
	s.Loaded = true
	revive := make([]byte, 8)
	binary.LittleEndian.PutUint16(revive, s.Actor)
	for i := 0; i < 3; i++ {
		seq := uint16(i*2 + 1)
		if _, e := s.HandleLife(40, seq, make([]byte, 16)); e != nil {
			t.Fatal(e)
		}
		if !s.DeathDeadline().IsZero() || s.CanBuyRevival(seq+1) {
			t.Fatal("ordinary death timer/coin flow")
		}
		p, e := s.HandleLife(41, seq+1, revive)
		if e != nil {
			t.Fatal(e)
		}
		if i < 2 {
			if len(p) != 2 || s.PlayerDead() || s.destiny3LifeUsed != uint32(i+1) {
				t.Fatal(p, s.destiny3LifeUsed)
			}
			if _, e = s.HandleLife(41, seq+1, revive); e != nil || s.destiny3LifeUsed != uint32(i+1) {
				t.Fatal("duplicate revive")
			}
		} else if !s.PlayerDead() || s.destiny3LifeUsed != 2 {
			t.Fatal("budget exceeded")
		}
	}
	if p, leave, e := s.RecoverDeath(time.Now().Add(time.Hour)); e != nil || leave || len(p) != 0 {
		t.Fatal("late forced town", p, leave, e)
	}
	s.Exit()
	if s.PlayerDead() {
		t.Fatal("exit retained death")
	}
}
