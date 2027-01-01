package characters

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestCosmeticRoleState567(t *testing.T) {
	fn := filepath.Join(t.TempDir(), "fixture.sqlite")
	ctx := context.Background()
	s, e := Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.Create(ctx, "RoleOne", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Create(ctx, "RoleTwo", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", fn)
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{"CREATE TABLE legacy_character(character_id INTEGER,account_id INTEGER)", "CREATE TABLE legacy_account_explorer(account_id INTEGER,name BLOB)", "CREATE TABLE legacy_character_client_option(character_id INTEGER,option_group INTEGER,option_key INTEGER,option_value INTEGER)", "CREATE TABLE legacy_character_title_animation(character_id INTEGER,item_id INTEGER)"} {
		if _, e = db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("INSERT INTO legacy_character VALUES(?,7)", a.ID); e != nil {
		t.Fatal(e)
	}
	name := []byte{0xb8, 0xb2, 'x'}
	if _, e = db.Exec("INSERT INTO legacy_account_explorer VALUES(7,?)", name); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO legacy_character_client_option VALUES(?,1,1,2)", a.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO legacy_character_title_animation VALUES(?,701)", a.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,3,13,702,0,'fixture-title')", a.ID); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for _, id := range []int64{a.ID, b.ID} {
		got, e := s.ExplorerName567(ctx, id)
		if e != nil || !bytes.Equal(got, name) {
			t.Fatal("same account name not restored", e)
		}
	}
	v, k, e := s.CharacterDisplayEffect567(ctx, a.ID)
	if e != nil || !k || v != 2 {
		t.Fatal("legacy effect", v, k, e)
	}
	if _, k, _ = s.CharacterDisplayEffect567(ctx, b.ID); k {
		t.Fatal("role effect leaked")
	}
	if e = s.SaveCharacterDisplaySettings567(ctx, a.ID, map[uint16]uint16{1: 3, 20: 8}); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveCharacterDisplaySettings567(ctx, b.ID, map[uint16]uint16{1: 0}); e != nil {
		t.Fatal(e)
	}
	v, k, e = s.CharacterDisplayEffect567(ctx, a.ID)
	if e != nil || !k || v != 3 {
		t.Fatal("role1 overwritten", e)
	}
	v, k, e = s.CharacterDisplayEffect567(ctx, b.ID)
	if e != nil || !k || v != 0 {
		t.Fatal("explicit zero lost", e)
	}
	settings, e := s.DisplaySettingsCN(ctx)
	if e != nil || settings[20] != 8 {
		t.Fatal("account options lost")
	}
	if _, found := settings[1]; found {
		t.Fatal("role setting persisted account-wide")
	}
	if id, e := s.TitleAnimation567(ctx, a.ID); e != nil || id != 701 {
		t.Fatal("legacy animation lost", e)
	}
	valid := func(id uint32) bool { return id == 702 }
	if e = s.SetTitleAnimation567(ctx, b.ID, 702, valid); e == nil {
		t.Fatal("other character's title accepted")
	}
	if e = s.SetTitleAnimation567(ctx, a.ID, 702, valid); e != nil {
		t.Fatal(e)
	}
	if e = s.SetTitleAnimation567(ctx, a.ID, 0, valid); e != nil {
		t.Fatal(e)
	}
	if id, e := s.TitleAnimation567(ctx, a.ID); e != nil || id != 0 {
		t.Fatal("clear resurrected legacy animation")
	}
}
