package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestEmber567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("actual 567 source required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportEmber567(a, os.Getenv("DNF_TEST_EMBER_SOURCE"))
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Cards) != 85 || len(r.Routes) != 16 || len(r.Stages) != 12 || r.Fame != 98455 || r.Weekly != 3 {
		t.Fatal("source rules")
	}
	keys := r.EnabledDungeonKeys([]uint32{0, 1, 2, 3, 4, 9, 100, 9999})
	want := []uint32{109138694, 109138695, 109138768, 109138786, 109138785, 109138784}
	if len(keys) != 6 {
		t.Fatal("key source count")
	}
	for i, k := range keys {
		if k.Object != want[i] || k.Equipment != (i == 3 || i == 5) {
			t.Fatal("key passive mapping")
		}
	}
	for i := 0; i < 1000; i++ {
		g := r.RollRoute()
		if len(g.Dungeons) < 4 || len(g.Dungeons) > 5 || g.Dungeons[0] != Ember567Counter {
			t.Fatal("route")
		}
		cs, e := r.RollCards(nil, nil)
		if e != nil || cs[0] == cs[1] || cs[0] == cs[2] || cs[1] == cs[2] {
			t.Fatal("card roll")
		}
	}
}
