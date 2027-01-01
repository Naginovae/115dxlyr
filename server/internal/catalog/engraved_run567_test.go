package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestEngravedOriginalRoutes567(t *testing.T) {
	f := os.Getenv("DNF_TEST_ENGRAVED_CACHE")
	if f == "" {
		t.Skip("original engraved CTP required")
	}
	a, e := pvf.OpenScriptCache(f)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := LoadEngravedRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	d, b := r.Routes[100005274], r.Routes[100005273]
	if d.FinalMap != 100017791 || d.TrialMap != 100017790 || b.FinalMap != 100017788 || b.TrialMap != 100017784 || len(r.Items) != 4 {
		t.Fatal("incorrect routes")
	}
	for _, v := range r.Routes {
		var n uint32
		for _, g := range v.Rewards {
			n += g.Count
		}
		if n != 100 {
			t.Fatal("authored rewards mismatch")
		}
	}
}
