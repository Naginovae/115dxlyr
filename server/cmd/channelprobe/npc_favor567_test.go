package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNPCFavor567ActualSource(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.ImportNPCFavor567(a)
	if e != nil || len(rules.Leaders) != 154 || len(rules.Shared) != 248 || rules.DailyLimit != 5 || rules.MinimumLevel != 20 {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "favor.sqlite")
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(t.Context(), "FriendNPC", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec("UPDATE characters SET level=115 WHERE id=?", r.ID)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	s, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.RestoreSharedMaterials(t.Context(), r.ID, tickets.StackableDef); e != nil {
		t.Fatal(e)
	}
	if _, e = s.GrantBagItem(t.Context(), r.ID, "shared-gift", 3033, 700, 999, "[material]"); e != nil {
		t.Fatal(e)
	}
	var npc, leader uint32
	for k, v := range rules.Shared {
		if rules.Leaders[v] > 5000 {
			npc, leader = k, v
			break
		}
	}
	if npc == 0 {
		t.Fatal("no shared recipient")
	}
	now := time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC)
	req := characters.NPCFavorRequest567{Operation: 0, Npc: npc, Space: 36, Slot: 363}
	call := func(key string, at time.Time) (characters.NPCFavorResult567, error) {
		return s.ApplyNPCFavor567(t.Context(), r.ID, rules, req, key, []byte(key), at, tickets.StackableDef)
	}
	first, e := call("first", now)
	if e != nil || first.Delta < 200 || first.Delta > 600 {
		t.Fatal(first, e)
	}
	again, e := call("first", now)
	if e != nil || !again.Replay || again.Total != first.Total {
		t.Fatal(again, e)
	}
	for i := 0; i < 4; i++ {
		if _, e = call(fmt.Sprintf("day1-%d", i), now); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = call("sixth", now); e == nil {
		t.Fatal("quota exceeded")
	}
	if _, e = call("next-day", now.Add(24*time.Hour)); e != nil {
		t.Fatal(e)
	}
	rows, _, e := s.SharedMaterialRows(t.Context(), r.ID)
	if e != nil || rows[0].Quantity != 100 {
		t.Fatal(e, rows)
	}
	state, e := s.NPCFavor567(t.Context(), r.ID, rules)
	if e != nil || len(state) != 1 || state[0].Npc != leader || state[0].Count != 1 {
		t.Fatal(state, e)
	}
	dye := characters.NPCFavorRequest567{Operation: 1, Npc: leader, Colors: []characters.NPCFavorColor567{{Slot: 0, Value: 1}}}
	if _, e = s.ApplyNPCFavor567(t.Context(), r.ID, rules, dye, "dye-locked", []byte("dye-locked"), now.Add(24*time.Hour), tickets.StackableDef); e == nil {
		t.Fatal("dye before max")
	}
	def, ok := tickets.StackableDef(10310267)
	if !ok {
		t.Fatal("extra gift source")
	}
	it, e := s.GrantBagItem(t.Context(), r.ID, "bag-gift", 10310267, 100, 999, def.Kind)
	if e != nil {
		t.Fatal(e)
	}
	req = characters.NPCFavorRequest567{Operation: 2, Npc: leader, Space: 0, Slot: it.Slot}
	at := now.Add(48 * time.Hour)
	for i := 0; i < 90; i++ {
		v, e := call(fmt.Sprintf("bag-%d", i), at.Add(time.Duration(i)*24*time.Hour))
		if e != nil {
			t.Fatal(e)
		}
		if v.Total == rules.Leaders[leader] {
			at = at.Add(time.Duration(i) * 24 * time.Hour)
			break
		}
	}
	if _, e = s.ApplyNPCFavor567(t.Context(), r.ID, rules, dye, "dye", []byte("dye"), at, tickets.StackableDef); e != nil {
		t.Fatal(e)
	}
	state, e = s.NPCFavor567(t.Context(), r.ID, rules)
	if e != nil || state[0].Colors[0] != 1 || state[0].Point != rules.Leaders[leader] {
		t.Fatal(state, e)
	}
	b, e := gamewire.NPCFavorSnapshot567(state)
	if e != nil || b[0] != 1 || binary.LittleEndian.Uint32(b[1:]) != leader {
		t.Fatal(e)
	}
}
func TestNPCFavor567Wire(t *testing.T) {
	b := make([]byte, 8)
	b[0] = 0
	binary.LittleEndian.PutUint32(b[1:], 1)
	b[5] = 36
	binary.LittleEndian.PutUint16(b[6:], 363)
	r, e := gamewire.ParseNPCFavor567(b)
	if e != nil || r.Slot != 363 {
		t.Fatal(r, e)
	}
	res := gamewire.NPCFavorReply567(r, characters.NPCFavorResult567{Delta: 200, Total: 500})
	if res[0] != 1 || binary.LittleEndian.Uint16(res[6:]) != 200 || binary.LittleEndian.Uint32(res[8:]) != 500 {
		t.Fatal(res)
	}
}
