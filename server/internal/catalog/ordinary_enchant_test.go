package catalog

import (
	"fmt"
	"os"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestOrdinaryEnchantCN(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for the CN enchantment data")
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	equipment, err := NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	e, err := ImportOrdinaryEnchant(a, equipment)
	if err != nil {
		t.Fatal(err)
	}
	if !e.IsBead(2600295) || e.IsBead(3601) || e.IsBead(490719061) || e.IsBead(0) ||
		!e.IsTitle(400330837) || e.IsTitle(100051414) {
		t.Fatal("wrong enchantment channel")
	}
	for _, tt := range []struct {
		bead, target, card uint32
		tier               byte
	}{
		{2600295, 100051414, 3601, 0},        // coat
		{2600295, 29016, 3601, 3},            // weapon
		{2601000, 29016, 11000, 0},           // pre-table card
		{10406087, 101001149, 10336596, 0},   // level 110+ weapon
		{490720352, 400330837, 490718059, 0}, // ordinary title card
		{2600295, 400330837, 0, 0},           // wrong equipment type
		{2600295, 29016, 0, 4},               // unknown tier
		{2601000, 29016, 0, 1},               // pre-table card only has tier 0
		{10406087, 29016, 0, 0},              // under-level weapon
		{10316798, 29016, 0, 0},              // missing 10309641
		{490719061, 400330837, 0, 0},         // auto-enchant title bead
		{10158322, 400330837, 0, 0},          // not on the title whitelist
		{3601, 29016, 0, 0},                  // a card is not a bead
		{2600295, 2600295, 0, 0},             // target is not equipment
	} {
		card, err := e.Roll(tt.bead, tt.target, tt.tier, 11, 1, 115, "[at swordman]")
		if card != tt.card || (err != nil) != (tt.card == 0) {
			t.Errorf("%+v => %d: %v", tt, card, err)
		}
	}
	if id, err := e.Roll(10158322, 100331531, 0, 11, 1, 115, "[at swordman]"); err != nil || id == 0 {
		t.Errorf("weighted title bead => %d: %v", id, err)
	}
	for _, growth := range []byte{1, 5} {
		id, err := e.Roll(10325383, 100323407, 0, 3, growth, 115, "[mage]")
		if growth == 5 && (id != 10318069 || err != nil) || growth != 5 && (id != 0 || err == nil) {
			t.Errorf("growth %d => %d: %v", growth, id, err)
		}
	}
	for _, tt := range []struct {
		card uint32
		tier byte
		fame uint32
	}{
		{3601, 0, 69}, {3618, 0, 86}, {3618, 1, 106}, {3618, 5, 106},
		{3677, 0, 69}, {3782, 0, 106}, {0, 0, 0}, {10309641, 0, 0}, {2600295, 0, 0},
	} {
		if actual := e.CardFame(tt.card, tt.tier); actual != tt.fame {
			t.Errorf("%+v: got fame %d", tt, actual)
		}
	}
}

func enchantCells(values ...any) []pvf.Token {
	var out []pvf.Token
	for _, v := range values {
		switch v := v.(type) {
		case int:
			out = append(out, pvf.Token{Value: int32(v)})
		case string:
			if v[0] == '@' {
				out = append(out, pvf.Token{Type: 3, Text: v[1:]})
			} else {
				out = append(out, pvf.Token{Type: 6, Text: v})
			}
		}
	}
	return out
}

func TestOrdinaryEnchantDraw(t *testing.T) {
	const weighted = "@[monster card id drop prob]"
	const uniform = "@[monster card id]"
	for _, tt := range []struct {
		cells []pvf.Token
		want  []uint32
	}{
		{enchantCells(uniform, 101, 102, 102), []uint32{101, 102, 102}},
		{enchantCells(uniform, 101, uniform, 101), []uint32{101}},
		{enchantCells(uniform, 101, weighted, 10, 2, 20, 0, 30, 1, 0, 1, 40, 2), []uint32{10, 10, 30, 40, 40}},
	} {
		for i, want := range tt.want {
			got, err := drawEnchantCard(tt.cells, func(total uint64) uint64 {
				if total != uint64(len(tt.want)) {
					t.Fatalf("weight %d", total)
				}
				return uint64(i)
			})
			if err != nil || got != want {
				t.Fatalf("roll %d => %d, want %d: %v", i, got, want, err)
			}
		}
	}
	for _, bad := range [][]pvf.Token{
		nil, enchantCells(uniform, 0), enchantCells(uniform, 1, weighted, 10),
		enchantCells(weighted, 10, 0), enchantCells(weighted, 10, "bad"),
		enchantCells(uniform, 101, uniform, 102),
	} {
		if got, err := drawEnchantCard(bad, func(uint64) uint64 { t.Fatal("unexpected draw"); return 0 }); got != 0 || err == nil {
			t.Fatalf("accepted invalid card pool %+v", bad)
		}
	}
}

func TestOrdinaryEnchantCard(t *testing.T) {
	base := enchantCells("@[string data]", "a.img", "[weapon]", "@[/string data]")
	table := enchantCells("@[enchant table]", "@[enchant index]", 2, "@[fame table]", "enchant", 8, "@[/enchant index]", "@[enchant index]", 4, "@[fame table]", "enchant", 12, "@[/enchant index]", "@[/enchant table]", "@[add fame value]", 3)
	c, err := parseOrdinaryEnchantCard(append(base, table...))
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(k fameKey) (uint32, error) { return uint32(k.index), nil }
	for tier, want := range []uint32{8, 8, 8, 8, 12, 12} {
		if got := c.fame(byte(tier), resolve); got != want {
			t.Fatalf("tier %d => %d", tier, got)
		}
	}
	if got := c.fame(2, func(fameKey) (uint32, error) { return 0, fmt.Errorf("missing") }); got != 3 {
		t.Fatalf("flat fame %d", got)
	}
	for _, bad := range [][]pvf.Token{
		nil, table, base, append(base, table[:len(table)-3]...), append(base, table[:7]...),
		append(base, append(table, table...)...), append(base, enchantCells("@[enchant]", "@[/enchant]")...),
		append(base, enchantCells("@[enchant table]", "@[enchant index]", 256, "@[/enchant index]", "@[/enchant table]")...),
	} {
		if _, err := parseOrdinaryEnchantCard(bad); err == nil {
			t.Fatalf("accepted invalid enchantment table %+v", bad)
		}
	}
}

func TestOrdinaryEnchantRestrictions(t *testing.T) {
	target := Item{ID: 99, Kind: "[weapon]", Source: Script{Cells: enchantCells("@[rarity]", 4, "@[minimum level]", 115)}}
	check := func(cells []pvf.Token) error {
		return checkEnchantBead(cells, target, 11, 1, 115, "[at swordman]", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	}
	valid := enchantCells("@[usable job]", "[at swordman]", "@[minimum level]", 115, "@[possible job and grow type]", 11, -1, "@[bead limited usable item]", 10, 99, "@[check usable itemlevel]", 100, 115)
	if err := check(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]pvf.Token{
		enchantCells("@[usable job]", "[fighter]"), enchantCells("@[minimum level]", 116),
		enchantCells("@[possible job and grow type]", 11, 2), enchantCells("@[possible job and grow type]", "[fighter]", -1),
		enchantCells("@[unable use rarity]", "common", "[Epic]"), enchantCells("@[unable use rarity]", 4),
		enchantCells("@[bead limited usable item]", 1), enchantCells("@[check usable itemlevel]", 100, 114),
		enchantCells("@[expiration date]", "2025-12-10 06:00:00"),
	} {
		if err := check(bad); err == nil {
			t.Fatalf("accepted restricted bead %+v", bad)
		}
	}
	c, err := parseOrdinaryEnchantCard(enchantCells("@[string data]", "[weapon]", "@[enchant]", "@[attack]", 1, "@[/enchant]", "@[unable use rarity]", "rare", "@[possible job and grow type]", 11, 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.allows(target, 0, 11, 1, "[at swordman]"); err != nil {
		t.Fatal(err)
	}
	if err := c.allows(target, 0, 11, 2, "[at swordman]"); err == nil {
		t.Fatal("card growth restriction ignored")
	}
	for _, cells := range [][]pvf.Token{
		enchantCells("@[rarity]", 2),
		enchantCells("@[rarity]", 4, "@[impossible contents]", "gift", "@[impossible contents]", "enchant upgrade"),
	} {
		target.Source.Cells = cells
		if err := c.allows(target, 0, 11, 1, "[at swordman]"); err == nil {
			t.Fatalf("accepted forbidden target %+v", cells)
		}
	}
}
