package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestNativeUpgradeFame567Reference(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires current scripts")
	}
	a, e := pvf.OpenInspectionCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := LoadNativeUpgradeFame567(a)
	if e != nil {
		t.Fatal(e)
	}
	if c.forge[8] != 13 {
		t.Fatal("wrong current forge mapping")
	}
	g, e := NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	weapon, ok := g.Item(101040834)
	if !ok {
		t.Fatal("missing weapon")
	}
	if v := c.Value(weapon, 19, 3, 8); v != 1656 {
		t.Fatalf("weapon reference fame %d", v)
	}
	armor, ok := g.Item(100051404)
	if !ok {
		t.Fatal("missing armor")
	}
	if v := c.Value(armor, 19, 3, 0); v != 426 {
		t.Fatalf("armor reference fame %d", v)
	}
	if c.Value(armor, 0, 0, 8) != 0 {
		t.Fatal("forging nonweapon counted")
	}
	if c.Value(weapon, 0, 0, 8) <= 0 {
		t.Fatal("missing forge contribution")
	}
}
