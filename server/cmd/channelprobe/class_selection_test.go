package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestClassSelectionRecordedC160(t *testing.T) {
	src := testSelectionSource(t)
	for _, tc := range []struct {
		box, want  uint32
		request    string
		durability uint16
	}{
		{490043207, 101031192, "5a00010000000002189d050600000000", 48},
		{490043207, 101021079, "5a000100000000029775050600000000", 48},
		{490720458, 2540017, "5400010000000002f1c1260000000000", 0},
		{490719899, 400360045, "44000100000000006d02dd1700000000", 100},
	} {
		t.Run(fmt.Sprint(tc.want), func(t *testing.T) {
			ctx := t.Context()
			p, err := hex.DecodeString(tc.request)
			if err != nil {
				t.Fatal(err)
			}
			wantSlot := binary.LittleEndian.Uint16(p)
			// Build a disposable inventory with the actual captured slot.
			store, id, first := ceraPackageBuyer(t, 810000)
			for slot := first + 1; slot < wantSlot; slot++ {
				if _, err := store.GrantBagItem(ctx, id, fmt.Sprintf("fill-%d", slot), 810000+uint32(slot), 1, 1, "[waste]"); err != nil {
					t.Fatal(err)
				}
			}
			box, err := store.GrantBagItem(ctx, id, "selector", tc.box, 1, 1, "[booster selection]")
			if err != nil || box.Slot != wantSlot {
				t.Fatal("fixture", box, err)
			}
			open := func(b []byte) ([]characters.BoosterGranted, error) {
				_, got, err := openSingleSelection(store, characters.Role{ID: id, Level: 115}, tc.box, b, src.index, src.tickets, src.equipment, true, false)
				return got, err
			}
			before, err := store.Items(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			for _, offset := range []int{0, 2, 6, 7, 12, 15} {
				bad := bytes.Clone(p)
				bad[offset] = 255
				if _, err := open(bad); err == nil {
					t.Fatalf("invalid byte at %d accepted", offset)
				}
			}
			bad := bytes.Clone(p)
			binary.LittleEndian.PutUint32(bad[8:], 2540007) // another grow type
			if _, err := open(bad); err == nil {
				t.Fatal("cross-category item accepted")
			}
			after, err := store.Items(ctx, id)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("rejected selection altered inventory", err)
			}
			got, err := open(p)
			if err != nil || len(got) != 1 || got[0].Count != 1 || got[0].Template != tc.want {
				t.Fatal("selection", got, err)
			}
			after, err = store.Items(ctx, id)
			if err != nil || len(after) != len(before) {
				t.Fatal("inventory", err)
			}
			if _, exists := findSlotItem(after, 0, box.Slot); exists {
				t.Fatal("box not consumed")
			}
			v, ok := findSlotItem(after, 0, got[0].Slot)
			if !ok || v.Template != tc.want || v.Durability != tc.durability {
				t.Fatal("reward", v)
			}
			if tc.durability == 0 {
				if v.Slot < 289 || v.Slot > 360 || v.Quantity != 1 {
					t.Fatal("wrong emblem stack", v)
				}
			} else if v.Slot < 9 || v.Slot > 64 || v.ID <= 0 {
				t.Fatal("wrong equipment page", v)
			}
			if tc.box == 490043207 && (len(v.State) != 212 || v.State[123]&0x80 == 0) {
				t.Fatal("lost bound soul flag", v.State)
			}
			if _, err := open(p); err == nil {
				t.Fatal("replayed depleted box")
			}
		})
	}
}

func TestClassSelectionCatalogRows(t *testing.T) {
	src := testSelectionSource(t)
	for _, box := range []uint32{490043207, 490043329, 490720116, 490720458, 490720297, 490719845, 490720459, 490720382, 490719899, 490719768} {
		t.Run(fmt.Sprint(box), func(t *testing.T) {
			plan, err := src.load(t.Context(), box, 115)
			if err != nil {
				t.Fatal(err)
			}
			total := 0
			for i, g := range plan.groups {
				for j, row := range g.Rows {
					reward, err := src.reward(t.Context(), box, plan, i, j)
					if err != nil || reward.Template != uint32(row[0]) || reward.Count != 1 {
						t.Fatalf("group %d,%d row %d: %v %+v", g.Category, g.Subcategory, row[0], err, reward)
					}
					total++
				}
			}
			if total == 0 || (box == 490043207 || box == 490720458) && len(plan.groups) != 71 {
				t.Fatalf("bad selector shape %d groups, %d choices", len(plan.groups), total)
			}
			t.Logf("%d categories, %d choices", len(plan.groups), total)
		})
	}
}

func TestClassSelectionFullPageRollback(t *testing.T) {
	src := testSelectionSource(t)
	for _, box := range []uint32{490043207, 490720458, 490719899} {
		t.Run(fmt.Sprint(box), func(t *testing.T) {
			ctx := t.Context()
			store, role, slot := ceraPackageBuyer(t, box)
			plan, err := src.load(ctx, box, 115)
			if err != nil {
				t.Fatal(err)
			}
			capacity := 32
			if box == 490720458 {
				capacity = 72
			}
			for i := 0; i < capacity; i++ {
				origin := fmt.Sprintf("filler-%d", i)
				if box == 490720458 {
					_, err = store.GrantBagItem(ctx, role, origin, 900000+uint32(i), 1, 1, "[avatar emblem]")
				} else {
					_, err = store.Collect(ctx, role, origin, 100051277, 1)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			before, err := store.Items(ctx, role)
			if err != nil {
				t.Fatal(err)
			}
			p := make([]byte, 16)
			binary.LittleEndian.PutUint16(p, slot)
			p[2] = 1
			binary.LittleEndian.PutUint32(p[8:], uint32(plan.groups[0].Rows[0][0]))
			_, got, err := openSingleSelection(store, characters.Role{ID: role, Level: 115}, box, p, src.index, src.tickets, src.equipment)
			if err == nil || !strings.Contains(err.Error(), "bag full") || len(got) != 0 {
				t.Fatal("expected full inventory", err, got)
			}
			after, err := store.Items(ctx, role)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("failed delivery changed inventory", err)
			}
		})
	}
}

func TestClassSelectionInvalidScript(t *testing.T) {
	tag := func(text string) pvf.Token { return pvf.Token{Type: 3, Text: text} }
	tokens := []pvf.Token{
		tag("[booster select category]"), {}, {}, tag("[recommend]"), {Value: 1}, {Value: 94},
		tag("[equipment]"), {Value: 95}, {Value: 1}, {Value: 94}, {Value: 1}, tag("[/equipment]"), tag("[/booster select category]"),
	}
	read := func(z []pvf.Token) (catalog.BoxChoice, error) {
		c := classSelector{kind: "[weapon]", width: 5, total: 90}
		g, _, err := c.category(z)
		return g, err
	}
	got, err := read(tokens)
	if err != nil || len(got.Rows) != 2 || got.Rows[0][0] != 95 {
		t.Fatal("recommendation changed available rewards", got, err)
	}
	for i, v := range map[int]pvf.Token{1: {Value: 1}, 4: {Value: 2}, 5: {Value: 97}, 6: tag("[etc]"), 8: {Value: 2}, 11: tag("[/etc]")} {
		bad := slices.Clone(tokens)
		bad[i] = v
		if _, err := read(bad); err == nil {
			t.Fatalf("invalid category at %d accepted", i)
		}
	}
	for i := 0; i < len(tokens); i++ {
		if _, err := read(tokens[:i]); err == nil {
			t.Fatal("truncated category accepted", i)
		}
	}
}
