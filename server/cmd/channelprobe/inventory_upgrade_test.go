package main

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestInventoryUpgradePacketsCNAndLegacy(t *testing.T) {
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "BagCN", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	source, err := store.GrantBagItem(ctx, role.ID, "ticket", 2660298, 4, 100, "[etc]")
	if err != nil {
		t.Fatal(err)
	}
	call := func(command uint16, body []byte, cn56, dungeon bool) []entryPacket {
		t.Helper()
		var out []entryPacket
		send := func(kind byte, id uint16, p []byte) error {
			out = append(out, entryPacket{Kind: kind, ID: id, Body: p})
			return nil
		}
		if !handleInventoryUpgrade(store, role, nil, &catalog.Starter{}, command, body, cn56, dungeon, nil, send, func(map[string]any) {}) {
			t.Fatal("closed session")
		}
		return out
	}
	body := make([]byte, 16)
	binary.LittleEndian.PutUint16(body, source.Slot)
	failure := func(out []entryPacket, code byte) {
		t.Helper()
		if len(out) != 2 || out[0].Kind != 1 || out[0].ID != 422 || len(out[0].Body) != 16 ||
			!bytes.Equal(out[0].Body[:3], []byte{0, code, 0}) || out[1].Kind != 0 || out[1].ID != 12 {
			t.Fatalf("invalid refusal %+v", out)
		}
	}
	failure(call(422, body, true, true), 0x5f)
	body[10] = 1
	failure(call(422, body, true, false), 0x11)
	body[10] = 0
	check := func(out []entryPacket, cmd uint16, slots byte) {
		t.Helper()
		if len(out) != 4 || out[0].Kind != 1 || out[0].ID != cmd || out[0].Body[0] != 1 ||
			out[1].Kind != 0 || out[1].ID != 66 || !bytes.Equal(out[1].Body, []byte{11, 0, slots, 0}) ||
			out[2].ID != 14 || out[3].ID != 13 || !bytes.Equal(out[3].Body[:3], []byte{0, slots, 0}) {
			t.Fatalf("invalid expansion response %+v", out)
		}
	}
	out := call(422, body, true, false)
	check(out, 422, 8)
	if len(out[0].Body) != 16 || !bytes.Equal(out[0].Body[1:], make([]byte, 15)) {
		t.Fatal(out[0])
	}
	use := bytes.Clone(body)
	binary.LittleEndian.PutUint32(use[7:], source.Template)
	check(call(44, use, true, false), 44, 16)
	old := call(422, body[:8], false, false)
	if len(old) != 3 || old[0].ID != 14 || old[1].ID != 13 || old[2].ID != 297 || !bytes.Equal(old[2].Body, []byte{3}) {
		t.Fatal(old)
	}
	failure(call(422, body, true, false), 0x13)
	items, err := store.Items(ctx, role.ID)
	it, ok := findSlotItem(items, 0, source.Slot)
	if err != nil || !ok || it.Quantity != 1 {
		t.Fatal(items, err)
	}
}
