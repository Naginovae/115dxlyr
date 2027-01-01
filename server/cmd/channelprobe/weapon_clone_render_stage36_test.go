package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
)

func TestWeaponCloneRenderStage36RealPair(t *testing.T) {
	dir, save, cache := os.Getenv("DNF_STAGE36_FIXTURES"), os.Getenv("DNF_TEST_COMPARE_DB"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if dir == "" || save == "" || cache == "" {
		t.Skip("stage36 saved snapshot and packet evidence required")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	gamewire.SetPermanentItems(true, nil)
	defer gamewire.SetPermanentItems(false, nil)
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	previous := itemByTemplate
	defer func() { itemByTemplate = previous }()
	itemByTemplate = gear.Item
	raw, e := os.ReadFile(save)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	items, e := s.Items(t.Context(), 1)
	if e != nil {
		t.Fatal(e)
	}
	rows := spaceRowsFor(items, 3)
	read := func(seq, id string) []byte {
		t.Helper()
		fs, e := filepath.Glob(filepath.Join(dir, "*-send-"+seq+"-kind-0-id-"+id+".bin"))
		if e != nil || len(fs) != 1 {
			t.Fatal(fs, e)
		}
		b, e := os.ReadFile(fs[0])
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	before, after := read("000489", "2"), read("000427", "2")
	// sent mode1 is still the CN565 layout, not expanded mode0.
	out, e := gamewire.ProjectWeaponCloneDetail567(before, rows)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(out, after) {
		t.Fatal("projected actor detail differs from successful actual unequip")
	}
	pos, e := gamewire.ClearWeaponClonePosition567(read("000466", "1437"))
	if e != nil || !bytes.Equal(pos, read("000403", "1437")) {
		t.Fatal("source position differs from real successful unequip", e)
	}
	if !bytes.Equal(read("000428", "2"), read("000490", "2")) {
		t.Fatal("both scenes must have identical visual model")
	}
	// Stage37 reproduced the failure despite matching the successful battle packets.
	// The remaining difference was mode0 before S15 (gate). It must use the direct
	// alias, not a clone template with its look pointer set to the alias.
	gateBad := read("000470", "2")
	gateGood := read("000407", "2")
	base := append(append([]byte(nil), gateBad[:183]...), gateBad[187:]...)
	var weapon characters.Item
	for _, it := range items {
		if it.Space == 3 && it.Slot == 12 {
			weapon = it
		}
	}
	visible, e := gamewire.ProjectDungeonWeaponVisual567(base, 1, weapon, 101010975, 690100000, false, true)
	if e != nil {
		t.Fatal(e)
	}
	gate, e := gamewire.ActorBasic567(visible)
	if e != nil || !bytes.Equal(gate, gateGood) {
		t.Fatal("before S15 projection does not match successful real gate packet", e)
	}
	// No actual worn item, original look source, row template or attributes altered.
	unchanged, e := s.Items(t.Context(), 1)
	if e != nil {
		t.Fatal(e)
	}
	for _, it := range unchanged {
		if it.Space == 3 && it.Slot == 10 {
			if it.AvatarLook == nil || it.AvatarLook.Template != 401600043 || it.Template != 401500535 {
				t.Fatal("actual worn clone or its persisted link changed")
			}
			return
		}
	}
	t.Fatal("missing actual weapon avatar")
}
