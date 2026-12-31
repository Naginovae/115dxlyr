package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

// These directory dungeon IDs identify channel admission rules, not map
// substitutions. Ozma's normal row is keyed by channel alone.
type raidRouteSpec struct {
	id                 byte
	channel, directory int64
	level              uint32
	objectTable        string
}

var normalRaidRoutes = []raidRouteSpec{
	{2, 45, 291100339, 95, ""},
	{3, 50, 4988, 95, ""},
	{6, 67, 100000231, 100, ""},
	{7, 76, 0, 100, ""},
	{8, 82, 100003165, 110, "contents/2022/bakalraid/etc/bakalmonster.cos"},
	{11, 93, 100003667, 110, "contents/2024/asrahanraid/etc/asrahanmonster.cos"},
	{12, 98, 100004097, 115, "contents/2025/artificialgodraid/etc/nabelobject.cos"},
}

// ImportRaidRoutes builds local sequential combat encounters only. It does
// not implement the party board, shared HP, quest completion or payout.
// One missing script family must not take the other channels offline.
func ImportRaidRoutes(a *pvf.Archive) (map[byte][]Dungeon, error) {
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	list, err := ordinaryIndexedPaths(a, "etc/raid/raid.lst")
	if err != nil {
		return nil, err
	}
	out := make(map[byte][]Dungeon)
	var problems []error
	for _, spec := range normalRaidRoutes {
		stages, err := idx.normalRoute(spec, list[uint32(spec.id)])
		if err != nil {
			problems = append(problems, fmt.Errorf("raid %d: %w", spec.id, err))
			continue
		}
		out[spec.id] = stages
	}
	return out, errors.Join(problems...)
}

func (idx raidStartIndex) normalRoute(spec raidRouteSpec, path string) ([]Dungeon, error) {
	if path == "" {
		return nil, fmt.Errorf("missing directory entry")
	}
	fame, err := raidStartFame(idx.archive, spec.channel, spec.directory)
	if err != nil {
		return nil, err
	}
	s, err := ResolveScript(idx.archive, path)
	if err != nil {
		return nil, err
	}
	// Read the ordinary listings only. Some files also have separate
	// hard, guide and APC phase blocks with different IDs and rules.
	cells := s.Cells
	for i, v := range cells {
		name, close, ok := textLabel(v)
		if ok && !close && (name == "raid phase of hardmode" || name == "single raid phase" || name == "single apc raid phase") {
			cells = cells[:i]
			break
		}
	}
	return idx.projectRaidRoute(spec, cells, fame)
}

func (idx raidStartIndex) projectRaidRoute(spec raidRouteSpec, cells []pvf.Token, fame uint32) ([]Dungeon, error) {
	block, index := "dungeon info", "[index]"
	if spec.id == 2 {
		block, index = "area info", "[dungeon index]"
	}
	entries, err := textBlocks(cells, block)
	if err != nil {
		return nil, err
	}
	var objects [][]pvf.Token
	if spec.objectTable != "" {
		table, err := ResolveScript(idx.archive, spec.objectTable)
		if err != nil {
			return nil, err
		}
		tag := "monster info"
		if spec.id == 12 {
			tag = "object"
		}
		objects, err = textBlocks(table.Cells, tag)
		if err != nil {
			return nil, err
		}
	}
	var stages []Dungeon
	var sunMoon int
	seen := make(map[uint32]bool)
	fiendVisits := make(map[uint32]int)
	var board bakalLocations
	if spec.id == 8 {
		board, err = loadBakalLocations(cells, objects)
		if err != nil {
			return nil, err
		}
	}
	for _, entry := range entries {
		v := section(entry, index)
		if len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
			continue
		}
		id := uint32(v[0].Value)
		if seen[id] || idx.dungeons[id] == "" {
			continue
		}
		seen[id] = true
		src, err := ResolveScript(idx.archive, idx.dungeons[id])
		if err != nil {
			return nil, err
		}
		var d Dungeon
		switch {
		case spec.id == 2:
			d, err = idx.fiendEncounter(spec, id, src, fiendVisits)
		case spec.id == 11 && len(section(entry, "[type]")) == 1 && section(entry, "[type]")[0].Text == "sun moon":
			d, err = idx.sunMoonEncounter(spec, id, src, objects, sunMoon%2)
			sunMoon++
		default:
			var spawn raidPlacement
			if spec.id == 8 && len(section(entry, "[type]")) == 0 {
				spawn = board.choose(id, src)
			}
			if spec.id == 12 && id == 100004102 {
				spawn = idx.nabelPhaseOne(cells, objects, src)
			}
			if spec.id == 12 && (id == 100004102 || id == 100004107) && spawn.template == 0 {
				spawn = nabelSingleActor(id, objects, src)
			}
			d, err = idx.raidBossRoom(spec, id, src, entry, objects, spawn)
		}
		if err != nil {
			return nil, fmt.Errorf("dungeon %d: %w", id, err)
		}
		if d.ID == 0 {
			continue
		}
		d.MinimumFame = fame
		stages = append(stages, d)
	}
	if len(stages) == 0 {
		return nil, fmt.Errorf("no independent combat rooms")
	}
	// Board listings put some primary bosses before their prerequisites.
	// Retain source order within each group and fight the final boss last.
	group := func(id uint32) int {
		switch spec.id {
		case 7:
			if id >= 100000610 && id <= 100000612 || id == 400001555 || id == 400001560 {
				return 1
			}
		case 8:
			if id == 100003149 {
				return 2
			}
			if id >= 100003150 && id <= 100003152 {
				return 1
			}
		case 12:
			if id == 100004102 {
				return 2
			}
			if id == 100004107 {
				return 1
			}
		}
		return 0
	}
	slices.SortStableFunc(stages, func(a, b Dungeon) int { return group(a.ID) - group(b.ID) })
	return stages, nil
}

// Fiend War areas list multiple alternative mazes. Pick the least visited
// available boss from this area's own alternatives, in source order on ties.
// Taking the first maze every time would repeat one actor across all lanes.
func (idx raidStartIndex) fiendEncounter(spec raidRouteSpec, id uint32, src Script, visits map[uint32]int) (Dungeon, error) {
	var best Dungeon
	mazes := sectionCellGroups(src.Cells, "[map specification]")
	bosses := sectionCellGroups(src.Cells, "[boss map]")
	if len(mazes) == 0 || len(mazes) != len(bosses) {
		return best, fmt.Errorf("unpaired Fiend War maps and destinations")
	}
	var chosen uint32
	for i, maze := range mazes {
		candidate := src
		candidate.Cells = slices.Concat([]pvf.Token{{Type: 3, Text: "[map specification]"}}, maze,
			[]pvf.Token{{Type: 3, Text: "[boss map]"}}, bosses[i], src.Cells)
		d, err := idx.raidBossRoom(spec, id, candidate, nil, nil, raidPlacement{})
		if err != nil {
			return Dungeon{}, err
		}
		if d.ID == 0 {
			continue
		}
		actor := d.Rooms[0].Monsters[0].Template
		if chosen == 0 || visits[actor] < visits[chosen] {
			best, chosen = d, actor
			best.Source = src
			if visits[actor] == 0 {
				break
			}
		}
	}
	if chosen != 0 {
		visits[chosen]++
	}
	return best, nil
}

// Raid maps with several starts have a single boss destination. Override
// the start only for parsing this encounter, retaining the unaltered script.
func (idx raidStartIndex) raidBossRoom(spec raidRouteSpec, id uint32, src Script, entry []pvf.Token, objects [][]pvf.Token, spawn raidPlacement) (Dungeon, error) {
	var none Dungeon
	level := section(src.Cells, "[minimum required level]")
	if len(level) != 1 || level[0].Type != 0 || level[0].Value < 1 || level[0].Value > 255 || !hasSection(src.Cells, "[no fatigue]") {
		return none, fmt.Errorf("invalid admission rule")
	}
	if !raidStartNumber(src.Cells, "[raid dungeon]", 1) && !(spec.id == 8 && id == 100003149) {
		return none, nil
	}
	target := section(src.Cells, "[boss map]")
	if spec.id == 6 && hasSection(src.Cells, "[random boss map]") {
		// Some Siroco maps use an out-of-bounds [boss map] sentinel.
		// The coordinates are (start X,Y, boss X,Y) pairs. Select the
		// first legal destination for this dungeon's actual start.
		start := section(src.Cells, "[start map]")
		boss := section(src.Cells, "[boss index]")
		points := section(src.Cells, "[coordinates]")
		if len(boss) != 1 || boss[0].Type != 0 || boss[0].Value <= 0 || len(points)%4 != 0 || len(start) != 2 {
			return none, fmt.Errorf("invalid random boss locations")
		}
		for i := 0; i < len(points); i += 4 {
			if sameRaidPoint(points[i:i+2], start) {
				spawn = raidPlacement{points[i+2 : i+4], uint32(boss[0].Value)}
				break
			}
		}
		if spawn.template == 0 {
			return none, nil
		}
	}
	if spawn.template != 0 {
		target = spawn.xy
	}
	if len(target) != 2 || target[0].Type != 0 || target[1].Type != 0 || target[0].Value < 0 || target[1].Value < 0 {
		return none, nil
	}
	projected := src
	projected.Cells = slices.Concat([]pvf.Token{{Type: 3, Text: "[start map]"}}, target, []pvf.Token{{Type: 3, Text: "[boss map]"}}, target, src.Cells)
	d, err := projectMaze(id, projected, false)
	if err != nil {
		return none, err
	}
	if d.Basis > 255 || !d.NoFatigue {
		return none, fmt.Errorf("invalid basis or fatigue rule")
	}
	var room Room
	for _, r := range d.Rooms {
		if [2]byte{r.X, r.Y} != d.Boss {
			continue
		}
		if room.ID != 0 || len(r.Layered) != 0 {
			return none, nil
		}
		room = r
	}
	if room.ID == 0 || idx.maps[room.ID] == "" {
		return none, nil
	}
	// Some modern encounters spawn from the raid's external object list.
	// Only use an object when that same dungeon also declares its template.
	var template, localBoss uint32
	template = spawn.template
	switch spec.id {
	case 7:
		hunt := section(src.Cells, "[hunt boss]")
		if len(hunt) == 2 && hunt[0].Type == 0 && hunt[0].Value > 0 && hunt[1].Type == 0 && hunt[1].Value == 1 {
			template = uint32(hunt[0].Value)
		}
	case 8, 11:
		if template != 0 {
			break
		}
		kind := section(entry, "[type]")
		if len(kind) != 1 {
			return none, nil
		}
		actorKind := kind[0].Text
		if spec.id == 11 && actorKind == "mu" {
			// Mu and the two Terminus encounters share a phase type and
			// preload. Their dungeon names identify the separate actors.
			if label := section(src.Cells, "[name]"); len(label) == 1 {
				switch label[0].Reference {
				case "<2::name_Terminus1_dungeon>":
					actorKind = "terminus"
				case "<2::name_Terminus2_dungeon>":
					actorKind = "terminus2"
				}
			}
		}
		preload := section(src.Cells, "[preload monster]")
		for _, obj := range objects {
			name, num := section(obj, "[monster type]"), section(obj, "[monster index]")
			if len(name) != 1 || name[0].Text != actorKind || len(num) != 1 || num[0].Type != 0 || num[0].Value < 0 {
				continue
			}
			// Lopes has no external spawn. The map must supply its own
			// boss matching the single monster declared by this dungeon.
			if num[0].Value == 0 {
				if len(preload) == 2 && preload[0].Type == 0 && preload[0].Value > 0 && preload[1].Type == 0 && preload[1].Value == 1 {
					localBoss = uint32(preload[0].Value)
				}
				continue
			}
			for j := 0; j+1 < len(preload); j += 2 {
				if preload[j].Type == 0 && preload[j].Value == num[0].Value {
					template = uint32(num[0].Value)
				}
			}
		}
		if template == 0 && localBoss == 0 {
			return none, nil
		}
	}
	if template != 0 {
		room.Source = src
		room.Monsters = []Monster{{Template: template, Level: byte(d.Basis), Rank: 3, Team: 100}}
	} else {
		room.Source, err = ResolveScript(idx.archive, idx.maps[room.ID])
		if errors.Is(err, pvf.ErrFileNotFound) {
			return none, nil
		}
		if err != nil {
			return none, err
		}
		spawns, err := projectMonsters(room.Source, d.Basis)
		if err != nil {
			return none, err
		}
		if localBoss != 0 && (!raidStartNumber(room.Source.Cells, "[dungeon]", int(id)) ||
			len(spawns) != 1 || spawns[0].Template != localBoss || spawns[0].Rank != 3) {
			return none, nil
		}
		if spec.id == 12 && len(spawns) > 0 {
			// Nabel's objects identify the lead actor. Keep its partner
			// bosses from the map as independent clear requirements.
			match := false
			for _, obj := range objects {
				main := section(obj, "[monster index]")
				if raidStartNumber(obj, "[battle dungeon]", int(id)) && len(main) > 0 && main[0].Type == 0 &&
					uint32(main[0].Value) == spawns[0].Template {
					match = true
					break
				}
			}
			if !match {
				return none, fmt.Errorf("unconfirmed Nabel encounter")
			}
		}
		for _, actor := range spawns {
			// The three True Coffins use a shared-HP fixture. In local
			// solo play use its matching, attackable Phase2 actor from
			// this same raid family in the same map and spawn row.
			if live := sirocoLiveActor[actor.Template]; spec.id == 6 && live != 0 && actor.Rank == 3 {
				fixture, err := ResolveScript(idx.archive, idx.monsters[actor.Template])
				if err != nil {
					return none, err
				}
				boss, err := ResolveScript(idx.archive, idx.monsters[live])
				if err != nil {
					return none, err
				}
				x, y := section(fixture.Cells, "[name]"), section(boss.Cells, "[name]")
				if len(x) != 1 || len(y) != 1 || x[0].Reference == "" || x[0].Reference != y[0].Reference ||
					!isRaidFixture(fixture) || isRaidFixture(boss) {
					return none, fmt.Errorf("unsupported shared-HP Siroco actor")
				}
				actor.Template = live
			}
			if actor.Rank == 3 && actor.Team == 100 && actor.Row < 4096 && idx.monsters[actor.Template] != "" &&
				!strings.Contains(strings.ToLower(idx.monsters[actor.Template]), "dummy") {
				actor.Row = uint32(len(room.Monsters))
				room.Monsters = append(room.Monsters, actor)
			}
		}
	}
	if len(room.Monsters) == 0 || len(room.Monsters) > 255 {
		return none, nil
	}
	for _, actor := range room.Monsters {
		if err := idx.monster(actor.Template); err != nil {
			return none, err
		}
	}
	d.Source = src
	d.MinimumLevel = max(spec.level, uint32(level[0].Value))
	// This independent raid route may not enter ordinary settlement.
	d.NoExperience, d.ExcludeGoldDrop = true, true
	d.Rooms = []Room{room}
	return d, nil
}

func isRaidFixture(s Script) bool {
	for _, x := range section(s.Cells, "[category]") {
		if x.Text == "[fixture]" {
			return true
		}
	}
	return false
}
