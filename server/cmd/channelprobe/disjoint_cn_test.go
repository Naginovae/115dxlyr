package main

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

const cnDisjointBatch = "00ffff99ebf505171d001a001e001f0020001b001c0021000f001000110012001300140017001800190009000a000b000c000d000e0000000000000000000000"

func testCNMachine(t *testing.T) disjointMachine {
	t.Helper()
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires merged scripts.db")
	}
	ar, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ar.Close() })
	eq, err := catalog.NewPVFEquipmentLookup(ar)
	if err != nil {
		t.Fatal(err)
	}
	var m disjointMachine
	if m.armory, err = loadArmoryCatalog(ar, eq); err != nil {
		t.Fatal(err)
	}
	if m.stacks, err = catalog.ImportUpgradeTicketCatalog(ar); err != nil {
		t.Fatal(err)
	}
	if m.rules, err = catalog.NewCNDisjoint(ar); err != nil {
		t.Fatal(err)
	}
	return m
}
func TestDisjointCNMixedBatch(t *testing.T) {
	m := testCNMachine(t)
	store, role := soloStore(t)
	ctx := t.Context()
	for i, id := range []uint32{101030782, 400070174, 400120169, 400170168, 400220168, 400270172, 101030473, 20002, 22002, 24002, 400270175, 400220171, 100354138, 100345963, 400170171, 400120172, 400070177, 100101183, 100345985, 100345985, 100201090, 100401596, 100391022, 100251132, 100401592} {
		it, err := store.Collect(ctx, role.ID, fmt.Sprintf("bag:%d", i), id, 1)
		if err != nil || int(it.Slot) != i+9 {
			t.Fatal(i, it, err)
		}
	}
	if _, err := store.GrantBagItem(ctx, role.ID, "old-cubes", 3037, 55523, 0, "[material]"); err != nil {
		t.Fatal(err)
	}
	plain, err := hex.DecodeString(cnDisjointBatch)
	if err != nil {
		t.Fatal(err)
	}
	req, err := gamewire.DecodeDisjointRequest(plain)
	if err != nil || len(req.SourceSlots) != 23 {
		t.Fatal(req, err)
	}
	invalid := append([]byte(nil), plain...)
	invalid[1] = 0
	if _, _, err = m.exchange(ctx, store, role.ID, "bad", invalid); err == nil {
		t.Fatal("not an NPC tool")
	}
	invalid[1] = 255
	invalid[3] = 0
	invalid[4] = 0
	if _, _, err = m.exchange(ctx, store, role.ID, "bad", invalid); err == nil {
		t.Fatal("unapproved NPC")
	}
	rows, again, err := m.exchange(ctx, store, role.ID, "first", plain)
	if err != nil || again {
		t.Fatal(err, again)
	}
	totals := map[uint32]uint32{}
	for _, row := range rows {
		totals[row.Item.Template] += row.Count
		if row.Item.Template == 3037 && row.Item.Quantity != 55523+row.Count {
			t.Fatal("wrong cube delta", row)
		}
	}
	if totals[10415190] != 3 || totals[3037] == 0 {
		t.Fatal(totals)
	}
	t.Logf("23 sources, granted %v", totals)
	bag, err := store.Items(ctx, role.ID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, item := range bag {
		if item.Space == 0 && item.Slot >= 9 && item.Slot <= 64 {
			if item.Slot != 21 && item.Slot != 22 {
				t.Fatal("unremoved source", item)
			}
			n++
		}
	}
	if n != 2 {
		t.Fatal("lost unselected gear")
	}
	stock, _, err := store.Armory(ctx, role.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[uint32]uint32{}
	for _, it := range stock {
		counts[it.Template] = it.Count
	}
	if counts[100345985] != 3 || counts[100401592] != 12 || counts[100401596] != 1 {
		t.Fatal(counts)
	}
	replay, again, err := m.exchange(ctx, store, role.ID, "first", plain)
	if err != nil || !again || !reflect.DeepEqual(replay, rows) {
		t.Fatal("wrong replay", err)
	}
	if _, _, err = m.exchange(ctx, store, role.ID, "second", plain); err == nil {
		t.Fatal("empty slots consumed twice")
	}
	after, err := store.Items(ctx, role.ID)
	if err != nil || !reflect.DeepEqual(after, bag) {
		t.Fatal("repeated material credit")
	}
	for _, window := range []bool{false, true} {
		if window {
			req.Context = 400001692
		}
		packets, err := m.refresh(ctx, store, role.ID, req, rows)
		if err != nil || len(packets) != 3 {
			t.Fatal("refresh", err)
		}
		if window {
			packets = []gamewire.RaidPacket{packets[2], packets[0], packets[1]}
		}
		if packets[0].ID != 26 || packets[0].Kind != 1 || packets[0].Body[1] != 23 || packets[1].ID != 13 || packets[2].ID != 2610 {
			t.Fatal("invalid packet order")
		}
		b, packed, err := gamewire.PackNotificationCN(0, 2610, packets[2].Body)
		if err != nil || !packed || len(b) >= 16468 {
			t.Fatal("uncompressed armory", err)
		}
	}
	if disjointRejected(role.ID, characters.ErrDisjointBagFull)[0].Body[1] != 4 || disjointRejected(role.ID, fmt.Errorf("invalid equipment"))[0].Body[1] == 4 {
		t.Fatal("ambiguous rejection")
	}
}

// Replay both captured commands on a private copy. Never open the checkpoint
// itself for writing, including when a test fails midway through an exchange.
func TestDisjointCNCheckpoint(t *testing.T) {
	save := os.Getenv("DNF_TEST_ARMORY_SAVE")
	if save == "" {
		t.Skip("requires pre-armory 214 checkpoint")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m := testCNMachine(t)
	ar := m.armory.equipment
	var err error
	m.names, err = sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "items.db"))+"?mode=ro&immutable=1")
	check(err)
	defer m.names.Close()
	snapshot, err := os.ReadFile(save)
	check(err)
	path := filepath.Join(t.TempDir(), "armory.db")
	check(os.WriteFile(path, snapshot, 0600))
	s, err := characters.Open(path)
	check(err)
	defer s.Close()
	ctx := t.Context()
	check(s.OpenGameplay(ctx))
	check(s.OpenQuestsAndWallets(ctx))
	const role = 2
	before, err := s.Items(ctx, role)
	check(err)
	gold, err := s.Gold(ctx, role)
	check(err)
	body, err := m.armory.snapshot(s, role, before, m.names)
	check(err)
	if len(body) != gamewire.EquipmentArmorySize {
		t.Fatal("missing initial journal")
	}
	const stone = 100401596
	_, err = s.SwapOathEquipment(ctx, role, 0, 30, 3, 38, stone, 0, ar.Item)
	check(err)
	plain, err := hex.DecodeString(cnDisjointBatch)
	check(err)
	if _, _, err = m.exchange(ctx, s, role, "worn", plain); err == nil {
		t.Fatal("stale disjoint consumed equipped stone")
	}
	_, err = s.SwapOathEquipment(ctx, role, 3, 38, 0, 30, stone, 0, ar.Item)
	check(err)
	restored, err := s.Items(ctx, role)
	check(err)
	if !reflect.DeepEqual(before, restored) {
		t.Fatal("equipment exchange changed original inventory")
	}
	rows, replay, err := m.exchange(ctx, s, role, "selected", plain)
	check(err)
	req, err := gamewire.DecodeDisjointRequest(plain)
	check(err)
	packets, err := m.refresh(ctx, s, role, req, rows)
	check(err)
	afterGold, err := s.Gold(ctx, role)
	check(err)
	if afterGold != gold || replay || len(rows) < 3 || len(packets) != 3 {
		t.Fatal("invalid batch", gold, afterGold, len(rows))
	}
	items, err := s.Items(ctx, role)
	check(err)
	selected := map[uint16]bool{}
	for _, slot := range req.SourceSlots {
		selected[slot] = true
	}
	left := map[int64]bool{}
	for _, item := range items {
		if item.ID > 0 {
			left[item.ID] = true
		}
	}
	for _, item := range before {
		if item.ID > 0 && left[item.ID] == (item.Space == 0 && selected[item.Slot]) {
			t.Fatalf("incorrect removal %d:%d %d", item.Space, item.Slot, item.Template)
		}
	}
	t.Log("verified captured equipment selection, retained other gear, gold", gold, "reward stacks", len(rows))
}
