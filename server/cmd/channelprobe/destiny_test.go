package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestDestinySettingsAndChat(t *testing.T) {
	put, read := binary.LittleEndian.PutUint32, binary.LittleEndian.Uint32
	chat := make([]byte, 16)
	chat[0] = 3
	put(chat[7:], 5)
	copy(chat[11:], "#4171")
	if !destinyShortcut(chat) || destinyShortcut(chat[:15]) || destinyShortcut(nil) {
		t.Fatal("C17 framing")
	}
	chat = append(chat, make([]byte, 16)...)
	put(chat[7:], 6)
	if !destinyShortcut(chat) {
		t.Fatal("C17 trailing NUL")
	}
	chat[16] = 'x'
	if destinyShortcut(chat) {
		t.Fatal("prefix accepted")
	}
	chat[0], chat[16] = 6, 0
	if destinyShortcut(chat) {
		t.Fatal("guild chat consumed")
	}
	p := characters.DestinyProfile{Angel: 55000, Chapters: 6, StoryViewed: 6, FinalCleared: true, BookPaid: true,
		Relics: [3]uint32{0, 400311039, 0}, Sins: [7]int{5}, Bless: [7]int{0, 2}}
	body := gamewire.DestinyStatus(p)
	if len(body) != 178 || read(body[1:]) != 55000 || read(body[29:]) != 2 || read(body[73:]) != 10000 ||
		read(body[81:]) != 5 || read(body[138:]) != 400311039 || body[150] != 1 || body[151] != 1 ||
		read(body[152:]) != 5 || body[161] != 1 || read(body[170:]) != 1 {
		t.Fatalf("status %x", body)
	}
	s, err := characters.Open(filepath.Join(t.TempDir(), "settings.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	role, err := s.Create(t.Context(), "Test", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	request := make([]byte, 16)
	put(request, 4171)
	put(request[4:], 8)
	out, err := destinySettings(s, role.ID, 681, request, true)
	if err != nil || len(out) != 2 || out[0].ID != 2047 || out[1].ID != 681 || len(out[1].Body) != 48 ||
		out[1].Body[0] != 1 || !bytes.Equal(out[1].Body[1:17], request) {
		t.Fatal(out, err)
	}
	put(request[4:], 4)
	put(request[8:], 1)
	out, err = destinySettings(s, role.ID, 681, request, true)
	if err == nil || len(out) != 2 || out[1].Body[1] != 19 || !bytes.Equal(out[1].Body[3:19], request) {
		t.Fatal(out, err)
	}
	if _, err = destinySettings(s, role.ID, 681, request[:6], true); err == nil {
		t.Fatal("short C681")
	}
	put(request, 400311039)
	if _, err = destinySettings(s, role.ID, 1896, request[:8], true); err == nil {
		t.Fatal("unowned relic")
	}
}

func TestDestinyCatalogAndRun(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires current CN catalog")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	items, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer items.Close()
	d, err := loadDestiny(a, items)
	if err != nil {
		t.Fatal(err)
	}
	s, err := characters.Open(filepath.Join(t.TempDir(), "run.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	role, err := s.Create(ctx, "Test", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	town := &world.Session{Role: role, Position: characters.Position{Town: 1, Area: 3, X: 500, Y: 210}}
	if _, _, err = enterDestiny(s, d, role, town); err == nil {
		t.Fatal("level gate ignored")
	}
	role.Level = 115
	town.Role = role
	town.Transient = true
	if _, _, err = enterDestiny(s, d, role, town); err == nil {
		t.Fatal("event in raid channel")
	}
	town.Transient = false
	read := binary.LittleEndian.Uint32
	start := func() *destinyRun {
		t.Helper()
		run, packets, err := enterDestiny(s, d, role, town)
		if err != nil || len(packets) != 7 {
			t.Fatal(packets, err)
		}
		for i, op := range []uint16{23, 26, 27, 3, 16, 28, 29} {
			if packets[i].ID != op {
				t.Fatal(packets)
			}
		}
		if packets[4].Kind != 1 || read(packets[5].Body) != catalog.DestinyDungeonID ||
			read(packets[6].Body[32:]) != 400005147 || packets[6].Body[36] != 2 {
			t.Fatal(packets)
		}
		if _, err := run.handle(1945, make([]byte, 8)); err == nil {
			t.Fatal("claimed before loading")
		}
		if _, err := run.scene.Handle(37, make([]byte, 16)); err != nil {
			t.Fatal(err)
		}
		if !run.owns(run.scene, role.ID) || run.owns(run.scene, role.ID+1) {
			t.Fatal("scene owner")
		}
		if allowed, _ := d.Revival(run.scene.Room); allowed {
			t.Fatal("coin limit")
		}
		return run
	}
	r := start()
	for _, bad := range [][]byte{{}, {0xda, 0, 14, 0xee, 0, 0, 0, 0}, {0xda, 1, 2, 0x36, 1, 0, 0, 0}, {2, 0, 15, 0, 0, 0, 0, 0}} {
		if _, err = r.handle(1945, bad); err == nil {
			t.Fatalf("invalid node %x", bad)
		}
	}
	result, err := r.handle(1895, []byte{5})
	if err != nil || len(result) != 1 || read(result[0].Body[1:]) != 0 || read(result[0].Body[9:]) != 0xffffffff {
		t.Fatal(result, err)
	}
	if _, err = r.handle(1945, make([]byte, 8)); err == nil {
		t.Fatal("accepted after result")
	}
	if _, err = normalReturnPackets(r.scene, town); err != nil {
		t.Fatal(err)
	}
	if r.owns(r.scene, role.ID) {
		t.Fatal("run survived return")
	}
	clear := func(run *destinyRun, stage int) {
		t.Helper()
		for _, node := range []byte{0, 1, 1, 6, 12, 13, 14, 14} {
			if _, err := run.handle(1945, []byte{0xda, byte(stage), node, 0, 0, 0, 0, 0}); err != nil {
				t.Fatal(err)
			}
		}
	}
	r = start()
	clear(r, 0)
	if _, err = r.scene.HandleLife(40, 1, make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	if _, err = r.handle(1945, []byte{0xda, 1, 2, 0x36, 1, 0, 0, 0}); err == nil {
		t.Fatal("claimed while dead")
	}
	result, err = r.handle(1895, nil)
	if err != nil || read(result[0].Body[1:]) != 1 || read(result[0].Body[5:]) != 550 || read(result[0].Body[9:]) != 490023499 {
		t.Fatal(result, err)
	}
	if _, err = normalReturnPackets(r.scene, town); err != nil {
		t.Fatal(err)
	}
	r = start()
	for stage := range 5 {
		clear(r, stage)
	}
	result, err = r.handle(1895, nil)
	if err != nil || len(result) != 1 || len(result[0].Body) != 57 || read(result[0].Body[1:]) != 5 ||
		read(result[0].Body[5:]) != 3750 || read(result[0].Body[9:]) != 0xffffffff || read(result[0].Body[41:]) != 490023503 {
		t.Fatal(result, err)
	}
	again, err := r.handle(1895, nil)
	if err != nil || !bytes.Equal(again[0].Body, result[0].Body) {
		t.Fatal("result replay", err)
	}
	state, err := s.DestinyStatus(ctx, role.ID)
	if err != nil || !state.FinalCleared || state.Angel != 4300 || state.Paid != 31 {
		t.Fatal(state, err)
	}
	mails, err := s.Mails(ctx, role.ID)
	if err != nil || len(mails) != 5 {
		t.Fatal(len(mails), err)
	}
}
