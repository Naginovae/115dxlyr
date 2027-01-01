package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestGMNativePackageActualSource(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("real source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := ImportGMPackages(a)
	if e != nil {
		t.Fatal(e)
	}
	var title, jade int
	for k := range c.branches {
		prof := byte(255)
		for i, j := range c.jobs {
			if j == k.job {
				prof = byte(i)
			}
		}
		if prof == 255 {
			continue
		}
		p, e := c.Plan(prof, k.growth, "both")
		if e != nil {
			t.Log("unsupported branch", k, e)
			continue
		}
		for _, v := range p {
			if v.Kind == "[odd]" {
				jade++
			} else {
				title++
			}
		}
	}
	if title < 70 || jade < 70 {
		t.Fatal("insufficient validated branches", title, jade)
	}
	a1, e := c.Plan(0, 1, "both")
	if e != nil || len(a1) != 2 || a1[1].OddType != 6 || a1[1].OddMax != 30 {
		t.Fatal(a1, e)
	}
	a2, e := c.Plan(4, 1, "both")
	if e != nil || len(a2) != 4 || a2[1].Skill != 84 || a2[2].OddType != 15 || a2[2].OddMax != 5 || a2[3].OddMax != 50 {
		t.Fatal(a2, e)
	}
	t.Log("validated title and jade branches", title, jade)
}
