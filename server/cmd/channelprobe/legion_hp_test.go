package main

import (
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func TestLegionMonsterHPRetry(t *testing.T) {
	bases := map[uint32]uint64{100: 250}
	for _, tc := range []struct {
		content       uint16
		submode, want byte
	}{
		{106, 1, 1}, {106, 10, 10}, {107, 1, 3}, {105, 10, 1},
	} {
		l := legionSession{content: tc.content, extraHPPercent: 200}
		l.view.Submode = tc.submode
		scene := tutorial.Session{Raid: true, Active: true}
		scene.SetLegionLife("run", 0, false)
		scene.SetLegionMonsterBases(bases)
		scene.SetLegionHPMultiplier(l.hpMultiplier())
		scene.Room.Monsters = []catalog.Monster{
			{Template: 100, Row: 1, Team: 1}, {Template: 101, Row: 2, Team: 1, Level: 145},
			{Template: 102, Row: 3, Team: 0},
		}
		for range 2 {
			hp := scene.LegionMonsterHP()
			if len(hp) != 2 || hp[0].Actor != 4097 || hp[0].Base != 250 || hp[0].Maximum != 250*uint64(tc.want) ||
				hp[0].Estimated || !hp[1].Estimated || hp[1].Maximum != 14500*uint64(tc.want) {
				t.Fatalf("content=%d expected %dx, got %+v", tc.content, tc.want, hp)
			}
		}
	}
}

func TestLegionHPFromScriptCache(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rules, err := catalog.ImportLegionSolo(a)
	if err != nil {
		t.Fatal(err)
	}
	bases := legionMonsterBases(a, rules)
	for _, id := range []uint16{106, 107} {
		var found, total int
		for _, d := range rules[id].Maps {
			for _, r := range d.Rooms {
				for _, m := range r.Monsters {
					if m.Team != 0 && m.Template != 0 {
						total++
						if bases[m.Template] > 0 {
							found++
						}
					}
				}
			}
		}
		t.Logf("content=%d MOB HP records %d/%d", id, found, total)
		if total == 0 || found != total {
			t.Fatalf("missing actors or MOB records for %d", id)
		}
	}
}
