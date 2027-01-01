package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

const EngravedGuideQuest = 23170
const EngravedRewardQuest = 26604
const EngravedQuestFame = 119414
const EngravedTown = 253
const EngravedBossDungeon = 100005274
const EngravedBossMap = 100017791
const EngravedBoss = 109019854
const EngravedRewardItem = 10429026
const LateQuestResourceSource = "b046b4ff8e7dea48adb5da9f38c2dc9537cb74fdf90934cf9d6706a1e9c4cd2b"

func (d QuestDefinition) EngravedQuest567() bool { return d.engravedQuest567 }

// Opt-in resource overlay. The actual 2026 engraved nightmare is a distinct
// semi-raid39, never the 2025 conquest32 dungeon. A caller must install this
// only together with its actual verified admission/battle owner.
func InstallEngravedQuests567(a *pvf.Archive, w *WorldCatalog, q *QuestCatalog, g *Gameplay) error {
	if a == nil || a.Snapshot().Checksum != LateQuestResourceSource || w == nil || q == nil || g == nil || w.Areas == nil || q.Quests == nil || g.Items == nil {
		return fmt.Errorf("missing 56.7.15 engraved resource")
	}
	if w.Source.Checksum != q.Source.Checksum || g.Source.Checksum != q.Source.Checksum {
		return fmt.Errorf("engraved owner catalog mismatch")
	}
	for _, i := range []uint32{0, 1} {
		if _, ok := w.Areas[AreaKey(EngravedTown, i)]; ok {
			return fmt.Errorf("engraved town collides")
		}
	}
	for _, id := range []uint32{EngravedGuideQuest, EngravedRewardQuest} {
		if _, ok := q.Quests[id]; ok {
			return fmt.Errorf("engraved quest collides")
		}
	}
	towns, e := roadScripts(a, "town", map[uint32]string{EngravedTown: "town/engravednightmare.twn"})
	if e != nil {
		return e
	}
	town := towns[EngravedTown]
	areas, e := parseWorldAreas(EngravedTown, town.Cells)
	if e != nil || len(areas) != 2 {
		return fmt.Errorf("engraved town shape")
	}
	if areas[0].Area != 0 || areas[0].MinimumLevel != 110 || areas[0].Kind != "[gate]" || areas[1].Area != 1 || areas[1].MinimumLevel != 115 || areas[1].Kind != "[dungeon gate]" || !roadAction(areas[1].Definition, "[dungeon gate]", 419) {
		return fmt.Errorf("engraved town gate mismatch")
	}
	for i := range areas {
		x := &areas[i]
		x.MapPath = strings.TrimPrefix(x.MapPath, "map/")
		want := []string{"contents/2026/engravednightmare/town/engravednightmare_seria.map", "contents/2026/engravednightmare/town/engravednightmare_village.map"}[i]
		if x.MapPath != want || len(x.Pending) != 0 {
			return fmt.Errorf("engraved town map mismatch")
		}
		x.Map, e = ReadScript(a, want)
		if e != nil {
			return e
		}
		if i == 0 {
			if !shopTag(x.Map, "[import script]", "Common/Gate_Seria.map") {
				return fmt.Errorf("engraved Seria import mismatch")
			}
			imported, er := ReadScript(a, "map/common/(r)gate_seria.map")
			if er != nil {
				return er
			}
			x.ImportedScripts = []Script{imported}
			x.Imports = []string{"map/common/(r)gate_seria.map"}
		} else if roadNPC(x.Map, 100003123) == nil {
			return fmt.Errorf("missing engraved NPC")
		}
		for _, s := range append([]Script{x.Map}, x.ImportedScripts...) {
			walk, er := sourceRectangles(section(s.Cells, "[virtual movable area]"), 4)
			if er != nil {
				return er
			}
			for _, r := range walk {
				x.Walkable = append(x.Walkable, [4]int32(r))
			}
		}
		if len(x.Walkable) == 0 {
			return fmt.Errorf("engraved walkable missing")
		}
		portals, er := sourceRectangles(section(x.Map.Cells, "[town movable area]"), 6)
		if er != nil {
			return er
		}
		for _, r := range portals {
			if r[4] == -1 && r[5] == -1 {
				x.Pending = append(x.Pending, "dynamic portal destination")
				continue
			}
			if r[4] != EngravedTown || r[5] != 1-int32(i) {
				return fmt.Errorf("unexpected engraved portal")
			}
			x.Portals = append(x.Portals, Portal{Bounds: [4]int32(r), Town: uint32(r[4]), Area: uint32(r[5])})
		}
		if len(x.Portals) != 1 {
			return fmt.Errorf("engraved portal absent")
		}
	}
	npc, e := roadScripts(a, "npc", map[uint32]string{100003123: "contents/2026/engravednightmare/npc/engravednightmare_npc.npc"})
	if e != nil {
		return e
	}
	for _, tag := range []string{"[create semi raid]", "[start semi raid]", "[continue semi raid]", "[give up semi raid]"} {
		if !roadAction(section(npc[100003123].Cells, "[role]"), tag, 39) {
			return fmt.Errorf("engraved semi raid action mismatch")
		}
	}
	defs, e := roadScripts(a, "quest", map[uint32]string{EngravedGuideQuest: "contents/2026/engravednightmare/quest/engravednightmare_guide.qst", EngravedRewardQuest: "contents/2026/engravednightmare/quest/engravednightmare_reward(c).qst"})
	if e != nil {
		return e
	}
	projected := make([]QuestDefinition, 0, 2)
	for _, id := range []uint32{EngravedGuideQuest, EngravedRewardQuest} {
		s := defs[id]
		c := s.Cells
		d := QuestDefinition{ID: id, Script: s, Kind: section(c, "[type]")[0].Text, ObjectiveCells: section(c, "[int data]"), RewardCells: section(c, "[reward int data]"), MinimumLevel: 115, MaximumLevel: 10000, Jobs: []string{"[all]"}}
		d.reprojectEligibility()
		if d.Grade != "[side]" || d.IsEvent || !roadInts(section(c, "[level]"), 115, 10000) || !shopTag(s, "[job]", "[all]") || !roadInts(section(c, "[grow type]"), -1) || !roadInts(section(c, "[npc index]"), 100003123) || !roadInts(section(c, "[complete npc index]"), -1) || !roadInts(section(c, "[fame value]"), EngravedQuestFame) || !roadInts(section(c, "[cant giveup]"), 3) || !shopTag(s, "[reward type]", "[item]") {
			return fmt.Errorf("engraved quest %d eligibility mismatch", id)
		}
		if id == EngravedGuideQuest {
			if d.Kind != "[reach the range]" || !roadInts(d.ObjectiveCells, 253, 1, 1500, 40, 2000, 500) || !roadInts(d.RewardCells, 0, 0) || !roadInts(section(c, "[sub type]"), 1) {
				return fmt.Errorf("engraved guide objective mismatch")
			}
		}
		if id == EngravedRewardQuest {
			if d.Kind != "[hunt monster]" || !roadInts(d.ObjectiveCells, EngravedBossDungeon, -1, EngravedBoss, 1) || !roadInts(d.RewardCells, EngravedRewardItem, 1) || !roadInts(section(c, "[dungeon info]"), EngravedBossDungeon, -1) || !roadInts(section(c, "[pre required quest]"), EngravedGuideQuest) {
				return fmt.Errorf("engraved reward objective mismatch")
			}
			d.Prerequisites = []uint32{EngravedGuideQuest}
			d.PrerequisiteGroups = [][]uint32{d.Prerequisites}
		}
		d.engravedQuest567 = true
		projected = append(projected, d)
	}
	// Source clear requirement is a monster in map 100017791, not the maze's
	// original marked boss map 100017790 (which holds the trial phase).
	ds, e := roadScripts(a, "dungeon", map[uint32]string{EngravedBossDungeon: "contents/2026/engravednightmare/dungeon/delezie/100005274_delezie.dgn"})
	if e != nil {
		return e
	}
	dgn := ds[EngravedBossDungeon]
	clear, e := textSingleBlock(dgn.Cells, "clear condition")
	if e != nil || !roadInts(section(clear, "[hunt boss]"), EngravedBoss, 1) {
		return fmt.Errorf("engraved boss clear mismatch")
	}
	m, e := roadScripts(a, "map", map[uint32]string{EngravedBossMap: "contents/2026/engravednightmare/dungeon/delezie/map/100017791_theonebeyonddeath_realworld.map"})
	if e != nil {
		return e
	}
	actors, e := projectMonsters(m[EngravedBossMap], 145)
	if e != nil {
		return e
	}
	if len(actors) != 1 || actors[0].Template != EngravedBoss || actors[0].Rank != 3 {
		return fmt.Errorf("actual engraved boss not found")
	}
	itemSrc, e := ReadScript(a, "stackable/10429001/10429026.stk")
	if e != nil {
		return e
	}
	item, e := ProjectBoxItem(EngravedRewardItem, itemSrc, true)
	if e != nil || item.Kind != "[booster selection]" {
		return fmt.Errorf("engraved reward item invalid: %w", e)
	}
	if _, exists := g.Items[EngravedRewardItem]; exists {
		return fmt.Errorf("engraved reward item collides")
	}
	w.Towns = append(w.Towns, town)
	for _, x := range areas {
		w.Areas[AreaKey(x.Town, x.Area)] = x
	}
	for _, d := range projected {
		q.Quests[d.ID] = d
	}
	g.Items[item.ID] = item
	return nil
}
