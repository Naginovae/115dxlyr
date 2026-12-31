package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestSelection567(t *testing.T) {
	base, path := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE and DNF_TEST_567_CACHE to test CN December selectors")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, err := pvf.OpenScriptCache(base)
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	b, err := pvf.OpenInspectionCache(path)
	check(err)
	defer b.Close()
	b.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	eq, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	for _, tc := range []struct {
		id    uint32
		count int
	}{{490044728, 132}, {490044738, 36}, {490044487, 804}} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			src, err := catalog.ReadScript(b, fmt.Sprintf("stackable/490044001/chn_%d.stk", tc.id))
			if err != nil {
				t.Fatal(err)
			}
			box := catalog.Item{ID: tc.id, Kind: "[booster selection]", MinimumLevel: 1, Stackable: true, Source: src}
			plan, err := parseEquipmentSelection567(box)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, g := range plan.groups {
				for j, r := range g.Rows {
					if _, err := selection567Equipment(eq, tc.id, g, j); err != nil {
						t.Fatal(g.Category, g.Subcategory, j, err)
					}
					p := make([]byte, 16)
					p[2], p[6], p[7] = 1, g.Category, g.Subcategory
					binary.LittleEndian.PutUint32(p[8:], uint32(r[0]))
					group, rows, err := plan.choices(p)
					if err != nil || len(rows) != 1 || rows[0] != j || plan.groups[group].Category != g.Category || plan.groups[group].Subcategory != g.Subcategory {
						t.Fatal("invalid choice", err)
					}
					n++
				}
			}
			if n != tc.count {
				t.Fatal(n)
			}
			t.Logf("%d valid rows", n)
			s, r, slot := ceraPackageBuyer(t, tc.id)
			role := characters.Role{ID: r, Level: 115}
			p := make([]byte, 16)
			binary.LittleEndian.PutUint16(p, slot)
			p[2] = 1
			g := plan.groups[len(plan.groups)-1]
			row := g.Rows[len(g.Rows)-1]
			p[6], p[7] = g.Category, g.Subcategory
			binary.LittleEndian.PutUint32(p[8:], uint32(row[0]))
			open := func() ([]characters.BoosterGranted, error) {
				_, got, err := openSelection567(s, role, p, box, tickets, eq, false)
				return got, err
			}
			p[7] = 4
			if _, err := open(); err == nil {
				t.Fatal("unavailable or empty category accepted")
			}
			p[7] = g.Subcategory
			p[12] = 1
			if _, err := open(); err == nil {
				t.Fatal("invalid padding accepted")
			}
			p[12] = 0
			binary.LittleEndian.PutUint32(p[8:], uint32(plan.groups[0].Rows[0][0]))
			if _, err := open(); err == nil {
				t.Fatal("cross-category choice")
			}
			binary.LittleEndian.PutUint32(p[8:], uint32(row[0]))
			if tc.id == 490044738 {
				var filler characters.Item
				for i := 0; i < 56; i++ {
					got, err := s.Collect(t.Context(), r, fmt.Sprintf("test-filler:%d", i), 100051277, 1)
					if err != nil && err.Error() == "equipment bag full" {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					filler = got
				}
				if _, err = open(); err == nil || err.Error() != "equipment bag full" {
					t.Fatal("expected full inventory failure", err)
				}
				_, err = s.Discard(t.Context(), r, characters.DiscardRequest{Reason: 1, Slot: filler.Slot, Template: filler.Template, Count: 1})
				if err != nil {
					t.Fatal(err)
				}
				// The immediate retry below must retain the original box and have
				// no cooldown from the rolled-back transaction.
			}
			got, err := open()
			if err != nil || len(got) != 1 || got[0].Template != uint32(row[0]) || got[0].Count != 1 {
				t.Fatal(got, err)
			}
			if _, err = open(); err == nil {
				t.Fatal("replayed selection")
			}
			all, err := s.Items(t.Context(), r)
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, v := range all {
				if v.Template == box.ID {
					t.Fatal("box not consumed")
				}
				if v.Template != got[0].Template {
					continue
				}
				if v.Space != 0 || v.Slot != got[0].Slot || len(v.State) != 212 || v.State[187]&2 == 0 || (v.State[123]&0x80 != 0) != (tc.id != 490044487) {
					t.Fatal("incorrect equipment flags", v)
				}
				found++
			}
			if found != 1 {
				t.Fatal("unexpected equipment count", found)
			}
		})
	}
}
