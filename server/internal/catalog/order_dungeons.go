package catalog

import (
	"fmt"
	"math"
	"slices"

	"dnflocal/internal/pvf"
)

const endkeeperDungeonID uint32 = 100005014

// ImportOrderDungeons reads the single-room Endkeeper and Boundary dungeons.
// Multiple mazes may point to the same map. Their indices and rates are still
// distinct and must survive selection and entry.
func ImportOrderDungeons(a *pvf.Archive) (Dungeons, error) {
	out := Dungeons{Source: a.Snapshot()}
	paths, err := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if err != nil {
		return Dungeons{}, err
	}
	maps, err := ordinaryIndexedPaths(a, "list/map.lst")
	if err != nil {
		return Dungeons{}, err
	}
	var tables orderEntryTables
	for _, id := range []uint32{endkeeperDungeonID, 100005067, 100005068} {
		name, ok := paths[id]
		if !ok {
			continue // Not every source has every difficulty.
		}
		if tables.materials == nil {
			_, hasEndkeeper := paths[endkeeperDungeonID]
			tables, err = readOrderEntryTables(a, hasEndkeeper)
			if err != nil {
				return Dungeons{}, err
			}
		}
		source, err := ResolveScript(a, name)
		if err != nil {
			return Dungeons{}, fmt.Errorf("order dungeon %d: %w", id, err)
		}
		mazes, err := projectOrderMazes(id, source)
		if err != nil {
			return Dungeons{}, fmt.Errorf("order dungeon %d: %w", id, err)
		}
		if err := tables.apply(mazes); err != nil {
			return Dungeons{}, fmt.Errorf("order dungeon %d entry: %w", id, err)
		}
		for _, maze := range mazes {
			d := maze.dungeon
			r := &d.Rooms[0]
			path, ok := maps[r.ID]
			if !ok {
				return Dungeons{}, fmt.Errorf("order dungeon %d map %d missing from list/map.lst", id, r.ID)
			}
			r.Source, err = ResolveScript(a, path)
			if err == nil {
				err = populateOrderRoom(r, d.Basis, maze.target)
			}
			if err != nil {
				return Dungeons{}, fmt.Errorf("order dungeon %d maze %d map %d: %w", id, d.MazeIndex, r.ID, err)
			}
			out.Dungeons = append(out.Dungeons, d)
		}
	}
	return out, nil
}

type orderMaze struct {
	dungeon Dungeon
	target  uint32
}

func projectOrderMazes(id uint32, source Script) ([]orderMaze, error) {
	kind := section(source.Cells, "[dungeon type]")
	if len(kind) != 1 || kind[0].Type != 6 || (kind[0].Text != "endkeeper of order" && kind[0].Text != "boundary of attunement") ||
		hasSection(source.Cells, "[quest connection]") {
		return nil, fmt.Errorf("unsupported ordinary dungeon type")
	}
	level, _, valid := ordinarySingleInt(source.Cells, "[minimum required level]")
	if !valid || level < 1 || level > math.MaxUint8 {
		return nil, fmt.Errorf("invalid minimum level")
	}
	fatigue, _, valid := ordinarySingleInt(source.Cells, "[use fatigue only start dungeon]")
	if !valid || fatigue < 1 || fatigue > math.MaxUint16 {
		return nil, fmt.Errorf("invalid entry fatigue")
	}
	// The source puts global settings such as [disable exp], fatigue and
	// [exclude gold drop] AFTER the final maze. Keep that trailer for every
	// projection, but never read room or victory rules from another variant.
	var starts []int
	end := 0
	for i, t := range source.Cells {
		if t.Type == 3 && t.Text == "[maze info]" {
			starts = append(starts, i)
		}
		if t.Type == 3 && t.Text == "[/clear condition]" {
			end = i + 1
		}
	}
	if len(starts) == 0 || len(starts) > 256 || end <= starts[len(starts)-1] {
		return nil, fmt.Errorf("invalid maze list")
	}
	starts = append(starts, end)
	var out []orderMaze
	var total int64
	for index, start := range starts[:len(starts)-1] {
		block := source.Cells[start:starts[index+1]]
		weight, _, valid := ordinarySingleInt(block, "[maze chance rate]")
		if !valid || weight <= 0 {
			return nil, fmt.Errorf("maze %d invalid weight", index)
		}
		total += weight
		condition, err := textSingleBlock(block, "clear condition")
		if err != nil || len(condition) != 3 || condition[0].Type != 3 || condition[0].Text != "[hunt boss]" ||
			condition[1].Type != 0 || condition[1].Value <= 0 || condition[2].Type != 0 || condition[2].Value != 1 {
			return nil, fmt.Errorf("maze %d unsupported boss objective", index)
		}
		spec := sectionCells(block, "[map specification]")
		if len(spec) != 4 || spec[0].Text != "boss" {
			return nil, fmt.Errorf("maze %d must specify one boss map", index)
		}
		projected := source
		projected.Cells = slices.Concat(source.Cells[:starts[0]], block, source.Cells[end:])
		d, err := projectMaze(id, projected, false)
		if err != nil {
			return nil, fmt.Errorf("maze %d: %w", index, err)
		}
		if len(d.Rooms) != 1 || len(d.Rooms[0].Layered) != 0 || d.Start != d.Boss ||
			d.Start != [2]byte{d.Rooms[0].X, d.Rooms[0].Y} {
			return nil, fmt.Errorf("maze %d requires a single boss room", index)
		}
		d.Source = source
		d.MazeIndex = byte(index)
		d.MazeWeight = uint32(weight)
		d.MinimumLevel = uint32(level)
		d.EntryFatigue = uint16(fatigue)
		out = append(out, orderMaze{dungeon: d, target: uint32(condition[1].Value)})
	}
	if total != 1_000_000 {
		return nil, fmt.Errorf("incomplete maze weights: %d", total)
	}
	return out, nil
}

func populateOrderRoom(r *Room, basis int32, target uint32) error {
	monsters, err := projectMonsters(r.Source, basis)
	if err != nil {
		return err
	}
	// The normal session completes on a ranked boss death. Only use this
	// path if that event exactly matches the source's [hunt boss] condition.
	found := false
	for _, m := range monsters {
		if m.Rank != 3 {
			continue
		}
		if found || m.Team == 0 || m.Template != target {
			return fmt.Errorf("ranked boss does not uniquely match target %d", target)
		}
		found = true
	}
	if !found || len(section(r.Source.Cells, "[ai character]")) != 0 {
		return fmt.Errorf("unsupported room for boss %d", target)
	}
	r.Monsters = monsters
	return nil
}
