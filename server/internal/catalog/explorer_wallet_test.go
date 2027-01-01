package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestExplorerWalletActualSource(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportExplorerWallet(a)
	if e != nil {
		t.Fatal(e)
	}
	if r.MaximumLevel != 50 || len(r.Shops) != 4 || r.Shops[0].Maximum != 250 || r.Shops[0].ExperiencePerPoint != 15000000 || r.Shops[0].Offers[10327304].Price != 1 {
		t.Fatal(r)
	}
	level, rem, e := r.Project(1717115351166)
	if e != nil || level != 43 || rem != 90579313785 {
		t.Fatal(level, rem, e)
	}
	t.Logf("source %d levels %d shops", r.MaximumLevel, len(r.Shops))
}
