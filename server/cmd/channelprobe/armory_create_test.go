package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestArmoryCreateCatalogCN(t *testing.T) {
	a := openArmoryTestCatalog(t)
	if len(a.creation) != 167 {
		t.Fatalf("got %d armory recipes", len(a.creation))
	}
	stones := 0
	for template, recipe := range a.creation {
		eq, ok := a.equipment.Item(template)
		if !ok {
			t.Errorf("missing equipment %d", template)
			continue
		}
		slot := armoryCreateSlot(eq, recipe.stone)
		if slot < 14 || slot == 24 || slot > 25 || len(recipe.payments) != 2 {
			t.Errorf("invalid creation item %d, kind %s, slot %d", template, eq.Kind, slot)
			continue
		}
		if recipe.stone {
			stones++
		}
		for _, method := range []int32{1, 2} {
			req := gamewire.ArmoryRequest{MaterialGroup: method, Choices: []gamewire.ArmoryChoice{{BodySlot: slot, Target: template}}}
			plan, err := a.planCreation(req, map[uint32]uint32{template: 1})
			if err != nil || len(plan.Creations) != 1 || plan.Creations[0].Template != template || (plan.Gold != 0) != (method == 1) || (method == 2 && len(plan.Materials) == 0) {
				t.Fatalf("recipe %d method %d: %+v %v", template, method, plan, err)
			}
		}
	}
	if stones != 102 {
		t.Fatalf("got %d fusion recipes", stones)
	}
}

func armoryCreateBody(group uint32, targets map[uint16]uint32) []byte {
	b := make([]byte, 64)
	binary.LittleEndian.PutUint32(b[1:], group)
	for slot := uint16(14); slot <= 25; slot++ {
		id, ok := targets[slot]
		if !ok {
			id = math.MaxUint32
		}
		binary.LittleEndian.PutUint32(b[5+4*(slot-14):], id)
	}
	return b
}

func TestArmoryCreatePaymentsCN(t *testing.T) {
	a := openArmoryTestCatalog(t)
	s, r := soloStore(t)
	ctx := t.Context()
	const coat, ear, stone = 100051317, 100391055, 100051322
	a.initial = []characters.ArmoryCredit{{Template: coat, Count: 1, Maximum: 5}, {Template: ear, Count: 1, Maximum: 5}, {Template: stone, Count: 1, Maximum: 5}}
	req := armoryCreateBody(1, map[uint16]uint32{14: coat, 25: ear})
	for _, bad := range [][]byte{
		armoryCreateBody(1, map[uint16]uint32{15: coat}),
		armoryCreateBody(1, map[uint16]uint32{16: stone}),
		armoryCreateBody(3, map[uint16]uint32{14: coat}),
		armoryCreateBody(1, map[uint16]uint32{14: 100051304}),
	} {
		if ack, err := a.createEquipment(s, r, "create", bad, true); err == nil || ack[0] != 0 {
			t.Fatal("accepted invalid request")
		}
	}
	if _, err := a.createEquipment(s, r, "create", req, false); err == nil {
		t.Fatal("accepted outside town")
	}
	if _, err := a.createEquipment(s, r, "create", req, true); err == nil || !strings.Contains(armoryCreateNotice(err), "金币不足") {
		t.Fatal(err)
	}
	if _, err := s.CollectGold(ctx, r.ID, "armory-create-gold", 60000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectStackableCount(ctx, r.ID, "armory-create-soul", 10361513, 1, 1, [2]uint16{180, 200}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.createEquipment(s, r, "create", req, true); err == nil || !strings.Contains(armoryCreateNotice(err), "还缺 1") {
		t.Fatal(err)
	}
	if gold, err := s.Gold(ctx, r.ID); err != nil || gold != 60000 {
		t.Fatal(gold, err)
	}
	if _, err := s.CollectStackableCount(ctx, r.ID, "armory-create-soul-2", 10361513, 1, 1, [2]uint16{180, 200}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if ack, err := a.createEquipment(s, r, "create", req, true); err != nil || len(ack) != 16 || ack[0] != 1 {
			t.Fatal(ack, err)
		}
	}
	if gold, err := s.Gold(ctx, r.ID); err != nil || gold != 0 {
		t.Fatal(gold, err)
	}
	if _, err := a.createEquipment(s, r, "create2", req, true); err == nil || !strings.Contains(armoryCreateNotice(err), "库存") && !strings.Contains(armoryCreateNotice(err), "缺少目标装备") {
		t.Fatal(err)
	}
	second := armoryCreateBody(2, map[uint16]uint32{14: stone})
	if _, err := s.CollectStackableCount(ctx, r.ID, "armory-create-fragments", 10401346, 6, 999, [2]uint16{180, 200}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.createEquipment(s, r, "create", second, true); err == nil {
		t.Fatal("conflicting replay accepted")
	}
	if _, err := a.createEquipment(s, r, "create2", second, true); err != nil {
		t.Fatal(err)
	}
	items, err := s.Items(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	created := 0
	for _, it := range items {
		switch it.Template {
		case coat, ear, stone:
			created++
			if it.Space != 0 || it.Slot < 9 || it.Slot > 64 || len(it.State) != 212 || it.State[123] != 0x80 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template ||
				binary.LittleEndian.Uint16(it.State[0:]) != it.Slot || it.Template == coat && it.Durability != 60 {
				t.Fatal(it)
			}
		case 10361513, 10401346:
			t.Fatalf("material not consumed: %v", it)
		}
	}
	if created != 3 {
		t.Fatalf("created %d items", created)
	}
	stock, _, err := s.Armory(ctx, r.ID, a.initial)
	if err != nil || len(stock) != 3 {
		t.Fatal(stock, err)
	}
	for _, row := range stock {
		if row.Count != 0 {
			t.Fatalf("stock not debited: %v", row)
		}
	}
}

func TestArmoryCreateNotice(t *testing.T) {
	if !strings.Contains(armoryCreateNotice(characters.ErrArmoryCreateBagFull), "空间不足") {
		t.Fatal("missing space notice")
	}
	if strings.Contains(armoryCreateNotice(errors.New("sensitive store failure")), "sensitive") {
		t.Fatal("leaked internal error")
	}
}

func TestArmoryCreateMalformedCatalog(t *testing.T) {
	const table = `[{"name":"create cost","children":[{"name":"group","children":[{"name":"item index","values":[5]},{"name":"costs","children":[{"name":"cost","values":[1,103,1,0,30000]}]}]}]}]`
	for i, raw := range []string{
		table,
		strings.Replace(table, "[5]", "[7]", 1),
		strings.Replace(table, "[5]", "[5,5]", 1),
		strings.Replace(table, "103,1", "103", 1),
		strings.Replace(table, "103,1", "103,0", 1),
		strings.Replace(table, "103,1", "null,1", 1),
		strings.Replace(table, "103,1", "103,-1", 1),
		strings.Replace(table, "103,1", "103,4294967296", 1),
	} {
		var rows []armorySection
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			t.Fatal(err)
		}
		got, err := armoryCreateRecipes(rows, map[string][]uint32{"peculiar group": {5}})
		if (i == 0) != (err == nil) {
			t.Fatalf("case %d: %+v %v", i, got, err)
		}
	}
}
