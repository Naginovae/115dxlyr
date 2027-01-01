package catalog

import (
	"fmt"
	"math"
	"slices"

	"dnflocal/internal/pvf"
)

// Native 56.7.15 N2399 stores five difficulty gates per dungeon lookup ID.
// Missing levels keep the native INT_MAX sentinel; authored zero remains zero.
const MissingDungeonFame567 uint32 = math.MaxInt32

type DungeonFameRows567 map[uint32][5]uint32

type DungeonFameAudit567 struct {
	SourceGroups, DirectRows, WorldFallbackRows, AbsentFromDungeonList, StoryOnly, ComplexWorldFallback, RuntimeAliases, RuntimeConflicts, DynamicRows, StaticRows int
}

func uniformDungeonFame567(v uint32) [5]uint32 { return [5]uint32{v, v, v, v, v} }

func readDungeonFameValues567(g []pvf.Token) ([5]uint32, bool, error) {
	row := uniformDungeonFame567(MissingDungeonFame567)
	if !hasSection(g, "[difficult]") {
		return row, false, nil
	}
	cells, e := textSingleBlock(g, "difficult")
	if e != nil || len(cells) == 0 || len(cells)%2 != 0 {
		return row, false, fmt.Errorf("invalid authored dungeon fame block: %v", e)
	}
	if len(cells) == 2 && cells[0].Text == "all" && cells[0].Type == 6 && cells[1].Type == 0 && cells[1].Value >= 0 {
		return uniformDungeonFame567(uint32(cells[1].Value)), true, nil
	}
	seen := map[int]bool{}
	for i := 0; i < len(cells); i += 2 {
		k, v := cells[i], cells[i+1]
		if k.Type != 6 || v.Type != 0 || v.Value < 0 {
			return row, false, fmt.Errorf("invalid authored fame value")
		}
		j := slices.Index([]string{"normal", "expert", "master", "king", "slayer"}, k.Text)
		if k.Text == "hard" { // The only hard label belongs to a raid channel with explicit native mode1.
			if !hasSection(g, "[channel kind]") {
				return row, false, fmt.Errorf("hard fame outside raid channel")
			}
			modes := section(g, "[mode]")
			match := false
			for i := 0; i+1 < len(modes); i += 2 {
				if modes[i].Type == 0 && modes[i].Value == 1 && modes[i+1].Type == 0 && modes[i+1].Value == v.Value {
					match = true
				}
			}
			if !match {
				return row, false, fmt.Errorf("hard fame lacks exact mode1")
			}
			j = 1
		}
		if j < 0 || seen[j] {
			return row, false, fmt.Errorf("unsupported/duplicate fame difficulty %q", k.Text)
		}
		seen[j] = true
		row[j] = uint32(v.Value)
	}
	return row, true, nil
}

// Import direct authored lookup IDs (including legacy directory ids not in
// current dungeon list; these are real client lookup keys, not admission).
// Whole-world defaults are applied only to flat native WDM dungeon lists and
// never override an explicit dungeon row. Story-only/dynamic conditional
// groups are not converted to normal difficulty gates.
func ImportDungeonFameRows567(a *pvf.Archive) (DungeonFameRows567, DungeonFameAudit567, error) {
	rows := DungeonFameRows567{}
	var audit DungeonFameAudit567
	if a == nil {
		return nil, audit, fmt.Errorf("missing fame archive")
	}
	raw, e := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return nil, audit, e
	}
	groups, e := textBlocks(raw, "specific info")
	if e != nil {
		return nil, audit, e
	}
	audit.SourceGroups = len(groups)
	dungeons, e := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if e != nil {
		return nil, audit, e
	}
	worlds, e := ordinaryIndexedPaths(a, "list/worldmap.lst")
	if e != nil {
		return nil, audit, e
	}
	fallback := map[uint32][5]uint32{}
	directIDs := map[uint32]bool{}
	for _, g := range groups {
		ids := section(g, "[dungeon index]")
		row, has, e := readDungeonFameValues567(g)
		if e != nil {
			return nil, audit, e
		}
		for _, id := range ids {
			if id.Type != 0 {
				return nil, audit, fmt.Errorf("invalid fame lookup index")
			}
			if id.Value <= 0 {
				continue
			}
			directIDs[uint32(id.Value)] = true
			if !has {
				audit.StoryOnly++
				continue
			}
			k := uint32(id.Value)
			if prior, ok := rows[k]; ok && prior != row {
				return nil, audit, fmt.Errorf("conflicting authored dungeon fame %d", k)
			}
			rows[k] = row
		}
		if len(ids) != 0 || !has {
			continue
		}
		maps := section(g, "[wolrdmap index]")
		for _, w := range maps {
			if w.Type != 0 || w.Value <= 0 {
				return nil, audit, fmt.Errorf("invalid authored world fame index")
			}
			path := worlds[uint32(w.Value)]
			if path == "" {
				return nil, audit, fmt.Errorf("missing world fame source %d", w.Value)
			}
			wm, e := ResolveScript(a, path)
			if e != nil {
				return nil, audit, e
			}
			blocks, e := textBlocks(wm.Cells, "dungeon")
			if e != nil {
				return nil, audit, e
			}
			for _, block := range blocks {
				flat := true
				for _, t := range block {
					if t.Type != 0 {
						flat = false
						break
					}
				}
				if !flat {
					audit.ComplexWorldFallback++
					continue
				}
				for _, d := range block {
					if d.Value <= 0 {
						continue
					}
					id := uint32(d.Value)
					if old, ok := fallback[id]; ok && old != row {
						return nil, audit, fmt.Errorf("conflicting world fallback fame %d", id)
					}
					fallback[id] = row
				}
			}
		}
	}
	audit.DirectRows = len(rows)
	for id, row := range fallback {
		if !directIDs[id] {
			rows[id] = row
			audit.WorldFallbackRows++
		}
	}
	for id := range rows {
		if dungeons[id] == "" {
			audit.AbsentFromDungeonList++
		}
	}
	if len(rows) == 0 {
		return nil, audit, fmt.Errorf("empty authored fame lookup")
	}
	return rows, audit, nil
}

// A server-authenticated special course can map its missing combat stage
// lookup ID to the proven, mode-independent admission gate. Never overwrite
// direct authored rows, never lower an explicit unavailable difficulty, and
// do not select an arbitrary threshold if one stage ID belongs to modes with
// different gates.
func (r DungeonFameRows567) AddRuntimeAliases(candidates map[uint32][]uint32) (added, conflicts int) {
	for id, vs := range candidates {
		if id == 0 || len(vs) == 0 || vs[0] == 0 || vs[0] >= MissingDungeonFame567 {
			continue
		}
		if _, ok := r[id]; ok {
			continue
		}
		same := true
		for _, v := range vs {
			if v != vs[0] {
				same = false
				break
			}
		}
		if !same {
			conflicts++
			continue
		}
		r[id] = uniformDungeonFame567(vs[0])
		added++
	}
	return
}

// Native N2399 is only the dynamic override table. The current reader
// 14793f230 returns 999999 before examining the row unless the PVF dungeon
// type is in the six-type whitelist. All ordinary gates are read locally
// from antievilinfo.etc (143470720); sending them in N2399 replaces that
// valid static result with the sentinel. Preserve full source audit, but
// publish only resource-backed dynamic types.
func (rows DungeonFameRows567) NativeDynamicRows567(a *pvf.Archive) (DungeonFameRows567, error) {
	paths, e := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if e != nil {
		return nil, e
	}
	out := DungeonFameRows567{}
	for id, row := range rows {
		path, ok := paths[id]
		if !ok {
			continue
		}
		s, e := ResolveScript(a, path)
		if e != nil {
			continue
		}
		v := section(s.Cells, "[dungeon type]")
		if len(v) != 1 || v[0].Type != 6 {
			continue
		}
		// Native parser 147ea2861/2de6/3542/35df/40e9/48e2:
		// enum values 144, 151, 178, 179, 196, 215 respectively.
		switch v[0].Text {
		case "storm in castle", "royal casino renewal", "joongcheon gold a", "joongcheon gold b", "unshackled nightmare challenge", "sky of thousand seas gold a":
			out[id] = row
		}
	}
	return out, nil
}
