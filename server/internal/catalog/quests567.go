package catalog

import (
	"fmt"
	"maps"

	"dnflocal/internal/pvf"
)

// Keep the save checksum and the installed Road maps. The current quest has
// a collection objective without a second NPC trigger or a [go guide] block.
func (d QuestDefinition) RoadSeeking567() bool {
	return d.ID == PrimevalRoadMaterialQuest && d.PrimevalRoadActive() && d.Kind == "[seeking]"
}

// An obsolete state can still exist in a character save even when its old
// definition was never installed in this process. The optional III overlay
// reinstalls its validated definitions after the baseline removals.
func (q *QuestCatalog) HiddenQuest567(id uint32) bool {
	switch id {
	case 23143, 23157, 26579:
		return q != nil && q.Quests[PrimevalRoadMaterialQuest].RoadSeeking567()
	case Destiny3Intro, Destiny3Visit, Destiny3Clear:
		return q != nil && q.Quests[PrimevalRoadMaterialQuest].RoadSeeking567() && !q.Quests[id].Destiny3Active()
	}
	return false
}

func ApplyQuests567(q *QuestCatalog, a *pvf.Archive) error {
	if q == nil || a == nil || len(q.Source.Checksum) != 64 {
		return fmt.Errorf("missing base quest catalog")
	}
	road := q.Quests[PrimevalRoadMaterialQuest]
	if !road.PrimevalRoadActive() || road.ID != PrimevalRoadMaterialQuest || !q.Quests[26588].PrimevalRoadActive() || !q.Quests[PrimevalRoadIntro].PrimevalRoadActive() {
		return fmt.Errorf("install primeval road before applying 56.7.15 quests")
	}
	ts, err := a.Tokens("list/quest.lst")
	if err != nil {
		return err
	}
	rows, err := ParseIndex(ts)
	if err != nil {
		return err
	}
	removed := []uint32{23143, 23157, 26579, Destiny3Intro, Destiny3Visit, Destiny3Clear}
	index := map[uint32]string{}
	for _, r := range rows {
		switch r.ID {
		case PrimevalRoadIntro, 26588, PrimevalRoadMaterialQuest, 23143, 23157, 26579, Destiny3Intro, Destiny3Visit, Destiny3Clear:
			if _, ok := index[r.ID]; ok {
				return fmt.Errorf("duplicate quest %d in 56.7.15", r.ID)
			}
			index[r.ID] = r.Path
		}
	}
	for _, id := range removed {
		if _, ok := index[id]; ok {
			return fmt.Errorf("legacy quest %d still present", id)
		}
	}
	for _, id := range []uint32{PrimevalRoadIntro, 26588, PrimevalRoadMaterialQuest} {
		if index[id] == "" || index[id] != q.Quests[id].Script.Path {
			return fmt.Errorf("unexpected 56.7.15 Road quest %d", id)
		}
	}
	s, err := ReadScript(a, index[PrimevalRoadMaterialQuest])
	if err != nil {
		return err
	}
	c := s.Cells
	text := func(tag, want string) bool {
		v := section(c, tag)
		return len(v) == 1 && v[0].Type == 6 && v[0].Text == want
	}
	if !text("[type]", "[seeking]") || !text("[grade]", "[special]") || !text("[job]", "[all]") || !text("[reward type]", "[item]") ||
		!roadInts(section(c, "[npc index]"), 400001890) || !roadInts(section(c, "[complete npc index]"), 400001890) ||
		!roadInts(section(c, "[event]"), 1) || !roadInts(section(c, "[synchronization account quest]"), 1) ||
		!roadInts(section(c, "[cant giveup]"), 3) || !roadInts(section(c, "[exposed by npc]"), 1) ||
		!roadInts(section(c, "[level]"), 115, 10000) || !roadInts(section(c, "[grow type]"), -1) ||
		!roadInts(sectionCells(c, "[pre required quest]"), 26588) || !roadInts(section(c, "[sub type]"), -1) ||
		!roadInts(section(c, "[int data]"), 490044104, 1) || !roadInts(section(c, "[reward int data]"), 0, 100, 490044104, 1) ||
		!roadInts(section(c, "[monster reward item]"), 407005739, 400002340, -1, 490044104, 1, 10, 1) ||
		hasSection(c, "[go guide]") || len(section(c, "[reward selection int data]")) > 0 {
		return fmt.Errorf("unexpected 56.7.15 Road material objective")
	}
	road.Script = s
	road.Kind = "[seeking]"
	road.ObjectiveCells = section(c, "[int data]")
	road.RewardCells = section(c, "[reward int data]")
	road.reprojectEligibility()
	// Publish the overlay only after validation. Catalog copies used by
	// legacy sessions must keep their original map of quest definitions.
	next := maps.Clone(q.Quests)
	for _, id := range removed {
		delete(next, id)
	}
	next[road.ID] = road
	q.Quests = next
	return nil
}
