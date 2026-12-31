package catalog

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

const PrimevalRoadDungeonID uint32 = 400002340

// The normal and origin gates each have their own weighted maze pool.
// Conditional summons are separate from the static N29 row numbers.
type PrimevalRoadDungeon struct {
	ConquestStage
	Conditional map[uint32][]ConquestSpawn
	Monsters    map[uint32]MonsterDefinition
}

func (p PrimevalRoadDungeon) RollMaze(rnd OrdinaryRandom, origin bool) (Dungeon, error) {
	if len(p.Mazes) != 6 {
		return Dungeon{}, fmt.Errorf("incomplete primeval road mazes")
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	roll, err := orderRandom(rnd, 100)
	if err != nil {
		return Dungeon{}, err
	}
	pool := p.Mazes[:3]
	if origin {
		pool = p.Mazes[3:]
	}
	for _, d := range pool {
		roll -= int64(d.MazeWeight)
		if roll < 0 {
			return d, nil
		}
	}
	return Dungeon{}, fmt.Errorf("incomplete primeval road maze weights")
}

func ImportPrimevalRoadDungeon(a *pvf.Archive) (PrimevalRoadDungeon, error) {
	var p PrimevalRoadDungeon
	if a == nil {
		return p, fmt.Errorf("missing primeval road archive")
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return p, err
	}
	s, err := ResolveScript(a, idx.dungeons[PrimevalRoadDungeonID])
	if err != nil {
		return p, err
	}
	fame, err := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return p, err
	}
	rows, err := textBlocks(fame, "specific info")
	if err != nil {
		return p, err
	}
	minimum, err := (orderEntryTables{fame: rows}).minimumFame(PrimevalRoadDungeonID)
	if err != nil {
		return p, err
	}
	p, err = projectPrimevalRoad(idx, s, minimum)
	if err != nil {
		return PrimevalRoadDungeon{}, err
	}
	t, err := a.CachedCompiledTable(roadTable)
	if err != nil {
		return PrimevalRoadDungeon{}, err
	}
	if err := p.checkRules(t); err != nil {
		return PrimevalRoadDungeon{}, err
	}
	return p, nil
}

// The encounter table identifies the crack for each gate and the possible
// scripted summons. Never route a conditional monster into a static boss slot.
func (p PrimevalRoadDungeon) checkRules(t pvf.CompiledTable) error {
	want := map[string][]uint32{
		"[dungeon index]":        {p.DungeonID},
		"[normal maze index]":    {0, 1, 2},
		"[primeval maze index]":  {3, 4, 5},
		"[crack object]":         p.Bosses,
		"[primeval drop object]": {407005740},
	}
	for _, spawn := range p.Conditional[p.Mazes[0].ClearMap] {
		want["[boss monster]"] = append(want["[boss monster]"], spawn.Template)
	}
	seen := map[string]bool{}
	for _, r := range t.Records {
		if ids, ok := want[r.Name]; ok {
			nums, err := conquestNumbers(r)
			if err != nil || seen[r.Name] || !slices.Equal(ids, nums) {
				return fmt.Errorf("primeval road %s does not match the maps", r.Name)
			}
			seen[r.Name] = true
		}
	}
	for name := range want {
		if !seen[name] {
			return fmt.Errorf("missing primeval road encounter rule %s", name)
		}
	}
	return nil
}

func projectPrimevalRoad(idx raidStartIndex, s Script, fame uint32) (PrimevalRoadDungeon, error) {
	var zero PrimevalRoadDungeon
	level, _, okLevel := ordinarySingleInt(s.Cells, "[minimum required level]")
	fatigue, _, okCost := ordinarySingleInt(s.Cells, "[use fatigue only start dungeon]")
	minimum, _, okMin := ordinarySingleInt(s.Cells, "[minimum enter fatigue]")
	if !okLevel || level <= 0 || level > 255 || !okCost || fatigue <= 0 || fatigue > math.MaxUint16 ||
		!okMin || minimum <= 0 || minimum > fatigue || fame == 0 || conquestText(s.Cells, "dungeon type") != "primeval road" ||
		conquestValue(s.Cells, "limit party count") != 1 || !hasSection(s.Cells, "[enter limit anti evil]") ||
		!hasSection(s.Cells, "[disable clear reward]") || !hasSection(s.Cells, "[exclude monster random drop]") {
		return zero, fmt.Errorf("invalid primeval road entry rules")
	}
	// This server waives only the event pass, not fatigue or other costs.
	required, err := textSingleBlock(s.Cells, "required item with trans")
	if err != nil || len(required) != 5 || required[0].Text != "[cost]" || required[1].Text != "[default]" ||
		conquestUint(required[2]) != 490044321 || conquestUint(required[3]) != 1 || required[4].Text != "[/cost]" {
		return zero, fmt.Errorf("unexpected primeval road materials")
	}
	var starts []int
	for i, t := range s.Cells {
		if t.Type == 3 && (t.Text == "[maze info]" || t.Text == "[warp map condition]") {
			starts = append(starts, i)
		}
	}
	if len(starts) != 7 || s.Cells[starts[6]].Text != "[warp map condition]" {
		return zero, fmt.Errorf("invalid primeval road maze list")
	}
	p := PrimevalRoadDungeon{Conditional: map[uint32][]ConquestSpawn{}, Monsters: map[uint32]MonsterDefinition{}}
	p.DungeonID = PrimevalRoadDungeonID
	warps, err := textSingleBlock(s.Cells, "warp map condition")
	if err != nil || len(warps) != 24*6 {
		return zero, fmt.Errorf("incomplete primeval road warp table")
	}
	for len(warps) > 0 {
		from, to := conquestPositions(warps[1:3], 2), conquestPositions(warps[4:6], 2)
		if warps[0].Text != "[source grid pos]" || warps[3].Text != "[dest grid pos]" || len(from) != 1 || len(to) != 1 {
			return zero, fmt.Errorf("invalid primeval road warp")
		}
		p.Warps = append(p.Warps, ConquestWarp{from[0], to[0]})
		warps = warps[6:]
	}
	var totals [2]uint64
	for i, at := range starts[:6] {
		block := s.Cells[at:starts[i+1]]
		one := s
		one.Cells = slices.Concat(s.Cells[:starts[0]], block, s.Cells[starts[6]:])
		d, err := projectMaze(p.DungeonID, one, false)
		if err != nil {
			return zero, err
		}
		d.Source, d.MazeIndex, d.MazeWeight = s, byte(i), conquestValue(block, "maze chance rate")
		d.MinimumLevel, d.MinimumFame = uint32(level), fame
		d.EntryFatigue, d.MinimumFatigue = uint16(fatigue), uint16(minimum)
		if d.NoFatigue || !d.FatigueStartOnly || !d.NoExperience || d.MazeWeight == 0 || d.Start != d.Boss ||
			d.Start != [2]byte{} || len(d.Rooms) != [2]int{1, 13}[i/3] || d.Basis > 255 {
			return zero, fmt.Errorf("invalid primeval road maze %d", i)
		}
		totals[i/3] += uint64(d.MazeWeight)
		if err := p.populate(idx, &d, block); err != nil {
			return zero, fmt.Errorf("primeval road maze %d: %w", i, err)
		}
		p.Mazes = append(p.Mazes, d)
	}
	if totals != [2]uint64{100, 100} {
		return zero, fmt.Errorf("invalid primeval road weights %v", totals)
	}
	if len(p.Conditional) != 6 || len(p.Monsters) != 13 || len(p.Bosses) != 2 {
		return zero, fmt.Errorf("incomplete primeval road encounters")
	}
	return p, nil
}

func (p *PrimevalRoadDungeon) populate(idx raidStartIndex, d *Dungeon, block []pvf.Token) error {
	clear, err := textSingleBlock(block, "clear condition")
	if err != nil || len(clear) != 3 || clear[0].Text != "[hunt boss]" || conquestUint(clear[2]) != 1 {
		return fmt.Errorf("invalid boss condition")
	}
	target := conquestUint(clear[1])
	if target != [2]uint32{407005739, 407005658}[d.MazeIndex/3] {
		return fmt.Errorf("unexpected crack %d", target)
	}
	if !slices.Contains(p.Bosses, target) {
		p.Bosses = append(p.Bosses, target)
	}
	seen := map[[2]byte]bool{}
	used := map[uint32]bool{}
	for i := range d.Rooms {
		r := &d.Rooms[i]
		pos := [2]byte{r.X, r.Y}
		if seen[pos] || used[r.ID] || len(r.Layered) > 0 {
			return fmt.Errorf("duplicate or layered room %v", pos)
		}
		seen[pos] = true
		used[r.ID] = true
		r.Source, err = ResolveScript(idx.archive, idx.maps[r.ID])
		if err != nil {
			return err
		}
		if conquestValue(r.Source.Cells, "dungeon") != d.ID {
			return fmt.Errorf("unrelated map %d", r.ID)
		}
		if pos == d.Boss {
			d.ClearMap = r.ID
			if err = populateOrderRoom(r, d.Basis, target); err != nil {
				return err
			}
			if err := p.readCrack(idx, *r, d.MazeIndex >= 3); err != nil {
				return err
			}
		} else {
			r.Monsters, err = projectMonsters(r.Source, d.Basis)
			if err != nil {
				return err
			}
			if len(r.Monsters) != 1 || r.Monsters[0].Rank == 3 || r.Monsters[0].Template != 407005898 {
				return fmt.Errorf("invalid origin target %d", r.ID)
			}
			if d.MazeIndex > 3 {
				first := p.Mazes[3].Rooms[i]
				if first.ID != r.ID || first.X != r.X || first.Y != r.Y {
					return fmt.Errorf("inconsistent origin room %d", r.ID)
				}
			}
		}
		for _, m := range r.Monsters {
			if err := p.actor(idx, m.Template); err != nil {
				return err
			}
		}
	}
	if !seen[d.Boss] || d.ClearMap != conquestValue(block, "seal door map index") {
		return fmt.Errorf("missing crack map")
	}
	var warps []ConquestWarp
	if d.MazeIndex >= 3 {
		warps = p.Warps
	}
	exits, err := conquestExits(*d, warps, conquestText(block, "greed"))
	if err != nil {
		return err
	}
	if len(exits) != len(warps) {
		return fmt.Errorf("unexpected primeval road exits")
	}
	for pos := range seen {
		if pos != d.Boss && (!exits[ConquestWarp{d.Boss, pos}] || !exits[ConquestWarp{pos, d.Boss}]) {
			return fmt.Errorf("unreachable origin room %v", pos)
		}
	}
	p.exits = append(p.exits, exits)
	return nil
}

func (p *PrimevalRoadDungeon) actor(idx raidStartIndex, id uint32) error {
	if _, ok := p.Monsters[id]; ok {
		return nil
	}
	name := idx.monsters[id]
	if !strings.HasPrefix(strings.ToLower(strings.ReplaceAll(name, "\\", "/")), "live/event/chn/2026/1126_primevalroad/monster/") {
		return fmt.Errorf("unknown primeval road actor %d", id)
	}
	s, err := ResolveScript(idx.archive, name)
	if err != nil {
		return err
	}
	p.Monsters[id] = MonsterDefinition{ID: id, Source: s}
	return nil
}

func (p *PrimevalRoadDungeon) readCrack(idx raidStartIndex, r Room, origin bool) error {
	// The map's own triggers create the first wave and then the crack.
	// Preserve the source row order so the client can apply these triggers.
	triggers := section(r.Source.Cells, "[monster create trigger]")
	if len(triggers) != len(r.Monsters) {
		return fmt.Errorf("invalid triggers on map %d", r.ID)
	}
	var dummy bool
	for i, m := range r.Monsters {
		trigger := uint32(1)
		if m.Template == 407005740 {
			if dummy || !origin {
				return fmt.Errorf("unexpected origin drop actor")
			}
			dummy = true
		}
		if m.Rank == 3 || m.Template == 407005740 {
			trigger = 2
		}
		if conquestUint(triggers[i]) != trigger {
			return fmt.Errorf("bad trigger on map %d row %d", r.ID, i)
		}
	}
	if dummy != origin {
		return fmt.Errorf("missing origin drop actor")
	}
	const stride = 13
	cells, err := textSingleBlock(r.Source.Cells, "conditional summon monster")
	if err != nil || len(cells) != 4*stride {
		return fmt.Errorf("invalid conditional summons on map %d", r.ID)
	}
	for len(cells) > 0 {
		row := cells[:stride]
		cells = cells[stride:]
		if row[8].Text != "[fixed]" || row[9].Text != "[normal]" {
			return fmt.Errorf("unsupported summon type")
		}
		for i, v := range []int32{1, 0, 1, 1, 0, 1, 1} {
			if row[i+1].Type != 0 || row[i+1].Value != v {
				return fmt.Errorf("invalid summon flags")
			}
		}
		if row[10].Type != 0 || row[11].Type != 0 || row[12].Type != 0 || row[10].Value < 0 || row[11].Value < 0 || row[12].Value != 0 {
			return fmt.Errorf("invalid summon position")
		}
		spawn := ConquestSpawn{Template: conquestUint(row[0]), X: row[10].Value, Y: row[11].Value, Z: row[12].Value}
		if err := p.actor(idx, spawn.Template); err != nil {
			return err
		}
		p.Conditional[r.ID] = append(p.Conditional[r.ID], spawn)
	}
	if len(p.Mazes) > 0 && !slices.Equal(p.Conditional[r.ID], p.Conditional[p.Mazes[0].ClearMap]) {
		return fmt.Errorf("inconsistent conditional summons on map %d", r.ID)
	}
	return nil
}
