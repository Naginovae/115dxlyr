package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestSeasonShop567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to CN cache")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	if err != nil {
		t.Fatal(err)
	}
	var shop catalog.CeraShop
	var g catalog.Gameplay
	m, err := loadSeasonShop567(filepath.Join(dir, "season-shop-56715.db"), &shop, &g, tickets, catalog.Starter{Professions: []catalog.Profession{{ID: 0, Job: "[swordman]"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.items) != 160 || len(m.selection) != 86 || len(m.boxes) != 15 || len(g.TimedItems) != 119 || len(shop.Products) != 13 {
		t.Fatal("season data incomplete")
	}
	for id, item := range m.items {
		if len(catalog.SectionTokens(item.Source, "[expiration date]")) > 0 {
			t.Fatal("expiry left", id)
		}
		if item.Stackable {
			if s, e := tickets.StackableScript(id); e != nil || s.Path != item.Source.Path {
				t.Fatal(id, e)
			}
		}
	}
	eq, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	if !testing.Short() {
		seen := map[uint32]bool{}
		for box, plan := range m.selection {
			for _, g := range plan.groups {
				if g.Group != "[avatar]" {
					continue
				}
				for _, row := range g.Rows {
					key := uint32(row[0])
					if seen[key] {
						continue
					}
					seen[key] = true
					item, ok := m.items[key]
					if !ok {
						item, ok = eq.Item(key)
					}
					choices, e := catalog.AvatarOptions(item.Source, m.cases)
					if !ok || e != nil || len(choices) == 0 {
						t.Fatalf("selector %d unresolved avatar %d: %v", box, key, e)
					}
				}
			}
		}
		for _, pool := range m.pools[3:] {
			for _, entry := range pool {
				if seen[entry.Template] {
					continue
				}
				seen[entry.Template] = true
				if _, ok := eq.Item(entry.Template); !ok {
					t.Fatalf("missing grouped avatar %d", entry.Template)
				}
			}
		}
		if len(seen) != 22334 {
			t.Fatal("incomplete avatar sources", len(seen))
		}
	}
	ctx := t.Context()
	s, roleID := shopMedicineStore(t)
	if err = s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.OpenSeasonQuota567(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.EnsureCeraWallet(ctx); err != nil {
		t.Fatal(err)
	}
	balance, err := s.Cera(ctx, roleID, 1000000)
	if err != nil {
		t.Fatal(err)
	}
	role := characters.Role{ID: roleID, Level: 115}
	now := time.Date(2026, 12, 28, 5, 59, 59, 0, time.FixedZone("CN", 28800))
	serial := 0
	buy := func(id uint32, quantity uint32, failPlacement bool) (characters.Item, error) {
		t.Helper()
		serial++
		p := shop.Products[id]
		q, err := quoteShopProduct(p, quantity)
		if err != nil {
			return characters.Item{}, err
		}
		lo, hi, _ := characters.StackableSlotRange(p.Kind)
		if failPlacement {
			hi = 0
		}
		placement := characters.ItemPlacement{Template: p.ItemID, Stackable: true, SlotMin: lo, SlotMax: hi, StackLimit: p.StackLimit, SeasonQuota: m.quota(id, now)}
		after, grant, err := s.PurchaseShopProduct(ctx, role.ID, q.cera, q.gold, fmt.Sprint("season-", serial), placement, q.units)
		if err == nil {
			if after+q.cera != balance || grant.Template != p.ItemID {
				t.Fatal(id, after, balance, grant)
			}
			balance = after
		} else if stored, e := s.Cera(ctx, role.ID, 0); e != nil || stored != balance {
			t.Fatal("failed checkout debited account", id, stored, e)
		}
		return grant, err
	}
	if _, err = buy(107010, 2, false); err == nil {
		t.Fatal("restricted multi-buy")
	}
	if _, err = buy(107010, 1, true); err == nil {
		t.Fatal("no inventory room")
	}
	prices := []uint32{1000, 10000, 1500, 15000, 49900, 19900, 8000, 1500, 1888, 3888, 2888, 2888, 2027}
	want := map[uint32]map[uint32]uint32{
		107005: {490720605: 10}, 107007: {490720606: 10},
		107008: {490720605: 10, 490720606: 20, 490720618: 1}, 107009: {490720605: 16, 490720606: 32},
		107010: {490720616: 1, 490720617: 1}, 107011: {490720614: 1, 490720615: 1},
	}
	var grouped characters.Item
	for i, price := range prices {
		code := 107004 + uint32(i)
		if shop.Products[code].CeraPrice != price {
			t.Fatal("bad price", code)
		}
		item, e := buy(code, 1, false)
		if e != nil {
			t.Fatal(code, e)
		}
		if code == 107004 {
			grouped = item
			if _, _, e := m.open(s, role, item.Slot, item.Template, 1); e == nil {
				t.Fatal("grouped box without seals")
			}
			continue
		}
		if code == 107006 {
			continue
		}
		_, rows, e := m.open(s, role, item.Slot, item.Template, 1)
		if e != nil || len(rows) != len(m.boxes[item.Template]) {
			t.Fatal(code, rows, e)
		}
		if fixed := want[code]; fixed != nil {
			if len(fixed) != len(rows) {
				t.Fatal(code, rows)
			}
			for _, r := range rows {
				if fixed[r.Template] != r.Count {
					t.Fatal(code, r)
				}
				if r.Template >= 490720614 && r.Template <= 490720617 {
					_, sub, err := m.open(s, role, r.Slot, r.Template, 1)
					if err != nil || len(sub) != 1 || !slices.ContainsFunc(m.boxes[r.Template][0], func(entry catalog.BoosterEntry) bool {
						return entry.Template == sub[0].Template && entry.Count == sub[0].Count
					}) {
						t.Fatal(code, sub, err)
					}
				}
			}
		}
	}
	other, err := s.Create(ctx, "Second", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	role.ID = other.ID
	if _, err = buy(107010, 1, false); !errors.Is(err, characters.ErrSeasonQuota567) {
		t.Fatal("account limit", err)
	}
	now = now.Add(time.Second)
	if _, err = buy(107010, 1, false); err != nil {
		t.Fatal("after CN weekly reset", err)
	}
	if _, err = buy(107012, 1, false); !errors.Is(err, characters.ErrSeasonQuota567) {
		t.Fatal("total limit", err)
	}
	role.ID = roleID
	for _, id := range []uint32{490720641, 490720679, 490720891, 490720892} {
		it, err := s.CollectStackable(ctx, role.ID, fmt.Sprint("selector-", id), id, 0, [2]uint16{65, 120})
		if err != nil {
			t.Fatal(err)
		}
		group := m.selection[id].groups[0]
		first := uint32(group.Rows[0][0])
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, it.Slot)
		p[2], p[6], p[7] = 1, group.Category, group.Subcategory
		binary.LittleEndian.PutUint32(p[8:], first)
		if id == 490720679 {
			bad := role
			bad.Profession = 17
			if _, _, err = m.openSelection(s, bad, id, p, eq); err == nil {
				t.Fatal("wrong job accepted")
			}
		}
		_, rows, err := m.openSelection(s, role, id, p, eq)
		if err != nil || len(rows) != 1 || rows[0].Template != first {
			t.Fatal(id, rows, err)
		}
		if id == 490720891 || id == 490720892 {
			if rows[0].Slot < 289 || rows[0].Slot > 360 {
				t.Fatal("emblem slot", rows[0])
			}
		} else if !m.hasSelection(first) {
			t.Fatal("nested selector not registered", first)
		}
	}
	// Restrict each draw to one sourced pool to avoid a probability-dependent test.
	for i, rate := range m.rates {
		draw := *m
		draw.rates = []catalog.BoosterEntry{rate}
		draw.pools = slices.Clone(m.pools)
		draw.pools[i] = draw.pools[i][:1]
		_, rows, e := draw.open(s, role, grouped.Slot, grouped.Template, 1)
		if e != nil || len(rows) != 1 || rows[0].Template != draw.pools[i][0].Template {
			t.Fatal(i, rows, e)
		}
		all, e := s.Items(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		if i >= 3 {
			if it, ok := findSlotItem(all, 1, rows[0].Slot); !ok || it.Template != rows[0].Template {
				t.Fatal("avatar not in space 1", rows)
			}
			continue
		}
		row := rows[0]
		plan := m.selection[row.Template]
		choice := plan.groups[0]
		if choice.Group != "[avatar]" {
			continue
		}
		job := catalog.SectionTokens(m.items[row.Template].Source, "[usable job]")[0].Text
		if job != "[all]" {
			m.jobs[0] = job
		}
		ids := choice.Rows
		if plan.mode == 1 {
			ids = ids[:1]
		}
		p := make([]byte, (8+4*len(ids)+1+5*len(ids)+2+7)&^7)
		binary.LittleEndian.PutUint16(p, row.Slot)
		p[2] = 1
		p[6] = choice.Category
		p[7] = choice.Subcategory
		j := 8 + 4*len(ids)
		p[j] = byte(len(ids))
		for k, v := range ids {
			id := uint32(v[0])
			av, ok := m.items[id]
			if !ok {
				av, ok = eq.Item(id)
			}
			opts, e := catalog.AvatarOptions(av.Source, m.cases)
			if !ok || e != nil || len(opts) == 0 {
				t.Fatal("options", id, e)
			}
			binary.LittleEndian.PutUint32(p[8+4*k:], id)
			binary.LittleEndian.PutUint32(p[j+1+5*k:], id)
			p[j+5+5*k] = byte(opts[0])
		}
		p[8] ^= 0x40
		if _, _, e := m.openSelection(s, role, row.Template, p, eq); e == nil {
			t.Fatal("forged selector")
		}
		p[8] ^= 0x40
		if _, out, e := m.openSelection(s, role, row.Template, p, eq); e != nil || len(out) != len(ids) {
			t.Fatal("selector", row.Template, len(out), e)
		}
	}
}
