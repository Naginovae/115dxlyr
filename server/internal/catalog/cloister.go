package catalog

import (
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/pvf"
)

const (
	CloisterTown      = 181
	CloisterIntro     = 26533
	CloisterVisit     = 26534
	CloisterBookNPC   = 400001482
	CloisterGateNPC   = 400001483
	CloisterMainEvent = 2691
	CloisterBookEvent = 2692
	cloisterRoot      = "live/event/chn/2023/0921_nightmarecloister/"
)

type Cloister struct {
	DirectFromSeria                                bool
	Weeks                                          []CloisterWeek
	BuffFloors                                     []int32
	CardWeights                                    [32]int
	Rewards                                        [9][2]uint32
	GrowthCosts                                    [7]uint32
	WeeklyCap, FloorScore, RateScore, TimeScore    uint32
	TimeLimit, BuffTimeout, MoveDelay, ResultDelay time.Duration
}
type CloisterWeek struct {
	Index      uint16
	Start, End time.Time
	Dungeon    Dungeon
}

func (c *Cloister) Current(now time.Time) *CloisterWeek {
	if c != nil {
		for i := range c.Weeks {
			w := &c.Weeks[i]
			if !now.Before(w.Start) && now.Before(w.End) {
				return w
			}
		}
	}
	return nil
}

func cloisterQuestPath(id uint32) string {
	return fmt.Sprintf("%squest/%02d_nightmarecloister.qst", cloisterRoot, id-CloisterIntro)
}
func (d QuestDefinition) CloisterActive() bool {
	return d.IsEvent && (d.ID == CloisterIntro || d.ID == CloisterVisit) && d.Script.Path == cloisterQuestPath(d.ID) && roadInts(section(d.Script.Cells, "[show quest on event]"), CloisterMainEvent)
}

func cloisterQuests(a *pvf.Archive, direct bool, walk [4]int32) ([]QuestDefinition, error) {
	scripts, err := roadScripts(a, "quest", map[uint32]string{CloisterIntro: cloisterQuestPath(CloisterIntro), CloisterVisit: cloisterQuestPath(CloisterVisit)})
	if err != nil {
		return nil, err
	}
	var defs []QuestDefinition
	for _, id := range []uint32{CloisterIntro, CloisterVisit} {
		sc := scripts[id]
		c := sc.Cells
		d := QuestDefinition{ID: id, Script: sc, Kind: "[meet npc]", ObjectiveCells: section(c, "[int data]"), RewardCells: section(c, "[reward int data]")}
		end := int32(CloisterBookNPC)
		var pre []int32
		if id == CloisterVisit {
			d.Kind = "[reach the range]"
			end = CloisterGateNPC
			town, area := int32(CloisterTown), int32(0)
			if direct {
				town, area, end = 38, 1, CloisterBookNPC
			}
			pre = []int32{CloisterIntro}
			d.Prerequisites = []uint32{CloisterIntro}
			d.PrerequisiteGroups = [][]uint32{d.Prerequisites}
			if !roadInts(d.ObjectiveCells, end, 5000, 5000) {
				return nil, fmt.Errorf("invalid book arrival objective")
			}
			// This variant uses a radius around the NPC, encompassing the entire room.
			d.ObjectiveCells = []pvf.Token{{Value: town}, {Value: area}, {Value: walk[0]}, {Value: walk[1]}, {Value: walk[2]}, {Value: walk[3]}}
		} else if !roadInts(d.ObjectiveCells, end) {
			return nil, fmt.Errorf("invalid book introduction")
		}
		d.reprojectEligibility()
		typ, job, reward := section(c, "[type]"), section(c, "[job]"), section(c, "[reward type]")
		if !d.CloisterActive() || d.Grade != "[special]" || d.ExposedByNPC != 1 || !roadInts(section(c, "[level]"), 110, 10000) ||
			len(typ) != 1 || typ[0].Text != d.Kind || len(job) != 1 || job[0].Text != "[all]" || len(reward) != 1 || reward[0].Text != "[item]" ||
			!roadInts(section(c, "[synchronization account quest]"), 1) || !roadInts(section(c, "[npc index]"), CloisterBookNPC) ||
			!roadInts(section(c, "[complete npc index]"), end) || !roadInts(sectionCells(c, "[pre required quest]"), pre...) || !roadInts(d.RewardCells, 0, 100) {
			return nil, fmt.Errorf("invalid nightmare cloister quest %d", id)
		}
		d.MinimumLevel, d.MaximumLevel, d.Jobs = 110, 10000, []string{"[all]"}
		defs = append(defs, d)
	}
	return defs, nil
}

// Verify every reference before adding either NPC to the shared world.
func InstallCloister(a *pvf.Archive, w *WorldCatalog, q *QuestCatalog) (*Cloister, error) {
	if a == nil || w == nil || q == nil || len(w.Source.Checksum) != 64 || w.Source.Checksum != q.Source.Checksum || q.Quests == nil {
		return nil, fmt.Errorf("missing matching cloister catalogs")
	}
	seria, ok := w.Areas[AreaKey(38, 1)]
	if !ok || !seria.SeriaReturnWarp {
		return nil, fmt.Errorf("missing Seria room")
	}
	for _, sc := range append([]Script{seria.Map}, seria.ImportedScripts...) {
		if roadNPC(sc, CloisterBookNPC) != nil {
			return nil, fmt.Errorf("book already placed")
		}
	}
	if _, ok := w.Areas[AreaKey(CloisterTown, 0)]; ok {
		return nil, fmt.Errorf("cloister town collision")
	}
	towns, err := roadScripts(a, "town", map[uint32]string{CloisterTown: "town/nightmarecloister.twn"})
	if err != nil {
		return nil, fmt.Errorf("cloister town: %w", err)
	}
	town := towns[CloisterTown]
	areas, err := parseWorldAreas(CloisterTown, town.Cells)
	if err != nil || len(areas) != 1 || !hasSection(town.Cells, "[exclude user pretown info]") {
		return nil, fmt.Errorf("invalid library town")
	}
	area := areas[0]
	area.MapPath = strings.TrimPrefix(area.MapPath, "map/")
	if area.Area != 0 || area.MinimumLevel != 110 || area.Kind != "[dungeon gate]" || !roadAction(area.Definition, "[dungeon gate]", 358) ||
		!roadInts(section(area.Definition, "[need quest]"), CloisterIntro) || area.MapPath != cloisterRoot+"map/town/nightmarecloister.map" {
		return nil, fmt.Errorf("invalid cloister gate %s %s %d %v", area.MapPath, area.Kind, area.MinimumLevel, area.Pending)
	}
	if required, e := area.EntryQuest(pvf.FormatScriptCache); e != nil || required != CloisterIntro {
		return nil, fmt.Errorf("invalid book requirement %d: %v", required, e)
	}
	area.Map, err = ReadScript(a, area.MapPath)
	if err != nil {
		return nil, err
	}
	walk, err := sourceRectangles(section(area.Map.Cells, "[virtual movable area]"), 4)
	if err != nil || len(walk) != 1 || roadNPC(area.Map, CloisterGateNPC) == nil {
		return nil, fmt.Errorf("invalid library placement")
	}
	area.Walkable = append(area.Walkable, [4]int32(walk[0]))
	npcs, err := roadScripts(a, "npc", map[uint32]string{CloisterBookNPC: cloisterRoot + "npc/the_book_of_nightmares/the_book_of_nightmares_seria.npc", CloisterGateNPC: cloisterRoot + "npc/the_book_of_nightmares/the_book_of_nightmares_town.npc"})
	if err != nil {
		return nil, fmt.Errorf("cloister npc: %w", err)
	}
	book, gate := npcs[CloisterBookNPC].Cells, npcs[CloisterGateNPC].Cells
	// Legacy local builds used a second town. A direct book must have the
	// library's real event action and must not expose a town transition.
	entry := section(book, "[role]")
	travel := roadAction(entry, "[move town]", CloisterGateNPC) || roadAction(entry, "[enter town]", CloisterGateNPC)
	direct := !travel && roadAction(entry, "[open link event popup]", 0) && roadInts(section(book, "[int data]"), CloisterMainEvent, 145)
	if !roadInts(section(book, "[open visible event]"), CloisterBookEvent) || !roadInts(section(gate, "[open visible event]"), CloisterBookEvent) ||
		(!travel && !direct) || !roadAction(section(gate, "[role]"), "[exit town]", 0) ||
		!roadAction(section(gate, "[role]"), "[open link event popup]", 0) || !roadInts(section(gate, "[int data]"), CloisterMainEvent, 145) {
		return nil, fmt.Errorf("invalid book NPC actions")
	}
	m, err := ReadScript(a, roadSeriaMap)
	if err != nil {
		return nil, err
	}
	row := roadNPC(m, CloisterBookNPC)
	if row == nil {
		return nil, fmt.Errorf("missing Seria book")
	}
	placement := Script{Path: m.Path, SHA256: m.SHA256, Cells: []pvf.Token{{Type: 3, Text: "[NPC]"}}}
	placement.Cells = append(placement.Cells, row...)
	placement.Cells = append(placement.Cells, pvf.Token{Type: 3, Text: "[/NPC]"})
	bounds := area.Walkable[0]
	if direct {
		main, err := ReadScript(a, cloisterRoot+"etc/nightmarecloister.cos")
		if err != nil {
			return nil, err
		}
		x, y := row[2].Value, row[3].Value
		if !roadInts(section(main.Cells, "[contents area]"), 38, 1, x, y) || x < 0 || y < 0 || x >= 5000 || y >= 5000 {
			return nil, fmt.Errorf("cloister panel destination does not match the room book")
		}
		// The original visit asks for a 5000-unit radius about the guide.
		// Keep it in the room so already accepted visits also settle on login.
		// Area coordinates are unsigned, so clip the lower edges at zero.
		bounds = [4]int32{0, 0, x + 5000, y + 5000}
	}
	defs, err := cloisterQuests(a, direct, bounds)
	if err != nil {
		return nil, err
	}
	for _, d := range defs {
		if _, exists := q.Quests[d.ID]; exists {
			return nil, fmt.Errorf("cloister quest collision %d", d.ID)
		}
	}
	rules, err := cloisterWeeks(a)
	if err != nil {
		return nil, err
	}
	rules.DirectFromSeria = direct
	seria.ImportedScripts = append(seria.ImportedScripts, placement)
	w.Areas[AreaKey(38, 1)] = seria
	w.Areas[AreaKey(CloisterTown, 0)] = area
	w.Towns = append(w.Towns, town)
	for _, d := range defs {
		q.Quests[d.ID] = d
	}
	return rules, nil
}

func cloisterWeeks(a *pvf.Archive) (*Cloister, error) {
	main, err := ReadScript(a, cloisterRoot+"etc/nightmarecloister.cos")
	if err != nil {
		return nil, err
	}
	dates, ids := section(main.Cells, "[week period]"), section(main.Cells, "[weekly dungeon index]")
	if len(dates) != 12 || len(ids) != 12 || !roadInts(section(main.Cells, "[buff floor]"), 4, 9, 14) || !roadInts(section(main.Cells, "[max clear dungeon count]"), 16) {
		return nil, fmt.Errorf("invalid weekly cloister schedule")
	}
	want := map[uint32]string{}
	for i := 0; i < len(ids); i += 2 {
		id := ids[i+1].Value
		if ids[i].Value != int32(i/2+1) || id < 400002169 || id > 400002177 {
			return nil, fmt.Errorf("invalid weekly dungeon id")
		}
		want[uint32(id)] = fmt.Sprintf("%sdungeon/week_%02d.dgn", cloisterRoot, id-400002169)
	}
	scripts, err := roadScripts(a, "dungeon", want)
	if err != nil || len(scripts) != 6 {
		return nil, fmt.Errorf("invalid cloister dungeon list: %v", err)
	}
	maps := map[uint32]string{}
	for id := uint32(400006842); id <= 400006863; id++ {
		maps[id] = fmt.Sprintf("%smap/%d.map", cloisterRoot, id)
	}
	rooms, err := roadScripts(a, "map", maps)
	if err != nil {
		return nil, fmt.Errorf("cloister maps: %w", err)
	}
	c := &Cloister{BuffFloors: []int32{4, 9, 14}}
	if err := c.projectRules(main); err != nil {
		return nil, err
	}
	loc := time.FixedZone("CST", 8*3600)
	for i := 0; i < len(dates); i += 2 {
		start, e1 := time.ParseInLocation(time.DateTime, dates[i].Text, loc)
		end, e2 := time.ParseInLocation(time.DateTime, dates[i+1].Text, loc)
		if e1 != nil || e2 != nil || !end.After(start) || i > 0 && !start.Equal(c.Weeks[i/2-1].End) {
			return nil, fmt.Errorf("invalid cloister dates %d", i)
		}
		id := uint32(ids[i+1].Value)
		sc := scripts[id]
		d, err := projectMaze(id, sc, false)
		if err != nil || !d.NoFatigue || !d.NoExperience || !hasSection(sc.Cells, "[disable drop item]") || !hasSection(sc.Cells, "[disable clear reward]") ||
			!roadInts(section(sc.Cells, "[minimum required level]"), 110) || !roadInts(section(sc.Cells, "[limit party count]"), 1) || len(d.Rooms) != 17 || d.Start != [2]byte{} || d.Boss != [2]byte{0, 16} {
			return nil, fmt.Errorf("invalid cloister maze %d rooms=%d: %v", id, len(d.Rooms), err)
		}
		d.MinimumLevel = 110
		d.ExcludeGoldDrop = true
		seen := map[uint32]bool{}
		for j := range d.Rooms {
			r := &d.Rooms[j]
			m, ok := rooms[r.ID]
			if !ok || seen[r.ID] || r.X != 0 || r.Y != byte(j) {
				return nil, fmt.Errorf("invalid room %d at %d", r.ID, j)
			}
			seen[r.ID] = true
			r.Source = m
			r.Monsters, err = projectMonsters(m, d.Basis)
			if err != nil || j == 0 && (r.ID != 400006842 || len(r.Monsters) != 0) || j > 0 && len(r.Monsters) != 1 || j == 16 && r.Monsters[0].Template != 407004576 {
				return nil, fmt.Errorf("invalid cloister floor %d monster: %v", j, err)
			}
		}
		c.Weeks = append(c.Weeks, CloisterWeek{Index: uint16(i/2 + 1), Start: start, End: end.Add(time.Second), Dungeon: d})
	}
	return c, nil
}

func (c *Cloister) projectRules(main Script) error {
	raw := main.Cells
	for tag, dst := range map[string]*uint32{
		"[counter growth point weekly limit]": &c.WeeklyCap, "[clear stage bonus point]": &c.FloorScore,
		"[counter attack success rate bonus point]": &c.RateScore, "[time bonus point]": &c.TimeScore,
	} {
		v := section(raw, tag)
		if len(v) != 1 || v[0].Type != 0 || v[0].Value < 1 || v[0].Value > 10000 {
			return fmt.Errorf("invalid cloister rule %s", tag)
		}
		*dst = uint32(v[0].Value)
	}
	for tag, dst := range map[string]*time.Duration{
		"[dungeon time out]": &c.TimeLimit, "[buff window close time]": &c.BuffTimeout,
		"[map move wating time]": &c.MoveDelay, "[result window close time]": &c.ResultDelay,
	} {
		v := section(raw, tag)
		if len(v) != 1 || v[0].Type != 0 || v[0].Value < 1 || v[0].Value > 60000 {
			return fmt.Errorf("invalid cloister timer %s", tag)
		}
		*dst = time.Duration(v[0].Value) * time.Millisecond
	}
	c.TimeLimit *= 1000
	r, cost := section(raw, "[counter growth acquire reward point]"), section(raw, "[counter growth required point]")
	if len(r) != len(c.Rewards)*3 || len(cost) != 16 || c.TimeLimit != 600*time.Second {
		return fmt.Errorf("invalid cloister reward rules")
	}
	for i := range c.Rewards {
		if r[i*3].Value != int32(i+1) || r[i*3+1].Value < 0 || r[i*3+2].Value < 0 || uint32(r[i*3+2].Value) > c.WeeklyCap {
			return fmt.Errorf("invalid reward row %d", i)
		}
		c.Rewards[i] = [2]uint32{uint32(r[i*3+1].Value), uint32(r[i*3+2].Value)}
	}
	for i := range c.GrowthCosts {
		if cost[i*2].Value != int32(i+1) || cost[i*2+1].Value < 1 {
			return fmt.Errorf("invalid growth row %d", i)
		}
		c.GrowthCosts[i] = uint32(cost[i*2+1].Value)
	}
	total, n := 0, 0
	for i, t := range raw {
		if t.Type != 3 || t.Text != "[card buff data set]" {
			continue
		}
		j := i + 1
		for j < len(raw) && raw[j].Text != "[/card buff data set]" {
			j++
		}
		id, p := section(raw[i+1:j], "[index]"), section(raw[i+1:j], "[probability]")
		if j == len(raw) || n >= len(c.CardWeights) || !roadInts(id, int32(n+1)) || len(p) != 1 || p[0].Value <= 0 {
			return fmt.Errorf("invalid buff %d", n)
		}
		c.CardWeights[n] = int(p[0].Value)
		total += c.CardWeights[n]
		n++
	}
	if n != len(c.CardWeights) || !roadInts(section(raw, "[card total prob]"), int32(total)) {
		return fmt.Errorf("invalid cloister card pool")
	}
	return nil
}
