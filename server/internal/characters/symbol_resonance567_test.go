package characters

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestActualSymbols567(t *testing.T) {
	db := os.Getenv("DNF_TEST_NATIVE_ROLES")
	if db == "" {
		t.Skip("legacy snapshot")
	}
	b, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "test.sqlite")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	if e = s.RestoreSymbols567(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreSymbols567(ctx); e != nil {
		t.Fatal(e)
	}
	roles, e := s.List(ctx)
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	for _, r := range roles {
		v, found, e := s.Symbols567(ctx, r.ID)
		if e != nil || !found || v.Fame != 1500 {
			t.Fatal(r.ID, found, v.Fame, e)
		}
		var rev uint64
		var original, board []byte
		if e = s.db.QueryRow("SELECT revision,symbols,board FROM legacy_character_emblem_resonance WHERE character_id=?", r.ID).Scan(&rev, &original, &board); e != nil || v.Revision != rev || !bytes.Equal(v.Symbols[:], original) || !bytes.Equal(v.Board, board) {
			t.Fatal("raw state changed", r.ID, e)
		}
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM legacy_character_star_emblem l JOIN emblems_567 e ON e.character_id=l.character_id AND e.socket_group=l.star_group AND e.slot=l.star_slot AND e.template=l.item_id").Scan(&n); e != nil || n != 74 {
		t.Fatal("migrated sockets changed", n, e)
	}
	t.Log("71 exact 15-byte maxed resonance states, originals unchanged; 74 socket rows intact")
}
