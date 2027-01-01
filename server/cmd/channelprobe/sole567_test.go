package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"testing"
)

func TestSoleRealPVF567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("requires cache")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	r, e := loadSole567(a, eq)
	if e != nil {
		t.Fatal(e)
	}
	if len(r) != 4 || r[100354181].Quality[0][10404807] != 8 || r[100391142].Create[1][0] != 100000000 || !r[100323675].Options[20108] {
		t.Fatalf("unexpected sole rules %v", r)
	}
	old := soleFameRules567
	defer func() { soleFameRules567 = old }()
	soleFameRules567 = r
	b := make([]byte, 212)
	binary.LittleEndian.PutUint32(b[2:], 100354181)
	b[203] = 100
	it := characters.Item{Template: 100354181, Space: 3, Slot: 23, State: b}
	if got := soleWornFame567(it); got != r[100354181].Fame[100] || got == 0 {
		t.Fatal(got)
	}
	it.Space = 0
	if got := soleWornFame567(it); got != 0 {
		t.Fatal(got)
	}
	t.Logf("four actual sole recipes, %d ring choices; full precision fame %d", len(r[100323675].Options), r[100354181].Fame[100])
}
