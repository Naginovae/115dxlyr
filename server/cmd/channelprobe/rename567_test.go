package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRename567ActualTickets(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("requires source cache")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	tokens, e := a.Tokens("list/stackable.lst")
	if e != nil {
		t.Fatal(e)
	}
	idx, e := catalog.IndexedPaths(tokens)
	if e != nil {
		t.Fatal(e)
	}
	var event, normal uint32
	for id, p := range idx {
		switch p {
		case "stackable/cash/charcter_rename_card.stk":
			event = id
		case "stackable/cash/chn_character_rename.stk":
			normal = id
		}
	}
	if event == 0 || normal == 0 {
		t.Fatal("missing current rename tickets")
	}
	now := time.Now()
	if e = tickets.CheckRenameTicket567(event, 1, "[swordman]", 1, nil, now); e != nil {
		t.Fatal(e)
	}
	if e = tickets.CheckRenameTicket567(normal, 1, "[swordman]", 1, nil, now); e == nil {
		t.Fatal("normal card ignored level30")
	}
	if e = tickets.CheckRenameTicket567(normal, 30, "[swordman]", 1, nil, now); e != nil {
		t.Fatal(e)
	}
	t.Log("current rename card IDs", normal, event)
	s, e := characters.Open(filepath.Join(t.TempDir(), "names.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = s.EnableRename567(t.Context()); e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(t.Context(), "OldName", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	other, e := s.Create(t.Context(), "Occupied", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	_ = other
	def, ok := tickets.StackableDef(event)
	if !ok {
		t.Fatal("source")
	}
	it, e := s.GrantBagItem(t.Context(), r.ID, "two-tickets", event, 2, 999, def.Kind)
	if e != nil {
		t.Fatal(e)
	}
	check := func(item uint32, lv byte, q uint32, state []byte) error {
		return tickets.CheckRenameTicket567(item, int(lv), "[swordman]", q, state, now)
	}
	req := characters.RenameRequest567{OldName: []byte("OldName"), NewName: []byte("Occupied"), Slot: it.Slot}
	if _, e = s.RenameCharacter567(t.Context(), r.ID, req, "occupied", []byte("occupied"), now, check); e == nil {
		t.Fatal("duplicate accepted")
	}
	req.NewName = []byte("NewName")
	result, e := s.RenameCharacter567(t.Context(), r.ID, req, "success", []byte("success"), now, check)
	if e != nil || result.Remaining != 1 || result.Name != "NewName" {
		t.Fatal(result, e)
	}
	result, e = s.RenameCharacter567(t.Context(), r.ID, req, "success", []byte("success"), now, check)
	if e != nil || !result.Replay || result.Remaining != 1 {
		t.Fatal(result, e)
	}
	if yes, e := s.Available(t.Context(), "OldName"); e != nil || yes {
		t.Fatal("released name reserved")
	}
	if _, e = s.Create(t.Context(), "OldName", 0, make([]byte, 10)); e == nil {
		t.Fatal("reserved name recreated")
	}
	req.OldName = []byte("NewName")
	req.NewName = []byte("ThirdName")
	result, e = s.RenameCharacter567(t.Context(), r.ID, req, "cooldown", []byte("cooldown"), now.Add(time.Hour), check)
	if !errors.Is(e, characters.ErrRenameCooldown567) || result.CooldownUntil != now.Unix()+90*86400 {
		t.Fatal(result, e)
	}
	items, e := s.Items(t.Context(), r.ID)
	if e != nil || len(items) != 1 || items[0].Quantity != 1 {
		t.Fatal(items, e)
	}
	rs, e := s.List(t.Context())
	if e != nil || rs[0].ID != r.ID || rs[0].Name != "NewName" {
		t.Fatal("role identity changed")
	}
}
func TestRename567Wire(t *testing.T) {
	b := make([]byte, 32)
	b[0] = 7
	binary.LittleEndian.PutUint32(b[1:], 3)
	copy(b[5:], "Old")
	binary.LittleEndian.PutUint32(b[8:], 3)
	copy(b[12:], "New")
	b[15] = 5
	binary.LittleEndian.PutUint16(b[16:], 72)
	idx, branch, r, e := gamewire.ParseRename567(b)
	if e != nil || idx != 7 || branch != 5 || r.Slot != 72 || string(r.NewName) != "New" {
		t.Fatal(idx, branch, r, e)
	}
	b[31] = 1
	if _, _, _, e = gamewire.ParseRename567(b); e == nil {
		t.Fatal("padding")
	}
	if msg, e := gamewire.RenameCooldownNotice567(time.Now().Unix()); e != nil || int(binary.LittleEndian.Uint32(msg[1:])) != len(msg)-5 {
		t.Fatal(e)
	}
}
func TestRename567LegacyTimes(t *testing.T) {
	p := os.Getenv("DNF_TEST_RENAME_COPY")
	if p == "" {
		t.Skip("disposable save required")
	}
	s, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.EnableRename567(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var c, res int
	e = db.QueryRow(`SELECT count(*) FROM legacy_character l JOIN character_rename_clock_567 r ON l.character_id=r.character_id AND l.renamed_at=r.renamed_at WHERE l.renamed_at>0`).Scan(&c)
	if e != nil {
		t.Fatal(e)
	}
	e = db.QueryRow(`SELECT count(*) FROM legacy_released_character_name l JOIN released_character_name_567 r ON l.name=r.name AND l.reusable_at=r.reusable_at`).Scan(&res)
	if e != nil || c != 1 || res != 1 {
		t.Fatal(c, res, e)
	}
	t.Log("restored original rename timestamps and name reservation", c, res)
}
