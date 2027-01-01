package characters

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

func TestCharacterSettingsCNSparseMigrationAndMerge(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "roles.sqlite")
	s, e := Open(path, Policy{InitialFatigue: 156})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	a, e := s.Create(ctx, "GuideA", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Create(ctx, "GuideB", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{`CREATE TABLE legacy_character_dungeon_setting(character_id INT,setting_key INT,setting_value INT)`, `CREATE TABLE legacy_character_client_option(character_id INT,option_group INT,option_key INT,option_value INT)`} {
		if _, e = s.db.ExecContext(ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.db.ExecContext(ctx, `INSERT INTO legacy_character_dungeon_setting VALUES(?,171,1),(?,172,0),(?,2,86),(?,105,65535)`, a.ID, a.ID, a.ID, b.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, `INSERT INTO legacy_character_client_option VALUES(?,18,2,0),(?,19,3,31),(?,1,1,1)`, a.ID, a.ID, a.ID); e != nil {
		t.Fatal(e)
	}
	got, e := s.CharacterSettingsCN(ctx, a.ID)
	if e != nil || !maps.Equal(got[5], map[uint16]uint16{171: 1, 172: 0, 2: 86}) || got[18][2] != 0 || len(got[18]) != 1 || got[19][3] != 31 || len(got[20]) != 0 || len(got[1]) != 0 {
		t.Fatalf("legacy restore %v %v", got, e)
	}
	if e = s.SaveCharacterSettingsCN(ctx, a.ID, 5, map[uint16]uint16{171: 0, 3: 114}); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveCharacterSettingsCN(ctx, a.ID, 20, map[uint16]uint16{127: 7}); e != nil {
		t.Fatal(e)
	}
	if e = s.SaveCharacterSettingsCN(ctx, a.ID, 5, map[uint16]uint16{171: 1, 176: 1}); e == nil {
		t.Fatal("invalid mixed delta committed")
	}
	if e = s.SaveCharacterSettingsCN(ctx, a.ID, 6, map[uint16]uint16{171: 1}); e == nil {
		t.Fatal("unverified group6 accepted")
	}
	if e = s.SaveCharacterSettingsCN(ctx, 9999, 5, map[uint16]uint16{171: 1}); e == nil {
		t.Fatal("unowned character accepted")
	}
	s.Close()
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	got, e = s.CharacterSettingsCN(ctx, a.ID)
	if e != nil || !maps.Equal(got[5], map[uint16]uint16{171: 0, 172: 0, 2: 86, 3: 114}) || got[20][127] != 7 {
		t.Fatalf("merged restore %v %v", got, e)
	}
	other, e := s.CharacterSettingsCN(ctx, b.ID)
	if e != nil || !maps.Equal(other[5], map[uint16]uint16{105: 65535}) {
		t.Fatalf("other settings changed %v %v", other, e)
	}
	var raw int
	if e = s.db.QueryRowContext(ctx, `SELECT setting_value FROM legacy_character_dungeon_setting WHERE character_id=? AND setting_key=171`, a.ID).Scan(&raw); e != nil || raw != 1 {
		t.Fatalf("legacy modified %d %v", raw, e)
	}
}

func TestCharacterSettingsCNUpgrade175WithoutLosingDeltas(t *testing.T) {
	ctx := t.Context()
	s, err := Open(filepath.Join(t.TempDir(), "roles.sqlite"), Policy{InitialFatigue: 156})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := s.Create(ctx, "GuideUpgrade", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, "GuideOther", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(characterSettingsCNSchema, "setting_id<176", "setting_id<175", 1)
	if _, err = s.db.ExecContext(ctx, old); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `INSERT INTO character_settings_cn VALUES(?,5,171,1),(?,5,174,0),(?,19,4,99),(?,5,171,0)`, a.ID, a.ID, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveCharacterSettingsCN(ctx, a.ID, 5, map[uint16]uint16{175: 1}); err != nil {
		t.Fatal(err)
	}
	g, err := s.CharacterSettingsCN(ctx, a.ID)
	if err != nil || !maps.Equal(g[5], map[uint16]uint16{171: 1, 174: 0, 175: 1}) || g[19][4] != 99 {
		t.Fatal(g, err)
	}
	other, err := s.CharacterSettingsCN(ctx, b.ID)
	if err != nil || !maps.Equal(other[5], map[uint16]uint16{171: 0}) {
		t.Fatal(other, err)
	}
	var temp int
	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name='character_settings_cn_v175_backup'`).Scan(&temp); err != nil || temp != 0 {
		t.Fatal("unfinished migration", temp, err)
	}
}
