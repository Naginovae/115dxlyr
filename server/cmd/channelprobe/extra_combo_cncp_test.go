package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"os"
	"path/filepath"
	"testing"
)

func TestExtraComboCNCPIsolatedBackend(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "cncp.sqlite")
	db, e := characters.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	r, e := db.Create(ctx, "Combo", 11, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	other, e := db.Create(ctx, "Other", 11, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	c := comboStarterCN()
	c.Source.Checksum = "legacy-mod-only-fixture"
	p := &c.Professions[0]
	// Only this isolated fixture models the exact old optional .skl extension
	// (active IDs 453-460); never add these to the current native catalog.
	for i := uint16(453); i <= 460; i++ {
		p.SkillDefinitions[i] = p.SkillDefinitions[452]
	}
	trees := [2][]gamewire.Skill{{{ID: 453, Level: 1}, {ID: 454, Level: 1}, {ID: 21, Level: 1}}, {{ID: 453, Level: 1}, {ID: 9, Level: 1}}}
	old := []characters.ExtraComboPresetCNCP{{Page: 0, Skill: 453, Entries: [5]uint16{21, 9, 65535, 65535, 50}}, {Page: 1, Skill: 453, Entries: [5]uint16{9, 65535, 65535, 65535, 0}}}
	batch, e := gamewire.EncodeExtraComboCNCP(uint32(r.ID), old)
	if e != nil {
		t.Fatal(e)
	}
	got, e := handleExtraComboCNCP(db, r, c, trees, batch)
	if e != nil || !bytes.Equal(got, batch) {
		t.Fatalf("save %x %v", got, e)
	}
	bad := []characters.ExtraComboPresetCNCP{{Page: 0, Skill: 453, Entries: [5]uint16{9, 65535, 65535, 65535, 100}}, {Page: 0, Skill: 454, Entries: [5]uint16{174, 65535, 65535, 65535, 100}}}
	payload, e := gamewire.EncodeExtraComboCNCP(uint32(r.ID), bad)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = handleExtraComboCNCP(db, r, c, trees, payload); e == nil {
		t.Fatal("partial invalid batch")
	}
	if _, e = handleExtraComboCNCP(db, other, c, trees, batch); e == nil {
		t.Fatal("foreign target accepted")
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = characters.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	empty, e := gamewire.EncodeExtraComboCNCP(uint32(r.ID), nil)
	if e != nil {
		t.Fatal(e)
	}
	got, e = handleExtraComboCNCP(db, r, c, trees, empty)
	if e != nil || !bytes.Equal(got, batch) {
		t.Fatal("relogin changed records", e)
	}
	otherRecords, e := db.LoadExtraComboCNCP(ctx, other, c.Source.Checksum)
	if e != nil || len(otherRecords) != 0 {
		t.Fatal("cross-role state")
	}
	// Single-edit header, clear page0 only, no side effects on page1.
	clear := make([]byte, 24)
	copy(clear, []byte{'C', 'N', 'C', 'P', 1, 0, byte(r.ID), 0, 0, 0, 197, 1, 255, 255, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0})
	got, e = handleExtraComboCNCP(db, r, c, trees, clear)
	if e != nil {
		t.Fatal(e)
	}
	want, e := gamewire.EncodeExtraComboCNCP(uint32(r.ID), old[1:])
	if e != nil || !bytes.Equal(got, want) {
		t.Fatal("clear page mismatch")
	}
}
func TestExtraComboCNCPRejectCurrentNative(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("current catalog required")
	}
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7")
	if e != nil {
		t.Fatal(e)
	}
	trees := [2][]gamewire.Skill{{{ID: 453, Level: 1}}}
	for _, p := range c.Professions {
		if e = validateExtraComboCNCP(p, trees, characters.ExtraComboPresetCNCP{Page: 0, Skill: 453, Entries: [5]uint16{65535, 65535, 65535, 65535, 0}}); e == nil {
			t.Fatalf("native catalog unexpectedly accepted extension profession %d", p.ID)
		}
	}
}
