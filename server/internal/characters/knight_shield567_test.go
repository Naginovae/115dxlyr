package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestKnightShieldActual567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SKY_567")
	if p == "" {
		t.Skip("actual utility source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	f, e := catalog.LoadKnightShieldFeature567(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx, s, x, y, _ := guildFixture(t)
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	opt := make([]byte, 10)
	opt[4] = 255
	opt[6] = 1
	if _, e = s.db.Exec("UPDATE characters SET profession=12,level=115,options=? WHERE id=?", opt, x.ID); e != nil {
		t.Fatal(e)
	}
	run := func(k string, v *KnightShieldState567, m *BagMove) (KnightShieldState567, error) {
		return s.KnightShieldChange567(ctx, x.ID, f, k, []byte(k), true, v, m)
	}
	locked := KnightShieldState567{0, 113370007}
	if _, e = run("locked", &locked, nil); e == nil {
		t.Fatal("quest bypass")
	}
	fav := KnightShieldState567{0, 113370003}
	out, e := run("fav", &fav, nil)
	if e != nil || out != fav {
		t.Fatal(out, e)
	}
	if _, e = s.KnightShieldState567(ctx, y.ID, f); e == nil {
		t.Fatal("nonknight accepted")
	}
	move := BagMove{FromSpace: 33, FromSlot: 1, FromID: 113370003, ToSpace: 33, ToSlot: 0}
	out, e = run("equip", nil, &move)
	if e != nil || out[0] != 113370003 || out[1] != 0 {
		t.Fatal(out, e)
	}
	again, e := run("equip", nil, &move)
	if e != nil || again != out {
		t.Fatal(again, e)
	}
	if _, e = run("stale", nil, &move); e == nil {
		t.Fatal("stale move accepted")
	}
	if _, e = run("favorites-active", &fav, nil); e == nil {
		t.Fatal("favorites replaced active")
	}
	if _, e = s.db.Exec("INSERT INTO quests VALUES(?,12735,'current','completed',0)", x.ID); e != nil {
		t.Fatal(e)
	}
	move = BagMove{FromSpace: 34, FromID: 113370007, ToSpace: 33, ToSlot: 0, ToID: 113370003}
	out, e = run("unlocked", nil, &move)
	if e != nil || out[0] != 113370007 {
		t.Fatal(out, e)
	}
	now, e := s.KnightShieldState567(ctx, x.ID, f)
	if e != nil || now != out {
		t.Fatal(now, e)
	}
}
func TestKnightShieldPhysical567(t *testing.T) {
	p, b := os.Getenv("DNF_TEST_SHIELD_PHYSICAL_567"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" || b == "" {
		t.Skip("physical source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	base, e := pvf.OpenScriptCache(b)
	if e != nil {
		t.Fatal(e)
	}
	defer base.Close()
	f, e := catalog.LoadKnightShieldFeature567(a)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(base)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.BindPhysical(a, eq); e != nil {
		t.Fatal(e)
	}
	ctx, s, x, y, _ := guildFixture(t)
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	opt := make([]byte, 10)
	opt[4] = 255
	opt[6] = 1
	if _, e = s.db.Exec("UPDATE characters SET profession=12,level=115,options=? WHERE id IN (?,?)", opt, x.ID, y.ID); e != nil {
		t.Fatal(e)
	}
	v := KnightShieldState567{0, 113370003, 113370008}
	if _, e = s.KnightShieldChange567(ctx, x.ID, f, "fav", []byte{1}, true, &v, nil); e != nil {
		t.Fatal(e)
	}
	var id int64
	if e = s.db.QueryRow("SELECT id FROM items WHERE character_id=? AND space=33 AND slot=1", x.ID).Scan(&id); e != nil {
		t.Fatal(e)
	}
	m := BagMove{FromSpace: 33, FromSlot: 1, FromID: 113370003, ToSpace: 33, ToSlot: 0}
	if _, e = s.KnightShieldChange567(ctx, x.ID, f, "equip", []byte{2}, true, nil, &m); e != nil {
		t.Fatal(e)
	}
	var actual int64
	if e = s.db.QueryRow("SELECT id FROM items WHERE character_id=? AND space=3 AND slot=24 AND template=113370003", x.ID).Scan(&actual); e != nil || actual != id {
		t.Fatal(actual, id, e)
	}
	items, e := s.Items(ctx, x.ID)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, it := range items {
		if it.Space == 3 && it.Slot == 24 && it.Template == 113370003 && len(it.State) == 212 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing native worn shield")
	}
	m = BagMove{FromSpace: 33, FromSlot: 0, FromID: 113370003, ToSpace: 34}
	if _, e = s.KnightShieldChange567(ctx, x.ID, f, "remove", []byte{3}, true, nil, &m); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,3,24,77777,1,'unrelated')", y.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.KnightShieldChange567(ctx, y.ID, f, "conflict", []byte{4}, true, &v, nil); e == nil {
		t.Fatal("overwrote existing worn item")
	}
}
