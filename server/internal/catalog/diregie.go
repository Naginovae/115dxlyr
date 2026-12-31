package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// DiregieStageOrder is the local sequential route, not a random board roll.
// Visit the three lock encounters first, then the remaining single-room
// encounters. The multi-room phase boss is not a clear of this route.
func DiregieStageOrder() []uint32 {
	return []uint32{100004613, 100004614, 100004615, 100004610, 100004611, 100004612}
}

func ImportDiregieStages(a *pvf.Archive) (map[uint32]Dungeon, error) {
	fame, err := raidStartFame(a, 112, 100004698)
	if err != nil {
		return nil, err
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	stages := make(map[uint32]Dungeon)
	for _, id := range DiregieStageOrder() {
		d, err := idx.combatDungeon(id, "delezie raid", fame)
		if err != nil {
			return nil, err
		}
		if !hasSection(d.Source.Cells, "[disable drop item]") || !hasSection(d.Source.Cells, "[no experience monster and result]") ||
			len(d.Rooms) != 1 || d.Start != d.Boss {
			return nil, fmt.Errorf("unexpected Diregie stage %d rules", id)
		}
		d.NoExperience, d.ExcludeGoldDrop = true, true
		r := &d.Rooms[0]
		if [2]byte{r.X, r.Y} != d.Start || len(r.Layered) != 0 || idx.maps[r.ID] == "" {
			return nil, fmt.Errorf("invalid Diregie stage %d start", id)
		}
		r.Source, err = ResolveScript(a, idx.maps[r.ID])
		if err != nil {
			return nil, err
		}
		owner, _, ok := ordinarySingleInt(r.Source.Cells, "[dungeon]")
		if !ok || owner != int64(id) || len(section(r.Source.Cells, "[ai character]")) != 0 {
			return nil, fmt.Errorf("unexpected Diregie map %d", r.ID)
		}
		r.Monsters, err = projectMonsters(r.Source, d.Basis)
		if err != nil {
			return nil, err
		}
		if len(r.Monsters) != 1 || r.Monsters[0].Rank != 3 {
			return nil, fmt.Errorf("unexpected Diregie actors in map %d", r.ID)
		}
		if err := idx.monster(r.Monsters[0].Template); err != nil {
			return nil, err
		}
		stages[id] = d
	}
	return stages, nil
}
