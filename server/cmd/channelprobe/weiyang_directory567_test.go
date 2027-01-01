package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestActualWeiyangDirectory567(t *testing.T) {
	src, wpath, fixture := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_WEDDING_WORLD"), os.Getenv("DNF_TEST_WEIYANG_MSG10")
	if src == "" || wpath == "" || fixture == "" {
		t.Skip("actual source")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	w, e := catalog.LoadWorld(wpath)
	if e != nil {
		t.Fatal(e)
	}
	table, e := world.LoadChannelTownTable(a, &w)
	if e != nil {
		t.Fatal(e)
	}
	base, e := channel.Load("../../configs/channel.json")
	if e != nil {
		t.Fatal(e)
	}
	base, e = base.WithScriptFixture(fixture)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	b := make([]byte, 80)
	for i, v := range []uint32{1, 2, 1} {
		binary.LittleEndian.PutUint32(b[i*4:], v)
	}
	copy(b[12:], "#ch.33")
	binary.LittleEndian.PutUint32(b[32:], 10)
	if e = os.WriteFile(filepath.Join(dir, "directory.bin"), b, 0600); e != nil {
		t.Fatal(e)
	}
	base, e = base.WithDirectoryFixtures(dir, 0)
	if e != nil {
		t.Fatal(e)
	}
	if e = validateWeiyangDirectory567(base, table, &w); e != nil {
		t.Fatal(e, table.Rooms[69], table.Admissions[69])
	}
	if base.LocalChannelRows()[69] != 45 {
		t.Fatal(base.LocalChannelRows()[69])
	}
	c, e := base.WithLocalChannelTypes(69)
	if e != nil {
		t.Fatal(e)
	}
	_, ids, e := c.WithDirectoryPortBase(49500)
	if e != nil || len(ids) != 2 || ids[1].Type != 69 || ids[1].ChannelNo != 45 || ids[1].Port != 49501 {
		t.Fatal(ids, e)
	}
	landing, e := weiyangLanding567(table, &w, characters.Role{ID: 1, Level: 115}, true)
	if e != nil || landing.Town != 126 {
		t.Fatal(landing, e)
	}
	if _, e = weiyangLanding567(table, &w, characters.Role{ID: 1, Level: 114}, true); e == nil {
		t.Fatal("underlevel")
	}
	if _, e = weiyangLanding567(table, &w, characters.Role{ID: 1, Level: 115}, false); e == nil {
		t.Fatal("not graduated")
	}
	if weiyangTownAllowed567(true, 22, 126) || weiyangTownAllowed567(true, 69, 38) || !weiyangTownAllowed567(true, 69, 126) {
		t.Fatal("channel boundary")
	}
	t.Log(landing, ids[1])
}
