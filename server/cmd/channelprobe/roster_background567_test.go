package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRosterBackground567ActualSource(t *testing.T) {
	path := os.Getenv("DNF_TEST_TITLE_COPY")
	dir := os.Getenv("DNF_TEST_567_BASE")
	if path == "" || dir == "" {
		t.Skip("requires isolated data copy")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.ImportRosterBackground567(a)
	if e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	state, e := s.RosterBackground567(t.Context(), "local-stage1", rules, nil, time.Now())
	if e != nil || len(state.Owned) != 18 {
		t.Fatal(state, e)
	}
	want := [5]uint16{38, 36, 37, 43, 0}
	for i, id := range want {
		if state.Pages[i].ID != id {
			t.Fatal(state.Pages)
		}
	}
	b, e := gamewire.RosterBackgroundSnapshot567(state)
	if e != nil || len(b) != 176 || b[36] != 18 {
		t.Fatal(len(b), e)
	}
	if _, e = s.RosterBackground567(t.Context(), "other", rules, nil, time.Now()); e == nil {
		t.Fatal("foreign account")
	}
	req := make([]byte, 16)
	req[0] = 1
	binary.LittleEndian.PutUint16(req[1:], 36)
	binary.LittleEndian.PutUint16(req[3:], 4)
	r, e := gamewire.ParseRosterBackground567(req)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.RosterBackground567(t.Context(), "local-stage1", rules, &r, time.Now())
	if e != nil || v.Pages[4].ID != 36 {
		t.Fatal(v, e)
	}
	r.Image.ID = 32767
	if _, e = s.RosterBackground567(t.Context(), "local-stage1", rules, &r, time.Now()); e == nil {
		t.Fatal("unowned allowed")
	}
	r.Image = catalog.RosterBackground567{}
	if _, e = s.RosterBackground567(t.Context(), "local-stage1", rules, &r, time.Now()); e != nil {
		t.Fatal(e)
	}
	t.Logf("current source images=%d; all 18 unlocks and 4 pages restored", len(rules.Images))
}
