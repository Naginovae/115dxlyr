package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestOathMoveCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	cache, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	pvfEquipment, err := catalog.NewPVFEquipmentLookup(cache)
	if err != nil {
		t.Fatal(err)
	}
	gameplay := catalog.Gameplay{Source: cache.Snapshot()}
	oldItem, oldFame := itemByTemplate, fameByTemplate
	defer func() { itemByTemplate, fameByTemplate = oldItem, oldFame }()
	itemByTemplate = pvfEquipment.Item
	fameByTemplate = func(id uint32) (uint32, error) { return gameplay.EquipmentFame(id, pvfEquipment) }

	ctx := t.Context()
	store, role := soloStore(t)
	xp, _, err := store.AddExperience(ctx, role.ID, "oath-level", 1, func(uint64) byte { return role.Level })
	if err != nil {
		t.Fatal(err)
	}

	// Captured C19 from character 214. Recreate only the requested item in a temporary store.
	raw, err := hex.DecodeString("001e00bc01fc05010000000326000000000000000000ffffffff000000000000")
	if err != nil {
		t.Fatal(err)
	}
	move, err := characters.DecodeBagMove(raw)
	if err != nil {
		t.Fatal(err)
	}
	move, ok := normalizeMoveEndpoints(move)
	if !ok || move != (characters.BagMove{FromSpace: 0, FromSlot: 30, FromID: 100401596, Amount: 1, ToSpace: 3, ToSlot: 38}) {
		t.Fatalf("unexpected C19 %+v", move)
	}
	first, err := store.Collect(ctx, role.ID, "oath-first", move.FromID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.MoveBagSlotsWith(ctx, role.ID, first.Slot, move.FromSlot, first.Template, 0, 1, pvfEquipment.Item); err != nil {
		t.Fatal(err)
	}

	swap := func(m characters.BagMove) []characters.Item {
		t.Helper()
		result, err := store.SwapOathEquipment(ctx, role.ID, m.FromSpace, m.FromSlot, m.ToSpace, m.ToSlot, m.FromID, m.ToID, pvfEquipment.Item)
		if err != nil {
			t.Fatalf("move %+v: %v", m, err)
		}
		latest, err := store.Items(ctx, role.ID)
		if err != nil {
			t.Fatal(err)
		}
		src, dst, err := equipmentMoveRecords(result, latest, m.FromSlot, m.ToSlot)
		if err != nil {
			t.Fatal(err)
		}
		if src != gamewire.EmptyItemRecord(m.FromSlot) || binary.LittleEndian.Uint16(dst[:]) != m.ToSlot || binary.LittleEndian.Uint32(dst[2:]) != m.FromID {
			t.Fatalf("move %+v: slot delta %x -> %x", m, src[:6], dst[:6])
		}
		return latest
	}

	var trees [2][]gamewire.Skill
	entry, err := gamewire.UserInfoAddition565(uint16(role.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480}, trees)
	if err != nil {
		t.Fatal(err)
	}
	// Entry sends mode 0 appearance first. Scene-ready and live swaps send
	// mode 1 detail followed by space-3 NOTI14. Check all three wire formats.
	check := func(items []characters.Item, want []uint32, fame uint32) {
		t.Helper()
		if got, missing := wornFame(items); got != fame || len(missing) != 0 {
			t.Fatalf("fame %d, want %d, missing %v", got, fame, missing)
		}
		basic, err := gamewire.UserInfoBasic565WithEquipment(uint16(role.ID), role.Name, role.Profession, role.PackedGrowth(), role.Level, items)
		if err != nil {
			t.Fatal(err)
		}
		count := 195 + int(binary.LittleEndian.Uint32(basic[185:]))
		packets, err := avatarVisualRefreshPackets(role, items, entry, trees, xp)
		if err != nil {
			t.Fatal(err)
		}
		if len(packets) != 2 || packets[0].ID != 2 || packets[1].ID != 14 {
			t.Fatal("missing detail or worn refresh")
		}
		detail, worn := packets[0].Body, packets[1].Body
		if got := binary.LittleEndian.Uint32(detail[26:]); got != fame {
			t.Fatalf("published fame %d, want %d", got, fame)
		}
		rows := detail[gamewire.ActorDetail565EquipmentOffset:]
		if int(basic[count]) != len(want) || int(rows[0]) != len(want) || worn[0] != 3 || int(binary.LittleEndian.Uint16(worn[1:])) != len(want) || len(worn) != 3+212*len(want) {
			t.Fatalf("wrong equipment counts or lengths for %d stones", len(want))
		}
		for i, id := range want {
			slot := byte(38 + i)
			appearance, compact, full := basic[count+1+35*i:], rows[1+134*i:], worn[3+212*i:]
			if appearance[0] != slot || compact[0] != slot || binary.LittleEndian.Uint16(full) != uint16(slot) ||
				binary.LittleEndian.Uint32(appearance[1:]) != id || binary.LittleEndian.Uint32(compact[1:]) != id || binary.LittleEndian.Uint32(full[2:]) != id {
				t.Fatalf("slot %d template %d: basic %x, detail %x, worn %x", slot, id, appearance[:5], compact[:5], full[:6])
			}
		}
	}

	latest := swap(move)
	want := []uint32{move.FromID}
	check(latest, want, 1700)
	for slot := uint16(39); slot <= 49; slot++ {
		id := move.FromID
		if slot >= 46 {
			id = 100401643
		}
		if slot == 49 {
			id = 100610072
		}
		item, err := store.Collect(ctx, role.ID, fmt.Sprintf("oath-%d", slot), id, 0)
		if err != nil {
			t.Fatal(err)
		}
		latest = swap(characters.BagMove{FromSlot: item.Slot, FromID: id, ToSpace: 3, ToSlot: slot, Amount: 1})
		want = append(want, id)
	}
	check(latest, want, 8*1700+3*2600+5015)
	latest = swap(characters.BagMove{FromSpace: 3, FromSlot: 49, FromID: 100610072, ToSlot: 30, Amount: 1})
	check(latest, want[:11], 8*1700+3*2600)
}
