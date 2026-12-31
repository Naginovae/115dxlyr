package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestForestSelectionRequiresExplicitChoice(t *testing.T) {
	box := catalog.Item{Kind: "[booster selection]", Stackable: true}
	if !isSingleSelection(make([]byte, 16), box, true) || isSingleSelection(make([]byte, 88), box, true) ||
		isSingleSelection(make([]byte, 16), box, false) || isSingleSelection(make([]byte, 16), catalog.Item{Kind: "[booster]", Stackable: true}, true) {
		t.Fatal("invalid single selection dispatch")
	}
	category := []pvf.Token{
		{Type: 3, Text: "[booster select category]"}, {Value: 1}, {Value: 0},
		{Type: 3, Text: "[avatar]"}, {Value: 412600347}, {Value: 1}, {Value: 4}, {Value: 0},
		{Type: 3, Text: "[/avatar]"}, {Type: 3, Text: "[/booster select category]"},
	}
	fields := []pvf.Token{
		{Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[all]"}, {Type: 3, Text: "[/usable job]"},
		{Type: 3, Text: "[minimum level]"}, {Value: 1},
		{Type: 3, Text: "[stackable type]"}, {Type: 6, Text: "[booster selection]"}, {Value: 0},
		{Type: 3, Text: "[booster selection num]"}, {Value: 0},
	}
	script := catalog.Script{Cells: append(fields, category...)}
	plan, err := parseSingleSelection(script)
	if err != nil {
		t.Fatal(err)
	}
	single := func(a, b byte, id uint32) error {
		p := make([]byte, 16)
		p[2], p[6], p[7] = 1, a, b
		binary.LittleEndian.PutUint32(p[8:], id)
		_, _, e := plan.choices(p)
		return e
	}
	if err := single(1, 0, 412600347); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		category, sub byte
		id            uint32
	}{{0, 0, 412600347}, {1, 1, 412600347}, {1, 0, 400330895}, {1, 0, 0}} {
		if err := single(tc.category, tc.sub, tc.id); err == nil {
			t.Fatalf("unverified choice accepted %+v", tc)
		}
	}
	plan.groups[0].Rows = append(plan.groups[0].Rows, []int32{1234, 1, 4, 0})
	if err := single(1, 0, 412600347); err == nil {
		t.Fatal("partial grant in whole category accepted")
	}
	for _, extra := range [][]pvf.Token{
		category, {{Type: 3, Text: "[need material]"}}, {{Type: 3, Text: "[cool time]"}, {Value: 100}},
		{{Type: 3, Text: "[possible events]"}}, {{Type: 3, Text: "[unknown conditions]"}},
		{{Type: 3, Text: "[booster equipment upgrade]"}}, {{Type: 3, Text: "[action usable place]"}, {Type: 6, Text: "[village]"}},
		{{Type: 3, Text: "[booster selection num]"}, {Value: 1}},
	} {
		bad := catalog.Script{Cells: append(script.Cells, extra...)}
		if _, err := parseSingleSelection(bad); err == nil {
			t.Fatalf("invalid metadata accepted %+v", extra)
		}
	}
	for i, change := range map[int]pvf.Token{1: {Type: 6, Text: "[swordman]"}, 9: {Value: 256}, 14: {Value: 0}, 15: {Value: 0}, 18: {Type: 3, Text: "[/item]"}} {
		bad := catalog.Script{Cells: append([]pvf.Token(nil), script.Cells...)}
		bad.Cells[i] = change
		if _, err := parseSingleSelection(bad); err == nil {
			t.Fatalf("mutated cell %d accepted", i)
		}
	}
}

func TestForestDualSelection(t *testing.T) {
	src := testSelectionSource(t)
	testItemLifetimeMode(t, true)
	for _, tc := range []struct {
		box, a, b, qty uint32
		first, last    uint16
	}{
		{490720284, 490720344, 490720351, 1, 65, 120},
		{490720285, 2500043, 2500042, 4, 289, 360},
	} {
		store, id, slot := ceraPackageBuyer(t, tc.box)
		p := make([]byte, 24)
		binary.LittleEndian.PutUint16(p, slot)
		p[2] = 1
		binary.LittleEndian.PutUint32(p[8:], tc.a)
		binary.LittleEndian.PutUint32(p[12:], tc.b)
		d, ok := src.tickets.StackableDef(tc.box)
		if !isSingleSelection(p, d, ok) {
			t.Fatalf("missed dual selector %d", tc.box)
		}
		open := func(data []byte) ([]characters.BoosterGranted, error) {
			_, got, e := openSingleSelection(store, characters.Role{ID: id, Level: 115}, tc.box, data, src.index, src.tickets, src.equipment)
			return got, e
		}
		for _, idx := range []uint32{tc.a, 1, 0, tc.box} {
			bad := bytes.Clone(p)
			binary.LittleEndian.PutUint32(bad[12:], idx)
			if _, err := open(bad); err == nil {
				t.Fatalf("invalid choice accepted %d", idx)
			}
		}
		for _, offset := range []int{2, 6, 7, 16, 17, 23} {
			bad := bytes.Clone(p)
			bad[offset] ^= 1
			if _, err := open(bad); err == nil {
				t.Fatalf("invalid byte accepted %d", offset)
			}
		}
		before, e := store.Items(t.Context(), id)
		if e != nil || len(before) != 1 || before[0].Template != tc.box {
			t.Fatalf("failed open mutated inventory %v %+v", e, before)
		}
		rows, e := open(p)
		if e != nil || len(rows) != 2 || rows[0].Template != tc.a || rows[1].Template != tc.b {
			t.Fatalf("box %d: %+v %v", tc.box, rows, e)
		}
		after, e := store.Items(t.Context(), id)
		if e != nil || len(after) != 2 {
			t.Fatalf("bad inventory %v %+v", e, after)
		}
		for _, row := range rows {
			got, ok := findSlotItem(after, 0, row.Slot)
			if !ok || got.Template != row.Template || got.Quantity != tc.qty || row.Count != tc.qty || row.Slot < tc.first || row.Slot > tc.last {
				t.Fatalf("bad reward %+v %+v", row, got)
			}
		}
		if _, e = open(p); e == nil {
			t.Fatal("opened one box twice")
		}
		t.Logf("box %d -> %+v", tc.box, rows)
	}
}

func TestForestDualSelectionSecondRewardRollback(t *testing.T) {
	const box = 490720284
	ctx := t.Context()
	src := testSelectionSource(t)
	store, id, slot := ceraPackageBuyer(t, box)
	// Fill the 32 base slots. Consuming the selector frees exactly one
	// slot for the first orb and the second grant must abort the transaction.
	for i := 0; i < 31; i++ {
		if _, err := store.GrantBagItem(ctx, id, fmt.Sprintf("filler-%d", i), uint32(800000+i), 1, 1, "[waste]"); err != nil {
			t.Fatal(err)
		}
	}
	before, err := store.Items(ctx, id)
	if err != nil || len(before) != 32 {
		t.Fatalf("expected a full consumable page: %d, %v", len(before), err)
	}
	p := make([]byte, 24)
	binary.LittleEndian.PutUint16(p, slot)
	p[2] = 1
	binary.LittleEndian.PutUint32(p[8:], 490720344)
	binary.LittleEndian.PutUint32(p[12:], 490720351)
	_, grants, err := openSingleSelection(store, characters.Role{ID: id, Level: 115}, box, p, src.index, src.tickets, src.equipment)
	if err == nil || !strings.Contains(err.Error(), "bag full") || len(grants) != 0 {
		t.Fatalf("expected second reward failure: %+v, %v", grants, err)
	}
	after, err := store.Items(ctx, id)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("partial changes after failed second reward: %v", err)
	}
}

func testSelectionSource(t *testing.T) selectionSource {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR for the CN catalog")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	archive, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { archive.Close() })
	archive.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(archive)
	if err != nil {
		t.Fatal(err)
	}
	gear, err := catalog.NewPVFEquipmentLookup(archive)
	if err != nil {
		t.Fatal(err)
	}
	return selectionSource{db, tickets, gear}
}

func TestForestSelectionMergedCatalog(t *testing.T) {
	src := testSelectionSource(t)
	db, tickets, gear := src.index, src.tickets, src.equipment
	// A valid first row is not permission to extract only that row from
	// a whole outfit or a two-choice box.
	for _, tc := range [][2]uint32{{490720279, 401550647}, {490720280, 401550655}, {490720284, 490720344}, {490720285, 2500043}} {
		store, role, slot := ceraPackageBuyer(t, tc[0])
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, slot)
		p[2] = 1
		binary.LittleEndian.PutUint32(p[8:], tc[1])
		if _, _, err := openSingleSelection(store, characters.Role{ID: role, Level: 115}, tc[0], p, db, tickets, gear); err == nil {
			t.Fatalf("partial grant accepted on %d", tc[0])
		}
		rows, err := store.Items(t.Context(), role)
		if err != nil || len(rows) != 1 || rows[0].Template != tc[0] || rows[0].Quantity != 1 {
			t.Fatalf("box lost on unsupported selection: %+v %v", rows, err)
		}
	}
	def, ok := tickets.StackableDef(490720286)
	if !ok {
		t.Fatal("missing amplification selector")
	}
	def.Source.Path = "unrelated.stk"
	if src.check(t.Context(), def) == nil {
		t.Fatal("item index mismatch accepted")
	}
	for _, tc := range []struct {
		box, id, count  uint32
		category, space byte
	}{
		{490720286, 490720287, 2, 0, 0},
		{490720286, 490720288, 1, 0, 0},
		{490720283, 412600347, 1, 1, 1},
		{490720283, 401600157, 1, 16, 1},
		{490720281, 401590489, 1, 0, 1},
		{490720281, 401590490, 1, 0, 1},
		{490720282, 400330895, 1, 0, 0},
		{490720282, 400330896, 1, 0, 0},
		// Additional selectors outside the original package cover every
		// supported script group and two different stack quantities.
		{10004700, 101600025, 1, 0, 1},
		{10003930, 100070051, 1, 0, 0},
		{10002804, 10002805, 1, 0, 0},
		{10000063, 8480, 5, 0, 0},
		{10000064, 8480, 10, 0, 0},
	} {
		store, roleID, slot := ceraPackageBuyer(t, tc.box)
		role := characters.Role{ID: roleID, Level: 10}
		request := make([]byte, 16)
		binary.LittleEndian.PutUint16(request, slot)
		request[2], request[6] = 1, tc.category
		binary.LittleEndian.PutUint32(request[8:], tc.id)
		open := func(p []byte) ([]characters.BoosterGranted, error) {
			_, rows, err := openSingleSelection(store, role, tc.box, p, db, tickets, gear)
			return rows, err
		}
		for _, offset := range []int{0, 2, 7, 11, 12, 15} {
			bad := bytes.Clone(request)
			bad[offset] ^= 1
			if _, err := open(bad); err == nil {
				t.Fatalf("box %d accepted altered byte %d", tc.box, offset)
			}
		}
		if _, err := open(request[:15]); err == nil {
			t.Fatal("truncated request accepted")
		}
		before, err := store.Items(t.Context(), roleID)
		if err != nil || len(before) != 1 || before[0].Template != tc.box || before[0].Quantity != 1 {
			t.Fatalf("rejected request changed inventory %+v %v", before, err)
		}
		rows, err := open(request)
		if err != nil || len(rows) != 1 || rows[0].Template != tc.id || rows[0].Count != tc.count {
			t.Fatalf("box %d reward %d got %+v %v", tc.box, tc.id, rows, err)
		}
		if _, err := open(request); err == nil {
			t.Fatal("accepted duplicate use of a consumed box")
		}
		after, err := store.Items(t.Context(), roleID)
		if err != nil || len(after) != 1 || after[0].Template != tc.id || after[0].Space != tc.space ||
			(after[0].ID == 0 && after[0].Quantity != tc.count) {
			t.Fatalf("invalid stored contents %+v %v", after, err)
		}
		t.Logf("box=%d choice=%d grant=%d count=%d space=%d", tc.box, tc.category, tc.id, tc.count, tc.space)
	}
}

// Read-only survey of the first N rows of the first category. No items are
// created and no choice is made for a player. Count only rows accepted by
// the same parser, ownership and source checks as the live dispatcher.
func TestSingleSelectionCoverage(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" || os.Getenv("DNF_TEST_SELECTION_SURVEY") != "1" {
		t.Skip("set DNF_TEST_SELECTION_SURVEY=1 and DNF_TEST_CATALOG_DIR")
	}
	src := testSelectionSource(t)
	ctx := t.Context()
	cursor, err := src.index.QueryContext(ctx, "SELECT id FROM items WHERE stackable=1 AND kind='[booster selection]' ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer cursor.Close()
	var ids []uint32
	for cursor.Next() {
		var id uint32
		if err := cursor.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := cursor.Err(); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	supported := map[string]int{}
	multi := 0
	for _, id := range ids {
		plan, err := src.load(ctx, id, 115)
		if err != nil {
			counts[err.Error()]++
			continue
		}
		g := plan.groups[0]
		n := int(plan.mode)
		if n == 0 {
			n = len(g.Rows)
		}
		if n > len(g.Rows) || n > 255 {
			counts["invalid selection size"]++
			continue
		}
		p := make([]byte, (10+4*n+7)&^7)
		p[2], p[6], p[7] = 1, g.Category, g.Subcategory
		for j, row := range g.Rows[:n] {
			binary.LittleEndian.PutUint32(p[8+4*j:], uint32(row[0]))
		}
		group, ordinals, err := plan.choices(p)
		if err != nil {
			counts[err.Error()]++
			continue
		}
		var grant characters.BoosterReward
		for _, ordinal := range ordinals {
			grant, err = src.reward(ctx, id, plan, group, ordinal)
			if err != nil {
				break
			}
		}
		if err != nil {
			counts[err.Error()]++
			continue
		}
		if supported[g.Group] < 3 {
			t.Logf("sample %d %s pair=%d,%d reward=%d qty=%d", id, g.Group, g.Category, g.Subcategory, grant.Template, grant.Count)
		}
		supported[g.Group]++
		if n > 1 {
			multi++
		}
	}
	var ok, rejected int
	for _, n := range supported {
		ok += n
	}
	for reason, n := range counts {
		rejected += n
		if n >= 80 {
			t.Logf("rejected %d: %s", n, reason)
		}
	}
	t.Logf("checked=%d accepted=%d multi=%d rejected=%d classes=%v", len(ids), ok, multi, rejected, supported)
	if len(ids) == 0 || len(supported) != 4 || ok+rejected != len(ids) {
		t.Fatal("invalid coverage totals")
	}
}
