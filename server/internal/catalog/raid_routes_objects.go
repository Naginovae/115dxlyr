package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

// Each Sun/Moon node owns two authored mazes. The [boss map] field
// points at the empty staging room. The named event rooms list all eight
// dungeon owners, and both actors occur in every node's preload.
func (idx raidStartIndex) sunMoonEncounter(spec raidRouteSpec, id uint32, src Script, objects [][]pvf.Token, side int) (Dungeon, error) {
	name := [...]string{"rosalind", "savelli"}[side]
	mazes := sectionCellGroups(src.Cells, "[map specification]")
	if len(mazes) != 2 {
		return Dungeon{}, fmt.Errorf("unexpected Sun/Moon maze count")
	}
	maze := mazes[side]
	var spawn raidPlacement
	var body Script
	for i := 0; i+3 < len(maze); i += 4 {
		room := uint32(maze[i+3].Value)
		if !strings.HasSuffix(strings.ToLower(idx.maps[room]), "_"+name+".map") {
			continue
		}
		var err error
		body, err = ResolveScript(idx.archive, idx.maps[room])
		if err != nil {
			return Dungeon{}, err
		}
		owners := section(body.Cells, "[dungeon]")
		if len(section(body.Cells, "[event monster position]")) == 0 || !slices.ContainsFunc(owners, func(x pvf.Token) bool { return x.Type == 0 && uint32(x.Value) == id }) {
			return Dungeon{}, fmt.Errorf("unknown Sun/Moon map owner")
		}
		spawn.xy = maze[i+1 : i+3]
	}
	preload := section(src.Cells, "[preload monster]")
	for _, obj := range objects {
		key, num := section(obj, "[monster type]"), section(obj, "[monster index]")
		if len(key) != 1 || key[0].Text != name || len(num) != 1 || num[0].Type != 0 || num[0].Value <= 0 {
			continue
		}
		for i := 0; i+1 < len(preload); i += 2 {
			if preload[i].Type == 0 && preload[i].Value == num[0].Value {
				spawn.template = uint32(num[0].Value)
			}
		}
	}
	if len(spawn.xy) != 2 || spawn.template == 0 {
		return Dungeon{}, fmt.Errorf("unconfirmed Sun/Moon spawn")
	}
	projected := src
	projected.Cells = slices.Concat([]pvf.Token{{Type: 3, Text: "[map specification]"}}, maze, src.Cells)
	d, err := idx.raidBossRoom(spec, id, projected, nil, nil, spawn)
	if err == nil && d.ID != 0 {
		d.Source = src
		d.Rooms[0].Source = body
	}
	return d, err
}

// Single and match give Eldirh and Nabel one level-zero actor each.
// Place it at the dungeon's default entrance without inferring any of
// the multi-level mappings used by a different mode.
func nabelSingleActor(id uint32, objects [][]pvf.Token, src Script) raidPlacement {
	start := section(src.Cells, "[start map]")
	goal := section(src.Cells, "[hunt max lv raid object monster]")
	if len(start) < 2 || len(goal) != 2 || goal[0].Value != -1 || goal[1].Value != 1 {
		return raidPlacement{}
	}
	for _, obj := range objects {
		actor := section(obj, "[monster index]")
		if raidStartNumber(obj, "[battle dungeon]", int(id)) && raidStartNumber(obj, "[max level]", 0) && len(actor) == 1 && actor[0].Type == 0 && actor[0].Value > 0 {
			return raidPlacement{start[:2], uint32(actor[0].Value)}
		}
	}
	return raidPlacement{}
}

// Only phase one has a map-specific entry trigger in ArtificialGod.etc.
// Do not infer the other phases by zipping [start map] and [monster index].
func (idx raidStartIndex) nabelPhaseOne(cells []pvf.Token, objects [][]pvf.Token, src Script) raidPlacement {
	const room = 100012634
	var spawn raidPlacement
	triggers, err := textBlocks(cells, "trigger")
	if err != nil || !slices.ContainsFunc(triggers, func(t []pvf.Token) bool {
		return raidStartNumber(t, "[on enter map]", room) && raidStartNumber(t, "[first nabel1 enter]", 1)
	}) {
		return spawn
	}
	maze := section(src.Cells, "[map specification]")
	starts := section(src.Cells, "[start map]")
	for i := 0; i+3 < len(maze); i += 4 {
		if maze[i+3].Value != room {
			continue
		}
		for j := 0; j+1 < len(starts); j += 2 {
			if sameRaidPoint(maze[i+1:i+3], starts[j:j+2]) {
				spawn.xy = starts[j : j+2]
			}
		}
	}
	if len(spawn.xy) != 2 {
		return raidPlacement{}
	}
	for _, obj := range objects {
		if !raidStartNumber(obj, "[battle dungeon]", 100004102) {
			continue
		}
		for _, v := range section(obj, "[monster index]") {
			if v.Type == 0 && strings.HasSuffix(strings.ToLower(idx.monsters[uint32(v.Value)]), "nabel_1phase.mob") {
				spawn.template = uint32(v.Value)
			}
		}
	}
	return spawn
}
