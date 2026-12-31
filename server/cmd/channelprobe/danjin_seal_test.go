package main

import (
	"bytes"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"testing"
)

func danjinBatchRequest(slot, material, count uint16) []byte {
	p := make([]byte, 16)
	le := binary.LittleEndian
	le.PutUint16(p[1:], slot)
	le.PutUint32(p[3:], 490711261)
	le.PutUint16(p[7:], material)
	le.PutUint32(p[9:], 490711262)
	le.PutUint16(p[13:], count)
	return p
}

func TestDanjinSealFromShop(t *testing.T) {
	ctx := t.Context()
	s, id := shopMedicineStore(t)
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Cera(ctx, id, 5000); err != nil {
		t.Fatal(err)
	}
	potion := characters.ItemPlacement{Template: 490711260, Stackable: true, SlotMin: 65, SlotMax: 120}
	for _, n := range []uint32{1, 100} {
		if _, _, err := s.PurchaseShopProduct(ctx, id, 100, 0, "test-potion", potion, n,
			characters.ShopBonus{Template: 490711261, Count: n, Kind: "[random upgradable legacy]"},
			characters.ShopBonus{Template: 490711262, Count: n, Kind: "[material]"}); err != nil {
			t.Fatal(err)
		}
	}
	le := binary.LittleEndian
	invoke := func(cmd, seq uint16, req []byte, allowed, ok bool) []entryPacket {
		t.Helper()
		var out []entryPacket
		err := handleDanjinSeal(s, characters.Role{ID: id}, "session", cmd, req, seq, allowed, func(kind byte, op uint16, b []byte) error {
			out = append(out, entryPacket{"test", kind, op, b})
			return nil
		})
		if err != nil || len(out) != 2 || out[0].ID != cmd || out[0].Kind != 1 || out[1].Kind != 0 {
			t.Fatalf("packets %+v: %v", out, err)
		}
		if ok {
			if out[0].Body[0] != 1 || out[1].ID != 14 {
				t.Fatalf("failed to seal %d: %v", seq, out)
			}
		} else if len(out[0].Body) != 16 || out[0].Body[0] != 0 || le.Uint16(out[0].Body[1:]) != 1 || out[1].ID != 12 {
			t.Fatalf("expected refusal %d: %v", seq, out)
		}
		return out
	}
	single := []byte{0, 66, 0, 121, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 0, 0}
	batch := danjinBatchRequest(66, 121, 100)
	invoke(208, 1, single, false, false)                         // in a dungeon or raid
	invoke(1122, 2, danjinBatchRequest(65, 121, 1), true, false) // potion is not the notebook
	invoke(1122, 3, danjinBatchRequest(66, 122, 1), true, false) // wrong key slot
	one := invoke(208, 4, single, true, true)
	ack := one[0].Body
	if len(ack) != 224 || !bytes.Equal(ack[:9], []byte{1, 0, 0, 66, 0, 121, 0, 1, 0}) || le.Uint32(ack[11:]) != 490711263 || le.Uint32(ack[15:]) != 1 {
		t.Fatalf("single reply %x", ack)
	}
	again := invoke(208, 4, single, true, true)
	if !bytes.Equal(again[0].Body, ack) || !bytes.Equal(again[1].Body, one[1].Body) {
		t.Fatal("single replay modified bag")
	}
	out := invoke(1122, 5, batch, true, true)
	ack = out[0].Body
	if len(ack) != 240 || !bytes.Equal(ack[:11], []byte{1, 0, 0, 100, 0, 66, 0, 121, 0, 1, 0}) || le.Uint32(ack[13:]) != 490711263 || le.Uint32(ack[17:]) != 100 || !bytes.Equal(ack[223:], make([]byte, 17)) {
		t.Fatalf("batch reply %x", ack)
	}
	jar := characters.Item{Template: 490711263, Quantity: 101, Slot: 67}
	want := gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.EmptyItemRecord(66), gamewire.EmptyItemRecord(121), gamewire.StoredItemRecord(jar)}, false)
	if !bytes.Equal(out[1].Body, want) {
		t.Fatal("partial or stale batch inventory refresh")
	}
	batch[15] = 0xff // unused padding is not a new transaction
	again = invoke(1122, 5, batch, true, true)
	if !bytes.Equal(again[0].Body, ack) || !bytes.Equal(again[1].Body, want) {
		t.Fatal("batch replay modified bag")
	}
	invoke(1122, 5, danjinBatchRequest(66, 121, 9), true, false)
	items, err := s.Items(ctx, id)
	if err != nil || len(items) != 2 || items[0].Template != 490711260 || items[0].Quantity != 101 || items[1].Template != jar.Template || items[1].Quantity != jar.Quantity {
		t.Fatalf("unexpected final inventory %v, %v", items, err)
	}
}

func TestDanjinSealReusesNotebookSlot(t *testing.T) {
	s, id := shopMedicineStore(t)
	for code, kind := range map[uint32]string{490711261: "[random upgradable legacy]", 490711262: "[material]"} {
		if _, err := s.GrantBagItem(t.Context(), id, kind, code, 1, 0, kind); err != nil {
			t.Fatal(err)
		}
	}
	var refresh []byte
	err := handleDanjinSeal(s, characters.Role{ID: id}, "session", 1122, danjinBatchRequest(65, 121, 1), 0, true, func(kind byte, id uint16, b []byte) error {
		if id == 14 {
			refresh = b
		}
		return nil
	})
	want := gamewire.ItemList(0, []gamewire.ItemRecord{
		gamewire.StoredItemRecord(characters.Item{Slot: 65, Template: 490711263, Quantity: 1}),
		gamewire.EmptyItemRecord(121),
	}, false)
	if err != nil || !bytes.Equal(refresh, want) {
		t.Fatalf("wrong reused slot refresh %x: %v", refresh, err)
	}
}

func TestDanjinSealInvalidRequests(t *testing.T) {
	valid := danjinBatchRequest(65, 121, 1)
	for _, i := range []int{0, 3, 9} {
		p := bytes.Clone(valid)
		p[i] ^= 1
		if _, ok := parseDanjinSeal(1122, p); ok {
			t.Fatalf("accepted field change at %d", i)
		}
	}
	for _, p := range [][]byte{nil, valid[:15], danjinBatchRequest(65, 65, 1), danjinBatchRequest(65, 121, 0), danjinBatchRequest(65, 121, 101)} {
		if _, ok := parseDanjinSeal(1122, p); ok {
			t.Fatalf("accepted %x", p)
		}
	}
}
