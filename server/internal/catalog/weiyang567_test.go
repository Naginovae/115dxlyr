package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestActualWeiyangCatalog567(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := ImportWeiyangCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Routes) != 656 {
		t.Fatal(len(c.Routes))
	}
	v := c.Routes[490015175]
	if v.Dungeon != 400000187 || v.Floor != 1 || v.Options != 2 || v.MinimumLevel != 100 || v.PartyLimit != 1 {
		t.Fatal(v)
	}
	t.Logf("%d actual source routes", len(c.Routes))
}
