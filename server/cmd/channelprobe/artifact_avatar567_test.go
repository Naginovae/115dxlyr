package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestArtifactAvatar567SessionReplay(t *testing.T) {
	path, cache := os.Getenv("DNF_TEST_ARTIFACT_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" || cache == "" {
		t.Skip("needs private 56.7.15 eight-piece avatar checkpoint")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	gamewire.SetPermanentItems(true, nil)
	defer gamewire.SetPermanentItems(false, nil)
	gear, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	save, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(t.TempDir(), "copy.sqlite")
	if err = os.WriteFile(copyPath, save, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := characters.Open(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	roles, err := db.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantRole, wantType := int64(3), byte(14)
	if raw := os.Getenv("DNF_TEST_ARTIFACT_ROLE"); raw != "" {
		v, e := strconv.ParseInt(raw, 10, 64)
		if e != nil {
			t.Fatal(e)
		}
		wantRole = v
	}
	if raw := os.Getenv("DNF_TEST_ARTIFACT_TYPE"); raw != "" {
		v, e := strconv.ParseUint(raw, 10, 8)
		if e != nil {
			t.Fatal(e)
		}
		wantType = byte(v)
	}
	prior := itemByTemplate
	defer func() { itemByTemplate = prior }()
	itemByTemplate = gear.Item
	var role characters.Role
	for _, r := range roles {
		if r.ID == wantRole {
			role = r
		}
	}
	items, err := db.Items(ctx, role.ID)
	if err != nil {
		t.Fatal(err)
	}
	var s artifactSession567
	s.syncOutfit(gear, role, items)
	if s.form != 1 || s.outfit.kind != wantType || s.outfit.role != wantRole {
		t.Fatal(role.ID, role.Level, s)
	}
	base, err := gamewire.UserInfoBasic565WithEquipment(uint16(role.ID), role.Name, role.Profession, role.PackedGrowth(), role.Level, validatedMigratedLooks(items))
	if err != nil {
		t.Fatal(err)
	}
	season, err := catalog.LoadOathSeason567(a)
	if err != nil {
		t.Fatal(err)
	}
	profile := func(body []byte) []byte {
		m, err := gamewire.WithActorChannel565(body, 2, 33)
		if err != nil {
			t.Fatal(err)
		}
		m, err = s.project(m, true)
		if err != nil {
			t.Fatal(err)
		}
		m, err = gamewire.WithOathSeason567(m, season)
		if err != nil {
			t.Fatal(err)
		}
		m, err = withEmblems567(db, m)
		if err != nil {
			t.Fatal(err)
		}
		m, err = gamewire.ActorBasic567(m)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	want := profile(base)
	if path := os.Getenv("DNF_TEST_ARTIFACT_BODY"); path != "" {
		captured, e := os.ReadFile(path)
		if e != nil || len(captured) != len(want) {
			t.Fatal("captured profile", len(captured), len(want), e)
		}
		for i, b := range captured {
			if i != 138 && i != 139 && b != want[i] {
				t.Fatalf("unrelated change at byte %d", i)
			}
		}
	}
	var sent []entryPacket
	send := func(k byte, id uint16, p []byte) error {
		if k == 0 && id == 2 {
			p = profile(p)
		}
		sent = append(sent, entryPacket{"", k, id, p})
		return nil
	}
	event := func(m map[string]any) {}
	// Captured 16-byte requests. The first DWORD is not an equipment ID.
	body := []byte{0x60, 0xd7, 0x95, 0x99, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	change := func(seq uint16, form byte) {
		t.Helper()
		body[4] = form
		sent = nil
		if !s.handle(db, gear, role, body, seq, true, send, event) {
			t.Fatal("handler closed")
		}
		want[138] = form
		if len(sent) != 2 || sent[0].Kind != 0 || sent[0].ID != 2 || !bytes.Equal(sent[0].Body, want) ||
			sent[1].Kind != 1 || sent[1].ID != 1787 || !bytes.Equal(sent[1].Body, append([]byte{1}, make([]byte, 15)...)) {
			t.Fatalf("bad form %d packets %d", form, len(sent))
		}
	}
	change(136, 2)
	change(161, 3)
	sent = nil
	body[4] = 2
	if !s.handle(db, gear, role, body, 136, true, send, event) || len(sent) != 0 || s.form != 3 {
		t.Fatal("stale replay changed form")
	}
	if !s.handle(db, gear, role, body, 162, false, send, event) || len(sent) != 1 || sent[0].ID != 12 {
		t.Fatal("outside town")
	}
	s.leaveTown()
	if s.form != 1 {
		t.Fatal("mount leaked into dungeon")
	}
	change(163, 2)
	change(164, 1)
	change(165, 3)
	s.syncOutfit(gear, role, items)
	if s.form != 3 {
		t.Fatal("unrelated refresh reset mount")
	}
	next := append([]characters.Item(nil), items...)
	for i, it := range next {
		if it.Space == 3 && it.Slot == 3 {
			next[i].ID += 1000000
		}
	}
	s.syncOutfit(gear, role, next)
	if s.form != 1 {
		t.Fatal("different instance retained form")
	}
	for i, it := range next {
		if it.Space == 3 && it.Slot == 3 {
			next[i].Space = 1
		}
	}
	s.syncOutfit(gear, role, next)
	if p := profile(base); p[138] != 0 || p[139] != 255 {
		t.Fatal("removed piece still active")
	}
	other := bytes.Clone(base)
	binary.LittleEndian.PutUint16(other[183:], 2)
	s.syncOutfit(gear, role, items)
	if p, e := s.project(other); e != nil || p[138] != 0 || p[139] != 255 {
		t.Fatal("wrong role")
	}
	body[4] = 3
	attempts := 0
	failed := func(byte, uint16, []byte) error { attempts++; return errors.New("failed to send") }
	if s.handle(db, gear, role, body, 166, true, failed, event) || s.form != 1 || attempts != 1 {
		t.Fatal("failed appearance acknowledged")
	}
	change(166, 3)
}
