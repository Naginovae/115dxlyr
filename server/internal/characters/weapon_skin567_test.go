package characters

import (
	"path/filepath"
	"testing"
)

func TestWeaponSkin567LegacyRoleIsolation(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(filepath.Join(t.TempDir(), "skins.db"))
	check(err)
	defer s.Close()
	a, err := s.Create(ctx, "First", 0, make([]byte, 12))
	check(err)
	b, err := s.Create(ctx, "Second", 0, make([]byte, 12))
	check(err)
	_, err = s.db.ExecContext(ctx, `CREATE TABLE legacy_character_skin(character_id INTEGER,skin_id INTEGER);CREATE TABLE legacy_account_skin(account_id INTEGER,skin_id INTEGER);CREATE TABLE legacy_character_skin_weapon_selection(character_id INTEGER,skin_id INTEGER);`)
	check(err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO legacy_character_skin VALUES(?,90),(?,90),(?,91),(?,92),(?,93);`, a.ID, a.ID, a.ID, a.ID, b.ID)
	check(err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO legacy_account_skin VALUES(1,94);`)
	check(err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO legacy_character_skin_weapon_selection VALUES(?,90),(?,93);`, a.ID, b.ID)
	check(err)
	eligible := func(id uint32) bool { return id == 90 || id == 91 || id == 93 || id == 94 }
	before, err := s.WeaponSkins567(ctx, a.ID, eligible)
	check(err)
	if len(before.Owned) != 2 || before.Selected != 90 {
		t.Fatalf("first owner %+v", before)
	}
	other, err := s.WeaponSkins567(ctx, b.ID, eligible)
	check(err)
	if len(other.Owned) != 1 || other.Selected != 93 {
		t.Fatalf("second owner %+v", other)
	}
	for _, id := range []uint32{92, 93, 94} {
		if _, err = s.SelectWeaponSkin567(ctx, a.ID, id, eligible); err == nil {
			t.Fatalf("invalid skin %d accepted", id)
		}
	}
	_, err = s.SelectWeaponSkin567(ctx, a.ID, 91, eligible)
	check(err)
	_, err = s.SelectWeaponSkin567(ctx, a.ID, 0, eligible)
	check(err)
	after, err := s.WeaponSkins567(ctx, a.ID, eligible)
	check(err)
	if after.Selected != 0 {
		t.Fatal("legacy selection resurrected after explicit remove")
	}
	_, err = s.SelectWeaponSkin567(ctx, a.ID, 90, eligible)
	check(err)
	after, err = s.WeaponSkins567(ctx, a.ID, func(uint32) bool { return false })
	check(err)
	if after.Selected != 0 || len(after.Owned) != 0 {
		t.Fatal("incompatible saved skin leaked")
	}
	other, err = s.WeaponSkins567(ctx, b.ID, eligible)
	check(err)
	if other.Selected != 93 {
		t.Fatalf("other changed %+v", other)
	}
	var count int
	check(s.db.QueryRowContext(ctx, "SELECT count(*) FROM legacy_character_skin").Scan(&count))
	if count != 5 {
		t.Fatal("archive changed")
	}
}
