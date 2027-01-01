package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacy83_95ActualDirectory567(t *testing.T) {
	f, root := os.Getenv("DNF_TEST_LEGACY83_95_CACHE"), os.Getenv("DNF_TEST_LEGACY83_95_INSTALL")
	if f == "" || root == "" {
		t.Skip("actual source directory required")
	}
	a, e := pvf.OpenScriptCache(f)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadLegacy83_95Rules567(a)
	if e != nil {
		t.Fatal(e)
	}
	data := filepath.Join(root, "server", "catalogs", "cn-permanent")
	w, e := catalog.LoadWorld(filepath.Join(data, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	q, e := catalog.LoadQuests(filepath.Join(data, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	orig, e := pvf.OpenScriptCache(filepath.Join(data, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer orig.Close()
	table, e := world.LoadChannelTownTable(orig, &w)
	if e != nil {
		t.Fatal(e)
	}
	base, e := channel.Load(filepath.Join(root, "server", "configs", "channel.json"))
	if e != nil {
		t.Fatal(e)
	}
	base, e = base.WithScriptFixture(filepath.Join(root, "launcher", "fixtures", "script-v5-17gid-cn.bin"))
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	d := make([]byte, 80)
	for i, v := range []uint32{1, 2, 1} {
		binary.LittleEndian.PutUint32(d[i*4:], v)
	}
	copy(d[12:], "#ch.33")
	binary.LittleEndian.PutUint32(d[32:], 10)
	if e = os.WriteFile(filepath.Join(dir, "directory.bin"), d, 0600); e != nil {
		t.Fatal(e)
	}
	base, e = base.WithDirectoryFixtures(dir, 0)
	if e != nil {
		t.Fatal(e)
	}
	r := &localRaidChannels{table: table, wc: &w}
	if e = addLegacy83_95Observation567(base, r, &q, a, rules, false); e != nil || len(r.types) != 0 {
		t.Fatal("default enabled")
	}
	if e = addLegacy83_95Observation567(base, r, &q, a, rules, true); e != nil {
		t.Fatal(e)
	}
	cfg, e := base.WithLocalChannelTypes(r.types...)
	if e != nil {
		t.Fatal(e)
	}
	_, ids, e := cfg.WithDirectoryPortBase(40629)
	if e != nil || len(ids) != 3 || ids[1].Type != 83 || ids[1].ChannelNo != 18 || ids[2].Type != 95 || ids[2].ChannelNo != 13 {
		t.Fatal(ids, e)
	}
	for typ, pre := range map[uint32]uint32{83: 21019, 95: 22599} {
		if _, yes, _ := table.Project(typ, 110, 1, true, map[uint32]bool{}); yes {
			t.Fatal("missing quest admitted")
		}
		if _, yes, _ := table.Project(typ, 109, 1, true, map[uint32]bool{pre: true}); yes {
			t.Fatal("underlevel admitted")
		}
		if room, yes, _ := table.Project(typ, 110, 1, true, map[uint32]bool{pre: true}); !yes || room.Town != rules[typ].Town {
			t.Fatal("valid landing denied", room)
		}
	}
}
func TestLegacy83_95CandidateWire567(t *testing.T) {
	if _, e := gamewire.DecodeLegacy83_95Candidate567(83, 2065, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := gamewire.DecodeLegacy83_95Candidate567(95, 2164, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := gamewire.DecodeLegacy83_95Candidate567(82, 2065, nil); e == nil {
		t.Fatal("ordinary Bakal incorrectly treated as total war")
	}
	p := make([]byte, 8)
	binary.LittleEndian.PutUint32(p, 109117556)
	if _, e := gamewire.DecodeLegacy83_95Candidate567(95, 2165, p); e != nil {
		t.Fatal(e)
	}
	p[7] = 1
	if _, e := gamewire.DecodeLegacy83_95Candidate567(95, 2165, p); e == nil {
		t.Fatal("invalid padding")
	}
	p = make([]byte, 16)
	binary.LittleEndian.PutUint32(p[1:], 23)
	binary.LittleEndian.PutUint32(p[5:], 4)
	if _, e := gamewire.DecodeLegacy83_95Candidate567(95, 2166, p); e != nil {
		t.Fatal(e)
	}
	p[5] = 5
	if _, e := gamewire.DecodeLegacy83_95Candidate567(95, 2166, p); e == nil {
		t.Fatal("unsupported sync level")
	}
}
