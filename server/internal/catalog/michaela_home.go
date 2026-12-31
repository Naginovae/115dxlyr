package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// ImportMichaelaHome projects only the staging room. The other cells of
// waiting_room.dgn belong to later scripted events, not to a clearable maze.
func ImportMichaelaHome(a *pvf.Archive) (Dungeon, error) {
	const home = 100005122
	paths, err := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if err != nil {
		return Dungeon{}, err
	}
	if paths[home] == "" {
		return Dungeon{}, fmt.Errorf("Michaela home absent")
	}
	source, err := ResolveScript(a, paths[home])
	if err != nil {
		return Dungeon{}, err
	}
	d, err := projectMaze(home, source, false)
	if err != nil {
		return Dungeon{}, err
	}
	kind := section(source.Cells, "[dungeon type]")
	level, _, ok := ordinarySingleInt(source.Cells, "[minimum required level]")
	if !ok || level < 1 || level > 255 || len(kind) != 1 || kind[0].Text != "michaela raid home" || !d.NoFatigue || !d.NoExperience || !hasSection(source.Cells, "[disable drop item]") || !hasSection(source.Cells, "[disable clear reward]") {
		return Dungeon{}, fmt.Errorf("unexpected Michaela home rules")
	}
	d.MinimumLevel = uint32(level)
	fame, err := ResolveScript(a, "etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return Dungeon{}, err
	}
	groups, err := textBlocks(fame.Cells, "specific info")
	if err != nil {
		return Dungeon{}, err
	}
	for _, block := range groups {
		index, _, ok := ordinarySingleInt(block, "[dungeon index]")
		if !ok || index != 100005125 {
			continue
		}
		channel, _, ok := ordinarySingleInt(block, "[channel kind]")
		if !ok || channel != 121 {
			continue
		}
		v, _, ok := ordinarySingleInt(block, "[channel enter min fame]")
		if !ok || v < 1 || d.MinimumFame != 0 {
			return Dungeon{}, fmt.Errorf("invalid Michaela channel fame")
		}
		d.MinimumFame = uint32(v)
	}
	if d.MinimumFame == 0 {
		return Dungeon{}, fmt.Errorf("missing Michaela channel fame")
	}
	maps, err := ordinaryIndexedPaths(a, "list/map.lst")
	if err != nil {
		return Dungeon{}, err
	}
	var start []Room
	for _, room := range d.Rooms {
		if [2]byte{room.X, room.Y} != d.Start {
			continue
		}
		if maps[room.ID] == "" || len(room.Layered) > 0 {
			return Dungeon{}, fmt.Errorf("missing or layered Michaela entrance")
		}
		room.Source, err = ResolveScript(a, maps[room.ID])
		if err != nil {
			return Dungeon{}, err
		}
		if len(section(room.Source.Cells, "[monster]")) != 0 || len(section(room.Source.Cells, "[ai character]")) != 0 {
			return Dungeon{}, fmt.Errorf("unexpected actors in Michaela entrance")
		}
		start = append(start, room)
	}
	if len(start) != 1 {
		return Dungeon{}, fmt.Errorf("ambiguous Michaela entrance")
	}
	d.Rooms = start
	d.Boss = [2]byte{255, 255}
	return d, nil
}
