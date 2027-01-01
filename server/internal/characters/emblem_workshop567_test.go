package characters

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestActualEmblemWorkshop567(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("actual source fixture")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	lookup := cat.StackableDef
	b, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	roles, e := s.List(ctx)
	if e != nil || len(roles) != 71 {
		t.Fatal(e)
	}
	role := roles[0].ID
	var groups []map[int][]uint32
	if e = json.Unmarshal(emblemGroupsRaw567, &groups); e != nil || len(groups) != 48 {
		t.Fatal(e)
	}
	var first, next uint32
	for _, g := range groups {
		if len(g[2]) > 0 && len(g[3]) > 0 {
			_, ok := lookup(g[2][0])
			_, ok2 := lookup(g[3][0])
			if ok && ok2 {
				first, next = g[2][0], g[3][0]
				break
			}
		}
	}
	if first == 0 {
		t.Fatal("current group missing")
	}
	if e = s.RestoreAccountCommon567(ctx, role, lookup); e != nil {
		t.Fatal(e)
	}
	var raw, old []byte
	var qty uint32
	if e = s.db.QueryRow("SELECT quantity,raw FROM account_common_567 WHERE template=490023498").Scan(&qty, &raw); e != nil || qty != 50 {
		t.Fatal(qty, e)
	}
	if e = s.db.QueryRow("SELECT state FROM legacy_account_common_item WHERE item_id=490023498").Scan(&old); e != nil || !bytes.Equal(raw, old) {
		t.Fatal("old common raw changed", e)
	}
	// Use currently empty emblem slot in an isolated copied character.
	var slot uint16
	for n := 289; n <= 360; n++ {
		var occupied bool
		if e = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM stackable_items WHERE character_id=? AND slot=?)", role, n).Scan(&occupied); e != nil {
			t.Fatal(e)
		}
		if !occupied {
			slot = uint16(n)
			break
		}
	}
	if slot == 0 {
		t.Fatal("no test slot")
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,?,?)", role, slot, first, 5); e != nil {
		t.Fatal(e)
	}
	low := func(lo, hi int) (int, error) { return lo, nil }
	req := []EmblemWorkshopSource{{slot, first, 1}}
	if _, e = s.DisjointEmblems567(ctx, role, req, "disjoint", lookup, low, false); e == nil {
		t.Fatal("unknown transport spent")
	}
	v, e := s.DisjointEmblems567(ctx, role, req, "disjoint", lookup, low, true)
	if e != nil || len(v.Rewards) != 1 || v.Rewards[0].Item != 490718835 || v.Rewards[0].Count != 3 {
		t.Fatal(v, e)
	}
	if _, e = s.DisjointEmblems567(ctx, role, req, "disjoint", lookup, low, true); e != nil {
		t.Fatal(e)
	}
	var commonSlot uint16
	if e = s.db.QueryRow("SELECT quantity,slot FROM account_common_567 WHERE template=490718835").Scan(&qty, &commonSlot); e != nil || qty != 3 {
		t.Fatal(qty, e)
	}
	if _, e = s.DisjointEmblems567(ctx, role, []EmblemWorkshopSource{{slot, first, 2}}, "bulk", lookup, low, true); e != nil {
		t.Fatal(e)
	}
	// Credit isolated test funding atomically into space45 (not ordinary bag).
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = creditAccountCommon567(ctx, tx, role, 490718835, 1000, 1000000); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	r := EmblemWorkshopUpgrade{First: EmblemWorkshopSource{slot, first, 1}, Material: EmblemWorkshopSource{commonSlot, 490718835, 15}}
	v, e = s.UpgradeEmblem567(ctx, role, r, "fail", lookup, low, true)
	if e != nil || v.Grade != 2 || v.Points != 15 {
		t.Fatal(v, e)
	}
	if _, e = s.UpgradeEmblem567(ctx, role, r, "fail", lookup, low, true); e != nil {
		t.Fatal(e)
	}
	high := func(lo, hi int) (int, error) {
		if hi == 10000 {
			return 7000, nil
		}
		return lo, nil
	}
	v, e = s.UpgradeEmblem567(ctx, role, r, "success", lookup, high, true)
	if e != nil || v.Grade != 3 || v.Points != 0 || len(v.Rewards) != 1 || v.Rewards[0].Item != next {
		t.Fatal(v, e)
	}
	if e = s.db.QueryRow("SELECT quantity FROM account_common_567 WHERE template=490718835").Scan(&qty); e != nil || qty != 979 {
		t.Fatal("replay/material quantity", qty, e)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM stackable_items WHERE template=490718835").Scan(&n); e != nil || n != 0 {
		t.Fatal("account currency leaked into backpack", n, e)
	}
	t.Log("48 source groups, true 45 material reward and debit, exact legacy common item50, grade probability/pity and replay")
}
