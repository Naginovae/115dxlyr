package characters

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestServerMegaphoneQuickbarOwnershipAndRestart(t *testing.T) {
	ctx := t.Context()
	db := filepath.Join(t.TempDir(), "speaker.sqlite")
	open := func() *Store {
		s, err := Open(db)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.OpenGameplay(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	create := func(name string) int64 {
		role, err := s.Create(ctx, name, 0, make([]byte, 12))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = s.AddExperience(ctx, role.ID, "xp-"+name, 1, func(uint64) byte { return 50 }); err != nil {
			t.Fatal(err)
		}
		return role.ID
	}
	speaker, other := create("Speaker"), create("Other")
	stack, err := s.GrantBagItem(ctx, speaker, "speaker-quickbar", ServerMegaphone, 2, 100, "[waste]")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE stackable_items SET slot=3 WHERE character_id=? AND slot=?", speaker, stack.Slot); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UseServerMegaphone(ctx, other); !errors.Is(err, ErrInsufficientStack) {
		t.Fatalf("cross-character spend: %v", err)
	}
	first, err := s.UseServerMegaphone(ctx, speaker)
	if err != nil || first.Slot != 3 || first.Quantity != 1 {
		t.Fatalf("quickbar %+v %v", first, err)
	}
	s.Close()
	s = open()
	last, err := s.UseServerMegaphone(ctx, speaker)
	if err != nil || last.Slot != 3 || last.Quantity != 0 {
		t.Fatalf("restart %+v %v", last, err)
	}
	if _, err = s.UseServerMegaphone(ctx, speaker); !errors.Is(err, ErrInsufficientStack) {
		t.Fatalf("overdraw: %v", err)
	}
}
