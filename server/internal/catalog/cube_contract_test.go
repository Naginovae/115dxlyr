package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestCubeContractActualSource(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := ImportCubeContract(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Choices) != 6 || c.Cooldown != 15000 || c.DungeonChanges != 1 {
		t.Fatal(c)
	}
	for i, id := range []uint32{3033, 3034, 3035, 3036, 3037, 3262} {
		v, ok := c.Choice(byte(i))
		if !ok || v.Material != id || v.Count != 1 || v.Interval != 30000 || v.Duration < 30000 {
			t.Fatal(v, ok)
		}
	}
}
