package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const Training567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

func ImportTraining567(a *pvf.Archive) (map[uint32]Dungeon, error) {
	if a == nil || a.Snapshot().Checksum != Training567Source {
		return nil, fmt.Errorf("training source mismatch")
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	out := map[uint32]Dungeon{}
	read := func(id uint32, ext, path string) (Script, error) {
		if path == "" {
			return Script{}, fmt.Errorf("missing training index %d", id)
		}
		return exactNativeSupplement567(a, path)
	}
	for _, id := range []uint32{5000, 7142, 100003314, 100003651, 100003652, 100003653, 100003654} {
		script, e := read(id, "dgn", idx.dungeons[id])
		if e != nil {
			return nil, e
		}
		starts := conquestPositions(section(script.Cells, "[start map]"), 2)
		if len(starts) != 1 {
			return nil, fmt.Errorf("training %d start", id)
		}
		d := Dungeon{ID: id, Source: script, Start: starts[0], Boss: starts[0], NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true, MinimumLevel: conquestValue(script.Cells, "minimum required level"), Basis: 1}
		grid := section(script.Cells, "[map specification]")
		if len(grid) != 4 && len(grid) != 12 {
			return nil, fmt.Errorf("training %d grid", id)
		}
		for i := 0; i < len(grid); i += 4 {
			xy := conquestPositions(grid[i+1:i+3], 2)
			mid := conquestUint(grid[i+3])
			if len(xy) != 1 || grid[i].Text != "map" {
				return nil, fmt.Errorf("training %d invalid grid", id)
			}
			ms, e := read(mid, "map", idx.maps[mid])
			if e != nil {
				return nil, e
			}
			d.Rooms = append(d.Rooms, Room{ID: mid, X: xy[0][0], Y: xy[0][1], Source: ms})
		}
		if d.MinimumLevel != 1 {
			return nil, fmt.Errorf("training %d unexpected level", id)
		}
		out[id] = d
	}
	return out, nil
}
