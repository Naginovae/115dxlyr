package catalog

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

func (c *Conquest) readStage(idx raidStartIndex, stage int, rules []pvf.Token) error {
	s := &c.Stages[stage]
	path := idx.dungeons[s.DungeonID]
	if path == "" {
		return fmt.Errorf("unindexed dungeon %d", s.DungeonID)
	}
	script, err := ResolveScript(idx.archive, path)
	if err != nil {
		return err
	}
	level, basis := conquestValue(script.Cells, "minimum required level"), conquestValue(script.Cells, "basis level")
	if level == 0 || level > 255 || basis == 0 || basis > 255 || c.MinimumLevel != 0 && byte(level) != c.MinimumLevel {
		return fmt.Errorf("invalid levels for dungeon %d", s.DungeonID)
	}
	c.MinimumLevel = byte(level)
	if c.Content == 36 || c.Content == 35 {
		c.CoinLimit = uint16(conquestValue(script.Cells, "coin limit"))
	}
	if len(s.Bosses) == 0 && !(c.Content == 26 && stage < 2 || c.Content == 37 && stage == 0) {
		return fmt.Errorf("missing dungeon target %d", s.DungeonID)
	}
	var starts []int
	for i, tok := range script.Cells {
		if tok.Type == 3 && tok.Text == "[maze info]" {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 || len(starts) > 256 {
		return fmt.Errorf("invalid maze count %d", len(starts))
	}
	warps, err := textBlocks(script.Cells, "warp map condition")
	if err != nil {
		return err
	}
	for _, block := range warps {
		for len(block) > 0 {
			if len(block) < 6 || block[0].Text != "[source grid pos]" || block[3].Text != "[dest grid pos]" {
				return fmt.Errorf("invalid warp")
			}
			from, to := conquestPositions(block[1:3], 2), conquestPositions(block[4:6], 2)
			if len(from) != 1 || len(to) != 1 {
				return fmt.Errorf("invalid warp coordinates")
			}
			s.Warps = append(s.Warps, ConquestWarp{from[0], to[0]})
			block = block[6:]
		}
	}
	starts = append(starts, len(script.Cells))
	for maze, start := range starts[:len(starts)-1] {
		block := script.Cells[start:starts[maze+1]]
		if c.Content == 26 && stage == 0 {
			for _, key := range []string{"taigo", "ostry"} {
				at := conquestPositions(section(block, "["+key+" map]"), 2)
				if len(at) != 1 {
					return fmt.Errorf("invalid %s map", key)
				}
				c.TempleGrids[key] = append(c.TempleGrids[key], at[0])
			}
		}
		startList := conquestPositions(section(block, "[start map]"), 2)
		goal := conquestPositions(section(block, "[boss map]"), 2)
		if len(startList) == 0 || len(goal) != 1 {
			return fmt.Errorf("invalid maze %d start/boss", maze)
		}
		chosen := startList[0]
		if row := section(block, "[default start map]"); len(row) > 0 {
			v := conquestPositions(row, 2)
			if len(v) != 1 || !slices.Contains(startList, v[0]) {
				return fmt.Errorf("invalid default start")
			}
			chosen = v[0]
		}
		d := Dungeon{ID: s.DungeonID, Source: script, MazeIndex: byte(maze), MazeWeight: conquestValue(block, "maze chance rate"),
			NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true, Basis: int32(basis), MinimumLevel: level, MinimumFame: c.Fame,
			Start: chosen, Boss: goal[0]}
		if c.Content == 26 && stage < 2 {
			// The map marked "boss" is an auxiliary room. Phase movement uses
			// the authored exit, with summons and progression handled separately.
			d.Boss = [][2]byte{{4, 1}, {5, 0}}[stage]
		}
		grid := firstNonEmptySection(block, "[map specification]")
		if len(grid) == 0 || len(grid)%4 != 0 {
			return fmt.Errorf("invalid map specification")
		}
		seen := map[[2]byte]bool{}
		found := false
		for i := 0; i < len(grid); i += 4 {
			row := grid[i : i+4]
			xy := conquestPositions(row[1:3], 2)
			id := conquestUint(row[3])
			if (row[0].Text != "map" && row[0].Text != "boss") || len(xy) != 1 || seen[xy[0]] || id == 0 || idx.maps[id] == "" {
				return fmt.Errorf("invalid grid entry %d (%d)", i/4, id)
			}
			pos := xy[0]
			seen[pos] = true
			if pos == d.Boss {
				d.ClearMap = id
			}
			r := Room{ID: id, X: pos[0], Y: pos[1]}
			if err = c.readRoom(idx, stage, &d, &r, rules); err != nil {
				return fmt.Errorf("maze %d map %d: %w", maze, id, err)
			}
			for _, m := range r.Monsters {
				if m.Rank == 3 && (!slices.Contains(s.Bosses, m.Template) || pos != d.Boss) {
					return fmt.Errorf("unexpected boss %d in map %d", m.Template, id)
				}
				if slices.Contains(s.Bosses, m.Template) && (m.Rank == 3 || c.Content == 24 && stage == 0) {
					found = true
				}
			}
			d.Rooms = append(d.Rooms, r)
		}
		if !seen[d.Start] || !seen[d.Boss] || len(s.Bosses) > 0 && !found {
			return fmt.Errorf("maze %d missing start, exit or target", maze)
		}
		exits, err := conquestExits(d, s.Warps, conquestText(block, "greed"))
		if err != nil {
			return fmt.Errorf("maze %d: %w", maze, err)
		}
		if err := c.checkRoute(d, exits); err != nil {
			return fmt.Errorf("maze %d: %w", maze, err)
		}
		s.exits = append(s.exits, exits)
		s.Mazes = append(s.Mazes, d)
	}
	return nil
}

// The supplemental artifact carries a serialized map script. Match both
// the CN index path and the export's digest of the original five-byte cells.
func conquestSupplement(raw []byte, expected string) (Script, error) {
	var s Script
	if err := json.Unmarshal(raw, &s); err != nil {
		return Script{}, err
	}
	path := strings.ReplaceAll(s.Path, "\\", "/")
	expected = strings.ReplaceAll(expected, "\\", "/")
	if !strings.EqualFold(path, expected) || len(s.Cells) == 0 {
		return Script{}, fmt.Errorf("map index mismatch: %s vs %s", s.Path, expected)
	}
	h := sha256.New()
	var cell [5]byte
	for _, t := range s.Cells {
		cell[0] = t.Type
		binary.LittleEndian.PutUint32(cell[1:], uint32(t.Value))
		h.Write(cell[:])
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), s.SHA256) {
		return Script{}, fmt.Errorf("invalid native cell digest for %s", expected)
	}
	return s, nil
}

// CN scripts always take precedence. Only the four incomplete DGN templates
// may look up their own exact map IDs in the supplemental offline cache.
func (c *Conquest) readRoom(idx raidStartIndex, stage int, d *Dungeon, r *Room, rules []pvf.Token) error {
	name := idx.maps[r.ID]
	_, present := idx.archive.FindFile(name)
	var err error
	if present {
		r.Source, err = ResolveScript(idx.archive, name)
	} else {
		switch d.ID {
		case 100000747, 100000748, 100000749, 100000750, 100000751, 100000752, 100000753, 100000754, 100000755, 100000756, 100000757, 100000758:
			if c.Content != 33 || idx.archive.Snapshot().Checksum != WorldBoss567Source {
				return fmt.Errorf("world boss map source mismatch")
			}
			r.Source, err = worldBossMap567(idx.archive, r.ID, name)
			if !slices.Contains(c.IndexedOnly, r.ID) {
				c.IndexedOnly = append(c.IndexedOnly, r.ID)
			}
		case 100004136, 100004531, 100003630, 100005013:
			raw, e := idx.archive.CachedRule(fmt.Sprintf("conquest-map-v1-%d", r.ID))
			if e != nil {
				return e
			}
			r.Source, err = conquestSupplement(raw, name)
			if !slices.Contains(c.IndexedOnly, r.ID) {
				c.IndexedOnly = append(c.IndexedOnly, r.ID)
			}
		default:
			return fmt.Errorf("missing map script %s", name)
		}
	}
	if err != nil {
		return err
	}
	r.Monsters, err = projectMonsters(r.Source, d.Basis)
	if err != nil {
		return err
	}
	pos := [2]byte{r.X, r.Y}
	// World Boss is authored as a timed damage contest; the CTP explicitly
	// identifies its target even though the map row has no [boss] rank tag.
	// Do not add or replace a monster: recognize only the exact existing actor.
	if c.Content == 33 && pos == d.Boss {
		found := 0
		for i := range r.Monsters {
			if slices.Contains(c.Stages[stage].Bosses, r.Monsters[i].Template) {
				r.Monsters[i].Rank = 3
				found++
			}
		}
		if found != 1 {
			return fmt.Errorf("invalid world boss target count %d", found)
		}
	}
	var actor uint32
	rank := byte(2)
	switch c.Content {
	case 24:
		if stage == 0 {
			// The four location identifiers correspond to the 1F maze themes.
			tag := map[uint32]string{100012770: "camp", 100012775: "lake", 100012780: "forest", 100012766: "door keeper"}[r.ID]
			if tag != "" {
				actor = conquestValue(rules, tag)
			}
		} else if slices.Contains(c.ZermioStops, pos) {
			actor = c.Zermio
		}
	case 26:
		if stage < 2 {
			if _, exists := c.TempleSummons[r.ID]; !exists {
				groups, err := conquestSummons(r.Source.Cells)
				if err != nil {
					return err
				}
				c.TempleSummons[r.ID] = groups
			}
		}
	case 35:
		if i := slices.Index(c.NamedPositions, pos); i >= 0 {
			actor = c.Rotations[0][i]
		}
	case 36:
		if pos == c.HiddenPos && !slices.ContainsFunc(r.Monsters, func(m Monster) bool { return m.Template == c.HiddenNamed }) {
			return fmt.Errorf("missing hidden actor %d", c.HiddenNamed)
		}
	case 37:
		if stage > 0 && pos == d.Boss {
			actor = c.Rotations[0][stage-1]
			rank = 3
		}
	}
	if actor == 0 {
		return nil
	}
	for _, existing := range r.Monsters {
		if existing.Template == actor {
			return nil
		}
	}
	m := Monster{Template: actor, Rank: rank, Team: 100, Level: byte(d.Basis), Row: uint32(len(r.Monsters))}
	positions := section(r.Source.Cells, "[event monster position]")
	if len(positions) == 0 || len(positions)%3 != 0 {
		return fmt.Errorf("missing event position")
	}
	m.EventRow = 10000
	r.Monsters = append(r.Monsters, m)
	return nil
}

// Each pair of letters encodes a cell's exits. Normal moves require
// matching doors on both rooms. Warps are explicitly directional.
func conquestExits(d Dungeon, warps []ConquestWarp, greed string) (map[ConquestWarp]bool, error) {
	rows := strings.Fields(greed)
	// Nightmare challenge slot 2 has four specified rooms but its row
	// omits the second central corridor.
	if d.ID == 100004531 && len(rows) == 1 && rows[0] == "BBFFEE" {
		rows[0] = "BBFFFFEE"
	}
	grid := map[[2]byte]byte{}
	for _, r := range d.Rooms {
		pos := [2]byte{r.X, r.Y}
		if d.ID == 100004136 && pos == [2]byte{0, 5} && len(rows) == 5 {
			grid[pos] = 0 // Moon Lake's transition room is outside the walking grid.
			continue
		}
		x, y := int(r.X)*2, int(r.Y)
		if y >= len(rows) || x+1 >= len(rows[y]) || rows[y][x] < 'A' || rows[y][x] > 'P' || rows[y][x] != rows[y][x+1] {
			return nil, fmt.Errorf("invalid door grid at %v", pos)
		}
		grid[pos] = rows[y][x] - 'A'
	}
	exits := map[ConquestWarp]bool{}
	for from, bits := range grid {
		x, y := int(from[0]), int(from[1])
		for i, xy := range [4][2]int{{x + 1, y}, {x, y - 1}, {x - 1, y}, {x, y + 1}} {
			if xy[0] < 0 || xy[0] > 255 || xy[1] < 0 || xy[1] > 255 {
				continue
			}
			to := [2]byte{byte(xy[0]), byte(xy[1])}
			if bits&(1<<i) != 0 && grid[to]&(1<<((i+2)%4)) != 0 {
				exits[ConquestWarp{from, to}] = true
			}
		}
	}
	if d.ID == 100004136 && len(rows) == 5 {
		warps = append(slices.Clone(warps), ConquestWarp{[2]byte{0, 4}, [2]byte{0, 5}})
	}
	for _, w := range warps {
		_, from := grid[w.From]
		_, to := grid[w.To]
		if !from || !to || w.From == w.To {
			return nil, fmt.Errorf("invalid warp %v", w)
		}
		exits[w] = true
	}
	return exits, nil
}

func (c Conquest) checkRoute(d Dungeon, exits map[ConquestWarp]bool) error {
	visited := map[[2]byte]bool{d.Start: true}
	queue := [][2]byte{d.Start}
	for len(queue) > 0 {
		xy := queue[0]
		queue = queue[1:]
		for w := range exits {
			if w.From == xy && !visited[w.To] {
				queue = append(queue, w.To)
				visited[w.To] = true
			}
		}
	}
	if !visited[d.Boss] {
		return fmt.Errorf("unreachable objective %v from %v", d.Boss, d.Start)
	}
	for _, pos := range c.NamedPositions {
		if !visited[pos] {
			return fmt.Errorf("unreachable library encounter %v", pos)
		}
	}
	if c.Content == 36 {
		for _, pos := range append(slices.Clone(c.HiddenConditions), c.HiddenPos, c.GatePos, c.Phase1Start) {
			if !visited[pos] {
				return fmt.Errorf("unreachable castle encounter %v", pos)
			}
		}
	}
	return nil
}

func (c Conquest) validateActors(idx raidStartIndex) error {
	ids := map[uint32]bool{}
	for _, stage := range c.Stages {
		for _, maze := range stage.Mazes {
			for _, r := range maze.Rooms {
				for _, m := range r.Monsters {
					ids[m.Template] = true
				}
			}
		}
	}
	for _, rotation := range c.Rotations {
		for _, id := range rotation {
			ids[id] = true
		}
	}
	for _, groups := range c.TempleSummons {
		for _, g := range groups {
			for _, m := range g.Monsters {
				ids[m.Template] = true
			}
		}
	}
	for id := range ids {
		if err := idx.monster(id); err != nil {
			return fmt.Errorf("monster %d: %w", id, err)
		}
	}
	if c.Content == 26 && (c.SummonLevel == 0 || len(c.TempleSummons) == 0) {
		return fmt.Errorf("missing temple summons")
	}
	for i := range c.Rotations {
		if c.RouteAt(i) == nil {
			return fmt.Errorf("invalid rotation %d", i)
		}
	}
	return nil
}

func conquestSummons(t []pvf.Token) ([]ConquestSummon, error) {
	lists, err := textBlocks(t, "temple of death summon monster list")
	if err != nil {
		return nil, err
	}
	var out []ConquestSummon
	for _, list := range lists {
		groups, err := textBlocks(list, "group")
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			obj := section(group, "[monster spawn object]")
			vote := len(obj) == 0
			if vote {
				obj = section(group, "[monster vote object]")
			}
			mobs := section(group, "[monsters]")
			if len(obj) != 4 || conquestUint(obj[0]) == 0 || len(mobs) == 0 || len(mobs)%4 != 0 {
				return nil, fmt.Errorf("invalid temple summon object %d", len(out))
			}
			g := ConquestSummon{Object: conquestUint(obj[0]), X: obj[1].Value, Y: obj[2].Value, Z: obj[3].Value, Vote: vote}
			for i := 0; i < len(mobs); i += 4 {
				if conquestUint(mobs[i]) == 0 {
					return nil, fmt.Errorf("invalid temple monster")
				}
				g.Monsters = append(g.Monsters, ConquestSpawn{conquestUint(mobs[i]), mobs[i+1].Value, mobs[i+2].Value, mobs[i+3].Value})
			}
			out = append(out, g)
		}
	}
	return out, nil
}
