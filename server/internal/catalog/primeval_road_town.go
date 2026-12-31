package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

const (
	PrimevalRoadEvent         = 2797
	PrimevalRoadTown          = 269
	PrimevalRoadIntro         = 26598
	PrimevalRoadMaterialQuest = 26589
	roadTownRoot              = "live/event/chn/2026/1126_primevalroad"
	roadSeriaMap              = "map/common/(r)gate_seria.map"
)

func (d QuestDefinition) PrimevalRoadActive() bool {
	return d.primevalRoadActive && d.IsEvent
}

func (d QuestDefinition) PrimevalRoadStart(town, area uint32) bool {
	if d.RoadSeeking567() {
		// The installed map for 269/0 contains the issuer 400001890.
		// Session.Handle also verifies the NPC on the current map.
		return town == PrimevalRoadTown && area == 0
	}
	guide := section(d.Script.Cells, "[go guide]")
	return d.PrimevalRoadActive() && len(guide) >= 3 && guide[0].Value == int32(town) && guide[1].Value == int32(area)
}

// InstallPrimevalRoadTown adds only the event's own areas, NPC placements and
// three linked quests. Keep the base catalog's checksum for existing saves.
// Each requested ID must resolve in the new export. Publish nothing on error.
func InstallPrimevalRoadTown(a *pvf.Archive, w *WorldCatalog, q *QuestCatalog) error {
	if a == nil || w == nil || q == nil || w.Areas == nil || q.Quests == nil ||
		len(w.Source.Checksum) != 64 || q.Source.Checksum != w.Source.Checksum {
		return fmt.Errorf("primeval road requires matching base catalogs")
	}
	seria, ok := w.Areas[AreaKey(38, 1)]
	if !ok || !seria.SeriaReturnWarp {
		return fmt.Errorf("missing Seria room for primeval road")
	}
	for _, key := range []string{AreaKey(269, 0), AreaKey(269, 1)} {
		if _, exists := w.Areas[key]; exists {
			return fmt.Errorf("primeval road town collision at %s", key)
		}
	}
	for _, id := range []uint32{PrimevalRoadIntro, 26588, 26589} {
		if _, exists := q.Quests[id]; exists {
			return fmt.Errorf("primeval road quest collision at %d", id)
		}
	}
	town, err := roadScripts(a, "town", map[uint32]string{269: "town/chn_2026_primevalroad.twn"})
	if err != nil {
		return err
	}
	t := town[269]
	areas, err := parseWorldAreas(269, t.Cells)
	if err != nil || len(areas) != 2 || !hasSection(t.Cells, "[disable save point]") || !hasSection(t.Cells, "[exclude user pretown info]") {
		return fmt.Errorf("invalid primeval road town")
	}
	for i := range areas {
		if err := loadRoadArea(a, &areas[i], uint32(i)); err != nil {
			return err
		}
	}
	npcs, err := roadScripts(a, "npc", map[uint32]string{
		400001886: roadTownRoot + "/npc/400001886_orte_phantom.npc",
		400001908: roadTownRoot + "/npc/400001908_orthaire_gem.npc",
		400001890: roadTownRoot + "/npc/400001890_orthaire_cradle.npc",
		400001180: roadTownRoot + "/npc/400001180_bonoz_harmony.npc",
	})
	if err != nil {
		return err
	}
	for id, npc := range npcs {
		if !roadInts(section(npc.Cells, "[open visible event]"), PrimevalRoadEvent) {
			return fmt.Errorf("missing primeval road visibility event for %d", id)
		}
	}
	if !roadAction(section(npcs[400001886].Cells, "[role]"), "[move town]", 400001890) ||
		!roadAction(section(npcs[400001890].Cells, "[role]"), "[exit town]", 0) {
		return fmt.Errorf("missing primeval road NPC transfer")
	}
	gate, err := ReadScript(a, roadSeriaMap)
	if err != nil {
		return err
	}
	// Retain the base Seria map and its other events. Only these two NPCs
	// belong to this event, occupying one position before/after quest 26598.
	phantom, gem := roadNPC(gate, 400001886), roadNPC(gate, 400001908)
	if phantom == nil || gem == nil || phantom[2].Value != gem[2].Value || phantom[3].Value != gem[3].Value || roadNPC(gate, 2) == nil || roadNPC(areas[1].Map, 400001180) == nil {
		return fmt.Errorf("missing primeval road NPC in source area")
	}
	guide := roadNPC(areas[0].Map, 400001890)
	if guide == nil {
		return fmt.Errorf("missing primeval road destination NPC")
	}
	quests, err := roadScripts(a, "quest", map[uint32]string{
		PrimevalRoadIntro: roadTownRoot + "_search/primevalroad_search_quest.qst",
		26588:             roadTownRoot + "/quest/primevalroadevent.qst",
		26589:             roadTownRoot + "/quest/primevalroadmaterial.qst",
	})
	if err != nil {
		return err
	}
	defs, err := roadQuestChain(quests, guide)
	if err != nil {
		return err
	}
	placement := Script{Path: gate.Path, SHA256: gate.SHA256, Cells: []pvf.Token{{Type: 3, Text: "[NPC]"}}}
	placement.Cells = append(placement.Cells, phantom...)
	placement.Cells = append(placement.Cells, gem...)
	placement.Cells = append(placement.Cells, pvf.Token{Type: 3, Text: "[/NPC]"})
	seria.ImportedScripts = append(seria.ImportedScripts, placement)
	w.Areas[AreaKey(38, 1)] = seria
	w.Towns = append(w.Towns, t)
	for _, area := range areas {
		w.Areas[AreaKey(area.Town, area.Area)] = area
	}
	for _, d := range defs {
		q.Quests[d.ID] = d
	}
	return nil
}

func roadScripts(a *pvf.Archive, index string, want map[uint32]string) (map[uint32]Script, error) {
	cells, err := a.Tokens("list/" + index + ".lst")
	if err != nil {
		return nil, err
	}
	rows, err := ParseIndex(cells)
	if err != nil {
		return nil, err
	}
	found := make(map[uint32]Script, len(want))
	for _, row := range rows {
		if expected, ok := want[row.ID]; !ok || expected != row.Path {
			continue
		}
		s, err := ReadScript(a, row.Path)
		if err != nil {
			return nil, err
		}
		found[row.ID] = s
	}
	if len(found) != len(want) {
		return nil, fmt.Errorf("incomplete primeval road %s index", index)
	}
	return found, nil
}

func roadInts(cells []pvf.Token, values ...int32) bool {
	if len(cells) != len(values) {
		return false
	}
	for i, v := range values {
		if cells[i].Type != 0 || cells[i].Value != v {
			return false
		}
	}
	return true
}

func roadNPC(s Script, id int32) []pvf.Token {
	c := section(s.Cells, "[NPC]")
	for i := 0; i+4 < len(c); i += 5 {
		if c[i].Type == 0 && c[i].Value == id && c[i+1].Type == 6 && c[i+2].Type == 0 && c[i+3].Type == 0 && c[i+4].Type == 0 {
			return c[i : i+5]
		}
	}
	return nil
}

func loadRoadArea(a *pvf.Archive, area *WorldArea, id uint32) error {
	area.MapPath = strings.TrimPrefix(area.MapPath, "map/")
	if area.Area != id || area.MinimumLevel != 115 || len(area.Pending) != 0 || !strings.HasPrefix(area.MapPath, roadTownRoot+"/map/town/") ||
		(id == 0 && area.Kind != "[normal]") || (id == 1 && (area.Kind != "[dungeon gate]" || !roadAction(area.Definition, "[dungeon gate]", 431))) {
		return fmt.Errorf("unexpected primeval road area %d", id)
	}
	m, err := ReadScript(a, area.MapPath)
	if err != nil {
		return err
	}
	area.Map = m
	walk, err := sourceRectangles(section(m.Cells, "[virtual movable area]"), 4)
	if err != nil || len(walk) == 0 {
		return fmt.Errorf("missing primeval road walkable area %d", id)
	}
	for _, r := range walk {
		area.Walkable = append(area.Walkable, [4]int32(r))
	}
	if _, _, ok := area.PrimevalRoadLanding(); !ok {
		return fmt.Errorf("invalid road town spawn %d", id)
	}
	doors, err := sourceRectangles(section(m.Cells, "[town movable area]"), 6)
	if err != nil {
		return err
	}
	for _, r := range doors {
		// A dynamic selector on the second map has no fixed town target.
		if id == 1 && r[4] == -1 && r[5] == -1 {
			continue
		}
		if r[4] != 269 || r[5] != 1-int32(id) {
			return fmt.Errorf("unexpected primeval road portal %d", id)
		}
		area.Portals = append(area.Portals, Portal{Bounds: [4]int32(r), Town: 269, Area: uint32(r[5])})
	}
	if len(area.Portals) != 1 {
		return fmt.Errorf("missing primeval road portal %d", id)
	}
	return nil
}

func roadAction(c []pvf.Token, action string, arg int32) bool {
	for i, t := range c {
		if t.Type == 6 && t.Text == action && i+1 < len(c) && c[i+1].Type == 0 && c[i+1].Value == arg {
			return true
		}
	}
	return false
}

func (a WorldArea) PrimevalRoadLanding() (uint16, uint16, bool) {
	p := section(a.Map.Cells, "[move map start position]")
	if a.Town != PrimevalRoadTown || len(p) != 3 || p[0].Type != 0 || p[1].Type != 0 || p[2].Type != 0 || p[2].Value != 0 {
		return 0, 0, false
	}
	x, y := p[0].Value, p[1].Value
	for _, r := range a.Walkable {
		if x >= 0 && x <= 65535 && y >= 0 && y <= 65535 && x >= r[0] && y >= r[1] && x <= r[0]+r[2] && y <= r[1]+r[3] {
			return uint16(x), uint16(y), true
		}
	}
	return 0, 0, false
}

func roadQuestChain(scripts map[uint32]Script, npc []pvf.Token) ([]QuestDefinition, error) {
	var defs []QuestDefinition
	for _, rule := range []struct {
		id                            uint32
		level, town, area, start, end int32
		kind                          string
		pre, goal, rewards            []int32
	}{
		{PrimevalRoadIntro, 1, 38, 1, 2, 2, "[meet npc]", nil, []int32{2}, []int32{490044335, 1}},
		{26588, 115, 38, 1, 400001886, 400001890, "[reach the range]", []int32{PrimevalRoadIntro}, []int32{400001890, 2000, 2000}, []int32{0, 100}},
		{PrimevalRoadMaterialQuest, 115, 269, 0, 400001890, 400001890, "[seek n meet npc]", []int32{26588}, []int32{490044104, 1, 400001890}, []int32{0, 100, 490044104, 1}},
	} {
		s := scripts[rule.id]
		c := s.Cells
		d := QuestDefinition{ID: rule.id, Script: s, Kind: rule.kind, ObjectiveCells: section(c, "[int data]"), RewardCells: section(c, "[reward int data]")}
		d.reprojectEligibility()
		job, typ, guide := section(c, "[job]"), section(c, "[type]"), section(c, "[go guide]")
		if !d.IsEvent || !roadInts(section(c, "[synchronization account quest]"), 1) || d.Grade != "[special]" || d.ExposedByNPC != 1 || len(job) != 1 || job[0].Text != "[all]" || len(typ) != 1 || typ[0].Text != rule.kind ||
			!roadInts(section(c, "[level]"), rule.level, 10000) || !roadInts(section(c, "[npc index]"), rule.start) || !roadInts(section(c, "[complete npc index]"), rule.end) ||
			!roadInts(sectionCells(c, "[pre required quest]"), rule.pre...) || !roadInts(d.ObjectiveCells, rule.goal...) || !roadInts(d.RewardCells, rule.rewards...) ||
			len(guide) != 5 || !roadInts(guide[:3], rule.town, rule.area, rule.start) ||
			(rule.id != PrimevalRoadIntro && !roadInts(section(c, "[cant giveup]"), 3)) {
			return nil, fmt.Errorf("unsupported primeval road quest %d", rule.id)
		}
		d.Jobs = []string{job[0].Text}
		d.MinimumLevel, d.MaximumLevel = uint32(rule.level), 10000
		if len(rule.pre) > 0 {
			d.Prerequisites = []uint32{uint32(rule.pre[0])}
			d.PrerequisiteGroups = [][]uint32{d.Prerequisites}
		}
		if rule.id == PrimevalRoadIntro {
			if !roadInts(sectionCells(c, "[npc]"), 400001886, 400001908) || !slices.EqualFunc(sectionCells(c, "[visibility]"), []string{"[show]", "[hide]"}, func(t pvf.Token, v string) bool { return t.Text == v }) {
				return nil, fmt.Errorf("missing primeval road visibility rules")
			}
		}
		if rule.id == 26588 {
			// Subtype zero stores NPC ID and a range, unlike ordinary
			// [reach the range] records which already have a town rectangle.
			// Preserve the original script cells for source audits.
			if len(npc) != 5 || npc[0].Value != rule.end || npc[2].Value < 0 || npc[2].Value > 65535 || npc[3].Value < 0 || npc[3].Value > 65535 || !roadInts(section(c, "[sub type]"), 0) {
				return nil, fmt.Errorf("invalid road quest NPC range")
			}
			// PvfTownQuestContext.Contains compares each absolute axis
			// distance to that axis's range plus a 40-pixel tolerance.
			rx, ry := d.ObjectiveCells[1].Value+40, d.ObjectiveCells[2].Value+40
			x, y := max(0, npc[2].Value-rx), max(0, npc[3].Value-ry)
			d.ObjectiveCells = []pvf.Token{{Value: 269}, {Value: 0}, {Value: x}, {Value: y}, {Value: npc[2].Value + rx - x}, {Value: npc[3].Value + ry - y}}
		}
		d.primevalRoadActive = true
		defs = append(defs, d)
	}
	return defs, nil
}
