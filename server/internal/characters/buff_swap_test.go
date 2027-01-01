package characters

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"
)

func buffTestRequest(skill uint16, target, space byte, slot uint16) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b, skill)
	b[2], b[3] = target, space
	binary.LittleEndian.PutUint16(b[4:], slot)
	return b
}
func TestBuffSwapPersistenceAndReplay(t *testing.T) {
	s, role := cnMailStore(t)
	s.policy.InitialVaultSlots = 264
	ctx := t.Context()
	item, e := s.Collect(ctx, role, "buff-test", 1234, 1)
	if e != nil {
		t.Fatal(e)
	}
	p := BuffSwapPolicy{Skill: func(s uint16) bool { return s == 5 || s == 0 }, Item: func(skill uint16, target byte, i Item, flags byte, cap uint16) bool {
		return (target == 12 || target == 13) && i.Template == 1234
	}}
	body := buffTestRequest(5, 12, 0, item.Slot)
	if e = s.EditBuffSwap(ctx, role, "reg", body, p); e != nil {
		t.Fatal(e)
	}
	if e = s.EditBuffSwap(ctx, role, "reg", body, p); e != nil {
		t.Fatal(e)
	}
	if e = s.EditBuffSwap(ctx, role, "reg", buffTestRequest(0, 50, 50, 65535), p); e == nil {
		t.Fatal("conflict accepted")
	}
	if e = s.EditBuffSwap(ctx, role, "wrong-skill", buffTestRequest(6, 50, 50, 65535), p); e == nil {
		t.Fatal("unlearned skill accepted")
	}
	if e = s.EditBuffSwap(ctx, role, "duplicate-item", buffTestRequest(5, 13, 0, item.Slot), p); e == nil {
		t.Fatal("duplicate accepted")
	}
	state, e := s.BuffSwap(ctx, role, p)
	if e != nil || state.Skill != 5 || len(state.Bindings) != 1 || state.Bindings[0].Item.ID != item.ID {
		t.Fatal(state, e)
	}
	if _, e = s.db.Exec("UPDATE items SET slot=? WHERE id=?", item.Slot+1, item.ID); e != nil {
		t.Fatal(e)
	}
	state, e = s.BuffSwap(ctx, role, p)
	if e != nil || len(state.Bindings) != 1 || state.Bindings[0].Item.Slot != item.Slot+1 {
		t.Fatal(state, e)
	}
	if _, e = s.db.Exec("UPDATE items SET template=4321 WHERE id=?", item.ID); e != nil {
		t.Fatal(e)
	}
	state, e = s.BuffSwap(ctx, role, p)
	if e != nil || len(state.Bindings) != 0 || state.Skill != 5 {
		t.Fatal(state, e)
	}
	if e = s.EditBuffSwap(ctx, role, "clear", buffTestRequest(0, 50, 50, 65535), p); e != nil {
		t.Fatal(e)
	}
	state, e = s.BuffSwap(ctx, role, p)
	if e != nil || state.Skill != 0 {
		t.Fatal(state, e)
	}
}
func TestBuffSwapMigratedFixture(t *testing.T) {
	path := os.Getenv("DNF_TEST_BUFF_DB")
	if path == "" {
		t.Skip("isolated migration fixture required")
	}
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	rows, e := s.db.Query("SELECT character_id,skill FROM legacy_character_buff_swap ORDER BY character_id")
	if e != nil {
		t.Fatal(e)
	}
	type entry struct {
		role  int64
		skill uint16
	}
	var roles []entry
	for rows.Next() {
		var v entry
		if e = rows.Scan(&v.role, &v.skill); e != nil {
			rows.Close()
			t.Fatal(e)
		}
		roles = append(roles, v)
	}
	rows.Close()
	n := 0
	p := BuffSwapPolicy{Skill: func(uint16) bool { return true }, Item: func(uint16, byte, Item, byte, uint16) bool { return true }}
	for _, r := range roles {
		state, e := s.BuffSwap(ctx, r.role, p)
		if e != nil || state.Skill != r.skill {
			t.Fatal(state, e)
		}
		var expected int
		e = s.db.QueryRow("SELECT count(*) FROM legacy_character_buff_item WHERE character_id=?", r.role).Scan(&expected)
		if e != nil || len(state.Bindings) != expected {
			t.Fatal(r, expected, len(state.Bindings), e)
		}
		for _, b := range state.Bindings {
			var id int64
			var template uint32
			e = s.db.QueryRow("SELECT i.id,i.template FROM legacy_character_buff_item b JOIN items i ON i.origin='csharp-migration:'||b.instance_id AND i.character_id=b.character_id WHERE b.character_id=? AND b.target=?", r.role, b.Target).Scan(&id, &template)
			if e != nil || id != b.Item.ID || template != b.Item.Template {
				t.Fatal(b, e)
			}
		}
		n += expected
		if _, e = s.BuffSwap(ctx, r.role, p); e != nil {
			t.Fatal(e)
		}
	}
	if len(roles) == 0 || n == 0 {
		t.Fatal(fmt.Errorf("fixture lacks buffs"))
	}
	t.Logf("%d roles %d instance-backed registrations matched", len(roles), n)
}
