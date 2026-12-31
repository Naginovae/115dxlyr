package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestSlotTicket44(t *testing.T) {
	src := testSelectionSource(t)
	qc, err := catalog.LoadQuests(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{490710140, 490710141, 490710142, 490710146} {
		if slotTicket44(id) {
			t.Fatalf("claimed unrelated ticket %d", id)
		}
	}
	for idx, tc := range []struct {
		template    uint32
		quest       uint16
		level, flag byte
	}{
		{490710143, 649, 60, characters.SlotSupport},
		{490710144, 650, 65, characters.SlotMagicStone},
		{490710145, 2636, 90, characters.SlotEarring},
	} {
		t.Run(fmt.Sprint(tc.template), func(t *testing.T) {
			if !slotTicket44(tc.template) {
				t.Fatal("missing ticket route")
			}
			ctx := t.Context()
			store, id, slot := ceraPackageBuyer(t, tc.template)
			role := characters.Role{ID: id, Level: 115}
			if err := store.OpenQuests(ctx); err != nil {
				t.Fatal(err)
			}
			p := make([]byte, 16)
			binary.LittleEndian.PutUint16(p, slot)
			binary.LittleEndian.PutUint32(p[3:], 0xaabbccdd)
			binary.LittleEndian.PutUint32(p[7:], tc.template)
			use := func(p []byte, town bool) ([]entryPacket, error) {
				return useSlotTicket44(store, role, p, src.tickets, &qc, town)
			}
			reject := func(p []byte, town bool, want error) {
				t.Helper()
				out, err := use(p, town)
				if err == nil || len(out) != 0 || want != nil && !errors.Is(err, want) || slotTicketNotice(err) == "" {
					t.Fatalf("invalid rejection: packets=%v err=%v want=%v", out, err, want)
				}
			}
			reject(p, true, characters.ErrSlotTicketLevel)
			source := qc.Source.Checksum
			if err := store.MarkTutorialComplete(ctx, id, source); err != nil {
				t.Fatal(err)
			}
			level := func(n byte) {
				t.Helper()
				if _, ok, err := store.AddExperience(ctx, id, fmt.Sprint(n), 10, func(uint64) byte { return n }); err != nil || !ok {
					t.Fatalf("set level %d: %v", n, err)
				}
			}
			level(tc.level - 1)
			reject(p, true, characters.ErrSlotTicketLevel)
			level(tc.level)
			reject(p, false, errSlotTicketTown)
			reject(p[:15], true, nil)
			for _, off := range []int{0, 2, 7, 11, 15} {
				bad := bytes.Clone(p)
				bad[off]++
				reject(bad, true, nil)
			}
			if flags, err := store.EquipmentSlotFlags(ctx, id); err != nil || flags != 0 {
				t.Fatalf("invalid unlock %x err=%v", flags, err)
			}
			if qs, err := store.Quests(ctx, id, source); err != nil || len(qs) != 0 {
				t.Fatalf("unexpected quests %v err=%v", qs, err)
			}
			if idx != 0 {
				if err := store.AcceptQuest(ctx, id, tc.quest, source, 1); err != nil {
					t.Fatal(err)
				}
				if idx == 2 {
					if err := store.AbandonQuest(ctx, id, tc.quest, source); err != nil {
						t.Fatal(err)
					}
				}
			}
			wantRow := gamewire.EmptyItemRecord(slot)
			if idx == 1 {
				it, err := store.GrantBagItem(ctx, id, "spare", tc.template, 1, 0, "[etc]")
				if err != nil || it.Slot != slot || it.Quantity != 2 {
					t.Fatalf("stack %v %v", it, err)
				}
				it.Quantity = 1
				wantRow = gamewire.StoredItemRecord(it)
			}
			packets, err := use(p, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(packets) != 2 || packets[0].Kind != 1 || packets[0].ID != 44 || len(packets[0].Body) != 32 || packets[0].Body[0] != 1 || !bytes.Equal(packets[0].Body[1:12], p[:11]) ||
				packets[1].Kind != 0 || packets[1].ID != 14 || !bytes.Equal(packets[1].Body, gamewire.ItemList(0, []gamewire.ItemRecord{wantRow}, false)) {
				t.Fatalf("unexpected reply %v", packets)
			}
			reject(p, true, characters.ErrSlotTicketUsed)
			items, err := store.Items(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if idx == 1 {
				if len(items) != 1 || items[0].Slot != slot || items[0].Template != tc.template || items[0].Quantity != 1 {
					t.Fatalf("remaining stack %v", items)
				}
			} else if len(items) != 0 {
				t.Fatalf("spent ticket still present: %v", items)
			}
			if flags, err := store.EquipmentSlotFlags(ctx, id); err != nil || flags != tc.flag {
				t.Fatalf("flags %x err=%v", flags, err)
			}
			qs, err := store.Quests(ctx, id, source)
			if err != nil || len(qs) != 1 || qs[0] != (characters.QuestState{ID: tc.quest, Status: "completed"}) {
				t.Fatalf("quests %v err=%v", qs, err)
			}
			receipt, err := store.FinishQuest(ctx, id, tc.quest, source, catalog.QuestReward{}, nil)
			if err != nil || receipt.Applied || receipt.Quest != tc.quest || receipt.Level != tc.level || receipt.Total != 20 || receipt.SlotExpansion == nil || int(*receipt.SlotExpansion) != idx {
				t.Fatalf("replay %v err=%v", receipt, err)
			}
		})
	}
}
