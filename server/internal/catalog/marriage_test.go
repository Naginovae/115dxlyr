package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestMarriageActualPVFRules(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("target source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportMarriage(a)
	if e != nil {
		t.Fatal(e)
	}
	if r.MinimumLevel != 30 || r.DailyLove != 1 || r.MaxLove != 999 || r.RingTickets[1].Item != 10002611 || r.RingTickets[5].Item != 10002615 || r.LoveItems[490706238] != 520 {
		t.Fatal(r)
	}
}

func TestMarriageActualFurnitureSource(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("target source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	d, ok := c.StackableDef(10002684)
	if !ok {
		t.Fatal("wedding furniture source missing")
	}
	needs := SectionTokens(d.Source, "[need material]")
	if len(needs) != 2 || needs[0].Value != 10002606 || needs[1].Value <= 0 {
		t.Fatal(needs)
	}
	t.Logf("native furniture kind %q, love point price %d", d.Kind, needs[1].Value)
}
