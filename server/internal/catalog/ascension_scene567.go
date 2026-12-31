package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

// LoadAscensionScene567 loads the scene entered on accepting quest 26606.
// Its [look cinematic] objective (400000092) belongs to the quest handler.
// Neither entering the final layer nor retiring its dummy boss is an objective.
func LoadAscensionScene567(a *pvf.Archive) (*Dungeon, error) {
	const (
		root = ascensionRoot567 + "dungeon/"
		id   = 400002429
	)
	if a == nil {
		return nil, fmt.Errorf("missing ascension scene archive")
	}
	scripts, err := roadScripts(a, "dungeon", map[uint32]string{
		id: root + "400002429_roia_prelude_town.dgn",
	})
	if err != nil {
		return nil, fmt.Errorf("ascension scene %d: %w", id, err)
	}
	src := scripts[id]
	d, err := projectMaze(id, src, false)
	if err != nil {
		return nil, err
	}
	c := src.Cells
	if !roadInts(sectionCells(c, "[quest connection]"), 0, 26606, -1) ||
		!roadInts(section(c, "[minimum required level]"), 1) || d.Basis != 110 ||
		!roadInts(section(c, "[limit party count]"), 1) || !roadInts(section(c, "[difficulty]"), 0) ||
		!shopTag(src, "[dungeon mode script]", "Scenario") ||
		!roadInts(section(c, "[enter without fatigue]"), 1) || !d.NoFatigue || d.FatigueStartOnly ||
		!d.NoExperience || !hasSection(c, "[disable drop item]") || !hasSection(c, "[disable clear reward]") ||
		!hasSection(c, "[disable clear gold reward]") || !roadInts(section(c, "[reward card]"), 0) ||
		!roadInts(section(c, "[result board]"), 0) {
		return nil, fmt.Errorf("unexpected ascension scene quest, admission or settlement rules")
	}
	if !roadInts(section(c, "[size]"), 1, 1) || d.Start != [2]byte{} || d.Boss != d.Start ||
		len(d.Rooms) != 1 || d.Rooms[0].ID != 400008225 || d.Rooms[0].X != 0 || d.Rooms[0].Y != 0 ||
		!slices.Equal(d.Rooms[0].Layered, []uint32{400008226, 400008227}) {
		return nil, fmt.Errorf("unexpected ascension scene layers")
	}
	d.QuestID, d.MinimumLevel, d.ExcludeGoldDrop = 26606, 1, true
	base := &d.Rooms[0]
	d.ClearMap = base.Layered[len(base.Layered)-1]
	// This event cache has no list/map.lst. All three source files use the
	// numeric map ID under the dungeon directory, with an explicit back-link.
	for i, mid := range append([]uint32{base.ID}, base.Layered...) {
		s, err := ReadScript(a, fmt.Sprintf("%smap/%d.map", root, mid))
		if err != nil {
			return nil, err
		}
		if !roadInts(section(s.Cells, "[dungeon]"), id) || !shopTag(s, "[basic action]", fmt.Sprintf("Action/%d.act", mid)) {
			return nil, fmt.Errorf("unexpected ascension map binding %d", mid)
		}
		monsters, err := projectMonsters(s, d.Basis)
		if err != nil {
			return nil, fmt.Errorf("ascension map %d: %w", mid, err)
		}
		// The first two scenes must be able to change layers without combat.
		// The final scene's only hostile row is the script's cinematic dummy.
		if len(monsters) != [...]int{2, 2, 9}[i] {
			return nil, fmt.Errorf("unexpected ascension actor count in map %d", mid)
		}
		for j, m := range monsters {
			if mid == d.ClearMap && j == 0 {
				if m.Template != 75099 || m.Rank != 3 || m.Team != 100 {
					return nil, fmt.Errorf("missing ascension scene dummy in map %d", mid)
				}
			} else if m.Team != 0 || m.Rank == 3 {
				return nil, fmt.Errorf("unexpected combat actor %d in ascension map %d", j, mid)
			}
		}
		if mid == base.ID {
			base.Source, base.Monsters = s, monsters
		} else {
			base.LayerRooms = append(base.LayerRooms, Room{ID: mid, X: base.X, Y: base.Y, Source: s, Monsters: monsters})
		}
	}
	return &d, nil
}
