package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryChoices567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("need cn-permanent")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	base, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	defer base.Close()
	base.SetPermanentItems(true)
	tix, err := catalog.ImportUpgradeTicketCatalog(base)
	check(err)
	eq, err := catalog.NewPVFEquipmentLookup(base)
	check(err)
	products, err := catalog.LoadHistoryShop567(filepath.Join(dir, "history-shop-56715.json"), tix)
	check(err)
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), base.Snapshot().Checksum)
	check(err)
	m, err := loadSeasonShop567(filepath.Join(dir, "season-shop-56715.db"), &catalog.CeraShop{}, &catalog.Gameplay{}, tix, starter)
	check(err)
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "events-56715.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	p, err := catalog.LoadCharacterPasses567(a)
	check(err)
	passes := map[uint32]*characters.PassPlan567{}
	for k, x := range p {
		passes[k], err = characters.NewPassPlan567(x, tix)
		check(err)
	}
	h, err := loadHistoryChoices567(products, passes, tix, eq, starter, m)
	check(err)
	boost, err := loadHistoryBoosters567(products, tix, eq)
	check(err)
	for _, v := range append(boost.choices(), 490718672, 490718673) {
		check(h.add(v))
	}
	n := 0
	bad := map[string]uint32{}
	for id, plan := range h.plans {
		for _, g := range plan.groups {
			for _, row := range g.Rows {
				reward, _, err := h.reward(row)
				if reward.CreatureKind != "" && !characters.SupportedCreature(reward.Template, reward.CreatureKind) {
					t.Error("missing creature", id, reward.Template)
				}
				if err != nil && len(bad) < 12 {
					bad[err.Error()] = id
				}
				n++
			}
		}
	}
	t.Logf("selectors=%d rows=%d", len(h.plans), n)
	if len(bad) > 0 {
		t.Fatal(bad)
	}
	if len(h.plans) != 558 || n != 36427 {
		t.Fatal("selector coverage changed")
	}
	for id, plan := range h.plans {
		func() {
			g := plan.groups[0]
			s, e := characters.Open(":memory:")
			check(e)
			defer s.Close()
			check(s.OpenGameplay(t.Context()))
			var role characters.Role
			for _, job := range starter.Professions {
				for growth := 1; growth <= 5; growth++ {
					opt := make([]byte, 12)
					opt[4], opt[6] = 255, byte(growth)
					if h.allowed(id, characters.Role{Level: 115, Profession: job.ID, Growth: byte(growth)}) {
						role, e = s.Create(t.Context(), "History", job.ID, opt)
						check(e)
						role.Level = 115
						break
					}
				}
				if role.ID != 0 {
					break
				}
			}
			if role.ID == 0 {
				t.Errorf("no eligible character %d", id)
				return
			}
			box, e := s.GrantBagItem(t.Context(), role.ID, "box", id, 1, 0, "[booster selection]")
			check(e)
			slot := box.Slot
			rows := g.Rows
			if plan.mode != 0 {
				rows = rows[:plan.mode]
			}
			if id == 10408715 {
				rows = [][]int32{g.Rows[0], g.Rows[len(g.Rows)-1]}
			}
			var ids []uint32
			for _, row := range rows {
				ids = append(ids, uint32(row[0]))
			}
			b := avatarRequest567(slot, g.Category, ids, g.Group == "[avatar]")
			b[7] = g.Subcategory
			if g.Group == "[avatar]" {
				for j, row := range rows {
					_, opts, e := h.reward(row)
					check(e)
					b[8+4*len(rows)+1+5*j+4] = byte(opts[0])
				}
			}
			binary.LittleEndian.PutUint32(b[8:], 1)
			if _, _, e := h.open(s, role, id, b); e == nil {
				t.Fatal("unsourced reward")
			}
			binary.LittleEndian.PutUint32(b[8:], ids[0])
			_, grants, err := h.open(s, role, id, b)
			if err != nil || len(grants) != len(rows) {
				t.Error(id, grants, err)
			}
		}()
	}
}
