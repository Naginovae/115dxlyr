package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func heldSelectionTestSource(t *testing.T) selectionSource {
	t.Helper()
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		dir = os.Getenv("DNF_AUDIT_CATALOG_DIR")
	}
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR for native selector scripts")
	}
	archivePath := filepath.Join(dir, "scripts-conquest.db")
	if _, e := os.Stat(archivePath); os.IsNotExist(e) {
		archivePath = filepath.Join(dir, "scripts.db")
	}
	a, e := pvf.OpenScriptCache(archivePath)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	a.SetPermanentItems(true)
	x, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return selectionSource{db, x, eq}
}
func TestHeldSelectionNative(t *testing.T) {
	src := heldSelectionTestSource(t)
	jobs := map[string]byte{}
	for j := byte(0); j < 18; j++ {
		job, e := src.tickets.SelectionProfessionJob(j)
		if e != nil {
			t.Fatal(e)
		}
		jobs[job] = j
	}
	for _, tc := range []struct {
		id    uint32
		count int
		job   string
		grow  byte
	}{
		{490043200, 132, "[swordman]", 1},
		{490043204, 12, "[swordman]", 1},
		{490043206, 12, "[swordman]", 1},
		{490709029, 1, "[swordman]", 1},
		{490709030, 1, "[demonic swordman]", 0},
		{490719149, 5, "[mage]", 5},
		{490720121, 737, "[swordman]", 1},
	} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			plan, e := src.load(t.Context(), tc.id, 115)
			if e != nil {
				t.Fatal(e)
			}
			total := 0
			seen := map[uint32]bool{}
			for gi, g := range plan.groups {
				for ord := range g.Rows {
					reward, e := src.reward(t.Context(), tc.id, plan, gi, ord)
					if e != nil {
						t.Fatal(e)
					}
					if seen[reward.Template] {
						t.Fatalf("duplicate native reward %d", reward.Template)
					}
					seen[reward.Template] = true
					total++
					if tc.id == 490720121 {
						def, ok := src.equipment.Item(reward.Template)
						if !ok {
							t.Fatal("unresolved")
						}
						j := catalog.SectionTokens(def.Source, "[usable job]")
						gr := catalog.SectionTokens(def.Source, "[useable growtype]")
						if len(j) != 1 || len(gr) != 1 {
							t.Fatal("missing profession")
						}
						role := characters.Role{Profession: jobs[j[0].Text], Growth: byte(gr[0].Value)}
						if e = src.heldSelectionRole(role, tc.id, reward.Template); e != nil {
							t.Fatal("valid growth", e)
						}
						role.Growth = (role.Growth + 1) % 6
						if e = src.heldSelectionRole(role, tc.id, reward.Template); e == nil {
							t.Fatal("wrong growth accepted")
						}
					}
				}
			}
			if total != tc.count {
				t.Fatal("wrong count", total)
			}
			store, id, slot := ceraPackageBuyer(t, tc.id)
			role := characters.Role{ID: id, Level: 115, Profession: jobs[tc.job], Growth: tc.grow}
			// Each target chooses an authored candidate (native first cell).
			g := plan.groups[0]
			chosen := uint32(g.Rows[0][0])
			p := make([]byte, 16)
			binary.LittleEndian.PutUint16(p, slot)
			p[2] = 1
			p[6], p[7] = g.Category, g.Subcategory
			binary.LittleEndian.PutUint32(p[8:], chosen)
			open := func(r characters.Role, b []byte) ([]characters.BoosterGranted, error) {
				_, v, e := openSingleSelection(store, r, tc.id, b, src.index, src.tickets, src.equipment)
				return v, e
			}
			before, e := store.Items(t.Context(), id)
			if e != nil {
				t.Fatal(e)
			}
			for _, off := range []int{0, 2, 6, 7, 8, 15} {
				bad := bytes.Clone(p)
				bad[off] = 255
				if _, e = open(role, bad); e == nil {
					t.Fatal("invalid selection accepted", off)
				}
			}
			if tc.id == 490720121 || tc.id == 490719149 || tc.id == 490709029 || tc.id == 490709030 {
				bad := role
				bad.Profession = jobs["[fighter]"]
				if _, e = open(bad, p); e == nil {
					t.Fatal("wrong profession accepted")
				}
			}
			if tc.id == 490720121 || tc.id == 490719149 {
				bad := role
				bad.Growth = (bad.Growth + 1) % 6
				if _, e = open(bad, p); e == nil {
					t.Fatal("wrong growth accepted")
				}
			}
			after, e := store.Items(t.Context(), id)
			if e != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("invalid request altered inventory", e)
			}
			grants, e := open(role, p)
			if e != nil || len(grants) != 1 || grants[0].Template != chosen || grants[0].Count != 1 {
				t.Fatal("valid native selection", grants, e)
			}
			after, e = store.Items(t.Context(), id)
			if e != nil {
				t.Fatal(e)
			}
			n := 0
			for _, item := range after {
				if item.Template == tc.id {
					t.Fatal("box not consumed")
				}
				if item.Template != chosen {
					continue
				}
				n++
				switch tc.id {
				case 490043200, 490720121:
					if item.Space != 0 || item.Slot < 9 || item.Slot > 64 || len(item.State) != 212 || item.State[187]&2 == 0 || (item.State[123]&128 != 0) != (tc.id == 490043200) {
						t.Fatal("incorrect native equipment flags", item)
					}
				case 490043204, 490043206:
					if item.Space != 0 || item.Slot < 9 || item.Slot > 64 {
						t.Fatal("incorrect equipment page")
					}
				case 490709029, 490709030:
					if item.Space != 1 {
						t.Fatal("incorrect avatar page")
					}
				case 490719149:
					if item.Quantity != 1 || item.Space != 0 {
						t.Fatal("incorrect stackable page")
					}
				}
			}
			if n != 1 {
				t.Fatal("reward not exactly one instance", n)
			}
			if _, e = open(role, p); e == nil {
				t.Fatal("replay of depleted box accepted")
			}
		})
	}
}

func TestHeldFixedAvatarNativeOptions(t *testing.T) {
	src := heldSelectionTestSource(t)
	for _, id := range []uint32{490709029, 490709030} {
		store, roleID, slot := ceraPackageBuyer(t, id)
		role := characters.Role{ID: roleID, Level: 115, Profession: 0, Growth: 1}
		box, ok := src.tickets.StackableDef(id)
		if !ok {
			t.Fatal("missing native avatar box")
		}
		plan, e := src.load(t.Context(), id, 115)
		if e != nil {
			t.Fatal(e)
		}
		chosen := uint32(plan.groups[0].Rows[0][0])
		p := make([]byte, 24)
		binary.LittleEndian.PutUint16(p, slot)
		p[2] = 1
		binary.LittleEndian.PutUint32(p[8:], chosen)
		p[12] = 1
		binary.LittleEndian.PutUint32(p[13:], chosen)
		if !isSingleSelection(p, box, true) {
			t.Fatal("explicit fixed avatar option not routed")
		}
		before, _ := store.Items(t.Context(), roleID)
		for _, offset := range []int{12, 13, 17, 18, 23} {
			bad := bytes.Clone(p)
			bad[offset] = 255
			if _, _, e = openSingleSelection(store, role, id, bad, src.index, src.tickets, src.equipment); e == nil {
				t.Fatal("malformed avatar accepted", offset)
			}
		}
		after, _ := store.Items(t.Context(), roleID)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("invalid option consumed box")
		}
		_, got, e := openSingleSelection(store, role, id, p, src.index, src.tickets, src.equipment)
		if e != nil || len(got) != 1 || got[0].Template != chosen {
			t.Fatal("explicit fixed option", got, e)
		}
	}
}
