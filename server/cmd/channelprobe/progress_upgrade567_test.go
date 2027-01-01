package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
)

func TestProgressActualRules567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("needs actual source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := loadProgress567(a.Snapshot().Checksum)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	var okPairs, missing int
	for _, table := range c.Tables {
		for _, group := range table.Groups {
			for old, next := range group.Upgrades {
				x, ok := eq.Item(old)
				y, valid := eq.Item(next)
				if !ok || !valid || x.Kind != y.Kind {
					missing++
					continue
				}
				okPairs++
			}
		}
	}
	t.Logf("verified %d actual source pairs, unresolved cache pairs %d", okPairs, missing)
	if okPairs == 0 || c.Tables["michaela"].Groups[2].Upgrades[100151201] != 100151233 || c.Tables["michaela"].Groups[2].Gold != 1000000 {
		t.Fatal("actual source rule absent")
	}
	s, r := soloStore(t)
	ctx := t.Context()
	it := wearArmoryTest(t, s, r.ID, 15, 100151201)
	if _, e = s.CollectGold(ctx, r.ID, "fixture", 1000000); e != nil {
		t.Fatal(e)
	}
	// Use existing local store stack grant path.
	for _, id := range []uint32{10361515, 10424499} {
		if _, e := s.CollectStackableCount(ctx, r.ID, fmt.Sprintf("material:%d", id), id, map[uint32]uint32{10361515: 1, 10424499: 240}[id], 9999, [2]uint16{121, 184}); e != nil {
			t.Fatal(e)
		}
	}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[1:], 3)
	binary.LittleEndian.PutUint16(b[5:], 15)
	binary.LittleEndian.PutUint32(b[7:], 2)
	out, e := c.apply(ctx, s, r, "fixture-upgrade", 2473, b, eq, false)
	if e != nil || out.After != 100151233 {
		t.Fatal(out, e)
	}
	if again, e := c.apply(ctx, s, r, "fixture-upgrade", 2473, b, eq, false); e != nil || !again.Replayed {
		t.Fatal(again, e)
	}
	if _, e := c.apply(ctx, s, r, "fixture-upgrade-new", 2473, b, eq, false); e == nil {
		t.Fatal("already upgraded item accepted")
	}
	if gold, e := s.Gold(ctx, r.ID); e != nil || gold != 0 {
		t.Fatal(gold, e)
	}
	rows, e := s.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range rows {
		if x.ID == it.ID {
			if x.Template != 100151233 || x.Durability != it.Durability {
				t.Fatal(x)
			}
			return
		}
	}
	t.Fatal("instance disappeared")
}

func TestProgressActualPurification567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("needs actual source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := loadProgress567(a.Snapshot().Checksum)
	if e != nil {
		t.Fatal(e)
	}
	g := c.Tables["diregie"].Groups[2]
	h := c.Tables["diregie"].SHA256
	s, r := soloStore(t)
	ctx := t.Context()
	source := uint32(101001226)
	target := g.Upgrades[source]
	if target == 0 {
		t.Fatal("actual purification recipe absent")
	}
	it, e := s.Collect(ctx, r.ID, "source", source, 33)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CollectGold(ctx, r.ID, "gold", 1500000); e != nil {
		t.Fatal(e)
	}
	for id, q := range g.Materials {
		if _, e = s.CollectStackableCount(ctx, r.ID, fmt.Sprintf("payment:%d", id), id, q*10, 9999, [2]uint16{121, 184}); e != nil {
			t.Fatal(e)
		}
	}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[8:], uint32(it.Slot))
	binary.LittleEndian.PutUint32(b[12:], 2)
	req, e := characters.ParseProgress567(2364, b)
	if e != nil {
		t.Fatal(e)
	}
	validator := func(item characters.Item, next uint32) error {
		if item.Template != source || next != target {
			return fmt.Errorf("unexpected target")
		}
		return nil
	}
	for i := 1; i <= 10; i++ {
		key := fmt.Sprintf("purify:%d", i)
		out, e := s.ChangeProgress567(ctx, r.ID, key, b, req, g, h, 99999, false, validator)
		if e != nil || out.Quality != uint32(i*10) {
			t.Fatal(out, e)
		}
		if i < 10 && out.After != source || i == 10 && out.After != target {
			t.Fatal(out)
		}
		replay, e := s.ChangeProgress567(ctx, r.ID, key, b, req, g, h, 0, false, validator)
		if e != nil || !replay.Replayed {
			t.Fatal(replay, e)
		}
	}
	if gold, e := s.Gold(ctx, r.ID); e != nil || gold != 0 {
		t.Fatal(gold, e)
	}
	rows, e := s.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		if row.ID == it.ID {
			if row.Template != target || row.Durability != 33 {
				t.Fatal(row)
			}
			return
		}
	}
	t.Fatal("weapon lost")
}

func TestProgressPVFEndkeeperResourceEquivalence567(t *testing.T) {
	const original = "74dbf5424fa01c0336f8c5b9528b09ebd01fb2d9313a38957aecff22b12c508f"
	const patched = "8117a35655daa55052b0640f0af88c4672242e4b3f430ded148670e45135557d"
	if !progressPVFEquivalent567(original, original) || !progressPVFEquivalent567(patched, original) {
		t.Fatal("verified exact pair rejected")
	}
	for _, pair := range [][2]string{{patched, "different"}, {"different", original}, {original, patched}, {patched[:len(patched)-1] + "a", original}} {
		if progressPVFEquivalent567(pair[0], pair[1]) {
			t.Fatalf("unverified pair accepted %v", pair)
		}
	}
}

func TestProgressPVFWeaponNativeAliasEquivalence567(t *testing.T) {
	const original = "74dbf5424fa01c0336f8c5b9528b09ebd01fb2d9313a38957aecff22b12c508f"
	const patched = "2d633a15c65e06fb870f25771c72413c6c44de8203870b2eb7ed75b847f2c652"
	if !progressPVFEquivalent567(patched, original) {
		t.Fatal("verified native avatar patch rejected")
	}
	if progressPVFEquivalent567(patched, "different") || progressPVFEquivalent567(patched[:len(patched)-1]+"a", original) {
		t.Fatal("unverified resource accepted")
	}
}
