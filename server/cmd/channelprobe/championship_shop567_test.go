package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestChampionship567CapturedBuy(t *testing.T) {
	raw, _ := hex.DecodeString("5e7c351d01000000588ad717db8ad7172400000000000000")
	if !isChampionshipShop567(raw) {
		t.Fatal("missed 17:05:43 shop request")
	}
	if _, e := characters.DecodeBuyRequest(raw); e == nil {
		t.Fatal("leaked buy to ordinary NPC")
	}
	for _, i := range []int{4, 8, 12, 16, 23} {
		bad := bytes.Clone(raw)
		bad[i] ^= 1
		if _, e := characters.DecodeChampionshipBuy567(bad); e == nil {
			t.Fatal("malformed request", i)
		}
	}
	base, overlay := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || overlay == "" {
		t.Skip("requires original CN script cache and 56.7.15 events")
	}
	testItemLifetimeMode(t, true)
	a, e := pvf.OpenScriptCache(base)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	b, e := pvf.OpenInspectionCache(overlay)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	b.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	boxes := map[uint32]catalog.Item{}
	if e = catalog.BindActivities567(b, &catalog.Gameplay{Items: map[uint32]catalog.Item{}}, tickets, boxes); e != nil {
		t.Fatal(e)
	}
	ids := []uint32{490044510, 490044746, 490044747, 490044748, 490044749, 490044750, 490044751, 490044752, 490044753, 490044754, 490044776, 490044777}
	costs := []uint32{0, 200, 100, 80, 80, 50, 50, 200, 250, 150, 10, 10}
	for slot, id := range ids {
		it, limit, e := tickets.ChampionshipOffer567(uint32(slot), id)
		if e != nil {
			t.Fatal(e)
		}
		if slot == 0 {
			if it.Price != 100000 || it.Kind != "[material]" || len(it.PurchaseMaterials) != 0 || limit != 0 {
				t.Fatal(it)
			}
		} else if it.Price != 0 || len(it.PurchaseMaterials) != 1 || it.PurchaseMaterials[0].Template != ids[0] || it.PurchaseMaterials[0].Amount != costs[slot] || slot == 1 && limit != 5 || slot > 1 && limit != 2 {
			t.Fatal(slot, it, limit)
		}
	}
	if _, _, e := tickets.ChampionshipOffer567(10, ids[1]); e == nil {
		t.Fatal("accepted slot mismatch")
	}
	ctx := t.Context()
	now := time.Date(2026, 12, 30, 17, 5, 43, 0, cnTime567)
	t.Run("selectors", func(t *testing.T) {
		eq, e := catalog.NewPVFEquipmentLookup(a)
		if e != nil {
			t.Fatal(e)
		}
		h, e := loadHistoryChoices567(nil, nil, tickets, eq, catalog.Starter{}, nil)
		if e != nil {
			t.Fatal(e)
		}
		h.jobs[0] = "[swordman]"
		c := catalog.AvatarBoxes{Items: map[uint32]catalog.AvatarChoiceItem{}}
		g := catalog.Gameplay{}
		if e = bindChampionshipAvatars567(c, h, b, &g); e != nil {
			t.Fatal(e)
		}
		end := 4
		if _, present := b.FindFile("equipment/character/swordman/avatar/weapon/chn_401600166.equ"); present {
			if len(c.Items) != 42 || len(g.Items) != 42 || len(h.plans) != 3 {
				t.Fatal(len(c.Items), len(g.Items), len(h.plans))
			}
			end = 7
		}
		t.Log("registered avatar choices", len(c.Items))
		prev := itemByTemplate
		itemByTemplate = eq.Item
		t.Cleanup(func() { itemByTemplate = prev })
		for _, id := range ids[1:end] {
			if e = h.add(id); e != nil {
				t.Fatal(e)
			}
			var total int
			for _, g := range h.plans[id].groups {
				for _, row := range g.Rows {
					total++
					if _, _, e = h.reward(row); e != nil {
						t.Fatal(id, row, e)
					}
				}
			}
			if total != map[uint32]int{490044746: 144, 490044747: 18, 490044748: 17, 490044749: 16, 490044750: 16, 490044751: 16}[id] {
				t.Fatal("incomplete selection list", id, total)
			}
			st, role, slot := ceraPackageBuyer(t, id)
			r := characters.Role{ID: role, Level: 115, Profession: 0}
			g := h.plans[id].groups[0]
			item := uint32(g.Rows[0][0])
			_, opts, e := h.reward(g.Rows[0])
			if e != nil || len(opts) == 0 {
				t.Fatal(id, e)
			}
			req := avatarRequest567(slot, g.Category, []uint32{item}, true)
			req[7] = g.Subcategory
			req[17] = byte(opts[0])
			_, grants, e := h.open(st, r, id, req)
			if e != nil || len(grants) != 1 {
				t.Fatal(id, e, grants)
			}
			if _, _, e = h.open(st, r, id, req); e == nil {
				t.Fatal("reopened selector", id)
			}
			part, ok := avatarPartIndex(item)
			if !ok || grants[0].Template != item {
				t.Fatal("missing avatar equipment registration", id, item)
			}
			worn, e := st.SwapEquipmentSlots(ctx, role, 1, grants[0].Slot, 3, uint16(part), item, 0)
			if e != nil || worn.SourceMoved.Space != 3 || worn.SourceMoved.Slot != uint16(part) || worn.SourceMoved.Template != item {
				t.Fatal("cannot equip selected avatar", id, item, e)
			}
		}
	})
	t.Run("fixed-boxes", func(t *testing.T) {
		for id, want := range map[uint32]uint32{490044753: 821, 490044754: 490700411, 490044776: 490044755, 490044777: 490044756} {
			store, role, slot := ceraPackageBuyer(t, id)
			r := characters.Role{ID: role, Level: 115}
			_, granted, e := openActivityBox(store, r, slot, 1, boxes[id], tickets)
			if e != nil || len(granted) != 1 {
				t.Fatalf("open %d: %v %+v", id, e, granted)
			}
			rows, e := store.Items(ctx, role)
			if e != nil || len(rows) != 1 || rows[0].Template != want || rows[0].Quantity != 1 {
				t.Fatalf("exchange %d: %v %+v", id, e, rows)
			}
			if _, _, e := openActivityBox(store, r, slot, 1, boxes[id], tickets); e == nil {
				t.Fatal("reopened", id)
			}
		}
	})
	t.Run("ticket-and-exchanges", func(t *testing.T) {
		store, role := cnMailboxFixture(t)
		if e := store.OpenSeasonQuota567(ctx); e != nil {
			t.Fatal(e)
		}
		if e := store.EnableLegacyCera(ctx); e != nil {
			t.Fatal(e)
		}
		if _, e := store.CollectGold(ctx, role.ID, "initial", 2000000); e != nil {
			t.Fatal(e)
		}
		if _, e := store.Cera(ctx, role.ID, 500); e != nil {
			t.Fatal(e)
		}
		var s championshipShopSession567
		packages := map[uint16][]byte{}
		var record map[string]any
		send := func(_ byte, id uint16, p []byte) error { packages[id] = p; return nil }
		log := func(r map[string]any) { record = r }
		buy := func(seq uint16, slot, qty uint32, ok bool) {
			t.Helper()
			clear(packages)
			req := bytes.Clone(raw)
			binary.LittleEndian.PutUint32(req, ids[slot])
			binary.LittleEndian.PutUint32(req[4:], qty)
			binary.LittleEndian.PutUint32(req[17:], slot)
			if !s.buy(store, role, tickets, req, seq, true, now, send, log) || len(packages[21]) == 0 || (packages[21][0] == 1) != ok {
				t.Fatal(seq, slot, record)
			}
			if ok && binary.LittleEndian.Uint32(packages[21][13:]) != 500 {
				t.Fatal("cash balance changed")
			}
		}
		buy(1, 0, 1, true)
		saved := bytes.Clone(packages[21])
		buy(1, 0, 1, true)
		if !bytes.Equal(saved, packages[21]) || record["replayed"] != true {
			t.Fatal("duplicate purchase", record)
		}
		buy(1, 0, 2, false)
		buy(2, 0, 1, true)
		buy(3, 0, 19, false)
		if g, e := store.Gold(ctx, role.ID); e != nil || g != 1800000 {
			t.Fatal(g, e)
		}
		buy(4, 10, 1, false)
		buy(5, 0, 18, true)
		buy(6, 10, 2, true)
		notice := packages[1569]
		if len(notice) != 36 || binary.LittleEndian.Uint32(notice[20:]) != ids[10] || binary.LittleEndian.Uint32(notice[24:]) != 2 {
			t.Fatal(notice)
		}
		buy(6, 10, 2, true)
		buy(7, 10, 1, false)
		other, e := store.Create(ctx, "Quota", 0, make([]byte, 10))
		if e != nil {
			t.Fatal(e)
		}
		if !championshipCounts567(store, other.ID, send, log) || !bytes.Equal(packages[707], append([]byte{1}, notice...)) {
			t.Fatal(packages[707], record)
		}
		r := characters.BuyRequest{Template: ids[10], Shop: catalog.ChampionshipShop567, NPC: championshipNPC567, Quantity: 1, PacketType: 36, Slot: 10}
		if _, _, e := store.BuyChampionship567(ctx, other, tickets, r); !errors.Is(e, characters.ErrSeasonQuota567) {
			t.Fatal(e)
		}
		items, e := store.Items(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		if len(items) != 1 || items[0].Template != ids[10] || items[0].Quantity != 2 || items[0].Slot < 65 || items[0].Slot > 120 {
			t.Fatal(items)
		}
		if g, e := store.Gold(ctx, role.ID); e != nil || g != 0 {
			t.Fatal(g, e)
		}
	})
	if save := os.Getenv("DNF_TEST_DECEMBER_567"); save != "" {
		t.Run("reported-save-copy", func(t *testing.T) {
			data, e := os.ReadFile(save)
			if e != nil {
				t.Fatal(e)
			}
			path := filepath.Join(t.TempDir(), "trial.db")
			if e = os.WriteFile(path, data, 0600); e != nil {
				t.Fatal(e)
			}
			store, e := characters.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			role := characters.Role{ID: 3, Level: 115}
			var s championshipShopSession567
			var ack []byte
			send := func(_ byte, id uint16, p []byte) error {
				if id == 21 {
					ack = p
				}
				return nil
			}
			log := func(r map[string]any) {
				if r["error"] != nil {
					t.Error(r)
				}
			}
			for _, seq := range []uint16{144, 144, 145} {
				if !s.buy(store, role, tickets, raw, seq, true, now, send, log) || len(ack) < 17 || ack[0] != 1 || binary.LittleEndian.Uint32(ack[13:]) != 829549 {
					t.Fatal(seq, ack)
				}
			}
			if g, e := store.Gold(ctx, role.ID); e != nil || g != 99800000 {
				t.Fatal(g, e)
			}
			items, e := store.Items(ctx, role.ID)
			if e != nil {
				t.Fatal(e)
			}
			for _, item := range items {
				if item.Template == ids[0] && item.Quantity == 2 && item.Slot >= 121 && item.Slot <= 176 {
					return
				}
			}
			t.Fatal("tickets absent")
		})
	}
}
