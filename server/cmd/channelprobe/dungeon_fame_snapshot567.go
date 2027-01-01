package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Merge only actual installed special-mode combat stages. Their admission
// thresholds were imported and validated from the current PVF. Do not infer
// a gate for uninstalled maps, or choose arbitrarily between different mode
// gates for the same missing ID. Source-authored entries always win.
func fullDungeonFameSnapshot567(a *pvf.Archive, solo soloCatalog, conquests conquestDirectory, judgment *catalog.MichaelaJudgment) ([]byte, catalog.DungeonFameAudit567, error) {
	rows, audit, e := catalog.ImportDungeonFameRows567(a)
	if e != nil {
		return nil, audit, e
	}
	candidates := map[uint32][]uint32{}
	add := func(id, fame uint32) {
		if id != 0 && fame > 0 {
			candidates[id] = append(candidates[id], fame)
		}
	}
	for _, modes := range solo.modes {
		for _, route := range modes {
			for _, d := range route {
				add(d.ID, d.MinimumFame)
			}
		}
	}
	for _, l := range solo.legions {
		for i := byte(0); i < 3; i++ {
			v, ok := l.WithDifficulty(i)
			if !ok {
				continue
			}
			for _, d := range v.Maps {
				add(d.ID, v.Fame)
			}
		}
	}
	for _, c := range conquests {
		if c == nil {
			continue
		}
		for _, stage := range c.rule.Stages {
			if len(stage.Mazes) > 0 {
				add(stage.DungeonID, c.rule.Fame)
			}
		}
		if c.dream != nil {
			for _, floor := range c.dream.Floors {
				add(floor.Dungeon.ID, c.dream.Fame)
			}
		}
		if c.ember != nil {
			for id := range c.ember.Stages {
				add(id, c.ember.Fame)
			}
		}
	}
	if judgment != nil {
		for id, d := range judgment.Dungeons {
			if len(d.Rooms) > 0 {
				f := d.MinimumFame
				if f == 0 {
					f = judgment.MinimumFame
				}
				add(id, f)
			}
		}
	}
	audit.RuntimeAliases, audit.RuntimeConflicts = rows.AddRuntimeAliases(candidates)
	// Complete audit is still useful, but ordinary PVF maps must not be
	// installed in the dynamic table, whose getter rejects those types.
	dynamic, e := rows.NativeDynamicRows567(a)
	if e != nil {
		return nil, audit, e
	}
	audit.DynamicRows = len(dynamic)
	audit.StaticRows = len(rows) - len(dynamic)
	b, e := gamewire.DungeonFameRows567(dynamic)
	return b, audit, e
}
