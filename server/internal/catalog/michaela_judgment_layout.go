package catalog

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
)

type MichaelaJudgmentPlacement struct {
	Phase, Preset, Location uint32
	Name, Category          string
	Ring                    int // -1 for fixed preset objects; 0..2 use the authored ring index.
	ObjectID, Dungeon, Boss uint32
	HP, LockedHP            uint32
	Locked                  bool // entry gate, distinct from a boss's HP floor
}

// Layout returns one initial placement per object, including each later
// preset separately. Only the current phase should be projected to the board.
// Randomization is local: the source fixes category counts, not a seed.
func (j *MichaelaJudgment) Layout(rnd OrdinaryRandom) ([]MichaelaJudgmentPlacement, error) {
	if j == nil || rnd == nil || len(j.Rings) != 3 || len(j.Candidates) == 0 || j.InitialSymbols["[MAX JUDGMENT COUNT]"] != uint32(len(j.Rings)) {
		return nil, fmt.Errorf("incomplete judgment layout")
	}
	inner, ok := j.InitialSymbols["[JUDGMENT INNER OPEN]"]
	if !ok || inner > 1 {
		return nil, fmt.Errorf("missing or invalid inner gate")
	}
	var layout []MichaelaJudgmentPlacement
	objects := map[uint32]bool{}
	occupied := map[[2]uint32]bool{}
	place := func(phase, location uint32, name, category string, ring int) error {
		o, found := j.Objects[name]
		loc, known := j.Locations[location]
		if !known || !found || o.ID == 0 || o.Dungeon == 0 || j.Dungeons[o.Dungeon].ID != o.Dungeon {
			return fmt.Errorf("unresolved heroes placement %s at %d", name, location)
		}
		// The last show belongs to UI phase two, with its own [PHASE] 3 preset.
		if !slices.Contains(loc.Phases, min(phase, 2)) || ring >= 0 && loc.Dungeon != j.Field {
			return fmt.Errorf("invalid phase %d at %d", phase, location)
		}
		key := [2]uint32{phase, location}
		if objects[o.ID] || occupied[key] {
			return fmt.Errorf("duplicate heroes placement %s at %d", name, location)
		}
		objects[o.ID] = true
		occupied[key] = true
		lockedHP := o.LockedHP
		if o.SharedHP != 0 {
			owner := j.Objects["1P_APOSTLE_MICHAELA"]
			if o.SharedHP != owner.ID || o.HP != owner.HP {
				return fmt.Errorf("invalid HP sharing for %s", name)
			}
			lockedHP = owner.LockedHP
		}
		if o.LockedHP != 0 && (!slices.Contains(o.Locks, o.LockedHP) || o.LockedHP >= o.HP) || len(o.Locks) > 0 && o.LockedHP == 0 {
			return fmt.Errorf("invalid HP lock for %s", name)
		}
		boss := o.Boss
		if boss == 0 {
			// The closing object specifies only its dungeon. Its script names
			// the final actor in [hunt boss].
			hunt := section(j.Dungeons[o.Dungeon].Source.Cells, "[hunt boss]")
			if name != "5P_LAST_SHOW" || len(hunt) != 2 || hunt[0].Value <= 0 {
				return fmt.Errorf("missing boss for %s", name)
			}
			boss = uint32(hunt[0].Value)
		}
		layout = append(layout, MichaelaJudgmentPlacement{
			Phase: phase, Preset: j.PhasePresets[phase-1], Location: location, Name: name, Category: category, Ring: ring,
			ObjectID: o.ID, Dungeon: o.Dungeon, Boss: boss, HP: o.HP, LockedHP: lockedHP,
			Locked: name == "1P_INNER_MICHAELA" && inner == 0,
		})
		return nil
	}
	for i, preset := range j.PhasePresets {
		if preset == 0 || len(j.Presets[preset]) == 0 {
			return nil, fmt.Errorf("missing heroes preset for phase %d", i+1)
		}
		for loc, name := range j.Presets[preset] {
			if err := place(uint32(i+1), loc, name, "", -1); err != nil {
				return nil, err
			}
		}
	}
	// The post-judgment replacement is deliberately absent until its trigger.
	// A missing fixed object would leave a usable-looking but unwinnable board.
	for _, name := range []string{"1P_APOSTLE_MICHAELA", "1P_INNER_MICHAELA", "2P_TRUTH_PIERCER", "5P_LAST_SHOW"} {
		if !objects[j.Objects[name].ID] {
			return nil, fmt.Errorf("missing preset object %s", name)
		}
	}
	// Use sorted category keys so that replaying the same RNG gives the same
	// assignments, independent of the Go map iteration order.
	pools := make(map[string][]string)
	for _, group := range slices.Sorted(maps.Keys(j.Candidates)) {
		pools[group] = slices.Clone(j.Candidates[group])
		if err := shuffleJudgment(rnd, pools[group]); err != nil {
			return nil, err
		}
	}
	reserved := map[uint32]bool{}
	for i, ring := range j.Rings {
		locations := slices.Clone(ring.Locations)
		for _, loc := range locations {
			if reserved[loc] || occupied[[2]uint32{1, loc}] || j.Locations[loc].Dungeon != j.Field {
				return nil, fmt.Errorf("duplicate or invalid ring location %d", loc)
			}
			reserved[loc] = true
		}
		if err := shuffleJudgment(rnd, locations); err != nil {
			return nil, err
		}
		for _, group := range slices.Sorted(maps.Keys(ring.Counts)) {
			n := ring.Counts[group]
			if n == 0 || int(n) > len(pools[group]) || int(n) > len(locations) {
				return nil, fmt.Errorf("insufficient heroes group %s", group)
			}
			for k, name := range pools[group][:n] {
				if err := place(1, locations[k], name, group, i); err != nil {
					return nil, err
				}
			}
			pools[group] = pools[group][n:]
			locations = locations[n:]
		}
	}
	for group, pool := range pools {
		if len(pool) > 0 {
			return nil, fmt.Errorf("unplaced heroes group %s", group)
		}
	}
	if objects[j.Objects["1P_APOSTLE_MICHAELA"].AfterJudgment] {
		return nil, fmt.Errorf("post-judgment replacement placed before trigger")
	}
	slices.SortFunc(layout, func(a, b MichaelaJudgmentPlacement) int {
		if n := cmp.Compare(a.Phase, b.Phase); n != 0 {
			return n
		}
		return cmp.Compare(a.Location, b.Location)
	})
	return layout, nil
}

func shuffleJudgment[T any](rnd OrdinaryRandom, items []T) error {
	for i := len(items) - 1; i > 0; i-- {
		n, err := rnd.NextInt(int64(i + 1))
		if err != nil {
			return err
		}
		if n < 0 || n > int64(i) {
			return fmt.Errorf("invalid judgment roll %d of %d", n, i+1)
		}
		items[i], items[n] = items[n], items[i]
	}
	return nil
}
