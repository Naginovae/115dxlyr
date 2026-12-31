package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

const (
	Ascension567Town = 277
	ascensionRoot567 = "contents/2026/recordofimmortalascent_prelude/"
	ascensionItem567 = 490045100
)

// This is an account episode. Its scripts do not have the [event] tag.
func (d QuestDefinition) Ascension567Active() bool {
	return d.ascension567Active && d.ID >= 26606 && d.ID <= 26609 && d.Grade == "[episode]"
}

// InstallAscension567 validates the entire episode before publishing any of
// its areas, quests or quest materials. Existing save/catalog hashes stay intact.
func InstallAscension567(a *pvf.Archive, w *WorldCatalog, q *QuestCatalog, g *Gameplay) error {
	if a == nil || w == nil || q == nil || g == nil || w.Areas == nil || q.Quests == nil || g.Items == nil ||
		len(w.Source.Checksum) != 64 || w.Source.Checksum != q.Source.Checksum || w.Source.Checksum != g.Source.Checksum {
		return fmt.Errorf("ascension requires matching base catalogs")
	}
	seria, ok := w.Areas[AreaKey(38, 1)]
	if !ok || !seria.SeriaReturnWarp || (roadNPC(seria.Map, 2) == nil && !slices.ContainsFunc(seria.ImportedScripts, func(s Script) bool {
		return roadNPC(s, 2) != nil
	})) {
		return fmt.Errorf("missing Seria in the base 38/1 map")
	}
	for area := uint32(0); area <= 1; area++ {
		if _, exists := w.Areas[AreaKey(Ascension567Town, area)]; exists {
			return fmt.Errorf("ascension town collision at 277/%d", area)
		}
	}
	for id := uint32(26606); id <= 26609; id++ {
		if _, exists := q.Quests[id]; exists {
			return fmt.Errorf("ascension quest collision at %d", id)
		}
	}
	if _, exists := g.Items[ascensionItem567]; exists {
		return fmt.Errorf("ascension quest item collision at %d", ascensionItem567)
	}
	towns, err := roadScripts(a, "town", map[uint32]string{Ascension567Town: "town/chn_roia_normal.twn"})
	if err != nil {
		return fmt.Errorf("ascension town: %w", err)
	}
	town := towns[Ascension567Town]
	areas, err := parseWorldAreas(Ascension567Town, town.Cells)
	if err != nil || len(areas) != 2 || !hasSection(town.Cells, "[disable save point]") || !hasSection(town.Cells, "[exclude user pretown info]") {
		return fmt.Errorf("invalid ascension episode town")
	}
	for i := range areas {
		if err := loadAscensionArea567(a, &areas[i], uint32(i)); err != nil {
			return err
		}
	}
	if err := verifyAscensionNPCs567(a); err != nil {
		return err
	}
	scripts, err := roadScripts(a, "quest", map[uint32]string{
		26606: ascensionRoot567 + "quest/roia_prelude_q_01.qst",
		26607: ascensionRoot567 + "quest/roia_prelude_q_02.qst",
		26608: ascensionRoot567 + "quest/roia_prelude_q_03.qst",
		26609: ascensionRoot567 + "quest/roia_prelude_q_04.qst",
	})
	if err != nil {
		return fmt.Errorf("ascension episode: %w", err)
	}
	defs, err := ascensionQuests567(scripts)
	if err != nil {
		return err
	}
	// The trimmed event cache keeps the selected stackables but omits their
	// much larger index. Validate the exact 26607 reward and 26608 input.
	stk, err := ReadScript(a, "stackable/490045001/chn_490045100.stk")
	if err != nil {
		return err
	}
	item, err := ProjectBoxItem(ascensionItem567, stk, true)
	if err != nil || item.Kind != "[quest]" || item.StackLimit != 2 || item.MinimumLevel != 1 {
		return fmt.Errorf("invalid ascension delivery item %d", ascensionItem567)
	}
	w.Towns = append(w.Towns, town)
	for _, area := range areas {
		w.Areas[AreaKey(area.Town, area.Area)] = area
	}
	for _, d := range defs {
		q.Quests[d.ID] = d
	}
	g.Items[item.ID] = item
	return nil
}

func verifyAscensionNPCs567(a *pvf.Archive) error {
	// Quest 26606 names a remote issuer but its go-guide points to Seria.
	// Check the issuer's index without placing an extra NPC in Seria's room.
	cells, err := a.Tokens("list/npc.lst")
	if err != nil {
		return err
	}
	index, err := ParseIndex(cells)
	if err != nil || !slices.Contains(index, IndexEntry{ID: 400001093, Path: "npc/chn_relic_play_lee_dk.npc"}) {
		return fmt.Errorf("missing ascension episode issuer 400001093")
	}
	npcs, err := roadScripts(a, "npc", map[uint32]string{
		2: "npc/seria.npc", 400001913: "npc/chn_2026_myeongyeon_prelude.npc", 400001914: "npc/chn_2026_suheo_prelude.npc",
	})
	if err != nil {
		return fmt.Errorf("ascension NPCs: %w", err)
	}
	gate, err := ReadScript(a, roadSeriaMap)
	if err != nil || roadNPC(gate, 2) == nil {
		return fmt.Errorf("missing ascension guide NPC 2 in 38/1")
	}
	for from, to := range map[uint32]int32{2: 400001914, 400001914: 2} {
		c := npcs[from].Cells
		if !roadAction(section(c, "[role]"), "[move town]", to) ||
			!roadInts(section(c, "[in progress quest]"), 26606, 26607, 26608, 26609) || !roadInts(section(c, "[open quest]"), 26606) {
			return fmt.Errorf("invalid ascension transfer at NPC %d", from)
		}
	}
	change := section(npcs[400001913].Cells, "[transform field animation]")
	if len(change) != 2 || change[0].Type != 0 || change[0].Value != 26609 {
		return fmt.Errorf("invalid ascension ending NPC")
	}
	return nil
}

func loadAscensionArea567(a *pvf.Archive, area *WorldArea, id uint32) error {
	area.MapPath = strings.TrimPrefix(area.MapPath, "map/")
	if area.Area != id || area.Kind != "[normal]" || area.MinimumLevel != 115 || len(area.Pending) != 0 ||
		area.MapPath != fmt.Sprintf("%stown/roia_prelude_village_%02d.map", ascensionRoot567, id+1) {
		return fmt.Errorf("invalid ascension area %d", id)
	}
	m, err := ReadScript(a, area.MapPath)
	if err != nil {
		return err
	}
	area.Map = m
	if roadNPC(m, 400001914-int32(id)) == nil {
		return fmt.Errorf("missing ascension NPC in area %d", id)
	}
	walk, err := sourceRectangles(section(m.Cells, "[virtual movable area]"), 4)
	if err != nil {
		return err
	}
	for _, r := range walk {
		area.Walkable = append(area.Walkable, [4]int32(r))
	}
	if _, _, ok := area.Ascension567Landing(); !ok {
		return fmt.Errorf("invalid ascension arrival in area %d", id)
	}
	doors, err := sourceRectangles(section(m.Cells, "[town movable area]"), 6)
	if err != nil || len(doors) != 1 || doors[0][4] != Ascension567Town || doors[0][5] != 1-int32(id) {
		return fmt.Errorf("invalid ascension portal in area %d", id)
	}
	area.Portals = []Portal{{Bounds: [4]int32(doors[0]), Town: Ascension567Town, Area: 1 - id}}
	return nil
}

func (a WorldArea) Ascension567Landing() (uint16, uint16, bool) {
	p := section(a.Map.Cells, "[move map start position]")
	if a.Town != Ascension567Town || a.Area > 1 || len(p) != 3 || p[0].Type != 0 || p[1].Type != 0 || p[2].Type != 0 || p[2].Value != 0 {
		return 0, 0, false
	}
	x, y := p[0].Value, p[1].Value
	for _, r := range a.Walkable {
		if x >= 0 && y >= 0 && x <= 65535 && y <= 65535 && x >= r[0] && y >= r[1] && x <= r[0]+r[2] && y <= r[1]+r[3] {
			return uint16(x), uint16(y), true
		}
	}
	return 0, 0, false
}

func ascensionQuests567(scripts map[uint32]Script) ([]QuestDefinition, error) {
	var defs []QuestDefinition
	for _, rule := range []struct {
		id                  uint32
		start, end          int32
		kind                string
		guide, goal, reward []int32
	}{
		{26606, 400001093, -1, "[look cinematic]", []int32{38, 1, 2}, []int32{400000092}, []int32{0, 0}},
		{26607, 400001913, -1, "[meet npc]", []int32{277, 1, 400001913}, []int32{400001913}, []int32{ascensionItem567, 2, 0, 0}},
		{26608, 400001913, 400001914, "[seek n meet npc]", []int32{277, 0, 400001914}, []int32{ascensionItem567, 2, 400001914}, []int32{0, 0}},
		{26609, 400001913, 400001913, "[meet npc]", []int32{277, 1, 400001913}, []int32{400001913}, []int32{0, 0}},
	} {
		c := scripts[rule.id].Cells
		d := QuestDefinition{ID: rule.id, Script: scripts[rule.id], Kind: rule.kind, ObjectiveCells: section(c, "[int data]"), RewardCells: section(c, "[reward int data]")}
		d.reprojectEligibility()
		job, typ, guide, reward := section(c, "[job]"), section(c, "[type]"), section(c, "[go guide]"), section(c, "[reward type]")
		if d.Grade != "[episode]" || d.IsEvent || !roadInts(section(c, "[synchronization account quest]"), 1) ||
			!roadInts(section(c, "[level]"), 115, 10000) || len(job) != 1 || job[0].Text != "[all]" || !roadInts(section(c, "[grow type]"), -1) ||
			len(typ) != 1 || typ[0].Text != rule.kind || !roadInts(section(c, "[sub type]"), -1) || !roadInts(section(c, "[npc index]"), rule.start) ||
			!roadInts(section(c, "[complete npc index]"), rule.end) || len(guide) != 5 || !roadInts(guide[:3], rule.guide...) ||
			!roadInts(d.ObjectiveCells, rule.goal...) || len(reward) != 1 || reward[0].Text != "[item]" || !roadInts(d.RewardCells, rule.reward...) {
			return nil, fmt.Errorf("invalid ascension quest %d", rule.id)
		}
		var pre, next []int32
		if d.ID > 26606 {
			pre = []int32{int32(d.ID - 1)}
			d.Prerequisites = []uint32{d.ID - 1}
			d.PrerequisiteGroups = [][]uint32{d.Prerequisites}
			if !hasSection(c, "[episode town use]") {
				return nil, fmt.Errorf("missing ascension town binding for %d", d.ID)
			}
		} else {
			move, err := textSingleBlock(c, "move to dungeon")
			if err != nil || !roadInts(sectionCells(move, "[dungeon]"), 400002429) {
				return nil, fmt.Errorf("invalid ascension cinematic dungeon")
			}
			condition, err := textSingleBlock(move, "condition")
			trigger := sectionCells(condition, "[type]")
			if err != nil || len(trigger) != 1 || trigger[0].Type != 6 || trigger[0].Text != "accept" {
				return nil, fmt.Errorf("invalid ascension cinematic trigger")
			}
		}
		if d.ID < 26609 {
			next = []int32{int32(d.ID + 1)}
		}
		if !roadInts(sectionCells(c, "[pre required quest]"), pre...) || !roadInts(sectionCells(c, "[relation quest]"), next...) {
			return nil, fmt.Errorf("invalid ascension links for %d", d.ID)
		}
		d.MinimumLevel, d.MaximumLevel = 115, 10000
		d.Jobs = []string{job[0].Text}
		d.ascension567Active = true
		defs = append(defs, d)
	}
	return defs, nil
}
