package characters

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAvatarLooksV12UpgradeAndClear(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "v12.sqlite")
	open := func() *Store {
		t.Helper()
		s, err := Open(path, Policy{InitialFatigue: 156})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	s := open()
	if err := s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "V12Clone", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	// An existing v12 save records IDs, not slots or template numbers.
	exec("DROP TABLE avatar_appearance_overrides")
	exec(`CREATE TABLE avatar_looks(clone_id INTEGER PRIMARY KEY, look_id INTEGER NOT NULL UNIQUE, CHECK(clone_id != look_id))`)
	exec(`INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES
		(11,?,3,3,70001,0,'clone'), (12,?,1,4,70002,0,'source'), (13,?,1,5,70002,0,'duplicate'),
		(14,?,3,4,70003,0,'second'), (15,?,1,6,70004,0,'foreign')`, role.ID, role.ID, role.ID, role.ID, other.ID)
	exec("INSERT INTO avatar_looks VALUES(11,12),(14,15)")
	reopen := func() {
		t.Helper()
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		s = open()
	}
	check := func(id int64, slot uint16) {
		t.Helper()
		items, err := s.Items(ctx, role.ID)
		if err != nil {
			t.Fatal(err)
		}
		worn, ok := avatarEndpoints(items, 3, 3)
		if !ok || worn.ID != 11 || worn.Template != 70001 {
			t.Fatalf("worn clone changed: %+v", worn)
		}
		if id == 0 {
			if worn.AvatarLook != nil {
				t.Fatalf("cleared look returned: %+v", worn.AvatarLook)
			}
		} else if worn.AvatarLook == nil || *worn.AvatarLook != (AvatarLook{Instance: id, Template: 70002, Slot: slot}) {
			t.Fatalf("want source %d in slot %d, got %+v", id, slot, worn.AvatarLook)
		}
		links, err := avatarRelations(ctx, s.db, role.ID)
		if err != nil || links[14] != 0 || links[11] != id {
			t.Fatalf("unexpected links %v: %v", links, err)
		}
	}
	reopen()
	check(12, 4)
	classify := func(id uint32) (byte, bool, bool) { return 3, id == 70001, id == 70001 || id == 70002 }
	sort := BagMove{FromSpace: 1, FromSlot: 4, FromID: 70002, ToSpace: 1, ToSlot: 5, ToID: 70002}
	if _, err := s.SwapAvatarSlots(ctx, role.ID, sort, classify); err != nil {
		t.Fatal(err)
	}
	check(12, 5)
	update := BagMove{FromSpace: 1, FromSlot: 4, FromID: 70002, ToSpace: 3, ToSlot: 3, ToID: 70001}
	noPacket := errors.New("preview failed")
	if _, err := s.ApplyAvatarAppearance(ctx, role.ID, update, classify, func([]Item) error { return noPacket }); !errors.Is(err, noPacket) {
		t.Fatal("preview failure not propagated", err)
	}
	check(12, 5)
	apply := func() {
		t.Helper()
		if ok, err := s.ApplyAvatarAppearance(ctx, role.ID, update, classify, func([]Item) error { return nil }); err != nil || !ok {
			t.Fatal("appearance change", ok, err)
		}
		reopen()
	}
	apply()
	check(13, 4)
	update.AppearanceFlag, update.FromID, update.ToID = 1, 0, 70002
	apply()
	check(0, 0)
	var old int64
	if err := s.db.QueryRow("SELECT look_id FROM avatar_looks WHERE clone_id=11").Scan(&old); err != nil || old != 12 {
		t.Fatal("v12 source was modified", old, err)
	}
}
