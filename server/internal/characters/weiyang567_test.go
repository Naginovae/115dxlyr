package characters

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"testing"
	"time"
)

func TestWeiyangCompassPreservation567(t *testing.T) {
	s, r := cnMailStore(t)
	ctx := t.Context()
	const id uint32 = 490015175
	c := &catalog.WeiyangCatalog567{Routes: map[uint32]catalog.WeiyangCompassRoute567{id: {Item: id, Floor: 1, Dungeon: 400000187, MinimumLevel: 1}}}
	if _, e := s.db.ExecContext(ctx, `CREATE TABLE migration_item_map(original_id INTEGER PRIMARY KEY,character_id INTEGER,template INTEGER,space INTEGER,slot INTEGER,quantity INTEGER,disposition TEXT,raw_state BLOB)`); e != nil {
		t.Fatal(e)
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], id)
	raw[128] = 2
	raw[129] = 3
	raw[136] = 5
	raw[143] = 7
	if _, e := s.db.ExecContext(ctx, `INSERT INTO migration_item_map VALUES(100,?,?,48,5,1,'pending_container',?)`, r, id, raw); e != nil {
		t.Fatal(e)
	}
	if n, e := s.RestoreWeiyangCompasses567(ctx, r, c); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if n, e := s.RestoreWeiyangCompasses567(ctx, r, c); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	it, route, e := s.InspectWeiyangCompass567(ctx, r, 5, c)
	if e != nil || route.Dungeon != 400000187 || !bytes.Equal(raw, it.State) {
		t.Fatal(it, route, e)
	}
	if _, _, e = s.InspectWeiyangCompass567(ctx, r+1000, 5, c); e == nil {
		t.Fatal("wrong role accessed compass")
	}
	if _, e = s.db.ExecContext(ctx, `DELETE FROM items WHERE id=?`, it.ID); e != nil {
		t.Fatal(e)
	}
	if n, e := s.RestoreWeiyangCompasses567(ctx, r, c); e != nil || n != 0 {
		t.Fatal("resurrected", n, e)
	}
}
func TestActualWeiyangSoloAdmission567(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := catalog.ImportWeiyangCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	s, r := cnMailStore(t)
	ctx := t.Context()
	if e = s.RefreshDailyFatigue(ctx, time.Now()); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, `UPDATE characters SET level=115,fatigue=156,fatigue_used=155 WHERE id=?`, r); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, `CREATE TABLE migration_item_map(original_id INTEGER PRIMARY KEY,character_id INTEGER,template INTEGER,space INTEGER,slot INTEGER,quantity INTEGER,disposition TEXT,raw_state BLOB)`); e != nil {
		t.Fatal(e)
	}
	for j, id := range []uint32{490015175, 490015175} {
		raw := make([]byte, 212)
		binary.LittleEndian.PutUint32(raw[2:], id)
		raw[128], raw[129], raw[136], raw[143] = 2, 5, 3, 7
		if _, e = s.db.ExecContext(ctx, `INSERT INTO migration_item_map VALUES(?,?,?,48,?,1,'pending_container',?)`, 100+j, r, id, 5+j, raw); e != nil {
			t.Fatal(e)
		}
	}
	if n, e := s.RestoreWeiyangCompasses567(ctx, r, c); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	i, route, e := s.InspectWeiyangCompass567(ctx, r, 5, c)
	if e != nil || route.EntryFatigue != 4 || route.MinimumFatigue != 1 || !route.DisableClearReward {
		t.Fatal(route, e)
	}
	bad := i
	bad.State = append([]byte(nil), i.State...)
	bad.State[129]++
	if _, e = s.BeginWeiyangSolo567(ctx, r, "bad", bad, c); e == nil {
		t.Fatal("stale core accepted")
	}
	if _, e = s.BeginWeiyangSolo567(ctx, r+1, "foreign", i, c); e == nil {
		t.Fatal("foreign role accepted")
	}
	out, e := s.BeginWeiyangSolo567(ctx, r, "real-source-test", i, c)
	if e != nil || out.Spent != 1 || out.Dungeon != 400000187 || out.Replayed {
		t.Fatal(out, e)
	}
	if _, _, e = s.InspectWeiyangCompass567(ctx, r, 5, c); e == nil {
		t.Fatal("ticket survived")
	}
	if out, e = s.BeginWeiyangSolo567(ctx, r, "real-source-test", i, c); e != nil || !out.Replayed || out.Spent != 1 {
		t.Fatal(out, e)
	}
	b, _, e := s.InspectWeiyangCompass567(ctx, r, 6, c)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.BeginWeiyangSolo567(ctx, r, "blocked", b, c); e == nil {
		t.Fatal("second entry accepted")
	}
	if b2, _, e := s.InspectWeiyangCompass567(ctx, r, 6, c); e != nil || b2.ID != b.ID {
		t.Fatal("second ticket removed", e)
	}
	var used uint16
	if e = s.db.QueryRowContext(ctx, `SELECT fatigue_used FROM characters WHERE id=?`, r).Scan(&used); e != nil || used != 156 {
		t.Fatal(used, e)
	}
}
