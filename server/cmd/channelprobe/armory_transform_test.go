package main

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func armoryBody(targets map[uint16]uint32, group uint32) []byte {
	b := make([]byte, 120)
	binary.LittleEndian.PutUint32(b[1:], group)
	for slot := uint16(12); slot <= 25; slot++ {
		f := b[5+(slot-12)*7:]
		id, ok := targets[slot]
		if !ok {
			id = ^uint32(0)
		}
		f[0] = 3
		binary.LittleEndian.PutUint16(f[1:], slot)
		binary.LittleEndian.PutUint32(f[3:], id)
	}
	return b
}

func wearArmoryTest(t *testing.T, s *characters.Store, role int64, slot uint16, id uint32) characters.Item {
	t.Helper()
	ctx := t.Context()
	item, err := s.Collect(ctx, role, fmt.Sprintf("armory:%d:%d", role, slot), id, 19)
	if err != nil {
		t.Fatal(err)
	}
	item, err = s.MoveItem(ctx, role, 0, item.Slot, 3, slot, id)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestArmoryHolySetCN(t *testing.T) {
	a := openArmoryTestCatalog(t)
	s, r := soloStore(t)
	ctx := t.Context()
	sets := map[uint32]map[uint16]uint32{}
	for id, set := range a.baseSet {
		eq, ok := a.equipment.Item(id)
		slot := characters.BodySlots[eq.Kind]
		if !ok || eq.MinimumLevel != 115 || slot < 14 || armoryValue(eq, "[part set index]") != set {
			t.Fatalf("invalid base %d: type %q level %d part set %d", id, eq.Kind, eq.MinimumLevel, armoryValue(eq, "[part set index]"))
		}
		if sets[set] == nil {
			sets[set] = map[uint16]uint32{}
		}
		sets[set][slot] = id
	}
	if len(sets) != 12 {
		t.Fatalf("holy sets %d", len(sets))
	}
	for id, slots := range sets {
		if len(slots) != 11 {
			t.Fatalf("invalid base set %d", id)
		}
	}
	worn := map[uint16]uint32{14: 100051414, 15: 100151233, 16: 100101294, 17: 100251245, 18: 100201207, 19: 100301826, 20: 100313529, 21: 100323419, 22: 100345963, 23: 100354138}
	original := map[uint16]int64{}
	for slot, id := range worn {
		original[slot] = wearArmoryTest(t, s, r.ID, slot, id).ID
	}
	if _, err := a.changeEquipment(s, r, 2474, "unseal", []byte{3}, true); err == nil {
		t.Fatal("unlocked without earrings")
	}
	original[25] = wearArmoryTest(t, s, r.ID, 25, 100391016).ID
	if _, err := a.changeEquipment(s, r, 2474, "unseal", []byte{4}, true); err == nil {
		t.Fatal("first unlock allowed a different set")
	}
	if _, err := a.changeEquipment(s, r, 2474, "unseal", nil, false); err == nil {
		t.Fatal("accepted out of town")
	}
	for range 2 {
		if ack, err := a.changeEquipment(s, r, 2474, "unseal", nil, true); err != nil || len(ack) != 16 || ack[0] != 1 {
			t.Fatalf("unseal: %x %v", ack, err)
		}
	}
	if _, err := a.changeEquipment(s, r, 2474, "unseal", []byte{3}, true); err == nil {
		t.Fatal("accepted replay with changed bytes")
	}
	check := func(expected uint32) {
		t.Helper()
		items, err := s.Items(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := a.snapshot(s, r.ID, items)
		if err != nil {
			t.Fatal(err)
		}
		table := characters.ArmoryCapacity * 8
		if got := binary.LittleEndian.Uint32(snapshot[table+60:]); got != expected {
			t.Fatalf("holy set %d want %d", got, expected)
		}
		for i := range 5 {
			if binary.LittleEndian.Uint32(snapshot[table+64+i*4:]) != 2 {
				t.Fatalf("worn stage %d", i)
			}
		}
		count := 0
		for i := 0; i < table; i += 8 {
			if a.baseSet[binary.LittleEndian.Uint32(snapshot[i:])] != 0 {
				count++
				if binary.LittleEndian.Uint32(snapshot[i+4:]) != 1 {
					t.Fatal("base stock drift")
				}
			}
		}
		if count != 132 {
			t.Fatalf("base stock %d", count)
		}
	}
	check(16203)
	if _, err := a.changeEquipment(s, r, 2260, "partial", armoryBody(map[uint16]uint32{14: 100051404}, 0), true); err == nil {
		t.Fatal("partial free switch")
	}
	for _, set := range []uint32{16203, 16204, 16205, 16206, 16207, 16208, 16209, 16210, 16211, 16212, 16201, 16202} {
		targets := sets[set]
		if set == 16203 {
			targets = map[uint16]uint32{}
			for i := uint16(14); i <= 18; i++ {
				targets[i] = sets[set][i]
			}
		}
		body := armoryBody(targets, 0)
		for range 2 {
			if _, err := a.changeEquipment(s, r, 2260, fmt.Sprintf("change:%d", set), body, true); err != nil {
				t.Fatalf("switch to %d: %v", set, err)
			}
		}
		check(set)
		items, err := s.Items(ctx, r.ID)
		if err != nil || len(items) != 11 {
			t.Fatal(len(items), err)
		}
		for _, it := range items {
			if original[it.Slot] != it.ID || it.Durability != 19 {
				t.Fatalf("identity changed %+v", it)
			}
			if target := targets[it.Slot]; target != 0 && (it.Template != target || len(it.State) != 212 || binary.LittleEndian.Uint32(it.State[2:]) != target || it.State[123]&0x90 != 0x80) {
				t.Fatalf("growth state %+v", it)
			}
		}
	}
	other, err := s.Create(ctx, "Other", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	stock, holy, err := s.Armory(ctx, other.ID, a.initial)
	if err != nil || holy != 0 || len(stock) != 12 {
		t.Fatalf("other journal %d %d %v", len(stock), holy, err)
	}
}

func TestArmoryPaidAscendedCN(t *testing.T) {
	a := openArmoryTestCatalog(t)
	s, r := soloStore(t)
	ctx := t.Context()
	wearArmoryTest(t, s, r.ID, 14, 100051414)
	if _, _, err := s.Armory(ctx, r.ID, []characters.ArmoryCredit{{Template: 100051286, Count: 1, Maximum: 99}}); err != nil {
		t.Fatal(err)
	}
	request := armoryBody(map[uint16]uint32{14: 100051415}, 1)
	if _, err := a.changeEquipment(s, r, 2260, "paid", request, true); err == nil || armoryNotice(err) != "装备变换金币不足。" {
		t.Fatal("unpaid conversion")
	}
	if _, err := s.CollectGold(ctx, r.ID, "armory", 41000); err != nil {
		t.Fatal(err)
	}
	if _, err := a.changeEquipment(s, r, 2260, "denied", armoryBody(map[uint16]uint32{14: 100051286}, 1), true); err == nil {
		t.Fatal("downgraded ascended equipment")
	}
	for range 2 {
		if _, err := a.changeEquipment(s, r, 2260, "paid", request, true); err != nil {
			t.Fatal(err)
		}
	}
	gold, err := s.Gold(ctx, r.ID)
	if err != nil || gold != 1000 {
		t.Fatal(gold, err)
	}
	stock, holy, err := s.Armory(ctx, r.ID, nil)
	if err != nil || holy != 0 || len(stock) != 2 || stock[0].Template != 100051286 || stock[0].Count != 0 || stock[1].Template != 100051414 || stock[1].Count != 1 {
		t.Fatal(stock, holy, err)
	}
	items, err := s.Items(ctx, r.ID)
	if err != nil || len(items) != 1 || items[0].Template != 100051415 {
		t.Fatal(items, err)
	}
	reverse := armoryBody(map[uint16]uint32{14: 100051414}, 2)
	if _, err := a.changeEquipment(s, r, 2260, "reverse", reverse, true); err == nil || !strings.Contains(armoryNotice(err), "装备变换材料不足") {
		t.Fatal("missing materials accepted")
	}
	req, err := gamewire.ParseArmoryTransform(reverse)
	if err != nil {
		t.Fatal(err)
	}
	locked := items[0]
	locked.State[96] = 1
	if _, err = a.planTransform(req, map[uint16]characters.Item{14: locked}, nil, map[uint32]uint32{100051414: 1}, 0); err == nil {
		t.Fatal("locked item accepted")
	}
	if _, err = s.CollectStackableCount(ctx, r.ID, "armory material", 10401346, 9, 99); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err = a.changeEquipment(s, r, 2260, "reverse", reverse, true); err != nil {
			t.Fatal(err)
		}
	}
	items, err = s.Items(ctx, r.ID)
	if err != nil || len(items) != 2 || items[0].Template != 10401346 || items[0].Quantity != 1 || items[1].Template != 100051414 {
		t.Fatal(items, err)
	}
	if gold, err = s.Gold(ctx, r.ID); err != nil || gold != 1000 {
		t.Fatal(gold, err)
	}
}
