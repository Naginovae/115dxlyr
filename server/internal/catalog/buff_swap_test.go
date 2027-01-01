package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestBuffSwapRealCatalog(t *testing.T) {
	path := os.Getenv("DNF_TEST_BUFF_PVF")
	if path == "" {
		t.Skip("target catalog required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	c, e := ImportBuffSwap(a)
	if e != nil {
		t.Fatal(e)
	}
	if !c.Supports("[swordman]", 1, 38) || !c.Supports("[swordman]", 2, 18) || !c.Supports("[swordman]", 3, 40) || c.Supports("[swordman]", 2, 38) || !c.Locked("[swordman]", 1, 3, 38, "[hair avatar]") {
		t.Fatal("native buff rules mismatch")
	}
	t.Logf("%d branches and %d lock blocks", len(c.Branches), len(c.locks))
}
