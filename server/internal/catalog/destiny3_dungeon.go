package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

const (
	Destiny3DungeonID = 400002337
	destiny3StartMap  = 400007730
)

// ImportDestiny3Dungeon projects the single entry room. The phase list drives
// the client event, not ordinary maze doors. Event 4171 also existed in II.
func ImportDestiny3Dungeon(a *pvf.Archive) (Dungeon, error) {
	if a == nil {
		return Dungeon{}, fmt.Errorf("missing destiny III archive")
	}
	indexed := func(list string, id uint32, expected string) (Script, error) {
		index, err := ordinaryIndexedPaths(a, list)
		if err != nil {
			return Script{}, err
		}
		if !strings.EqualFold(strings.ReplaceAll(index[id], "\\", "/"), expected) {
			return Script{}, fmt.Errorf("unexpected destiny III index %s for %d", list, id)
		}
		return ReadScript(a, expected)
	}
	source, err := indexed("list/dungeon.lst", Destiny3DungeonID, destiny3TownRoot+"/dungeon/decisionsuntodestiny3.dgn")
	if err != nil {
		return Dungeon{}, err
	}
	start, err := indexed("list/map.lst", destiny3StartMap, destiny3TownRoot+"/map/destinystart/lv_event_destinystart_01.map")
	if err != nil {
		return Dungeon{}, err
	}
	return projectDestiny3Dungeon(source, start)
}

func projectDestiny3Dungeon(source, start Script) (Dungeon, error) {
	d, err := projectMaze(Destiny3DungeonID, source, false)
	if err != nil {
		return Dungeon{}, err
	}
	mode := section(source.Cells, "[dungeon mode script]")
	if len(mode) != 1 || mode[0].Text != "DecisionsUntoDestiny3" || !d.NoFatigue || !d.NoExperience ||
		!hasSection(source.Cells, "[disable clear reward]") || hasSection(source.Cells, "[entry cost]") ||
		len(d.Rooms) != 1 || d.Rooms[0].ID != destiny3StartMap || d.Start != d.Boss {
		return Dungeon{}, fmt.Errorf("invalid destiny III dungeon rules")
	}
	for tag, want := range map[string]int32{
		"[minimum required level]": 115, "[limit party count]": 1, "[coin limit]": 0,
		"[free skill consume item]": 1, "[enter without fatigue]": 1,
	} {
		if !roadInts(section(source.Cells, tag), want) {
			return Dungeon{}, fmt.Errorf("unexpected destiny III rule %s", tag)
		}
	}
	d.MinimumLevel = 115
	room := &d.Rooms[0]
	room.Source = start
	room.Monsters, err = projectMonsters(start, d.Basis)
	if err != nil {
		return Dungeon{}, err
	}
	if !roadInts(section(start.Cells, "[dungeon]"), Destiny3DungeonID) || d.Start != [2]byte{room.X, room.Y} ||
		len(room.Monsters) != 2 || room.Monsters[0].Template != 407005622 || room.Monsters[1].Template != 500000186 ||
		!hasSection(start.Cells, "[phase shift map]") {
		return Dungeon{}, fmt.Errorf("invalid destiny III starting room")
	}
	// Current map (-1), recovery, five groups of normal/named/boss, shop and treasure.
	phases := sectionCells(start.Cells, "[map index]")
	if len(phases) != 19 || !roadInts(phases[:1], -1) {
		return Dungeon{}, fmt.Errorf("invalid destiny III phase list")
	}
	for i, p := range phases[1:] {
		if p.Type != 0 || p.Value != destiny3StartMap+1+int32(i) {
			return Dungeon{}, fmt.Errorf("unexpected destiny III phase %d", i+1)
		}
	}
	return d, nil
}
