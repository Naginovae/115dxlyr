package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

// ImportTrainingRooms covers the public Pungjin rooms. 100003314 has
// [gm only enter dungeon]; class trials and raid practice have other rules.
func ImportTrainingRooms(a *pvf.Archive) (map[uint32]Dungeon, error) {
	if a == nil {
		return nil, fmt.Errorf("missing training archive")
	}
	dungeons, err := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if err != nil {
		return nil, err
	}
	maps, err := ordinaryIndexedPaths(a, "list/map.lst")
	if err != nil {
		return nil, err
	}
	normalize := func(path string) string { return strings.ToLower(strings.ReplaceAll(path, "\\", "/")) }
	out := make(map[uint32]Dungeon)
	for id, suffix := range map[uint32]string{
		5000: "", 100003651: "_movedungeon", 100003652: "_movedungeon_eachmap",
		100003653: "_movedungeon_keepstate", 100003654: "_movedungeon_keepstate_eachmap",
	} {
		path := normalize(dungeons[id])
		if path == "" {
			continue
		}
		if path != "dungeon/poongjintrainingroom/poongjintrainingroom"+suffix+".dgn" {
			return nil, fmt.Errorf("unexpected training dungeon %d: %s", id, path)
		}
		src, err := ReadScript(a, path)
		if err != nil {
			return nil, err
		}
		d, err := projectTrainingRoom(id, src)
		if err != nil {
			return nil, err
		}
		for i := range d.Rooms {
			r := &d.Rooms[i]
			path := normalize(maps[r.ID])
			if !strings.HasPrefix(path, "map/poongjintrainingroom/") {
				return nil, fmt.Errorf("unexpected training map %d: %s", r.ID, path)
			}
			m, err := ReadScript(a, path)
			if err != nil {
				return nil, err
			}
			bound := false
			for _, t := range section(m.Cells, "[dungeon]") {
				bound = bound || t.Type == 0 && t.Value == int32(id)
			}
			if !bound || len(sectionCells(m.Cells, "[monster]")) != 0 || len(sectionCells(m.Cells, "[ai character]")) != 0 {
				return nil, fmt.Errorf("unexpected training map binding or actors %d/%d", id, r.ID)
			}
			r.Source = m
		}
		out[id] = d
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no training room in dungeon index")
	}
	return out, nil
}

func projectTrainingRoom(id uint32, src Script) (Dungeon, error) {
	c := src.Cells
	level := section(c, "[minimum required level]")
	if len(level) != 1 || level[0].Type != 0 || level[0].Value < 1 || level[0].Value > 255 ||
		!roadInts(section(c, "[designate dungeon difficulty]"), 0) || hasSection(c, "[gm only enter dungeon]") ||
		hasSection(c, "[entry cost]") || hasSection(c, "[quest connection]") {
		return Dungeon{}, fmt.Errorf("unexpected training room rules %d", id)
	}
	d, err := projectMazeLayout(Dungeon{ID: id, Source: src, MinimumLevel: uint32(level[0].Value),
		TrainingRoom: true, NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true})
	if err != nil {
		return Dungeon{}, err
	}
	// The multi-room maps allow direct warps, including left <-> right.
	width, first := 1, uint32(36250)
	if id != 5000 {
		width, first = 3, 100010442
		if !roadInts(sectionCells(c, "[source grid pos]"), -1, -1, -1, -1, -1, -1) ||
			!roadInts(sectionCells(c, "[dest grid pos]"), 0, 0, 1, 0, 2, 0) {
			return Dungeon{}, fmt.Errorf("unexpected training room warp routes %d", id)
		}
	}
	if !roadInts(section(c, "[size]"), int32(width), 1) || len(d.Rooms) != width ||
		d.Start != [2]byte{byte(width / 2), 0} || d.Boss != d.Start {
		return Dungeon{}, fmt.Errorf("unexpected training room grid %d", id)
	}
	for i, r := range d.Rooms {
		if r.ID != first+uint32(i) || r.X != byte(i) || r.Y != 0 || len(r.Layered) != 0 {
			return Dungeon{}, fmt.Errorf("unexpected training room cell %d/%d", id, r.ID)
		}
	}
	return d, nil
}
