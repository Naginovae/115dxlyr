package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestTitleBook567ActualSource(t *testing.T) {
	path := os.Getenv("DNF_TEST_TITLE_COPY")
	dir := os.Getenv("DNF_TEST_567_BASE")
	if path == "" || dir == "" {
		t.Skip("requires disposable migrated save")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	r, e := catalog.ImportTitleBook567(a)
	if e != nil {
		t.Fatal(e)
	}
	l, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	n, e := s.RestoreTitleBook567(t.Context(), r, l.Item)
	if e != nil || n != 501 {
		t.Fatal(n, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}

	var exact int
	e = db.QueryRow(`SELECT count(*) FROM legacy_character_item l JOIN items i ON i.id=l.instance_id AND i.character_id=l.character_id AND i.template=l.item_id AND i.space=100 AND i.slot=l.slot JOIN item_growth g ON g.item_id=i.id AND g.state=l.state WHERE l.space=100`).Scan(&exact)
	if e != nil || exact != 501 {
		t.Fatal(exact, e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	roles, e := s.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	total := 0
	var chosen characters.Item
	var owner int64
	for _, role := range roles {
		rows, e := s.TitleBookItems567(t.Context(), role.ID, r)
		if e != nil || len(rows) == 0 {
			t.Fatal(e)
		}
		total += len(rows)
		for cat := byte(0); cat < 5; cat++ {
			b, e := gamewire.TitleBookSync567(cat, rows)
			if e != nil || len(b) < 16 {
				t.Fatal(e)
			}
		}
		normal, e := s.Items(t.Context(), role.ID)
		if e != nil {
			t.Fatal(e)
		}
		for _, i := range normal {
			if i.Space == 100 {
				t.Fatal("book leaked into ordinary inventory")
			}
		}
		if chosen.ID == 0 {
			owner = role.ID
			chosen = rows[0]
		}
	}
	if total != 501 {
		t.Fatal(total)
	}
	request := characters.TitleBookMove567{Space: 0, Slot: 65, BookSlot: chosen.Slot, Owner: uint32(owner)}
	i, e := s.MoveTitleBook567(t.Context(), owner, request, r, l.Item)
	if e != nil || i.ID != chosen.ID || i.Template != chosen.Template || i.Space != 0 || !bytes.Equal(i.State[2:], chosen.State[2:]) {
		t.Fatal("withdrawal changed title", e)
	}
	request.Slot = i.Slot
	request.Into = true
	request.Owner = i.Template
	i, e = s.MoveTitleBook567(t.Context(), owner, request, r, l.Item)
	if e != nil || i.ID != chosen.ID || i.Slot != chosen.Slot || !bytes.Equal(i.State[2:], chosen.State[2:]) {
		t.Fatal("deposit changed title", e)
	}
	if _, e = s.MoveTitleBook567(t.Context(), owner, request, r, l.Item); e == nil {
		t.Fatal("double deposit")
	}
	if n, e = s.RestoreTitleBook567(t.Context(), r, l.Item); e != nil || n != 501 {
		t.Fatal(n, e)
	}
	t.Logf("source titles=%d, original exact state before move=%d, owners=%d", len(r.ItemSlots), exact, len(roles))
}
func TestTitleBook567Wire(t *testing.T) {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint32(b[4:], 9)
	binary.LittleEndian.PutUint32(b[12:], 1)
	binary.LittleEndian.PutUint32(b[16:], 81)
	r, e := gamewire.ParseTitleBookMove567(404, b)
	if e != nil || r.BookSlot != 4177 || gamewire.TitleBookReply567(r)[0] != 1 {
		t.Fatal(r, e)
	}
	state := make([]byte, 212)
	state[16] = 9
	v := characters.Item{ID: 1, Space: 100, Slot: 4177, Template: 26693, State: state}
	x, e := gamewire.TitleBookSync567(1, []characters.Item{v})
	if e != nil || len(x) != 48 || binary.LittleEndian.Uint16(x[11:]) != 81 || x[27] != 9 || x[33] != 4 {
		t.Fatal(x, e)
	}
}
