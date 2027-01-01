package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyNativeComboActualMigrationCN(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	save := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || save == "" {
		t.Skip("requires actual migration")
	}
	ck := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	const src = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	ck(e)
	c, e = c.WithSkillRules567()
	ck(e)
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	ck(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	ck(e)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "combo.sqlite")
	in, e := os.Open(save)
	ck(e)
	out, e := os.Create(path)
	ck(e)
	_, e = io.Copy(out, in)
	ck(e)
	ck(in.Close())
	ck(out.Close())
	db, e := characters.Open(path)
	ck(e)
	db.EnableSkillEnhancement567()
	defer db.Close()
	roles, e := db.List(ctx)
	ck(e)
	original, e := db.LoadCombosCN(ctx, roles[0], src)
	ck(e)
	old3, e := db.LoadCombosCN(ctx, roles[2], src)
	ck(e)
	if old3[2] != nil {
		t.Fatal("missing preset fixture changed")
	}
	n, e := migrateLegacyNativeCombosCN(db, c, g, h)
	ck(e)
	if n != 1 {
		t.Fatalf("imported %d", n)
	}
	want, e := db.LegacyNativeComboCN(ctx, roles[2])
	ck(e)
	saved3, e := db.LoadCombosCN(ctx, roles[2], src)
	ck(e)
	if !bytes.Equal(want, saved3[2]) {
		t.Fatal("original bytes not restored")
	}
	saved1, e := db.LoadCombosCN(ctx, roles[0], src)
	ck(e)
	if !bytes.Equal(saved1[2], original[2]) {
		t.Fatal("existing preset overwritten")
	}
	trees, _, e := loadRoleSkillTrees(db, roles[2], c, g, h)
	ck(e)
	packets, e := restoreCombosCN(db, roles[2], c, trees)
	ck(e)
	if len(packets) != 1 || packets[0].ID != 2758 || !bytes.Equal(packets[0].Body, bytes.Repeat(want, 2)) {
		t.Fatal("native restore payload mismatch")
	}
	ck(db.Close())
	db, e = characters.Open(path)
	ck(e)
	defer db.Close()
	db.EnableSkillEnhancement567()
	n, e = migrateLegacyNativeCombosCN(db, c, g, h)
	ck(e)
	if n != 0 {
		t.Fatal("migration replayed")
	}
}
