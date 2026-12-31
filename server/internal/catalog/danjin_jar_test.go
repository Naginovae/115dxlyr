package catalog

import (
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestDanjinJarMissingSource(t *testing.T) {
	for _, c := range []*UpgradeTicketCatalog{nil, {}} {
		if _, err := c.DanjinJarPools(); err == nil {
			t.Fatal("missing scripts accepted")
		}
	}
	if _, err := parseDanjinJar(nil); err == nil {
		t.Fatal("empty event accepted")
	}
}

func TestDanjinJarScript(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a local CN script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	script, err := ResolveScript(a, danjinJarScript)
	if err != nil {
		t.Fatal(err)
	}
	pools, err := parseDanjinJar(script.Cells)
	if err != nil {
		t.Fatal(err)
	}
	want := []BoosterEntry{{1, 98600, 1}, {2, 1000, 1}, {3, 400, 1}}
	if !slices.Equal(pools.Grades, want) || len(pools.Goods) != 19 || len(pools.Items[1]) != 30 ||
		len(pools.Items[2]) != 18 || len(pools.Items[3]) != 2 {
		t.Fatalf("unexpected pools %+v", pools)
	}
	if pools.Goods[0] != (BoosterEntry{490711264, 20000, 2}) ||
		!slices.Contains(pools.Items[1], BoosterEntry{490711263, 1000, 3}) ||
		pools.Items[2][0] != (BoosterEntry{490711263, 32000, 10}) ||
		pools.Items[3][0] != (BoosterEntry{490720274, 50000, 1}) {
		t.Fatal("jar items, weights or quantities misplaced")
	}
	// No subset may retain valid odds after a catalog error.
	for _, name := range []string{"missing group", "duplicate grade", "truncated reward", "missing weight"} {
		c := slices.Clone(script.Cells)
		switch name {
		case "missing group":
			c = c[:slices.IndexFunc(c, func(v pvf.Token) bool { return v.Text == "[result item group]" })]
		case "duplicate grade":
			c[4].Text = c[2].Text
		case "truncated reward":
			i := slices.IndexFunc(c, func(v pvf.Token) bool { return v.Text == "[/item list]" })
			c = slices.Delete(c, i-4, i)
		case "missing weight":
			c[3].Value = 0
		}
		if _, err := parseDanjinJar(c); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
