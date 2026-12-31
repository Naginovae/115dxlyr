package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func odysseyItemFixture(t *testing.T) (*characters.Store, characters.Role) {
	t.Helper()
	s, _ := shopMedicineStore(t)
	role, err := s.Create(t.Context(), "OdysItem", 0, []byte{0, 0, 0, 0, 255, 0, 1, 0, 2, 0, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	return s, role
}

func TestOdysseyItemTimerAndFrame(t *testing.T) {
	s, r := odysseyItemFixture(t)
	ctx := t.Context()
	now := time.Now()
	mem, err := s.GrantBagItem(ctx, r.ID, "memory", 10420563, 1, 0, "[unlimited waste]")
	if err != nil {
		t.Fatal(err)
	}
	use := func(d time.Duration) error {
		it, err := s.UseOdysseyKeepsake(ctx, r.ID, mem.Slot, 10420563, now.Add(d))
		if err == nil && it.Quantity != 1 {
			t.Fatal("journey record consumed")
		}
		return err
	}
	if err := use(0); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(use(30*time.Minute-time.Millisecond), characters.ErrMedicineCooldown) {
		t.Fatal("early use")
	}
	if err := use(30 * time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.SelectOdysseyFrame(ctx, r.ID, true); err == nil {
		t.Fatal("unowned frame")
	}
	if _, err := s.UseOdysseyKeepsake(ctx, r.ID, mem.Slot, 10420562, now); err == nil {
		t.Fatal("wrong slot")
	}
	if p, err := odysseyFrameSnapshot(s, r.ID); len(p) != 0 || err != nil {
		t.Fatal(p, err)
	}
}

func TestOdysseyItemsFromScripts(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		path = filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			t.Skip("set DNF_TEST_SCRIPT_CACHE to scripts-conquest.db")
		}
	}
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
	eq, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	fixed := map[uint32][]uint32{
		10419342: {100991331, 1, 101591087, 1, 10418028, 10, 10418029, 5},
		10419344: {10419743, 2}, 10419345: {10419744, 2}, 10419346: {10418036, 10}, 10419347: {10418035, 10},
		10419348: {100346169, 1}, 10419349: {100354355, 1}, 10419350: {100391259, 1},
		10419351: {10418036, 60}, 10419352: {10418035, 60}, 10419523: {10418036, 100}, 10419524: {10418035, 100},
		10419538: {10401346, 200}, 10419745: {10418028, 5, 10418029, 3}, 10420561: {10420562, 1, 10420563, 1},
	}
	for id := uint32(10417789); id <= 10420561; id++ {
		if !odysseyBox(id) {
			continue
		}
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			s, r := odysseyItemFixture(t)
			ctx := t.Context()
			def, ok := tickets.StackableDef(id)
			if !ok {
				t.Fatal("no script", id)
			}
			box, err := s.GrantBagItem(ctx, r.ID, "test", id, 1, def.StackLimit, def.Kind)
			if err != nil {
				t.Fatal(err)
			}
			want := fixed[id]
			p := make([]byte, 8)
			if def.Kind == "[booster selection]" {
				plan, err := odysseySelections(def.Source)
				if err != nil {
					t.Fatal(err)
				}
				if (id == 10417789 || id >= 10417792 && id <= 10417795) && len(plan.groups) != 71 {
					t.Fatal(len(plan.groups))
				}
				for _, g := range plan.groups {
					for _, row := range g.Rows {
						if _, err := odysseyReward(tickets, eq, g.Group, uint32(row[0]), uint32(row[1])); err != nil {
							t.Fatal(g.Category, g.Subcategory, row, err)
						}
					}
				}
				g := plan.groups[0]
				n := int(plan.mode)
				if n == 0 {
					n = len(g.Rows)
				}
				p = make([]byte, (8+4*n+2+7)&^7)
				p[6], p[7] = g.Category, g.Subcategory
				for k, row := range g.Rows[:n] {
					le.PutUint32(p[8+k*4:], uint32(row[0]))
					want = append(want, uint32(row[0]), uint32(row[1]))
				}
				if id == 10417791 && !reflect.DeepEqual(want, []uint32{10417789, 1, 10417790, 1, 10418028, 30}) {
					t.Fatal(want)
				}
				if id == 10417790 && n != 8 || id == 10417796 && n != 10 {
					t.Fatal(n)
				}
			}
			le.PutUint16(p, box.Slot)
			p[2] = 1
			open := func(p []byte, town bool) ([]characters.BoosterGranted, error) {
				_, result, err := openOdysseyBox(s, r, id, p, tickets, eq, town)
				return result, err
			}
			before, err := s.Items(ctx, r.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = open(p, false); err == nil {
				t.Fatal("out of town")
			}
			bad := append([]byte(nil), p...)
			if len(p) > 8 {
				le.PutUint32(bad[8:], 1)
			} else {
				bad[2] = 2
			}
			if _, err = open(bad, true); err == nil {
				t.Fatal("invalid template or quantity")
			}
			if after, err := s.Items(ctx, r.ID); err != nil || !reflect.DeepEqual(after, before) {
				t.Fatal("rejection changed inventory", err)
			}
			got, err := open(p, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(got)*2 != len(want) {
				t.Fatal(got, want)
			}
			for j, row := range got {
				if row.Template != want[2*j] || row.Count != want[2*j+1] {
					t.Fatal(got, want)
				}
			}
			if _, err = open(p, true); err == nil {
				t.Fatal("reused spent box")
			}
			if id == 10419342 {
				gear, err := s.Items(ctx, r.ID)
				if err != nil {
					t.Fatal(err)
				}
				for j, space := range []byte{characters.CreatureSpace, 1, 0, 0} {
					if row, ok := findSlotItem(gear, space, got[j].Slot); !ok || row.Template != got[j].Template {
						t.Fatal("wrong bag", j)
					}
				}
				if pk, err := creatureSnapshot(gear); err != nil || len(pk) == 0 {
					t.Fatal("pet inventory sync", err)
				}
			}
			if id != 10420561 {
				return
			}
			for j, action := range []uint32{198, 401} {
				req := make([]byte, 80)
				le.PutUint16(req, got[j].Slot)
				le.PutUint32(req[7:], action)
				req[63] = 1
				pk, handled, err := handleOdysseyItem(s, r, 507, req, true, tickets)
				if err != nil || !handled || len(pk) < 2 || pk[0].Body[0] != 1 || pk[len(pk)-1].ID != 14 {
					t.Fatal(pk, handled, err)
				}
			}
			choose := make([]byte, 88)
			le.PutUint32(choose[8:], 20078)
			le.PutUint32(choose[12:], 50000)
			le.PutUint32(choose[16:], 60000)
			if _, ok, err := handleOdysseyItem(s, r, 1565, choose, true, tickets); err != nil || !ok {
				t.Fatal(ok, err)
			}
			pk, err := odysseyFrameSnapshot(s, r.ID)
			if err != nil || len(pk) != 2 || pk[0].ID != 1545 || pk[1].ID != 1546 || le.Uint32(pk[1].Body[1:]) != 20078 {
				t.Fatal(pk, err)
			}
		})
	}
	t.Run("batch-selector", func(t *testing.T) {
		s, r := odysseyItemFixture(t)
		box, err := s.GrantBagItem(t.Context(), r.ID, "batch", 10419741, 2, 0, "[booster selection]")
		if err != nil {
			t.Fatal(err)
		}
		p := make([]byte, 16)
		le.PutUint16(p, box.Slot)
		le.PutUint32(p[2:], 2)
		le.PutUint32(p[8:], 100051398)
		_, got, err := openOdysseyBox(s, r, 10419741, p, tickets, eq, true)
		if err != nil || len(got) != 2 || got[0].Template != 100051398 || got[1].Template != 100051398 || got[0].Slot == got[1].Slot {
			t.Fatal(got, err)
		}
	})
	t.Run("potions", func(t *testing.T) {
		s, r := odysseyItemFixture(t)
		m := shopMedicines{}
		if err := installOdysseyMedicines(&m, tickets); err != nil {
			t.Fatal(err)
		}
		if p := m.fatigue.Items[10419343]; p.Amount != 30 || p.DailyUses != 1 || !p.Village || !p.Dungeon {
			t.Fatal(p)
		}
		ctx := t.Context()
		energy, err := s.GrantBagItem(ctx, r.ID, "energy", 10419343, 2, 0, "[expert town potion]")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err = s.SpendFatigue(ctx, r.ID, "Odyssey-potion", 75); err != nil {
			t.Fatal(err)
		}
		if pk, used, limit, err := m.use507(s, r.ID, shopMedicine507(energy.Slot), catalog.FatiguePotions{}, false); err != nil || used != 45 || limit != 156 || len(pk) != 3 {
			t.Fatal(pk, used, limit, err)
		}
		if _, _, _, err := m.use507(s, r.ID, shopMedicine507(energy.Slot), catalog.FatiguePotions{}, false); err == nil {
			t.Fatal("reused daily fatigue potion")
		}
		for _, id := range []uint32{10418028, 10418029} {
			it, err := s.GrantBagItem(t.Context(), r.ID, fmt.Sprint(id), id, 2, 0, "[waste]")
			if err != nil {
				t.Fatal(err)
			}
			req := shopMedicine44(it.Slot, id)
			now := time.Now()
			if _, _, _, err := m.use44(s, r.ID, req, true, nil, 1, now); err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := m.use44(s, r.ID, req, true, nil, 2, now); !errors.Is(err, characters.ErrMedicineCooldown) {
				t.Fatal(err)
			}
		}
	})
	t.Run("shop-currency", func(t *testing.T) {
		s, r := odysseyItemFixture(t)
		ctx := t.Context()
		for _, id := range []uint32{10418035, 10418036} {
			it, err := s.GrantBagItem(ctx, r.ID, fmt.Sprint(id), id, 100, 0, "[unlimited waste]")
			if err != nil {
				t.Fatal(err)
			}
			p := shopMedicine44(it.Slot, id)
			if _, handled, err := handleOdysseyItem(s, r, 44, p, false, tickets); err == nil || !handled {
				t.Fatal(handled, err)
			}
			if pk, handled, err := handleOdysseyItem(s, r, 44, p, true, tickets); err != nil || !handled || len(pk) != 2 || pk[0].ID != 44 || pk[1].ID != 14 {
				t.Fatal(pk, handled, err)
			}
			items, err := s.Items(ctx, r.ID)
			if err != nil {
				t.Fatal(err)
			}
			if row, ok := findSlotItem(items, 0, it.Slot); !ok || row.Quantity != 100 {
				t.Fatal("opening shop consumed coins")
			}
		}
	})
	t.Run("full-bag", func(t *testing.T) {
		s, r := odysseyItemFixture(t)
		ctx := t.Context()
		// The box frees one slot. After the pet, aura and first potion,
		// the second potion runs out of space. None may be left behind.
		box, err := s.GrantBagItem(ctx, r.ID, "package", 10419342, 1, 0, "[booster]")
		if err != nil {
			t.Fatal(err)
		}
		// Fresh characters have 32 unlocked slots on each normal bag page.
		for j := uint32(0); j < 31; j++ {
			if _, err := s.GrantBagItem(ctx, r.ID, fmt.Sprint(j), 2000+j, 1, 1, "[waste]"); err != nil {
				t.Fatal(j, err)
			}
		}
		before, err := s.Items(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		req := make([]byte, 8)
		le.PutUint16(req, box.Slot)
		req[2] = 1
		if _, _, err := openOdysseyBox(s, r, box.Template, req, tickets, eq, true); err == nil {
			t.Fatal("full inventory accepted")
		}
		after, err := s.Items(ctx, r.ID)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatal("partial reward or lost package", err)
		}
	})
}
