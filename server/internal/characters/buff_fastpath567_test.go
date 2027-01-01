package characters

import (
	"fmt"
	"testing"
)

func TestBuffSwapEmptyFastPath567(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	// An unrelated item can bear unmodelled data. An unregistered buff remains
	// empty instead of forcing the unrelated inventory projection on every action.
	item, e := s.Collect(ctx, role, "buff-empty", 1234, 1)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("PRAGMA ignore_check_constraints=ON"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,X'00','now')", item.ID, role); e != nil {
		t.Fatal(e)
	}
	p := BuffSwapPolicy{Skill: func(id uint16) bool { return id == 0 || id == 5 }, Item: func(uint16, byte, Item, byte, uint16) bool {
		t.Fatal("empty buff must not inspect unrelated inventory")
		return false
	}}
	state, e := s.BuffSwap(ctx, role, p)
	if e != nil || len(state.Bindings) != 0 {
		t.Fatal(state, e)
	}
	if e = s.EditBuffSwap(ctx, role, "empty-skill", buffTestRequest(5, 50, 50, 65535), p); e != nil {
		t.Fatal(e)
	}
	state, e = s.BuffSwap(ctx, role, p)
	if e != nil || state.Skill != 5 || len(state.Bindings) != 0 {
		t.Fatal(state, e)
	}
	if _, e = s.db.Exec("INSERT INTO character_buff_item VALUES(?,?,?,?)", role, 12, item.ID, item.Template); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BuffSwap(ctx, role, p); e == nil {
		t.Fatal("bound instance must still use full inventory validation")
	}
}

func BenchmarkBuffSwapEmpty567(b *testing.B) {
	s, e := Open(b.TempDir()+"/buff.sqlite", Policy{InitialVaultSlots: 264})
	if e != nil {
		b.Fatal(e)
	}
	defer s.Close()
	ctx := b.Context()
	if e = s.OpenGameplay(ctx); e != nil {
		b.Fatal(e)
	}
	role, e := s.Create(ctx, "BuffEmpty", 0, make([]byte, 10))
	if e != nil {
		b.Fatal(e)
	}
	for i := 0; i < 90; i++ {
		if _, e = s.db.ExecContext(ctx, "INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,1,?,1234,1,?)", role.ID, i, fmt.Sprint("equipment-", i)); e != nil {
			b.Fatal(e)
		}
	}
	p := BuffSwapPolicy{Skill: func(uint16) bool { return true }, Item: func(uint16, byte, Item, byte, uint16) bool { return true }}
	if _, e = s.BuffSwap(ctx, role.ID, p); e != nil {
		b.Fatal(e)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e = s.BuffSwap(ctx, role.ID, p); e != nil {
			b.Fatal(e)
		}
	}
}
