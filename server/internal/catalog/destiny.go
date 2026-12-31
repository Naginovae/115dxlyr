package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const DestinyDungeonID = 400001963

// ImportDestinyDungeon resolves the entry room only. Its phase-shift maps are
// run by the event on the client and are not ordinary dungeon selections.
func ImportDestinyDungeon(a *pvf.Archive) (Dungeon, error) {
	indexed := func(list string, id uint32) (Script, error) {
		index, err := ordinaryIndexedPaths(a, list)
		if err != nil {
			return Script{}, err
		}
		if index[id] == "" {
			return Script{}, fmt.Errorf("missing %d in %s", id, list)
		}
		return ResolveScript(a, index[id])
	}
	source, err := indexed("list/dungeon.lst", DestinyDungeonID)
	if err != nil {
		return Dungeon{}, err
	}
	d, err := projectMaze(DestinyDungeonID, source, false)
	if err != nil {
		return Dungeon{}, err
	}
	if !d.NoFatigue || !d.NoExperience || !hasSection(source.Cells, "[disable clear reward]") ||
		hasSection(source.Cells, "[entry cost]") || len(d.Rooms) != 1 || d.Rooms[0].ID != 400005147 || d.Start != d.Boss {
		return Dungeon{}, fmt.Errorf("unsupported destiny dungeon rules")
	}
	for tag, want := range map[string]int32{"[minimum required level]": 100, "[coin limit]": 0, "[limit party count]": 1, "[free skill consume item]": 1} {
		t := section(source.Cells, tag)
		if len(t) != 1 || t[0].Type != 0 || t[0].Value != want {
			return Dungeon{}, fmt.Errorf("unexpected destiny rule %s", tag)
		}
	}
	d.MinimumLevel = 100
	room := &d.Rooms[0]
	room.Source, err = indexed("list/map.lst", room.ID)
	if err != nil {
		return Dungeon{}, err
	}
	room.Monsters, err = projectMonsters(room.Source, d.Basis)
	if err != nil {
		return Dungeon{}, err
	}
	if len(room.Monsters) != 2 || room.Monsters[0].Template != 407003951 || room.Monsters[1].Template != 500000186 ||
		!hasSection(room.Source.Cells, "[phase shift map]") || d.Start != [2]byte{room.X, room.Y} {
		return Dungeon{}, fmt.Errorf("unexpected destiny starting map")
	}
	return d, nil
}
