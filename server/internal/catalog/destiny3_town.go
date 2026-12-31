package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

const (
	Destiny3Town  = 261
	Destiny3Intro = 26585
	Destiny3Visit = 26586
	Destiny3Clear = 26587

	destiny3TownRoot     = "live/event/chn/2026/1021_decisionsuntodestiny3"
	destiny3TownMap      = destiny3TownRoot + "/map/destinytown/lv_event_destinytown_01.map"
	destiny3TownSeriaNPC = 400001876
	destiny3TownGuideNPC = 400001877
)

func destiny3QuestPath(id uint32) string {
	return fmt.Sprintf("%s/quest/decisionsuntodestiny3_%d.qst", destiny3TownRoot, id-Destiny3Intro+1)
}

// Event 4171 was reused. Neither a legacy event profile nor a matching
// numeric quest ID alone identifies the 2026 quest chain.
func (d QuestDefinition) Destiny3Active() bool {
	return d.IsEvent && d.ID >= Destiny3Intro && d.ID <= Destiny3Clear &&
		d.Script.Path == destiny3QuestPath(d.ID) && roadInts(section(d.Script.Cells, "[show quest on event]"), 4171)
}

func (d QuestDefinition) Destiny3Start(town, area uint32) bool {
	if !d.Destiny3Active() {
		return false
	}
	// The final quest omits [go guide]. Its issuer is the event town NPC.
	if d.ID == Destiny3Clear {
		return town == Destiny3Town && area == 0 && roadInts(section(d.Script.Cells, "[npc index]"), destiny3TownGuideNPC)
	}
	guide := section(d.Script.Cells, "[go guide]")
	return len(guide) == 5 && roadInts(guide[:3], int32(town), int32(area), destiny3TownSeriaNPC)
}

func (a WorldArea) Destiny3Landing() (uint16, uint16, bool) {
	if a.Town != Destiny3Town || a.Area != 0 {
		return 0, 0, false
	}
	p := section(a.Map.Cells, "[move map start position]")
	if len(p) != 3 || p[0].Type != 0 || p[1].Type != 0 || !roadInts(p[2:], 0) {
		return 0, 0, false
	}
	x, y := p[0].Value, p[1].Value
	if x < 0 || y < 0 || x > 65535 || y > 65535 {
		return 0, 0, false
	}
	for _, r := range a.Walkable {
		if x >= r[0] && y >= r[1] && x <= r[0]+r[2] && y <= r[1]+r[3] {
			return uint16(x), uint16(y), true
		}
	}
	return 0, 0, false
}

// InstallDestiny3Town verifies the town, both NPCs and all three quests
// before publishing anything. Keep the base catalog identity and Seria's
// other live events intact; the activities share a map, not a placement.
func InstallDestiny3Town(a *pvf.Archive, w *WorldCatalog, q *QuestCatalog) error {
	if a == nil || w == nil || q == nil || w.Areas == nil || q.Quests == nil ||
		len(w.Source.Checksum) != 64 || q.Source.Checksum != w.Source.Checksum {
		return fmt.Errorf("destiny III requires matching base catalogs")
	}
	seria, ok := w.Areas[AreaKey(38, 1)]
	if !ok || !seria.SeriaReturnWarp {
		return fmt.Errorf("missing Seria room for destiny III")
	}
	for _, script := range append([]Script{seria.Map}, seria.ImportedScripts...) {
		if roadNPC(script, destiny3TownSeriaNPC) != nil {
			return fmt.Errorf("destiny III Seria NPC collision")
		}
	}
	if _, exists := w.Areas[AreaKey(Destiny3Town, 0)]; exists {
		return fmt.Errorf("destiny III town collision")
	}
	wanted := make(map[uint32]string, 3)
	for id := uint32(Destiny3Intro); id <= Destiny3Clear; id++ {
		if _, exists := q.Quests[id]; exists {
			return fmt.Errorf("destiny III quest collision at %d", id)
		}
		wanted[id] = destiny3QuestPath(id)
	}
	towns, err := roadScripts(a, "town", map[uint32]string{Destiny3Town: "town/decisionsuntodestiny3.twn"})
	if err != nil {
		return fmt.Errorf("destiny III town: %w", err)
	}
	t := towns[Destiny3Town]
	areas, err := parseWorldAreas(Destiny3Town, t.Cells)
	if err != nil || len(areas) != 1 || !hasSection(t.Cells, "[disable save point]") || !hasSection(t.Cells, "[exclude user pretown info]") {
		return fmt.Errorf("invalid destiny III town")
	}
	area := areas[0]
	area.MapPath = strings.TrimPrefix(area.MapPath, "map/")
	if area.Area != 0 || area.MinimumLevel != 115 || len(area.Pending) != 0 || area.MapPath != destiny3TownMap ||
		area.Kind != "[dungeon gate]" || !roadAction(area.Definition, "[dungeon gate]", Destiny3Town) {
		return fmt.Errorf("invalid destiny III dungeon gate")
	}
	maps, err := roadScripts(a, "map", map[uint32]string{400007907: area.MapPath})
	if err != nil {
		return fmt.Errorf("destiny III map: %w", err)
	}
	area.Map = maps[400007907]
	walk, err := sourceRectangles(section(area.Map.Cells, "[virtual movable area]"), 4)
	if err != nil || hasSection(area.Map.Cells, "[town movable area]") {
		return fmt.Errorf("invalid destiny III town movement rules")
	}
	for _, r := range walk {
		area.Walkable = append(area.Walkable, [4]int32(r))
	}
	if _, _, ok := area.Destiny3Landing(); !ok {
		return fmt.Errorf("invalid destiny III town landing")
	}
	npcs, err := roadScripts(a, "npc", map[uint32]string{
		destiny3TownSeriaNPC: destiny3TownRoot + "/npc/400001876_lamier_decisionsuntodestiny3_seria.npc",
		destiny3TownGuideNPC: destiny3TownRoot + "/npc/400001877_lamier_decisionsuntodestiny3_town.npc",
	})
	if err != nil {
		return fmt.Errorf("destiny III NPCs: %w", err)
	}
	start, guide := npcs[destiny3TownSeriaNPC].Cells, npcs[destiny3TownGuideNPC].Cells
	if !roadInts(section(start, "[event id]"), 4171) || !roadInts(section(start, "[open visible event]"), 4171) || !roadInts(section(guide, "[open visible event]"), 4171) ||
		!roadAction(section(start, "[role]"), "[enter town]", destiny3TownGuideNPC) ||
		!roadAction(section(guide, "[role]"), "[exit town]", 0) || !roadAction(section(guide, "[role]"), "[open link event popup]", 0) ||
		!roadInts(section(guide, "[int data]"), 4171, 44) {
		return fmt.Errorf("invalid destiny III NPC transfer or panel")
	}
	gate, err := ReadScript(a, roadSeriaMap)
	if err != nil {
		return err
	}
	placement, err := destiny3SeriaPlacement(gate)
	if err != nil {
		return err
	}
	if roadNPC(area.Map, destiny3TownGuideNPC) == nil {
		return fmt.Errorf("missing destiny III NPC placement")
	}
	quests, err := roadScripts(a, "quest", wanted)
	if err != nil {
		return fmt.Errorf("destiny III quests: %w", err)
	}
	defs, err := destiny3QuestChain(quests)
	if err != nil {
		return err
	}
	seria.ImportedScripts = append(seria.ImportedScripts, placement)
	w.Areas[AreaKey(38, 1)] = seria
	w.Areas[AreaKey(area.Town, area.Area)] = area
	w.Towns = append(w.Towns, t)
	for _, d := range defs {
		q.Quests[d.ID] = d
	}
	return nil
}

// Use the source coordinates verbatim. Never replace the entire Seria map
// with the event export: other events can be installed independently.
func destiny3SeriaPlacement(gate Script) (Script, error) {
	row := roadNPC(gate, destiny3TownSeriaNPC)
	if row == nil {
		return Script{}, fmt.Errorf("missing destiny III Seria NPC placement")
	}
	p := Script{Path: gate.Path, SHA256: gate.SHA256, Cells: []pvf.Token{{Type: 3, Text: "[NPC]"}}}
	p.Cells = append(p.Cells, row...)
	p.Cells = append(p.Cells, pvf.Token{Type: 3, Text: "[/NPC]"})
	return p, nil
}

func destiny3QuestChain(scripts map[uint32]Script) ([]QuestDefinition, error) {
	var defs []QuestDefinition
	for _, rule := range []struct {
		id                       uint32
		from, to                 int32
		kind                     string
		pre, next, goal, subtype []int32
	}{
		{Destiny3Intro, destiny3TownSeriaNPC, destiny3TownSeriaNPC, "[meet npc]", nil, []int32{Destiny3Visit}, []int32{destiny3TownSeriaNPC}, []int32{-1}},
		{Destiny3Visit, destiny3TownSeriaNPC, destiny3TownGuideNPC, "[meet npc]", []int32{Destiny3Intro}, []int32{Destiny3Clear}, []int32{destiny3TownGuideNPC}, []int32{-1}},
		{Destiny3Clear, destiny3TownGuideNPC, destiny3TownGuideNPC, "[clear a dungeon]", []int32{Destiny3Visit}, nil, []int32{400002337, -1}, []int32{-1, 6}},
	} {
		s := scripts[rule.id]
		c := s.Cells
		d := QuestDefinition{ID: rule.id, Script: s, Kind: rule.kind, ObjectiveCells: section(c, "[int data]"), RewardCells: section(c, "[reward int data]")}
		d.reprojectEligibility()
		job, typ, reward := section(c, "[job]"), section(c, "[type]"), section(c, "[reward type]")
		if !d.Destiny3Active() || d.Grade != "[special]" || d.ExposedByNPC != 1 || !roadInts(section(c, "[synchronization account quest]"), 1) ||
			len(job) != 1 || job[0].Text != "[all]" || len(typ) != 1 || typ[0].Text != rule.kind || !roadInts(section(c, "[level]"), 115, 10000) ||
			len(reward) != 1 || reward[0].Text != "[item]" || !roadInts(section(c, "[grow type]"), -1) ||
			!roadInts(section(c, "[npc index]"), rule.from) || !roadInts(section(c, "[complete npc index]"), rule.to) ||
			!roadInts(sectionCells(c, "[pre required quest]"), rule.pre...) || !roadInts(sectionCells(c, "[relation quest]"), rule.next...) ||
			!roadInts(sectionCells(c, "[sub type]"), rule.subtype...) || !roadInts(d.ObjectiveCells, rule.goal...) || !roadInts(d.RewardCells, 0, 100) {
			return nil, fmt.Errorf("invalid destiny III quest %d", rule.id)
		}
		if guide := section(c, "[go guide]"); rule.id != Destiny3Clear && (len(guide) != 5 || !roadInts(guide[:3], 38, 1, rule.from)) {
			return nil, fmt.Errorf("invalid destiny III quest guide %d", rule.id)
		}
		d.MinimumLevel, d.MaximumLevel, d.Jobs = 115, 10000, []string{job[0].Text}
		if len(rule.pre) > 0 {
			d.Prerequisites = []uint32{uint32(rule.pre[0])}
			d.PrerequisiteGroups = [][]uint32{d.Prerequisites}
		}
		defs = append(defs, d)
	}
	return defs, nil
}
