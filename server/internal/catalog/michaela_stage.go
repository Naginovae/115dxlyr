package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

// ImportMichaelaStages exposes only each stage's opening combat room. The
// raid session owns progression, so keep the source boss position and actor
// ranks even when a boss is already present in that room.
func ImportMichaelaStages(a *pvf.Archive) (map[uint32]Dungeon, error) {
	paths, err := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if err != nil {
		return nil, err
	}
	maps, err := ordinaryIndexedPaths(a, "list/map.lst")
	if err != nil {
		return nil, err
	}
	monsters, err := ordinaryIndexedPaths(a, "list/monster.lst")
	if err != nil {
		return nil, err
	}
	load := func(id uint32, single bool) (Dungeon, error) {
		if paths[id] == "" {
			return Dungeon{}, fmt.Errorf("missing dungeon index")
		}
		source, err := ResolveScript(a, paths[id])
		if err != nil {
			return Dungeon{}, err
		}
		d, err := projectMichaelaStage(id, source, single)
		if err != nil {
			return Dungeon{}, err
		}
		r := &d.Rooms[0]
		if maps[r.ID] == "" {
			return Dungeon{}, fmt.Errorf("missing map index %d", r.ID)
		}
		r.Source, err = ResolveScript(a, maps[r.ID])
		if err != nil {
			return Dungeon{}, err
		}
		r.Monsters, err = projectMonsters(r.Source, d.Basis)
		if err != nil {
			return Dungeon{}, err
		}
		if len(r.Monsters) == 0 || len(r.Monsters) > 255 || len(section(r.Source.Cells, "[ai character]")) != 0 {
			return Dungeon{}, fmt.Errorf("invalid opening actors in map %d", r.ID)
		}
		for _, m := range r.Monsters {
			if monsters[m.Template] == "" {
				return Dungeon{}, fmt.Errorf("missing monster index %d", m.Template)
			}
			if _, err := ResolveScript(a, monsters[m.Template]); err != nil {
				return Dungeon{}, err
			}
		}
		return d, nil
	}
	stages := make(map[uint32]Dungeon)
	for id := uint32(100005126); id <= 100005136; id++ {
		d, err := load(id, false)
		if err != nil {
			return nil, fmt.Errorf("Michaela stage %d: %w", id, err)
		}
		stages[id] = d
	}
	// The CN cache may index a weekly solo map without including its script.
	// Each week stands alone. Never substitute a different room or week.
	for id := uint32(100005226); id <= 100005229; id++ {
		if d, err := load(id, true); err == nil {
			stages[id] = d
		}
	}
	return stages, nil
}

func projectMichaelaStage(id uint32, source Script, single bool) (Dungeon, error) {
	kind := section(source.Cells, "[dungeon type]")
	level, _, ok := ordinarySingleInt(source.Cells, "[minimum required level]")
	if !ok || level < 1 || level > 255 || len(kind) != 1 || kind[0].Text != "michaela raid object" ||
		!hasSection(source.Cells, "[disable drop item]") || !hasSection(source.Cells, "[no fatigue]") ||
		!hasSection(source.Cells, "[no experience monster and result]") ||
		(!single && !hasSection(source.Cells, "[disable clear reward]")) {
		return Dungeon{}, fmt.Errorf("unexpected Michaela combat rules")
	}
	if len(sectionCellGroups(source.Cells, "[maze info]")) != 1 || len(sectionCellGroups(source.Cells, "[start map]")) != 1 {
		return Dungeon{}, fmt.Errorf("ambiguous Michaela maze")
	}
	projected := source
	if single {
		// Weekly scripts also list resume points. Only the explicit default
		// is an initial entry and it must be one of the declared starts.
		starts := section(source.Cells, "[start map]")
		entry := sectionCells(source.Cells, "[default start map]")
		if len(entry) != 2 || len(starts)%2 != 0 {
			return Dungeon{}, fmt.Errorf("missing weekly entrance")
		}
		found := false
		for i := 0; i < len(starts); i += 2 {
			if starts[i].Type != 0 || starts[i+1].Type != 0 {
				return Dungeon{}, fmt.Errorf("invalid weekly start")
			}
			found = found || (starts[i].Value == entry[0].Value && starts[i+1].Value == entry[1].Value)
		}
		if !found {
			return Dungeon{}, fmt.Errorf("weekly entrance not in start list")
		}
		projected.Cells = slices.Concat([]pvf.Token{{Type: 3, Text: "[start map]"}}, entry, source.Cells)
	}
	d, err := projectMaze(id, projected, false)
	if err != nil {
		return Dungeon{}, err
	}
	var entrance []Room
	for _, r := range d.Rooms {
		if [2]byte{r.X, r.Y} == d.Start {
			entrance = append(entrance, r)
		}
	}
	if len(entrance) != 1 || len(entrance[0].Layered) != 0 {
		return Dungeon{}, fmt.Errorf("missing or ambiguous Michaela entrance")
	}
	d.Source = source
	d.MinimumLevel = uint32(level)
	d.NoExperience = true
	d.ExcludeGoldDrop = true
	d.Rooms = entrance
	return d, nil
}
