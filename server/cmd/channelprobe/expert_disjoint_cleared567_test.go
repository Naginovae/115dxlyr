package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const personalStage62Request567 = "0100000209000a00"

func TestPersonalDisjointGate567(t *testing.T) {
	raw, _ := hex.DecodeString(personalStage62Request567)
	q, e := gamewire.DecodeExpertDisjoint567(raw)
	if e != nil {
		t.Fatal(e)
	}
	cleared := tutorial.Session{Role: 1, Active: true, Loaded: true, Completed: true, Normal: true}
	if !expertDisjointAllowed567(&cleared, 1, q, false, false, false) || !expertDisjointAllowed567(nil, 1, q, true, false, false) {
		t.Fatal("actual town and cleared room should be allowed")
	}
	for _, change := range []func(*tutorial.Session){
		func(s *tutorial.Session) { s.Completed = false }, func(s *tutorial.Session) { s.Active = false }, func(s *tutorial.Session) { s.Loaded = false }, func(s *tutorial.Session) { s.Normal = false }, func(s *tutorial.Session) { s.Training = true }, func(s *tutorial.Session) { s.Raid = true }, func(s *tutorial.Session) { s.Odyssey = true }, func(s *tutorial.Session) { s.CinematicOnly = true },
	} {
		bad := cleared
		change(&bad)
		if expertDisjointAllowed567(&bad, 1, q, false, false, false) {
			t.Fatal("unverified scene accepted")
		}
	}
	other := q
	other.Owner = 2
	if expertDisjointAllowed567(&cleared, 1, other, false, false, false) || expertDisjointAllowed567(&cleared, 2, q, false, false, false) || expertDisjointAllowed567(&cleared, 1, q, false, true, false) || expertDisjointAllowed567(&cleared, 1, q, false, false, true) || expertDisjointAllowed567(&cleared, 1, q, true, false, false) {
		t.Fatal("wrong actor/other owner/raid/transition accepted")
	}
}
func TestPersonalDisjointStage62Actual(t *testing.T) {
	backup := os.Getenv("DNF_TEST_PERSONAL_DISJOINT_SAVE")
	capture := os.Getenv("DNF_TEST_PERSONAL_DISJOINT_CAPTURE")
	if backup == "" || capture == "" {
		t.Skip("requires stage62 backup and real capture")
	}
	m := testCNMachine(t)
	raw, e := os.ReadFile(filepath.Join(capture, "game-1798731308553577500-request-381-id-235.bin.decrypted"))
	if e != nil {
		t.Fatal(e)
	}
	townRaw, e := os.ReadFile(filepath.Join(capture, "game-1798731308553577500-request-400-id-235.bin.decrypted"))
	if e != nil || !bytes.Equal(raw, townRaw) || hex.EncodeToString(raw) != personalStage62Request567 {
		t.Fatal("capture mismatch", e)
	}
	fail, e := os.ReadFile(filepath.Join(capture, "game-1798731308553577500-send-000708-kind-1-id-235.bin"))
	if e != nil || len(fail) != 16 || fail[0] != 0 || fail[1] != 19 {
		t.Fatal("missing actual cleared failure", e)
	}
	success, e := os.ReadFile(filepath.Join(capture, "game-1798731308553577500-send-000745-kind-1-id-235.bin"))
	if e != nil || len(success) != 72 || success[0] != 1 || success[1] != 2 {
		t.Fatal("missing actual town success", e)
	}
	data, e := os.ReadFile(backup)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "stage62.sqlite")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	// Stage62 backup predates this exact dungeon run. Reconstitute only the two
	// equipment slots from the captured, source-authenticated N14 bag rows.
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	ids := map[int64]bool{}
	for i, seq := range []int{701, 704} {
		b, e := os.ReadFile(filepath.Join(capture, fmt.Sprintf("game-1798731308553577500-send-%06d-kind-0-id-14.bin", seq)))
		if e != nil {
			db.Close()
			t.Fatal(e)
		}
		if len(b) != 215 || b[0] != 0 || binary.LittleEndian.Uint16(b[1:]) != 1 || binary.LittleEndian.Uint16(b[3:]) != uint16(9+i) {
			db.Close()
			t.Fatal("unexpected bag row", seq)
		}
		state := b[3:]
		template := binary.LittleEndian.Uint32(state[2:])
		if template != []uint32{100401592, 100201100}[i] {
			db.Close()
			t.Fatal("unexpected item", template)
		}
		var id int64
		if e = db.QueryRow("SELECT id FROM items WHERE character_id=1 AND space=0 AND slot=?", 9+i).Scan(&id); e != nil {
			db.Close()
			t.Fatal(e)
		}
		ids[id] = true
		if _, e = db.Exec("DELETE FROM item_random_options WHERE item_id=?", id); e != nil {
			db.Close()
			t.Fatal(e)
		}
		if _, e = db.Exec("UPDATE items SET template=?, durability=0 WHERE id=?", template, id); e != nil {
			db.Close()
			t.Fatal(e)
		}
		if _, e = db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,1,?,'stage62-fixture') ON CONFLICT(item_id) DO UPDATE SET state=excluded.state", id, state); e != nil {
			db.Close()
			t.Fatal(e)
		}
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
	r := characters.Role{ID: 1}
	q, e := gamewire.DecodeExpertDisjoint567(raw)
	if e != nil {
		t.Fatal(e)
	}
	before, e := s.ExpertJob(ctx, 1)
	if e != nil || before.Type != 3 || before.Endurance != 153 {
		t.Fatal(before, e)
	}
	prior, e := s.Items(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	sharedBefore, revisionBefore, e := s.SharedMaterialRows(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	// A second replayer must never succeed outside the actual completed room.
	scene := tutorial.Session{Role: 1, Active: true, Loaded: true, Completed: false, Normal: true}
	if expertDisjointAllowed567(&scene, 1, q, false, false, false) {
		t.Fatal("battle disjoint permitted")
	}
	scene.Completed = true
	if !expertDisjointAllowed567(&scene, 1, q, false, false, false) {
		t.Fatal("completed room rejected")
	}
	_, rows, e := m.exchangeExpert567(ctx, s, r, "stage62-cleared-replay", raw, "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7")
	if e != nil || len(rows) == 0 {
		t.Fatal(rows, e)
	}
	after, e := s.ExpertJob(ctx, 1)
	if e != nil || before.Endurance-after.Endurance < 2 || before.Endurance-after.Endurance > 6 || after.Experience < before.Experience || after.Experience-before.Experience > 2 {
		t.Fatal(before, after, e)
	}
	items, e := s.Items(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	for _, i := range items {
		if ids[i.ID] {
			t.Fatalf("source still present: %d", i.ID)
		}
	}
	oldQty, newQty := map[uint32]uint32{}, map[uint32]uint32{}
	for _, i := range prior {
		if i.ID == 0 {
			oldQty[i.Template] += i.Quantity
		}
	}
	for _, i := range items {
		if i.ID == 0 {
			newQty[i.Template] += i.Quantity
		}
	}
	sharedAfter, revisionAfter, e := s.SharedMaterialRows(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	if revisionAfter < revisionBefore {
		t.Fatal("shared ledger revision decreased")
	}
	for _, i := range sharedBefore {
		oldQty[i.Template] += i.Quantity
	}
	for _, i := range sharedAfter {
		newQty[i.Template] += i.Quantity
	}
	rewards := map[uint32]uint32{}
	for _, row := range rows {
		rewards[row.Item.Template] += row.Count
	}
	for id, count := range rewards {
		if count == 0 || newQty[id]-oldQty[id] != count {
			t.Fatalf("reward %d expected delta %d, got %d", id, count, newQty[id]-oldQty[id])
		}
	}
	gold, e := s.Gold(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	reply, e := gamewire.ExpertDisjointReply567(q, rows, gold, after.Endurance)
	if e != nil || reply[0] != 1 || reply[1] != 2 {
		t.Fatal(reply, e)
	}
	_, again, e := m.exchangeExpert567(ctx, s, r, "stage62-cleared-replay", raw, "")
	if e != nil || !reflect.DeepEqual(rows, again) {
		t.Fatal("receipt replay changed result", again, e)
	}
	final, e := s.ExpertJob(ctx, 1)
	if e != nil || !reflect.DeepEqual(after, final) {
		t.Fatal("replay consumed endurance", final, e)
	}
	items2, e := s.Items(ctx, 1)
	if e != nil || !reflect.DeepEqual(items, items2) {
		t.Fatal("replay changed assets", e)
	}
	sharedEnd, revisionEnd, e := s.SharedMaterialRows(ctx, 1)
	if e != nil || revisionEnd != revisionAfter || !reflect.DeepEqual(sharedEnd, sharedAfter) {
		t.Fatal("replay changed shared ledger", e)
	}
	t.Logf("actual source slots 9/10; %d material types; endurance %d→%d; receipt reused with no additional effect", len(rewards), before.Endurance, after.Endurance)
}
