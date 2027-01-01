package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"reflect"
	"testing"
)

func TestExpertDisjointNPCParity567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires actual current PVF")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	eq, e := NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := NewCNDisjoint(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, g := range rules.groups {
		if g.min == 115 && (len(g.souls[0].ids) != 0 || len(g.souls[1].ids) != 0) {
			t.Fatal("modern common/advanced soul fabricated")
		}
	}
	machine := ExpertInitial{Type: 3, Level: 1, Endurance: 100}
	cases := []struct {
		id, soul, crystal uint32
		rarity            int64
	}{
		{12079, 10100115, 0, 0}, {12080, 10100116, 0, 1}, {12095, 10099773, 0, 2}, {12081, 10099774, 0, 3}, {100100783, 10158124, 0, 4}, {100100788, 10099775, 0, 6},
		{100101187, 10361512, 10362396, 2}, {100101158, 10361513, 10362397, 3}, {100101160, 10361515, 10362399, 4}, {100101159, 10361514, 10362398, 6}, {100323409, 10361516, 10362400, 8},
	}
	for _, tc := range cases {
		item, ok := eq.Item(tc.id)
		if !ok {
			t.Fatal("missing actual equipment", tc.id)
		}
		r, _, valid := ordinarySingleInt(item.Source.Cells, "[rarity]")
		if !valid || r != tc.rarity {
			t.Fatal("wrong actual rarity", tc.id, r)
		}
		for _, d := range []struct {
			name string
			draw func(int) int
			want uint32
		}{{"ordinary", func(n int) int { return n - 1 }, tc.soul}, {"first", func(n int) int { return 0 }, func() uint32 {
			if tc.crystal != 0 {
				return tc.crystal
			}
			return tc.soul
		}()}} {
			npc, e := rules.roll(item, nil, true, d.draw)
			if e != nil {
				t.Fatal(tc.id, e)
			}
			own, e := rules.ExpertDisjoint567(item, nil, machine, d.draw)
			if e != nil || !reflect.DeepEqual(npc, own.Rewards) {
				t.Fatal("NPC/expert differ", tc.id, d.name, npc, own, e)
			}
			found := false
			for _, row := range own.Rewards {
				if row.Template == d.want && row.Count > 0 {
					found = true
				}
			}
			if !found {
				t.Fatal("lacks source-backed soul", tc.id, d.want, own.Rewards)
			}
			if own.Endurance < 1 || own.Endurance > 3 || own.Experience > 1 {
				t.Fatal("invalid independent machine progression", own)
			}
		}
	}
	// Account-bound modern item identity does not select a tradable
	// crystallized soul; NPC and personal use the same untradeable pool.
	for _, tc := range cases[6:] {
		item, _ := eq.Item(tc.id)
		raw := make([]byte, 212)
		raw[123] = 128
		draw := func(n int) int { return 0 }
		npc, e := rules.roll(item, raw, true, draw)
		if e != nil {
			t.Fatal(tc.id, e)
		}
		own, e := rules.ExpertDisjoint567(item, raw, machine, draw)
		if e != nil || !reflect.DeepEqual(npc, own.Rewards) {
			t.Fatal(tc.id, npc, own, e)
		}
		found := false
		for _, r := range own.Rewards {
			if r.Template == tc.crystal {
				t.Fatal("bound item produced tradable crystal", tc.id)
			}
			if r.Template == tc.soul {
				found = true
			}
		}
		if !found {
			t.Fatal("bound item lacks own soul", tc.id, own)
		}
	} // Exact user's 115神器 starstone opts out of ordinary soul. Both
	// registered routes return the actual PVF micro-soul reward, not an
	// invented artifact soul. Non-registering Delilah lacks that journal row.
	item, ok := eq.Item(100401604)
	if !ok {
		t.Fatal("captured starstone missing")
	}
	for _, draw := range []func(int) int{func(n int) int { return 0 }, func(n int) int { return n - 1 }} {
		npc, e := rules.roll(item, nil, true, draw)
		if e != nil {
			t.Fatal(e)
		}
		own, e := rules.ExpertDisjoint567(item, nil, machine, draw)
		if e != nil || !reflect.DeepEqual(npc, own.Rewards) {
			t.Fatal(npc, own, e)
		}
		micro := uint32(0)
		for _, row := range own.Rewards {
			if row.Template == 10361513 || row.Template == 10362397 {
				t.Fatal("excluded starstone fabricated artifact soul", own)
			}
			if row.Template == 10415190 {
				micro += row.Count
			}
		}
		if micro != 2 {
			t.Fatal("captured starstone micro soul", micro)
		}
		delilah, e := rules.roll(item, nil, false, draw)
		if e != nil {
			t.Fatal(e)
		}
		for _, row := range delilah {
			if row.Template == 10415190 || row.Template == 10361513 || row.Template == 10362397 {
				t.Fatal("non-registration reward fabricated", delilah)
			}
		}
	}
	if _, e = rules.ExpertDisjoint567(item, nil, ExpertInitial{Type: 2, Level: 1, Endurance: 100}, nil); e == nil {
		t.Fatal("non-disassembler accepted")
	}
	if _, e = rules.ExpertDisjoint567(item, nil, ExpertInitial{Type: 3, Level: 1, Endurance: 1}, func(n int) int { return n - 1 }); e == nil {
		t.Fatal("insufficient durability accepted")
	}
	locked := make([]byte, 212)
	locked[109] = 1
	if _, e = rules.ExpertDisjoint567(item, locked, machine, nil); e == nil {
		t.Fatal("protected item accepted")
	}
	t.Logf("same sampled NPC materials for %d real equipment identities; source-specific starstone exclusion and journal micro soul preserved", len(cases))
}
