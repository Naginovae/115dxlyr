package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"path/filepath"
	"testing"
)

func TestSkillSwitchCNReopen(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "switch.sqlite")
	db, e := characters.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	opts := make([]byte, 12)
	opts[4] = 255
	role, e := db.Create(ctx, "Switch", 0, opts)
	if e != nil {
		t.Fatal(e)
	}
	other, e := db.Create(ctx, "Other", 0, opts)
	if e != nil {
		t.Fatal(e)
	}
	c := catalog.Starter{Professions: []catalog.Profession{{ID: 0, SkillDefinitions: map[uint16]catalog.Script{21: {}}}}}
	raw := make([]byte, 32)
	copy(raw[8:], []byte{21, 0, 1, 255})
	if e = saveSkillSwitchCN(db, role, c, raw); e != nil {
		t.Fatal(e)
	}
	raw[10] = 2
	if e = saveSkillSwitchCN(db, role, c, raw); e == nil {
		t.Fatal("bad flag accepted")
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = characters.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	want := make([]byte, 32)
	copy(want, []byte{21, 0, 1, 0})
	have, e := restoreSkillSwitchCN(db, role, c)
	if e != nil || !bytes.Equal(have, want) {
		t.Fatalf("restored %x %v", have, e)
	}
	have, e = restoreSkillSwitchCN(db, other, c)
	if e != nil || len(have) != 0 {
		t.Fatalf("cross-role switching %x %v", have, e)
	}
	if e = saveSkillSwitchCN(db, role, c, make([]byte, 20)); e != nil {
		t.Fatal(e)
	}
	have, e = restoreSkillSwitchCN(db, role, c)
	if e != nil || len(have) != 0 {
		t.Fatalf("clear %x %v", have, e)
	}
}
