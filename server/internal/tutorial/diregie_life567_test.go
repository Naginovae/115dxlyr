package tutorial

import "testing"

func TestDiregieRaidTagDeathRevive(t *testing.T) {
	s := lifeTestSession(t)
	s.Raid = true
	b := &RaidReviveBudget{Limit: 2}
	s.SetRaidReviveBudget(b)
	if _, err := s.Store.GrantBagItem(t.Context(), s.Role, "four", 1, 4, 999, "[etc]"); err != nil {
		t.Fatal(err)
	}
	if s.HandleRaidTagDeath(9, []byte{1}) || s.PlayerDead() {
		t.Fatal("AI seat killed owner")
	}
	if !s.HandleRaidTagDeath(10, make([]byte, 8)) || !s.PlayerDead() || s.RaidExitLife() != nil {
		t.Fatal("missing tag state")
	}
	p, err := s.HandleLife(41, 11, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	if err != nil || s.PlayerDead() || len(p) != 2 || p[0].ID != 41 || p[1].ID != 14 || b.Used != 1 {
		t.Fatal(p, err, b)
	}
	if !s.HandleRaidTagDeath(10, []byte{0}) || s.PlayerDead() {
		t.Fatal("stale tag revived death")
	}
	p, err = s.HandleLife(41, 11, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	if err != nil || len(p) != 1 || b.Used != 1 {
		t.Fatal(p, err, b)
	}
	if !s.HandleRaidTagDeath(12, []byte{0}) {
		t.Fatal("second death")
	}
	p, err = s.HandleLife(40, 13, make([]byte, 16))
	if err != nil || len(p) != 1 || !s.life.hasPosition || s.life.generation != 2 {
		t.Fatal(p, err)
	}
	p, err = s.HandleLife(41, 14, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	if err != nil || len(p) != 3 || b.Used != 2 {
		t.Fatal(p, err, b)
	}
	s.life = playerLife{}
	s.Run = "next-scene"
	s.Room.ID++
	s.SetRaidReviveBudget(b)
	if !s.HandleRaidTagDeath(20, []byte{0}) {
		t.Fatal("third death")
	}
	p, err = s.HandleLife(41, 21, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	if err != nil || !s.PlayerDead() || b.Used != 2 || len(p) == 0 || p[0].Body[0] != 0 {
		t.Fatal(p, err, b)
	}
	items, err := s.Store.Items(t.Context(), s.Role)
	if err != nil || len(items) != 1 || items[0].Quantity != 2 {
		t.Fatal(items, err)
	}
}
