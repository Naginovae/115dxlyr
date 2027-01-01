package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Opt-in replay against a disposable copy of a migrated save. No specific
// role name, account, local path or item IDs are embedded in the repository.
func TestWeaponSkin567MigratedSave(t *testing.T) {
	src, cache, dir := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if src == "" || cache == "" || dir == "" {
		t.Skip("set migrated save, script cache and catalog dir")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(cache)
	check(err)
	defer a.Close()
	if !weaponSkinPage567(a) {
		t.Fatal("current PVF weapon skin page absent")
	}
	enabled, err := weaponSkinEnabled567("true", "56.7.15.0", a)
	check(err)
	if !enabled {
		t.Fatal("explicit exact-version opt-in refused")
	}
	enabled, err = weaponSkinEnabled567(weaponSkinDefault567, "56.7.15.0", a)
	check(err)
	if enabled {
		t.Fatal("default unexpectedly enabled with actual PVF")
	}

	gear, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	source := a.Snapshot().Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(err)
	gp, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(err)
	h, err := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), source)
	check(err)
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	in, err := os.Open(src)
	check(err)
	out, err := os.Create(path)
	check(err)
	_, err = io.Copy(out, in)
	check(err)
	check(out.Close())
	check(in.Close())
	db, err := sql.Open("sqlite", path)
	check(err)
	defer db.Close()
	rows, err := db.Query(`SELECT character_id,skin_id FROM legacy_character_skin_weapon_selection WHERE skin_id<>0 ORDER BY character_id`)
	check(err)
	expected := map[int64]uint32{}
	for rows.Next() {
		var role int64
		var skin uint32
		check(rows.Scan(&role, &skin))
		expected[role] = skin
	}
	check(rows.Err())
	check(rows.Close())
	store, err := characters.Open(path)
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	roles, err := store.List(ctx)
	check(err)
	n, owned := 0, 0
	for _, role := range roles {
		// Query the actual owned archive with a weapon-only predicate to avoid
		// building skill trees for roles which never registered a weapon skin.
		all, err := store.WeaponSkins567(ctx, role.ID, func(id uint32) bool { d, ok := gear.Item(id); return ok && d.Kind == "[weapon]" })
		check(err)
		if len(all.Owned) == 0 {
			continue
		}
		trees, _, err := loadRoleSkillTrees(store, role, starter, gp, h)
		check(err)
		allowed := weaponSkinAllowed567(starter, gear, role, trees)
		state, err := store.WeaponSkins567(ctx, role.ID, allowed)
		check(err)
		if before, ok := expected[role.ID]; ok && state.Selected != before {
			t.Fatalf("role %d stored selection %d refused by current PVF/skills", role.ID, before)
		}
		owned += len(state.Owned)
		packets, err := weaponSkinSnapshotPackets567(state)
		check(err)
		if len(packets) != 2 {
			t.Fatal("missing snapshot")
		}
		if state.Selected == 0 {
			continue
		}
		n++
		items, err := store.Items(ctx, role.ID)
		check(err)
		basic, err := gamewire.UserInfoBasic565WithEquipment(uint16(role.ID), role.Name, role.Profession, role.PackedGrowth(), role.Level, items)
		check(err)
		visual, err := gamewire.WithWeaponSkinAppearance565(basic, uint16(role.ID), state.Selected)
		check(err)
		if _, err = gamewire.ActorBasic567(visual); err != nil {
			t.Fatal(err)
		}
		// A complete select/clear/reselect must only mutate the selection table.
		req := make([]byte, 88)
		req[0] = 4
		binary.LittleEndian.PutUint32(req[8:12], 0)
		response, handled, err := handleWeaponSkinSelect567(store, role, req, true, allowed)
		check(err)
		if !handled || len(response) != 2 {
			t.Fatal("clear not acknowledged")
		}
		cleared, err := store.WeaponSkins567(ctx, role.ID, allowed)
		check(err)
		if cleared.Selected != 0 {
			t.Fatal("clear not persisted")
		}
		binary.LittleEndian.PutUint32(req[8:12], state.Selected)
		_, handled, err = handleWeaponSkinSelect567(store, role, req, true, allowed)
		check(err)
		if !handled {
			t.Fatal("select not acknowledged")
		}
		latest, err := store.Items(ctx, role.ID)
		check(err)
		if len(latest) != len(items) {
			t.Fatal("equipment count changed during cosmetic selection")
		}
		for i, old := range items {
			if old.ID != latest[i].ID || old.Template != latest[i].Template || !bytes.Equal(old.State, latest[i].State) {
				t.Fatal("equipment instance altered by cosmetic selection")
			}
		}
	}
	if n != len(expected) {
		t.Fatalf("replayed %d of %d saved selections", n, len(expected))
	}
	t.Logf("current PVF: %d roles, %d eligible owned weapons, %d stored selection replays", len(roles), owned, n)
}
