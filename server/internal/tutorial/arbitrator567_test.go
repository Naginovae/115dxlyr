package tutorial

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestArbitrator567Scene(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("current source cache required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportArbitrator567(a)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "arb.db")
	ctx := t.Context()
	store, e := characters.Open(file, characters.Policy{InitialFatigue: 156})
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = store.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	role, e := store.Create(ctx, "Arb", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.ArbitratorProgress567(ctx, role.ID); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", file)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO quests VALUES(?,21237,?,'completed',0)", role.ID, catalog.Arbitrator567Source); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO arbitrator_progress567 VALUES(?,100,0,0)", role.ID); e != nil {
		t.Fatal(e)
	}
	db.Close()
	if _, e = store.CollectStackableCount(ctx, role.ID, "stone", 10345004, 72, 9999, [2]uint16{121, 176}); e != nil {
		t.Fatal(e)
	}
	s, e := NewQuestDungeon(r.Mazes[0], uint16(role.ID))
	if e != nil {
		t.Fatal(e)
	}
	s.Arbitrator = r
	s.Role = role.ID
	s.Store = store
	s.Run = "scene"
	b := make([]byte, 32)
	binary.LittleEndian.PutUint32(b, catalog.Arbitrator567ID)
	b[9], b[10] = 255, 255
	packets, e := s.Handle(16, b)
	if e != nil {
		t.Fatal(e)
	}
	if s.FatigueUsed != 12 || len(packets) < 3 || packets[len(packets)-2].ID != 1766 || len(packets[len(packets)-2].Body) != 13 {
		t.Fatal("entry shape")
	}
	if _, e = s.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	move := make([]byte, 128)
	move[0] = 1
	if _, e = s.Handle(45, move); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	death := make([]byte, 64)
	binary.LittleEndian.PutUint16(death, 4117)
	if _, e = s.Handle(39, death); e == nil {
		t.Fatal("premature final permitted")
	}
	for i := 0; i < 22; i++ {
		binary.LittleEndian.PutUint16(death, uint16(4096+i))
		ps, e := s.Handle(39, death)
		if e != nil {
			t.Fatalf("wave %d: %v", i, e)
		}
		if i < 21 && s.Completed {
			t.Fatal("early clear")
		}
		if i == 21 && (!s.Completed || ps[len(ps)-2].ID != 2436 || len(ps[len(ps)-2].Body) != 8) {
			t.Fatal("missing native progress")
		}
	}
	if _, e = s.Handle(39, death); e != nil {
		t.Fatal(e)
	}
	pickup := make([]byte, 24)
	binary.LittleEndian.PutUint32(pickup, 8192)
	ps, e := s.Handle(43, pickup)
	if e != nil || len(ps) != 3 {
		t.Fatalf("pickup %v %v", ps, e)
	}
	if ps, e = s.Handle(43, pickup); e != nil || len(ps) != 1 {
		t.Fatal("duplicate inventory")
	}
	if ps, e = s.Handle(46, make([]byte, 16)); e != nil || len(ps) != 2 || ps[0].ID != 34 || ps[1].ID != 35 {
		t.Fatalf("result %v", e)
	}
}
