package catalog

import (
	"os"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestTitleEnchantCN(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for the CN title enchant data")
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	e, err := ImportTitleEnchant(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		bead, title uint32
		job         string
		pool        uint16
		count       int
		weight      uint64
		last        byte
	}{
		{490718991, 400330837, "[at swordman]", 10012, 134, 10050, 142},
		{490719061, 400330837, "[at swordman]", 30012, 67, 3350, 71},
		{490719070, 400330846, "[thief]", 30007, 67, 3350, 69},
		{490719599, 400330885, "[imperial knight]", 30018, 13, 650, 13},
		// The only row in 40044 has the native index 2, not 1.
		{490719119, 400330837, "[at swordman]", 40044, 1, 100000, 2},
	} {
		rows := e.pools[tc.pool]
		if len(rows) != tc.count {
			t.Fatalf("pool %d got %d eligible rows", tc.pool, len(rows))
		}
		last, err := pickTitleEnchant(rows, tc.job, func(total uint64) uint64 {
			if total != tc.weight {
				t.Fatalf("pool %d got weight %d", tc.pool, total)
			}
			return total - 1
		})
		if err != nil || last != tc.last {
			t.Fatalf("pool %d last=%d err=%v", tc.pool, last, err)
		}
		pool, index, err := e.Roll(tc.bead, tc.title, tc.job, 115)
		if err != nil || pool != tc.pool || index == 0 || index > tc.last {
			t.Fatalf("bead %d title %d -> %d/%d: %v", tc.bead, tc.title, pool, index, err)
		}
	}
	for _, bad := range []struct {
		bead, title uint32
		job         string
		level       byte
	}{
		{490719061, 400330837, "[swordman]", 115},
		{490719061, 400330837, "", 115},
		{490719061, 400330837, "[all]", 115},
		{490719061, 400330837, "[at swordman]", 0},
		{490719061, 400330706, "[at swordman]", 115},
		{490719061, 100051414, "[at swordman]", 115},
		{490719140, 400330837, "[at swordman]", 115}, // only skill in the pool is 281
		{10014539, 100331226, "[swordman]", 115},     // legacy bead with no matching pool
		{10401346, 400330837, "[at swordman]", 115},
	} {
		if pool, index, err := e.Roll(bad.bead, bad.title, bad.job, bad.level); err == nil || pool != 0 || index != 0 {
			t.Fatalf("invalid enchant %+v returned %d/%d: %v", bad, pool, index, err)
		}
	}
}

func TestTitleEnchantPoolWeights(t *testing.T) {
	number := func(v int32) pvf.Token { return pvf.Token{Type: 0, Value: v} }
	job := func(v string) pvf.Token { return pvf.Token{Type: 6, Text: v} }
	cells := []pvf.Token{
		{Type: 3, Text: "[index]"}, number(30007),
		number(1), number(1), number(0), job("[thief]"), number(4), number(2),
		number(2), number(1), number(99), job("[fighter]"), number(17), number(2),
		number(4), number(2), number(5), job("[fighter]"), number(5), number(2), job("[thief]"), number(6), number(2),
		number(8), number(1), number(88), job("[thief]"), number(256), number(2),
		number(9), number(1), number(2), job("[all]"), number(255), number(1),
		{Type: 3, Text: "[/index]"},
	}
	p, err := parseTitleEnchantPools(cells)
	if err != nil {
		t.Fatal(err)
	}
	for roll, want := range []byte{4, 4, 4, 4, 4, 9, 9} {
		got, err := pickTitleEnchant(p[30007], "[thief]", func(n uint64) uint64 {
			if n != 7 {
				t.Fatalf("wrong weight %d", n)
			}
			return uint64(roll)
		})
		if err != nil || got != want {
			t.Fatalf("roll=%d index=%d err=%v", roll, got, err)
		}
	}
	if _, err := pickTitleEnchant(p[1], "[thief]", func(uint64) uint64 { t.Fatal("empty pool drew"); return 0 }); err == nil {
		t.Fatal("missing pool accepted")
	}
	for _, bad := range [][]pvf.Token{nil, cells[:1], cells[:len(cells)-1], append(cells, cells...)} {
		if _, err := parseTitleEnchantPools(bad); err == nil {
			t.Fatal("invalid title pool accepted")
		}
	}
}

func TestTitleEnchantEligibility(t *testing.T) {
	bead := []pvf.Token{
		{Type: 3, Text: "[stackable type]"}, {Type: 6, Text: "[auto enchant]"}, {},
		{Type: 3, Text: "[minimum level]"}, {Value: 30},
		{Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[thief]"},
		{Type: 3, Text: "[random title enchant]"}, {Value: 30007},
		{Type: 3, Text: "[bead limited usable item]"}, {Value: 42}, {Value: 43},
		{Type: 3, Text: "[expiration date]"}, {Type: 6, Text: "2026-06-25 06:00:00"},
	}
	title := []pvf.Token{{Type: 3, Text: "[equipment type]"}, {Type: 6, Text: "[title name]"}, {Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[all]"}}
	deadline := time.Date(2026, 6, 24, 22, 0, 0, 0, time.UTC)
	before := deadline.Add(-time.Second)
	if id, err := titleEnchantPool(bead, title, 43, "[thief]", 30, before); err != nil || id != 30007 {
		t.Fatal(id, err)
	}
	if _, err := titleEnchantPool(bead, title, 43, "[thief]", 30, deadline); err == nil {
		t.Fatal("expired bead")
	}
	if _, err := titleEnchantPool(bead, title, 43, "[thief]", 29, before); err == nil {
		t.Fatal("under-level character")
	}
	if _, err := titleEnchantPool(bead, title, 43, "[mage]", 30, before); err == nil {
		t.Fatal("wrong bead job")
	}
	if _, err := titleEnchantPool(bead, title, 44, "[thief]", 30, before); err == nil {
		t.Fatal("unlisted title")
	}
	if _, err := titleEnchantPool(bead[:9], title, 43, "[thief]", 30, before); err == nil {
		t.Fatal("missing whitelist")
	}
	bead[1].Text = "[enchant waste]"
	if _, err := titleEnchantPool(bead, title, 43, "[thief]", 30, before); err == nil {
		t.Fatal("normal enchant bead")
	}
}
