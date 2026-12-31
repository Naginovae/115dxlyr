package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

func judgmentXY(row pvf.CompiledRecord) ([2]int32, error) {
	var xy [2]int32
	if row.Index == -2 {
		return [2]int32{-1, -1}, nil
	}
	if len(row.Cells) != 2 {
		return xy, fmt.Errorf("invalid board coordinates")
	}
	for i, c := range row.Cells {
		if (c.Type != 4 && c.Type != 5) || c.Number < -1 || c.Number > 255 || float64(int32(c.Number)) != c.Number {
			return xy, fmt.Errorf("invalid board coordinate %v", c.Number)
		}
		xy[i] = int32(c.Number)
	}
	return xy, nil
}

func (j *MichaelaJudgment) readSymbols(t judgmentRows) error {
	cells := t.one(-1, "[SYMBOL]").Cells
	if len(cells) == 0 || len(cells)%2 != 0 {
		return fmt.Errorf("missing Michaela symbols")
	}
	j.SymbolIDs = map[string]uint32{}
	seen := map[uint32]bool{}
	for i := 0; i < len(cells); i += 2 {
		id, err := judgmentUint(cells[i])
		name := cells[i+1].Text
		if err != nil || id == 0 || seen[id] || name == "" || j.SymbolIDs[name] != 0 {
			return fmt.Errorf("invalid Michaela symbol %q", name)
		}
		j.SymbolIDs[name] = id
		seen[id] = true
	}
	return nil
}

func (j *MichaelaJudgment) readBoard(t, objects, buffs judgmentRows) error {
	phase := t.one(-1, "[PHASE]").Index
	j.MinimumClears = t.number(phase, "[MINIMAL DUNGEON CLEAR COUNT]")
	j.CoinLimit = t.number(phase, "[PHASE COIN LIMIT]")
	if j.MinimumClears == 0 || j.CoinLimit == 0 {
		return fmt.Errorf("missing heroes phase settings")
	}
	j.InitialSymbols = make(map[string]uint32)
	for _, r := range t.rows(phase, "[BEHAVIOR]") {
		sets := t.rows(r.Index, "[SET]")
		if !slices.ContainsFunc(sets, func(s pvf.CompiledRecord) bool { return len(s.Cells) == 2 && s.Cells[0].Text == "[RAID INIT]" }) {
			continue
		}
		for _, r := range sets {
			if len(r.Cells) != 2 || r.Cells[0].Text == "" {
				return fmt.Errorf("invalid initial heroes symbol")
			}
			k := r.Cells[0].Text
			n, err := judgmentUint(r.Cells[1])
			if _, duplicate := j.InitialSymbols[k]; duplicate || err != nil || j.SymbolIDs[k] == 0 {
				return fmt.Errorf("invalid heroes symbol %s", k)
			}
			j.InitialSymbols[k] = n
		}
	}
	if _, ok := j.InitialSymbols["[JUDGMENT INNER OPEN]"]; !ok || j.InitialSymbols["[RAID INIT]"] != 1 {
		return fmt.Errorf("missing heroes initial state")
	}
	j.Locations = map[uint32]MichaelaJudgmentLocation{}
	for _, row := range t.rows(t.one(phase, "[LOCATIONS]").Index, "[LOCATION INFO]") {
		ids, err := conquestNumbers(t.one(row.Index, "[LOCATION INDEX]"))
		if err != nil || len(ids) != 1 {
			return fmt.Errorf("invalid heroes location")
		}
		id := ids[0]
		if _, ok := j.Locations[id]; ok {
			return fmt.Errorf("duplicate heroes location %d", id)
		}
		loc := MichaelaJudgmentLocation{Dungeon: t.number(row.Index, "[DUNGEON INDEX]")}
		loc.XY, err = judgmentXY(t.one(row.Index, "[LOCATION XY]"))
		if err != nil {
			return err
		}
		loc.SpecificXY, err = judgmentXY(t.one(row.Index, "[LOCATION SPECIFIC XY]"))
		if err != nil {
			return err
		}
		loc.Phases, err = conquestNumbers(t.one(row.Index, "[APPLY PHASE]"))
		if err != nil {
			return err
		}
		j.Locations[id] = loc
	}
	j.BuffLimits = map[string]uint32{}
	for _, r := range buffs.rows(buffs.one(-1, "[RAID BUFF]").Index, "[BUFF INFO]") {
		name, limit := buffs.text(r.Index, "[TYPE]"), buffs.number(r.Index, "[MAX STACK]")
		if name == "" || limit == 0 || j.BuffLimits[name] != 0 {
			return fmt.Errorf("invalid heroes buff %s", name)
		}
		j.BuffLimits[name] = limit
	}
	if len(j.BuffLimits) == 0 {
		return fmt.Errorf("missing heroes buffs")
	}
	if err := j.readObjects(objects); err != nil {
		return err
	}
	// Phase 3 is the closing scene, reached from the second combat phase.
	// Preserve its own preset and countdown instead of using a third raid.
	for _, r := range t.rows(phase, "[BEHAVIOR]") {
		preset := t.number(r.Index, "[SUMMON OBJECTS BY PRESET WITH LOCATION]")
		if preset == 0 {
			continue
		}
		if len(j.Presets[preset]) == 0 {
			return fmt.Errorf("unknown heroes preset %d", preset)
		}
		var step uint32
		for _, set := range t.rows(r.Index, "[SET]") {
			if len(set.Cells) == 2 && set.Cells[0].Text == "[PHASE]" {
				v, err := judgmentUint(set.Cells[1])
				if err != nil || step != 0 {
					return fmt.Errorf("invalid heroes phase")
				}
				step = v
			}
		}
		if step < 1 || step > 3 || j.PhasePresets[step-1] != 0 {
			return fmt.Errorf("invalid heroes preset phase %d", step)
		}
		j.PhasePresets[step-1] = preset
		if step == 3 {
			row := t.one(r.Index, "[SET TIMER]")
			if len(row.Cells) != 3 || row.Cells[0].Text != "[TIMER : LAST SHOW]" {
				return fmt.Errorf("missing last show timer")
			}
			n, err := judgmentUint(row.Cells[2])
			if err != nil || n == 0 {
				return fmt.Errorf("invalid last show timer")
			}
			j.FinalSeconds = n
		}
	}
	if slices.Contains(j.PhasePresets[:], 0) {
		return fmt.Errorf("incomplete heroes phases")
	}
	return nil
}

func (j *MichaelaJudgment) readObjects(t judgmentRows) error {
	j.Objects = map[string]MichaelaJudgmentObject{}
	ids := map[uint32]string{}
	var main int
	for _, row := range t.rows(t.one(-1, "[OBJECTS]").Index, "[OBJECT]") {
		k := row.Index
		name := t.text(k, "[TYPE]")
		o := MichaelaJudgmentObject{
			ID: t.number(k, "[INDEX]"), Dungeon: t.number(k, "[DUNGEON INDEX]"), Boss: t.number(k, "[BOSS INDEX]"),
			StateSymbol: j.SymbolIDs[t.text(k, "[STATE SYMBOL]")],
			HP:          t.number(k, "[STATIC HP]"), JudgmentDungeon: t.number(k, "[JUDGMENT DUNGEON INDEX]"),
			JudgmentThreshold: t.number(k, "[JUDGMENT DUNGEON THRESHOLD]"),
			AfterJudgment:     t.number(k, "[JUDGMENT AFTER UI OBJECT]"), SharedHP: t.number(k, "[SHARE HP INFO OBJECT]"),
		}
		if o.ID == 0 || o.StateSymbol == 0 || o.Dungeon == 0 || ids[o.ID] != "" || name == "" || j.Objects[name].ID != 0 || (name != "5P_LAST_SHOW" && (o.Boss == 0 || o.HP == 0)) {
			return fmt.Errorf("invalid heroes object %s", name)
		}
		o.Face = -1 // Inner combat and the closing show have no face row.
		if face := t.one(k, "[FACE IMAGE INDEX]"); face.Index != -2 {
			if len(face.Cells) != 1 {
				return fmt.Errorf("invalid face for %s", name)
			}
			c := face.Cells[0]
			if (c.Type != 4 && c.Type != 5) || c.Number < -1 || c.Number > 255 || c.Number != float64(int32(c.Number)) {
				return fmt.Errorf("invalid face index for %s", name)
			}
			o.Face = int32(c.Number)
		} else if name != "1P_INNER_MICHAELA" && name != "5P_LAST_SHOW" {
			return fmt.Errorf("missing face for %s", name)
		}
		o.OpensInner = t.text(k, "[JUDGMENT EFFECT]") == "INNER_DUNGEON_OPEN"
		locks, err := conquestNumbers(t.one(k, "[HP LOCK]"))
		if err != nil {
			return err
		}
		o.Locks = locks
		if len(locks) > 0 {
			success := t.one(t.one(k, "[SUMMON EFFECT]").Index, "[SUCCESS]").Cells
			if len(success) < 4 || success[0].Text != "SYSTEM" || success[1].Text != "INIT HP LOCK" || success[2].Text != name {
				return fmt.Errorf("missing initial HP lock for %s", name)
			}
			active, err := judgmentUint(success[3])
			if err != nil || int(active) >= len(locks) || locks[active] == 0 || locks[active] >= o.HP {
				return fmt.Errorf("invalid initial HP lock for %s", name)
			}
			o.LockedHP = locks[active]
		}
		ids[o.ID] = name
		j.Objects[name] = o
		if name == "1P_APOSTLE_MICHAELA" {
			main = k
		}
	}
	first := j.Objects["1P_APOSTLE_MICHAELA"]
	if first.JudgmentDungeon == 0 || first.JudgmentThreshold == 0 || first.AfterJudgment == 0 ||
		j.Objects[ids[first.AfterJudgment]].Dungeon != first.JudgmentDungeon || j.Objects["1P_INNER_MICHAELA"].SharedHP != first.ID {
		return fmt.Errorf("missing heroes judgment transition")
	}
	for _, r := range t.rows(t.one(main, "[JUDGMENT]").Index, "[INTERVAL TIMER]") {
		if len(r.Cells) != 3 || r.Cells[0].Text != "[TIMER : JUDGMENT GAUGE]" {
			return fmt.Errorf("invalid judgment timer")
		}
		n, err := judgmentUint(r.Cells[2])
		if err != nil || n == 0 {
			return fmt.Errorf("invalid judgment interval")
		}
		j.Intervals = append(j.Intervals, n)
	}
	if err := j.readRings(t, t.one(main, "[SANCTUARY LAYER]").Index); err != nil {
		return err
	}
	j.Presets = map[uint32]map[uint32]string{}
	for _, r := range t.rows(t.one(-1, "[OBJECT PRESETS WITH LOCATION]").Index, "[OBJECT PRESET]") {
		id := t.number(r.Index, "[INDEX]")
		cells := t.one(r.Index, "[OBJECT LOCATION]").Cells
		if id == 0 || j.Presets[id] != nil || len(cells) == 0 || len(cells)%2 != 0 {
			return fmt.Errorf("invalid heroes preset %d", id)
		}
		places := map[uint32]string{}
		for i := 0; i < len(cells); i += 2 {
			name := cells[i].Text
			loc, err := judgmentUint(cells[i+1])
			_, ok := j.Locations[loc]
			if err != nil || !ok || places[loc] != "" || j.Objects[name].ID == 0 {
				return fmt.Errorf("invalid preset %d location for %s", id, name)
			}
			places[loc] = name
		}
		j.Presets[id] = places
	}
	return nil
}

func (j *MichaelaJudgment) readRings(t judgmentRows, parent int) error {
	j.Candidates = map[string][]string{}
	seen := map[string]bool{}
	for _, r := range t.rows(parent, "[CANDIDATE]") {
		if len(r.Cells) != 2 {
			return fmt.Errorf("invalid ring candidate")
		}
		name, group := r.Cells[0].Text, r.Cells[1].Text
		if group == "" || seen[name] || j.Objects[name].ID == 0 {
			return fmt.Errorf("invalid ring candidate %q", name)
		}
		j.Candidates[group] = append(j.Candidates[group], name)
		seen[name] = true
	}
	rings := t.rows(parent, "[RING]")
	if len(rings) != 3 || len(j.Intervals) != len(rings) {
		return fmt.Errorf("incomplete judgment rings or timers")
	}
	j.Rings = make([]MichaelaJudgmentRing, len(rings))
	used := map[uint32]bool{}
	required := map[string]uint32{}
	for _, r := range rings {
		idx, err := conquestNumbers(t.one(r.Index, "[RING INDEX]"))
		if err != nil || len(idx) != 1 || int(idx[0]) >= len(rings) || j.Rings[idx[0]].Counts != nil {
			return fmt.Errorf("invalid ring index")
		}
		locs, err := conquestNumbers(t.one(r.Index, "[LOCATIONS]"))
		if err != nil || len(locs) == 0 {
			return fmt.Errorf("missing ring locations")
		}
		for _, loc := range locs {
			l := j.Locations[loc]
			if used[loc] || l.Dungeon != j.Field || !slices.Contains(l.Phases, 1) {
				return fmt.Errorf("invalid ring location %d", loc)
			}
			used[loc] = true
		}
		counts := map[string]uint32{}
		var sum uint32
		for _, count := range t.rows(r.Index, "[CATEGORY COUNT]") {
			if len(count.Cells) != 2 {
				return fmt.Errorf("invalid ring count")
			}
			group := count.Cells[0].Text
			n, err := judgmentUint(count.Cells[1])
			if err != nil || n == 0 || counts[group] != 0 || int(n) > len(j.Candidates[group]) {
				return fmt.Errorf("invalid ring category %q", group)
			}
			counts[group] = n
			required[group] += n
			sum += n
		}
		if sum == 0 || int(sum) > len(locs) {
			return fmt.Errorf("invalid ring capacity")
		}
		j.Rings[idx[0]] = MichaelaJudgmentRing{Locations: locs, Counts: counts}
	}
	for group, names := range j.Candidates {
		if int(required[group]) != len(names) {
			return fmt.Errorf("incomplete ring category %s", group)
		}
	}
	return nil
}
