package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
)

const EpilogueQuest567 = 23159
const EpilogueDungeon567 = 100005638
const EpilogueLastMap567 = 100019627
const SilentTruthQuest567 = 23161
const SilentTruthDungeon567 = 100005855
const SilentTruthMap567 = 100020298
const SilentTruthMovie567 = 2877
const SilentTruthTitle567 = 100333487

func (d QuestDefinition) LateStory567() bool { return d.lateStory567 }
func EpilogueMovie567(mapID uint32) uint32 {
	if mapID < 100019621 || mapID > 100019627 {
		return 0
	}
	return 3483 + mapID - 100019621
}

// Both tasks are optional until the authored scene wire is exercised on 567.
func InstallLateStory567(a *pvf.Archive, q *QuestCatalog, g *Gameplay, mazes *Dungeons) (*Dungeon, error) {
	if a == nil || a.Snapshot().Checksum != LateQuestResourceSource || q == nil || g == nil || mazes == nil || q.Source.Checksum != g.Source.Checksum || q.Source.Checksum != mazes.Source.Checksum {
		return nil, fmt.Errorf("missing late story resource")
	}
	for _, id := range []uint32{EpilogueQuest567, SilentTruthQuest567} {
		if _, ok := q.Quests[id]; ok {
			return nil, fmt.Errorf("late story quest collision %d", id)
		}
	}
	defs, e := roadScripts(a, "quest", map[uint32]string{EpilogueQuest567: "contents/2026/seon_epilogue/quest/michaelaepliogue.qst", SilentTruthQuest567: "contents/2026/silenttruth/quest/silenttruth.qst"})
	if e != nil {
		return nil, e
	}
	projected := map[uint32]QuestDefinition{}
	for id, s := range defs {
		c := s.Cells
		typ := section(c, "[type]")
		if len(typ) != 1 {
			return nil, fmt.Errorf("late story primary type")
		}
		d := QuestDefinition{ID: id, Script: s, Kind: typ[0].Text, ObjectiveCells: section(c, "[int data]"), RewardCells: section(c, "[reward int data]"), MinimumLevel: 115, MaximumLevel: 10000, Jobs: []string{"[all]"}}
		d.reprojectEligibility()
		if d.Grade != "[side]" || d.IsEvent || !roadInts(section(c, "[level]"), 115, 10000) || !shopTag(s, "[job]", "[all]") || !roadInts(section(c, "[grow type]"), -1) || !roadInts(section(c, "[cant giveup]"), 1) || !shopTag(s, "[reward type]", "[item]") {
			return nil, fmt.Errorf("late story eligibility")
		}
		if id == EpilogueQuest567 {
			if d.Kind != "[clear map]" || !roadInts(d.ObjectiveCells, EpilogueLastMap567) || !roadInts(d.RewardCells, 0, 0) || !roadInts(section(c, "[account quest]"), 1) || !roadInts(section(c, "[pre required quest]"), 23130) || !roadInts(section(c, "[dungeon info]"), EpilogueDungeon567, -1) || !roadInts(section(c, "[npc index]"), 100003106) || !roadInts(section(c, "[complete npc index]"), 100001881) || !hasSection(c, "[low exp reward quest]") {
				return nil, fmt.Errorf("epilogue objective mismatch")
			}
			d.Prerequisites = []uint32{23130}
			d.PrerequisiteGroups = [][]uint32{d.Prerequisites}
		}
		if id == SilentTruthQuest567 {
			if d.Kind != "[reach the range]" || !roadInts(d.ObjectiveCells, 252, 0, 68, 40, 1500, 500) || !roadInts(d.RewardCells, SilentTruthTitle567, 1) || !roadInts(section(c, "[required silent truth of oath level]"), 9) || !roadInts(section(c, "[npc index]"), -1) || !roadInts(section(c, "[complete npc index]"), -1) {
				return nil, fmt.Errorf("silent truth objective mismatch")
			}
			move, e := textSingleBlock(c, "move to dungeon")
			if e != nil || !roadInts(sectionCells(move, "[dungeon]"), SilentTruthDungeon567) {
				return nil, fmt.Errorf("silent truth move mismatch")
			}
			cond, e := textSingleBlock(move, "condition")
			if e != nil || !roadInts(sectionCells(cond, "[int datas]"), 252, 0) || len(sectionCells(cond, "[type]")) != 1 || sectionCells(cond, "[type]")[0].Text != "arrive in town" {
				return nil, fmt.Errorf("silent truth entry mismatch")
			}
		}
		d.lateStory567 = true
		projected[id] = d
	}
	scenes, e := roadScripts(a, "dungeon", map[uint32]string{EpilogueDungeon567: "contents/2026/seon_epilogue/dungeon/michaelaepilogue/michaelaepilogue.dgn", SilentTruthDungeon567: "contents/2026/silenttruth/dungeon/silenttruth.dgn"})
	if e != nil {
		return nil, e
	}
	ep, e := projectMaze(EpilogueDungeon567, scenes[EpilogueDungeon567], false)
	if e != nil {
		return nil, e
	}
	st, e := projectMaze(SilentTruthDungeon567, scenes[SilentTruthDungeon567], false)
	if e != nil {
		return nil, e
	}
	for _, pair := range []struct {
		d     *Dungeon
		q     uint16
		first uint32
	}{{&ep, EpilogueQuest567, 100019621}, {&st, SilentTruthQuest567, SilentTruthMap567}} {
		d := pair.d
		c := d.Source.Cells
		if !roadInts(sectionCells(c, "[quest connection]"), 0, int32(pair.q), -1) || !d.NoFatigue || !hasSection(c, "[disable clear reward]") || !roadInts(section(c, "[reward card]"), 0) || len(d.Rooms) != 1 || d.Rooms[0].ID != pair.first || d.Start != [2]byte{} || d.Boss != d.Start {
			return nil, fmt.Errorf("late story maze mismatch")
		}
		d.QuestID = pair.q
		d.MinimumLevel = 115
		d.ExcludeGoldDrop = true
	}
	want := []uint32{100019622, 100019623, 100019624, 100019625, 100019626, 100019627}
	if !slices.Equal(ep.Rooms[0].Layered, want) || len(st.Rooms[0].Layered) != 0 || !st.NoExperience {
		return nil, fmt.Errorf("late story layer mismatch")
	}
	for i, mid := range append([]uint32{100019621}, want...) {
		root := "contents/2026/seon_epilogue/dungeon/michaelaepilogue/map/"
		m, e := roadScripts(a, "map", map[uint32]string{mid: fmt.Sprintf("%s100005638_%d.map", root, mid)})
		if e != nil {
			return nil, e
		}
		s := m[mid]
		act, e := ReadScript(a, fmt.Sprintf("%saction/%d.act", root, mid))
		if e != nil || !shopTag(s, "[basic action]", fmt.Sprintf("Action/%d.act", mid)) || !roadInts(section(act.Cells, "[CINEMATIC]"), int32(EpilogueMovie567(mid))) {
			return nil, fmt.Errorf("epilogue action mismatch %d", mid)
		}
		actors, e := projectMonsters(s, ep.Basis)
		if e != nil || len(actors) != []int{1, 6, 3, 2, 6, 3, 8}[i] {
			return nil, fmt.Errorf("epilogue actor mismatch %d %v", mid, e)
		}
		r := Room{ID: mid, Source: s, Monsters: actors}
		if i == 0 {
			ep.Rooms[0].Source = s
			ep.Rooms[0].Monsters = actors
		} else {
			ep.Rooms[0].LayerRooms = append(ep.Rooms[0].LayerRooms, r)
		}
	}
	ep.ClearMap = EpilogueLastMap567
	root := "contents/2026/silenttruth/dungeon/map/"
	m, e := roadScripts(a, "map", map[uint32]string{SilentTruthMap567: root + "100005855_100020298.map"})
	if e != nil {
		return nil, e
	}
	sm := m[SilentTruthMap567]
	act, e := ReadScript(a, root+"action/100020298.act")
	if e != nil || !shopTag(sm, "[basic action]", "Action/100020298.act") || !roadInts(section(act.Cells, "[CINEMATIC]"), SilentTruthMovie567) || !roadInts(section(act.Cells, "[ON END CINEMATIC]"), SilentTruthMovie567) || !hasSection(act.Cells, "[OUT DUNGEON]") {
		return nil, fmt.Errorf("silent truth scene mismatch")
	}
	actors, e := projectMonsters(sm, st.Basis)
	if e != nil || len(actors) != 1 || actors[0].Template != 75099 {
		return nil, fmt.Errorf("silent truth dummy mismatch")
	}
	st.Rooms[0].Source = sm
	st.Rooms[0].Monsters = actors
	st.ClearMap = SilentTruthMap567
	eq, e := NewPVFEquipmentLookup(a)
	if e != nil {
		return nil, e
	}
	title, ok := eq.Item(SilentTruthTitle567)
	if !ok || title.Kind != "[title name]" || title.Stackable {
		return nil, fmt.Errorf("silent truth title mismatch")
	}
	if _, ok := g.Items[title.ID]; ok {
		return nil, fmt.Errorf("silent truth title collision")
	}
	for _, d := range mazes.Dungeons {
		if d.ID == EpilogueDungeon567 || d.ID == SilentTruthDungeon567 {
			return nil, fmt.Errorf("late story dungeon collision")
		}
	}
	for id, d := range projected {
		q.Quests[id] = d
	}
	g.Items[title.ID] = title
	mazes.Dungeons = append(mazes.Dungeons, ep)
	return &st, nil
}
