package main

import (
	"database/sql"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPersonalDisjointStage63SoulActual(t *testing.T) {
	backup := os.Getenv("DNF_TEST_PERSONAL_SOUL_SAVE")
	capture := os.Getenv("DNF_TEST_PERSONAL_SOUL_CAPTURE")
	if backup == "" || capture == "" {
		t.Skip("actual stage63 backup/capture required")
	}
	m := testCNMachine(t)
	reqBody, e := os.ReadFile(filepath.Join(capture, "game-1798732561181570200-request-348-id-235.bin.decrypted"))
	if e != nil {
		t.Fatal(e)
	}
	q, e := gamewire.DecodeExpertDisjoint567(reqBody)
	if e != nil || q.Owner != 1 || len(q.Slots) != 1 || q.Slots[0] != 9 {
		t.Fatal(q, e)
	}
	previous, e := os.ReadFile(filepath.Join(capture, "game-1798732561181570200-send-000803-kind-1-id-235.bin"))
	if e != nil || len(previous) != 56 || previous[0] != 1 || binary.LittleEndian.Uint32(previous[10:]) != 10415190 {
		t.Fatal("actual old personal reply missing", e)
	}
	raw, e := os.ReadFile(filepath.Join(capture, "game-1798732561181570200-send-000795-kind-0-id-14.bin"))
	if e != nil || len(raw) != 215 || binary.LittleEndian.Uint16(raw[3:]) != 9 || binary.LittleEndian.Uint32(raw[5:]) != 100401604 {
		t.Fatal("actual starstone N14 missing", e)
	}
	data, e := os.ReadFile(backup)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "stage63.sqlite")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	// The immutable backup predates the dungeon loot; source N14 holds
	// the exact item instance acquired after the backup.
	insert, e := db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(1,0,9,100401604,0,'stage63-actual-starstone')")
	if e != nil {
		db.Close()
		t.Fatal(e)
	}
	id, e := insert.LastInsertId()
	if e != nil {
		db.Close()
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,1,?,'stage63-capture')", id, raw[3:]); e != nil {
		db.Close()
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	role := characters.Role{ID: 1}
	before, e := s.ExpertJob(ctx, 1)
	if e != nil || before.Endurance != 151 || before.Type != 3 {
		t.Fatal(before, e)
	}
	_, rows, e := m.exchangeExpert567(ctx, s, role, "stage63-actual", reqBody, "")
	if e != nil {
		t.Fatal(e)
	}
	micro := uint32(0)
	for _, row := range rows {
		if row.Item.Template == 10415190 {
			micro += row.Count
		}
		if row.Item.Template == 10361513 || row.Item.Template == 10362397 || row.Item.Template == 2610045 {
			t.Fatal("excluded or non-NPC material fabricated", row)
		}
	}
	if micro != 2 {
		t.Fatal("exact starstone micro-soul not retained", rows)
	}
	after, e := s.ExpertJob(ctx, 1)
	if e != nil || after.Endurance >= before.Endurance || before.Endurance-after.Endurance > 3 {
		t.Fatal(before, after, e)
	}
	_, replay, e := m.exchangeExpert567(ctx, s, role, "stage63-actual", reqBody, "")
	if e != nil || !reflect.DeepEqual(rows, replay) {
		t.Fatal("repeat changed material receipt", replay, e)
	}
	// Exercise the live C235 entry with five ordinary level-115 item grades.
	// Each real rarity's roll must deliver its own soul or corresponding
	// crystal, not another rarity, and consume only the selected instances.
	sources := []uint32{100101187, 100101158, 100101159, 100101160, 100323409}
	pools := [][2]uint32{{10361512, 10362396}, {10361513, 10362397}, {10361514, 10362398}, {10361515, 10362399}, {10361516, 10362400}}
	b := []byte{1, 0, 0, byte(len(sources))}
	ids := map[int64]bool{}
	for i, template := range sources {
		it, e := s.Collect(ctx, 1, "stage63-grade-fixture-"+string(rune('a'+i)), template, 0)
		if e != nil {
			t.Fatal(e)
		}
		ids[it.ID] = true
		b = binary.LittleEndian.AppendUint16(b, it.Slot)
	}
	for len(b)%8 != 0 {
		b = append(b, 0)
	}
	state, e := s.ExpertJob(ctx, 1)
	if e != nil || state.Endurance != after.Endurance {
		t.Fatal("replay consumed durability", state, e)
	}
	_, ordinary, e := m.exchangeExpert567(ctx, s, role, "stage63-mixed-ordinary", b, "")
	if e != nil {
		t.Fatal(e)
	}
	got := map[uint32]uint32{}
	for _, row := range ordinary {
		got[row.Item.Template] += row.Count
	}
	for _, p := range pools {
		if got[p[0]]+got[p[1]] == 0 {
			t.Fatal("missing corresponding real grade soul", p, got)
		}
	}
	items, e := s.Items(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	for _, it := range items {
		if ids[it.ID] {
			t.Fatal("source survived", it.ID)
		}
	}
	last, e := s.ExpertJob(ctx, 1)
	if e != nil || state.Endurance-last.Endurance < 5 || state.Endurance-last.Endurance > 15 {
		t.Fatal(state, last, e)
	}
	_, again, e := m.exchangeExpert567(ctx, s, role, "stage63-mixed-ordinary", b, "")
	if e != nil || !reflect.DeepEqual(ordinary, again) {
		t.Fatal("ordinary receipt changed", e)
	}
	t.Logf("captured artifact starstone kept micro-soul ×2, 5 ordinary grade sources gave corresponding soul/crystal pools; endurance %d→%d→%d", before.Endurance, after.Endurance, last.Endurance)
}
