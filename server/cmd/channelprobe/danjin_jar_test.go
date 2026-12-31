package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func danjinTestRequest(mode byte, slot uint16) []byte {
	p := []byte{0, mode}
	p = binary.LittleEndian.AppendUint16(p, slot)
	return binary.LittleEndian.AppendUint32(p, danjinJarItem)
}

func TestDanjinJarRequests(t *testing.T) {
	for _, slot := range []uint16{3, 8, 65, 120} {
		for mode, count := range []uint32{1, 10} {
			r, ok := parseDanjinJar(danjinTestRequest(byte(mode), slot))
			if !ok || r.count != count || r.slot != slot {
				t.Fatal(slot, mode, r, ok)
			}
		}
	}
	wrong := danjinTestRequest(1, 65)
	wrong[4]--
	for _, p := range [][]byte{nil, make([]byte, 16), wrong, danjinTestRequest(2, 65), danjinTestRequest(0, 9), danjinTestRequest(0, 121)} {
		if _, ok := parseDanjinJar(p); ok {
			t.Fatalf("accepted %x", p)
		}
	}
}

func TestDanjinJarCN2040(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a local CN script cache")
	}
	testItemLifetimeMode(t, true)
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := catalog.ImportShopContracts(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{30, 31, 43, 44, 2660409, 2660703, 10000388, 10000391} {
		if rules.ByItem[id].Seconds == 0 {
			t.Fatalf("missing contract %d", id)
		}
	}
	ctx := t.Context()
	store := openCNShopTest(t, filepath.Join(t.TempDir(), "jar.sqlite"), rules)
	role, err := store.Create(ctx, "JarTest", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	jar, err := store.GrantBagItem(ctx, role.ID, "jar", danjinJarItem, 11, 0, "[new lucky box]")
	if err != nil {
		t.Fatal(err)
	}
	var session danjinJarSession
	var commands []uint16
	var reply, bag, contract []byte
	send := func(kind byte, command uint16, p []byte) error {
		commands = append(commands, command)
		switch command {
		case 2040:
			if kind != 1 {
				t.Fatal("not a command reply")
			}
			reply = bytes.Clone(p)
		case 13:
			bag = p
		case 66:
			contract = p
		}
		return nil
	}
	handle := func(p []byte, seq uint16, source *catalog.UpgradeTicketCatalog, town, success bool) {
		t.Helper()
		commands, reply, bag, contract = nil, nil, nil, nil
		if !session.handle(store, role, p, seq, source, town, send, func(e map[string]any) { t.Log(e) }) {
			t.Fatal("unexpected disconnect")
		}
		if success {
			if len(commands) < 2 || commands[0] != 2040 || commands[1] != 13 || len(reply) != 180 || reply[0] != 1 {
				t.Fatalf("bad result %v %x", commands, reply)
			}
		} else if len(commands) != 2 || commands[0] != 2040 || commands[1] != 12 || !bytes.Equal(reply, []byte{0, 1, 0, 0}) {
			t.Fatalf("unexpected refusal %v %x", commands, reply)
		}
	}
	p := danjinTestRequest(1, jar.Slot)
	handle(p, 1, nil, true, false)
	handle(p, 2, &catalog.UpgradeTicketCatalog{}, true, false)
	handle(p, 3, tickets, false, false)
	handle(danjinTestRequest(1, jar.Slot+1), 4, tickets, true, false)
	if items, err := store.Items(ctx, role.ID); err != nil || len(items) != 1 || items[0].Quantity != 11 {
		t.Fatal("failed attempts changed inventory", items, err)
	}

	// Roll one 1-day contract in each goods slot. Cycle B/A/S through
	// three bonus jars, ten bonus jars and the first S reward.
	draws := 0
	session.roll = func(pool []catalog.BoosterEntry) (catalog.BoosterEntry, error) {
		grade, part := uint32(draws/3%3+1), draws%3
		draws++
		want := []uint32{grade, danjinJarItem, 30}[part]
		if part == 1 && grade == 3 {
			want = 490720274
		}
		for _, r := range pool {
			if r.Template == want {
				return r, nil
			}
		}
		t.Fatalf("missing reward %d", want)
		return catalog.BoosterEntry{}, nil
	}
	handle(p, 5, tickets, true, true)
	first := bytes.Clone(reply)
	le := binary.LittleEndian
	if reply[1] != 1 || le.Uint32(reply[2:]) != 0 || le.Uint32(reply[176:]) != 0 {
		t.Fatal("batch header or tail", reply)
	}
	for i := range 10 {
		r := reply[6+17*i:]
		if r[0] != byte(i%3+1) || le.Uint32(r[1:]) != 30 || le.Uint32(r[5:]) != []uint32{danjinJarItem, danjinJarItem, 490720274}[i%3] ||
			le.Uint32(r[9:]) != 1 || le.Uint32(r[13:]) != []uint32{3, 10, 1}[i%3] {
			t.Fatalf("row %d: %x", i, r[:17])
		}
	}
	checkState := func(jars uint32, days int64) {
		t.Helper()
		items, err := store.Items(ctx, role.ID)
		if err != nil {
			t.Fatal(err)
		}
		gold, err := store.Gold(ctx, role.ID)
		if err != nil || !bytes.Equal(gamewire.MainInventorySnapshot(items, gold), bag) {
			t.Fatal("snapshot mismatch", err)
		}
		stack, found := findSlotItem(items, 0, jar.Slot)
		if len(items) != 2 || !found || stack.Template != danjinJarItem || stack.Quantity != jars {
			t.Fatal("unexpected inventory", items)
		}
		rows, err := store.ShopContracts(ctx, role.ID)
		if err != nil || len(rows) != 1 || rows[0].Type != rules.ByItem[30].Type ||
			rows[0].Remaining < days*86400-5 || rows[0].Remaining > days*86400 ||
			len(contract) != 16 || contract[2] != rows[0].Type || int64(le.Uint64(contract[3:])) < rows[0].Remaining {
			t.Fatal("contract not applied/refreshed", rows, contract, err)
		}
	}
	checkState(43, 10)
	handle(p, 5, tickets, true, true)
	if draws != 30 || !bytes.Equal(first, reply) {
		t.Fatal("retry rerolled the batch")
	}
	checkState(43, 10)
	one := danjinTestRequest(0, jar.Slot)
	handle(one, 5, tickets, true, false)
	handle(one, 6, tickets, true, true)
	if draws != 33 || reply[1] != 0 || reply[6] != 2 || !bytes.Equal(reply[23:], make([]byte, 157)) {
		t.Fatal("single draw", draws, reply)
	}
	checkState(52, 11)

	// A contract granted first must also roll back if the second reward
	// cannot fit. Keep a second jar so opening one won't free its slot.
	store = openCNShopTest(t, filepath.Join(t.TempDir(), "full.sqlite"), rules)
	role, err = store.Create(ctx, "JarFull", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	jar, err = store.GrantBagItem(ctx, role.ID, "two", danjinJarItem, 2, 0, "[new lucky box]")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 31 { // a fresh, unexpanded page holds 32 stacks
		if _, err := store.GrantBagItem(ctx, role.ID, fmt.Sprintf("filler-%d", i), 1085, 1, 1, "[waste]"); err != nil {
			t.Fatal(err)
		}
	}
	handle(danjinTestRequest(1, jar.Slot), 7, tickets, true, false)
	draws = 6 // grade S, a new item that needs a free slot
	handle(danjinTestRequest(0, jar.Slot), 8, tickets, true, false)
	rows, err := store.Items(ctx, role.ID)
	stack, found := findSlotItem(rows, 0, jar.Slot)
	if err != nil || len(rows) != 32 || !found || stack.Quantity != 2 || stack.Template != danjinJarItem {
		t.Fatal("failed batch or full bag consumed jars", err, stack)
	}
	if active, err := store.ShopContracts(ctx, role.ID); err != nil || len(active) != 0 {
		t.Fatal("failed opening applied a contract", active, err)
	}
}
