package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestFrameSkin567CurrentPVF(t *testing.T) {
	path := os.Getenv("FRAME_SKIN_PVF_CACHE")
	if path == "" {
		t.Skip("real PVF cache not specified")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := NewPVFFrameSkinCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	if c.Defaults != [3]uint32{20000, 50000, 60000} || c.RaidDefault != 80000 {
		t.Fatalf("wrong defaults %+v %d", c.Defaults, c.RaidDefault)
	}
	for id, want := range map[uint32]byte{420000040: 0, 470000000: 3, 60000: 2} {
		got, ok := c.Family(id)
		if !ok || got != want {
			t.Fatalf("frame %d family %d/%v", id, got, ok)
		}
	}
	if _, ok := c.Family(101040575); ok {
		t.Fatal("weapon leaked into category0")
	}
	t.Logf("actual PVF frame definitions %d; default IDs %v raid %d", len(c.families), c.Defaults, c.RaidDefault)
}
