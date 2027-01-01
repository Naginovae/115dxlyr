package characters

import (
	"path/filepath"
	"testing"
)

func TestAICompanionSelection567(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "ai.sqlite")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.Create(ctx, "Aster", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Create(ctx, "Birch", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	c, e := s.Create(ctx, "Cedar", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if v, e := s.AICompanionSelection567(ctx, a.ID, []int32{int32(b.Slot), int32(c.Slot), int32(b.Slot), -1}); e != nil || len(v) != 2 {
		t.Fatal(v, e)
	}
	if _, e = s.AICompanionSelection567(ctx, a.ID, []int32{int32(a.Slot)}); e == nil {
		t.Fatal("self allowed")
	}
	s.Close()
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if v, e := s.AICompanionSelection567(ctx, b.ID, nil); e != nil || len(v) != 1 || v[0].ID != c.ID {
		t.Fatal(v, e)
	}
	if v, e := s.AICompanionSelection567(ctx, a.ID, nil); e != nil || len(v) != 2 || v[0].ID != b.ID {
		t.Fatal(v, e)
	}
	if _, e = s.AICompanionSelection567(ctx, 99999, []int32{}); e == nil {
		t.Fatal("unknown owner")
	}
	if v, e := s.AICompanionSelection567(ctx, a.ID, []int32{-1, -1, -1, -1}); e != nil || len(v) != 0 {
		t.Fatal(v, e)
	}
}
