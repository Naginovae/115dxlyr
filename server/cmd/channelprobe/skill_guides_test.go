package main

import (
	"bytes"
	"encoding/hex"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestCNSkillGuideCompletedBuild(t *testing.T) {
	store, role := soloStore(t)
	parse := func(s string) []byte {
		v, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// The recorded full set on 214 includes 3 breakthrough choices and
	// 5 evolution choices. Three skill IDs are shared across the two lists.
	page := characters.SkillOptions{
		Enhancement: parse("0f0001000000001b00010000000066000100000000"),
		Evolution:   parse("09000100000001000f000200000001001b000200000001006600020000000100f800010000000100"),
	}
	original := bytes.Clone(page.Evolution)
	check := func(o characters.SkillOptions, want []byte) {
		t.Helper()
		got, e := skillGuideSnapshotCN(store, role.ID, [2]characters.SkillOptions{o, {Points: 5}})
		if e != nil || !bytes.Equal(got, want) {
			t.Fatalf("N1485 %x want %x, err %v", got, want, e)
		}
	}
	check(characters.SkillOptions{}, make([]byte, 16))
	check(page, parse("050900050f00051b0005660005f80005"))
	if !bytes.Equal(original, page.Evolution) {
		t.Fatal("snapshot modified build")
	}
	if history, err := store.SkillGuides(t.Context(), role.ID); err != nil || len(history) != 0 {
		t.Fatal(history, err)
	}
	page.Points = 1
	check(page, make([]byte, 16))
	page.Points = 0
	page.Enhancement[2] = 3
	check(page, make([]byte, 16))
	store.EnableSkillEnhancement567()
	check(page, parse("050900050f00051b0005660005f80005"))
	page.Enhancement[6] = 2
	check(page, make([]byte, 16))
}

func TestCNSkillGuideSelectionAndPreset(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "guides.db")
	open := func() *characters.Store {
		s, err := characters.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer func() { store.Close() }()
	a, err := store.Create(ctx, "First", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.Create(ctx, "Other", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	var session skillGuideSession
	var empty [2]characters.SkillOptions
	read := func(id int64, raw []byte) {
		t.Helper()
		packet, err := skillGuideSnapshotCN(store, id, empty)
		if err != nil || len(packet) != 16 || !bytes.Equal(packet, append(raw, make([]byte, 16-len(raw))...)) {
			t.Fatal(packet, err)
		}
	}
	for _, op := range []uint16{2178, 2348} {
		out, err := session.handle(store, a.ID, op, 11, []byte{})
		if err != nil || len(out) != 1 || out[0].ID != op || out[0].Kind != 1 || !bytes.Equal(out[0].Body, []byte{1}) {
			t.Fatal(out, err)
		}
	}
	read(a.ID, nil)
	report := []byte{1, 0, 9, 0, 2, 0, 0, 0}
	apply := func(seq uint16) {
		t.Helper()
		if out, err := session.handle(store, a.ID, 1532, seq, report); err != nil || len(out) != 0 {
			t.Fatal(out, err)
		}
	}
	apply(1)
	apply(1)
	read(a.ID, []byte{1, 9, 0, 2})
	read(b.ID, nil)
	other := bytes.Clone(report)
	other[2] = 100
	if _, err = session.handle(store, a.ID, 1532, 1, other); err == nil {
		t.Fatal("conflicting guide replay")
	}
	apply(2)
	read(a.ID, []byte{1, 9, 0, 4})
	apply(3)
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	read(a.ID, []byte{1, 9, 0, 5})
	read(b.ID, nil)
	if _, err = session.handle(store, b.ID, 1532, 1, other); err != nil {
		t.Fatal(err)
	}
	read(b.ID, []byte{1, 100, 0, 2})
	invalid := [][]byte{nil, make([]byte, 8), {1, 0, 9, 0, 0, 0, 0, 0}, {1, 1, 9, 0, 1, 0, 0, 0}, {2, 0, 9, 0, 1, 0, 9, 0, 1, 0, 0, 0, 0, 0, 0, 0}}
	for _, row := range invalid {
		if _, err = gamewire.DecodeSkillGuidesCN(row); err == nil {
			t.Fatalf("accepted %x", row)
		}
	}
	additions := map[uint16]byte{}
	for i := uint16(100); i < 355; i++ {
		additions[i] = 2
	}
	if err := store.RecordSkillGuides(ctx, a.ID, additions); err == nil {
		t.Fatal("accepted 256 distinct skills")
	}
	read(a.ID, []byte{1, 9, 0, 5})
}
