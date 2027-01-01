package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"os"
	"path/filepath"
	"testing"
)

func TestParadox567ActualSource(t *testing.T) {
	d := os.Getenv("DNF_TEST_567_BASE")
	if d == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(d, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.LoadParadox567(a.Snapshot().Checksum)
	if e != nil {
		t.Fatal(e)
	}
	for r := byte(0); r < 50; r++ {
		for p := byte(0); p < 5; p++ {
			for i := byte(0); i < 5; i++ {
				v, e := cat.Node(r, p, i, 3)
				if e != nil || v != 1 {
					t.Fatal("source center")
				}
			}
		}
	}
	wc, e := catalog.ImportWorld(a)
	if e != nil {
		t.Fatal(e)
	}
	tab, e := world.LoadChannelTownTable(a, &wc)
	if e != nil {
		t.Fatal(e)
	}
	if e = world.InstallParadoxChannel567(a, tab, &wc); e != nil {
		t.Fatal(e)
	}
	room, ok, why := tab.Project(118, 115, 0, true, nil)
	if !ok || room.Town != 238 || room.Area != 0 {
		t.Fatal(room, why)
	}
	if _, ok, _ = tab.Project(118, 114, 0, true, nil); ok {
		t.Fatal("sub115 admitted")
	}
	b := characters.ParadoxBoard567{Level: 11, Center: 1, Side: 3, Discovery: 5}
	for i := 0; i < 5; i++ {
		b.Visible |= 1 << uint(i*7+3)
	}
	wire, e := gamewire.ParadoxBoardNotice567(cat, b, 0)
	if e != nil || len(wire) != 226 || wire[225] != 11 || wire[220] != 5 {
		t.Fatal("invalid board wire", e)
	}
	merc, e := gamewire.ParadoxMercenaryNotice567(b, nil, 1)
	if e != nil || len(merc) != 764 || len(gamewire.ParadoxMercenaryEmptyBound567()) != 850 {
		t.Fatal("bad mercenary wire", e)
	}
}
