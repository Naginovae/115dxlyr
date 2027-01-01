package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const Story21029Quest = 21029
const Story21029Dungeon = 100004400
const Story21029Map = 100014294
const Story21029Movie = 21000

func (d QuestDefinition) Story21029Active() bool { return d.story21029Active }

// Only enable the single authored scene after all source identities and the
// no-fatigue/no-reward map contract have been validated.
func InstallStory21029(a *pvf.Archive, qc *QuestCatalog) (*Dungeon, error) {
	if a == nil || qc == nil {
		return nil, fmt.Errorf("story scene catalog unavailable")
	}
	q := qc.Quests[Story21029Quest]
	c := q.Script.Cells
	if q.ID != Story21029Quest || q.Script.Path != "contents/2022/new_scenario_renewal/season_1/skycastle/quest/skycastle_23.qst" || q.Kind != "[look cinematic]" || q.Grade != "[epic]" || q.MinimumLevel != 22 || !roadInts(q.ObjectiveCells, Story21029Movie) || !roadInts(q.RewardCells, 0, 0) || !roadInts(sectionCells(c, "[pre required quest]"), 3192) || !roadInts(section(c, "[npc index]"), 149) || !roadInts(section(c, "[complete npc index]"), 148) {
		return nil, fmt.Errorf("unexpected 21029 quest source")
	}
	move, e := textSingleBlock(c, "move to dungeon")
	if e != nil || !roadInts(sectionCells(move, "[dungeon]"), Story21029Dungeon) {
		return nil, fmt.Errorf("unexpected 21029 scene routing")
	}
	cond, e := textSingleBlock(move, "condition")
	if e != nil || !roadInts(sectionCells(cond, "[int datas]"), 39, 1) || len(sectionCells(cond, "[type]")) != 1 || sectionCells(cond, "[type]")[0].Text != "arrive in town" {
		return nil, fmt.Errorf("unexpected 21029 entry condition")
	}
	scripts, e := roadScripts(a, "dungeon", map[uint32]string{Story21029Dungeon: "contents/2025/s1_13_towncmt_scenario/dungeon/q21029_100004400.dgn"})
	if e != nil {
		return nil, e
	}
	src := scripts[Story21029Dungeon]
	d, e := projectMaze(Story21029Dungeon, src, false)
	if e != nil {
		return nil, e
	}
	if !roadInts(sectionCells(src.Cells, "[quest connection]"), 0, Story21029Quest, -1) || !roadInts(section(src.Cells, "[limit party count]"), 1) || !shopTag(src, "[dungeon mode script]", "Scenario") || !roadInts(section(src.Cells, "[difficulty]"), 0) || !d.NoFatigue || !d.NoExperience || !hasSection(src.Cells, "[disable drop item]") || !hasSection(src.Cells, "[disable clear reward]") || !hasSection(src.Cells, "[disable clear gold reward]") || !roadInts(section(src.Cells, "[reward card]"), 0) || !roadInts(section(src.Cells, "[result board]"), 0) || len(d.Rooms) != 1 || d.Rooms[0].ID != Story21029Map || len(d.Rooms[0].Layered) != 0 || d.Start != [2]byte{} || d.Boss != d.Start {
		return nil, fmt.Errorf("unexpected 21029 scene maze")
	}
	m, e := roadScripts(a, "map", map[uint32]string{Story21029Map: "contents/2025/s1_13_towncmt_scenario/dungeon/map/100004400_100014294.map"})
	if e != nil {
		return nil, e
	}
	ms := m[Story21029Map]
	if !roadInts(section(ms.Cells, "[dungeon]"), Story21029Dungeon) || !shopTag(ms, "[basic action]", "Action/100012550.act") {
		return nil, fmt.Errorf("unexpected 21029 action binding")
	}
	actors, e := projectMonsters(ms, d.Basis)
	if e != nil {
		return nil, e
	}
	wanted := []uint32{65510, 65507, 65506, 65488, 109015474, 65509, 109015417, 75099}
	if len(actors) != len(wanted) {
		return nil, fmt.Errorf("unexpected 21029 actor count")
	}
	for i, a := range actors {
		team := uint32(0)
		if i == 7 {
			team = 100
		}
		if a.Template != wanted[i] || a.Team != team {
			return nil, fmt.Errorf("unexpected 21029 actor %d", i)
		}
	}
	d.QuestID = Story21029Quest
	d.MinimumLevel = 22
	d.ClearMap = Story21029Map
	d.ExcludeGoldDrop = true
	d.Rooms[0].Source = ms
	d.Rooms[0].Monsters = actors
	q.story21029Active = true
	qc.Quests[q.ID] = q
	return &d, nil
}
