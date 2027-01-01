package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"testing"
)

func TestEngravedMixedBoxWire567(t *testing.T) {
	f := os.Getenv("DNF_TEST_ENGRAVED_CACHE")
	if f == "" {
		t.Skip("original engraved CTP required")
	}
	a, e := pvf.OpenScriptCache(f)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadEngravedRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	st, id, slot := ceraPackageBuyer(t, 10429026)
	role := characters.Role{ID: id, Level: 115}
	p := make([]byte, 24)
	binary.LittleEndian.PutUint16(p, slot)
	p[2] = 1
	binary.LittleEndian.PutUint32(p[8:], 10429028)
	binary.LittleEndian.PutUint32(p[12:], 100333546)
	if _, _, e = openEngravedRewardBox567(st, role, p[:16], rules); e == nil {
		t.Fatal("truncated envelope accepted")
	}
	p[16] = 1
	if _, _, e = openEngravedRewardBox567(st, role, p, rules); e == nil {
		t.Fatal("avatar flag accepted")
	}
	p[16] = 0
	p[6] = 1
	if _, _, e = openEngravedRewardBox567(st, role, p, rules); e == nil {
		t.Fatal("foreign category accepted")
	}
	p[6] = 0
	if _, g, e := openEngravedRewardBox567(st, role, p, rules); e != nil || len(g) != 2 {
		t.Fatal(g, e)
	}
	if _, _, e = openEngravedRewardBox567(st, role, p, rules); e == nil {
		t.Fatal("duplicate consumed shell reopened")
	}
}
