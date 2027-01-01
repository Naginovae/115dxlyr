package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestOathClaims567ActualPVF(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("actual PVF script cache required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := LoadOathClaims567(a)
	if e != nil {
		t.Fatal(e)
	}
	if c.MaximumAcquisitions != 20 || c.EquipmentCount() != 12 {
		t.Fatal(c.MaximumAcquisitions, c.EquipmentCount())
	}
	for i, w := range []uint32{100610043, 100610077, 100610079, 100610081, 100610047, 100610051, 100610055, 100610059, 100610063, 100610067, 100610071, 100610075} {
		v, ok := c.Equipment(uint32(i))
		if !ok || v.ID != w {
			t.Fatal(i, v.ID, w)
		}
	}
	for i, pair := range [][2]uint32{{40, 10417657}, {60, 10421344}, {80, 10417658}} {
		v, ok := c.Stage(pair[0])
		if !ok || v.Item.ID != pair[1] || v.Mask != 1<<i || v.Count != 1 {
			t.Fatal(v)
		}
		t.Logf("level %d item %d type %s", v.Level, v.Item.ID, v.Item.Kind)
	}
	if c.EarnedAcquisitions(115, 0) != 0 || c.EarnedAcquisitions(115, c.Season.MaximumXP()) != 20 || c.EarnedAcquisitions(114, c.Season.MaximumXP()) != 0 {
		t.Fatal("acquisition eligibility")
	}
}
