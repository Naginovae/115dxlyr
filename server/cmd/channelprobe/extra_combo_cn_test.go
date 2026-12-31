package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func comboStarterCN() catalog.Starter {
	active := catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[type]"}, {Type: 6, Text: "[active]"}}}
	passive := catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[type]"}, {Type: 6, Text: "[passive]"}}}
	slot := catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[combo set]"}}}
	c := catalog.Starter{Professions: []catalog.Profession{
		{ID: 11, SkillDefinitions: map[uint16]catalog.Script{452: active, 21: active, 9: active, 174: passive}},
		{ID: 9, SkillDefinitions: map[uint16]catalog.Script{118: slot, 119: slot, 46: active, 5: active, 108: active, 174: passive}},
	}}
	c.Source.Checksum = "combo-test"
	return c
}

func TestExtraComboCNNativePreset(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "preset.sqlite")
	s, err := characters.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	r, err := s.Create(ctx, "One", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, "Two", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	c := comboStarterCN()
	trees := [2][]gamewire.Skill{{{ID: 452, Level: 1}, {ID: 21, Level: 1}, {ID: 9, Level: 2}}}
	if pk, err := restoreCombosCN(s, r, c, trees); err != nil || len(pk) != 0 {
		t.Fatal(pk, err)
	}
	if err := s.ReplaceSkillCommands(ctx, r.ID, map[uint16][]byte{21: {8}}); err != nil {
		t.Fatal(err)
	}
	request := []byte{0, 196, 1, 21, 0, 9, 0, 255, 255, 255, 255, 44, 1, 0, 0, 0}
	want := bytes.Repeat(request[1:15], 2)
	for range 2 {
		pk, err := handleComboCN(s, r, c, trees, 2347, request)
		if err != nil || len(pk) != 1 || pk[0].ID != 2347 || pk[0].Kind != 1 || !bytes.Equal(pk[0].Body, []byte{1}) {
			t.Fatal(pk, err)
		}
	}
	bad := bytes.Clone(request)
	bad[3] = 174
	if pk, err := handleComboCN(s, r, c, trees, 2347, bad); err == nil || !bytes.Equal(pk[0].Body, []byte{0}) {
		t.Fatal("passive preset accepted")
	}
	if _, err := handleComboCN(s, r, c, [2][]gamewire.Skill{}, 2347, request); err == nil {
		t.Fatal("missing preset skill accepted")
	}
	if _, err := handleComboCN(s, r, c, trees, 502, make([]byte, 16)); err == nil {
		t.Fatal("dark knight reset affected normal preset")
	}
	clear(request)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = characters.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if pk, err := restoreCombosCN(s, r, c, trees); err != nil || len(pk) != 1 || pk[0].Kind != 0 || pk[0].ID != 2758 || !bytes.Equal(pk[0].Body, want) {
		t.Fatal(pk, err)
	}
	if cmds, err := s.SkillCommands(ctx, r.ID); err != nil || !bytes.Equal(cmds[21], []byte{8}) {
		t.Fatal("normal command lost")
	}
	if pk, err := restoreCombosCN(s, other, c, trees); err != nil || len(pk) != 0 {
		t.Fatal("preset leaked to other role")
	}
	if err := s.SaveComboCN(ctx, r, "other-source", characters.SharedPresetCN, want[:14]); err == nil {
		t.Fatal("catalog mismatch was ignored")
	}
	if err := s.Delete(ctx, r.Slot, r.Name); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveComboCN(ctx, r, c.Source.Checksum, characters.SharedPresetCN, want[:14]); err == nil {
		t.Fatal("archived character was modified")
	}
}

func TestExtraComboCNDarkKnight(t *testing.T) {
	s, _ := soloStore(t)
	r, err := s.Create(t.Context(), "Knight", 9, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	c := comboStarterCN()
	tree := []gamewire.Skill{{ID: 118, Level: 1}, {ID: 119, Level: 1}, {ID: 46, Level: 1}, {ID: 5, Level: 1}, {ID: 174, Level: 1}}
	trees := [2][]gamewire.Skill{tree, tree}
	// Shared duplicate, recursive, unlearned and passive links are removed.
	// The first valid occurrence wins, then slots are sorted in the reply.
	first := []byte{0, 2, 119, 0, 5, 46, 0, 174, 0, 108, 0, 46, 0, 118, 0, 118, 0, 2, 5, 0, 46, 0, 0, 0}
	want := []byte{0, 1, 0, 2, 118, 0, 1, 5, 0, 119, 0, 1, 46, 0}
	got, err := handleComboCN(s, r, c, trees, 500, first)
	if err != nil || len(got) != 2 || got[0].ID != 500 || !bytes.Equal(got[0].Body, []byte{1}) || got[1].ID != 433 || !bytes.Equal(got[1].Body, want) {
		t.Fatal(got, err)
	}
	second := []byte{1, 1, 118, 0, 1, 46, 0, 0}
	if got, err = handleComboCN(s, r, c, trees, 500, second); err != nil || len(got) != 1 || got[0].Body[0] != 1 {
		t.Fatal(got, err)
	}
	want[1] = 2
	want = append(want, second[:7]...)
	for _, bad := range [][]byte{
		{1, 1, 118, 0, 1, 222, 0, 0}, // unknown link
		{1, 1, 46, 0, 1, 5, 0, 0},    // not a slot
		{1, 2, 118, 0, 0, 118, 0, 0}, // repeated slot
		{1, 1, 118, 0, 1, 5, 0, 1},   // bad padding
		{2, 0, 0, 0}, {0, 1, 118, 0}, {0, 0, 0, 0, 0, 0, 0, 0},
	} {
		got, err = handleComboCN(s, r, c, trees, 500, bad)
		if err == nil || len(got) != 2 || got[0].Body[0] != 0 || !bytes.Equal(got[1].Body, want) {
			t.Fatalf("malformed request %x changed state: %v, %v", bad, got, err)
		}
	}
	if _, err := handleComboCN(s, r, c, trees, 502, make([]byte, 4)); err == nil {
		t.Fatal("short clear accepted")
	}
	if got, err = handleComboCN(s, r, c, trees, 502, make([]byte, 16)); err != nil || len(got) != 1 || got[0].ID != 502 || got[0].Body[0] != 1 {
		t.Fatal(got, err)
	}
	check := func(body []byte) {
		t.Helper()
		got, err = restoreCombosCN(s, r, c, trees)
		if err != nil || len(got) != 1 || got[0].ID != 433 || !bytes.Equal(got[0].Body, body) {
			t.Fatal(got, err)
		}
	}
	check([]byte{0, 2, 0, 0, 1, 1, 118, 0, 1, 46, 0})
	trees[1] = tree[:2] // 46 unlearned
	check([]byte{0, 2, 0, 0, 1, 1, 118, 0, 0})
}

func TestExtraComboCNCatalog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires current CN catalog")
	}
	data, err := os.ReadFile(filepath.Join(dir, "source.json"))
	if err != nil {
		t.Fatal(err)
	}
	var source pvf.ArchiveSnapshot
	if err := json.Unmarshal(data, &source); err != nil {
		t.Fatal(err)
	}
	c, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	h, err := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range []byte{9, 11} {
		s, err := characters.Open(filepath.Join(t.TempDir(), "cn.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		r, err := s.Create(t.Context(), "CNCombo", job, make([]byte, 12))
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Profession(job)
		if err != nil {
			t.Fatal(err)
		}
		state, err := s.EnsureInitial(t.Context(), r, c)
		if err != nil {
			t.Fatal(err)
		}
		trees, err := entrySkillTrees(p, state, h, characters.SkillLayout{})
		if err != nil {
			t.Fatal(err)
		}
		op, notice := uint16(2347), uint16(2758)
		body := []byte{0, 196, 1, 21, 0, 9, 0, 255, 255, 255, 255, 44, 1, 0, 0, 0}
		if job == 9 {
			op, notice = 500, 433
			body = []byte{0, 1, 118, 0, 2, 46, 0, 5, 0, 0, 0, 0}
		}
		saved, err := handleComboCN(s, r, c, trees, op, body)
		if err != nil || len(saved) != 1 || saved[0].Body[0] != 1 {
			t.Fatalf("%s: %v %v", p.Job, saved, err)
		}
		pk, err := restoreCombosCN(s, r, c, trees)
		if err != nil || len(pk) != 1 || pk[0].ID != notice {
			t.Fatalf("%s: %v %v", p.Job, pk, err)
		}
	}
}
