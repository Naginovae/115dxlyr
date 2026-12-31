package main

import (
	"math"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func (l *legionSession) hpMultiplier() byte {
	switch l.content {
	case 106: // C2291 supplies the total multiplier, echoed in N2655.
		return max(1, min(l.view.Submode, 10))
	case 107: // C12 supplies a bonus, not the total.
		return 1 + byte(l.extraHPPercent/100)
	}
	return 1
}

// Index only the MOB records used by legion encounters. Missing or
// nonnumeric HP is handled at spawn time using the actor's current level.
func legionMonsterBases(a *pvf.Archive, rules map[uint16]catalog.LegionSolo) map[uint32]uint64 {
	cells, err := a.Tokens("list/monster.lst")
	if err != nil {
		return nil
	}
	paths, err := catalog.IndexedPaths(cells)
	if err != nil {
		return nil
	}
	bases := make(map[uint32]uint64)
	var collect func(catalog.Room)
	collect = func(r catalog.Room) {
		for _, m := range r.Monsters {
			if _, seen := bases[m.Template]; seen || m.Team == 0 || m.Template == 0 {
				continue
			}
			cells, err := a.Tokens(paths[m.Template])
			if err == nil {
				bases[m.Template] = legionBaseHP(cells)
			}
		}
		for _, layer := range r.LayerRooms {
			collect(layer)
		}
	}
	for _, rule := range rules {
		for _, d := range rule.Maps {
			for _, r := range d.Rooms {
				collect(r)
			}
		}
	}
	return bases
}

func legionBaseHP(cells []pvf.Token) uint64 {
	inAbility := false
	for i, t := range cells {
		// CN MOB ability entries use type 6 for the HP key, type 3 for section tags.
		if t.Type != 3 && t.Type != 6 {
			continue
		}
		switch strings.ToLower(t.Text) {
		case "[ability category]":
			inAbility = true
		case "[/ability category]":
			inAbility = false
		case "[hp max]":
			if !inAbility {
				continue
			}
			for _, v := range cells[i+1 : min(i+4, len(cells))] {
				if (v.Type == 0 || v.Type == 1) && v.Value > 0 {
					return uint64(v.Value)
				}
				if v.Type == 2 && v.Number > 0 && v.Number <= math.MaxInt64/10 {
					return max(1, uint64(math.RoundToEven(float64(v.Number))))
				}
			}
		}
	}
	return 0
}
