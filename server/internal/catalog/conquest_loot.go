package catalog

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"dnflocal/internal/pvf"
)

// CN115 conquest uses two direct equipment draws plus the contents of
// the basic and monster-piece boxes. A smart-drop carrier must be resolved
// before any reward is shown, journalled or mailed.
type ConquestLoot struct {
	level            int32
	equipment        []RaidReward
	normal, matching []RaidReward
	boxes            []raidRewardDraw
	challenge        map[uint32][]RaidReward
	items            map[uint32]RaidReward
	weapons          *conquestWeapons
}

const conquestEmptyDraw = 10330673

// Reward provides the inventory metadata of a real outcome in this pool.
func (p *ConquestLoot) Reward(id uint32) (RaidReward, bool) {
	if p == nil {
		return RaidReward{}, false
	}
	item, ok := p.items[id]
	return item, ok
}

func (p *ConquestLoot) remember(rows []RaidReward) error {
	for _, r := range rows {
		if len(r.draws) > 0 {
			for _, d := range r.draws {
				if err := p.remember(d.choices); err != nil {
					return err
				}
			}
			continue
		}
		if r.Item == 0 || r.Item == conquestEmptyDraw {
			continue
		}
		if r.Kind == "" || r.Kind == "[virtual]" || strings.Contains(r.Kind, "avatar") || strings.Contains(r.Kind, "creature") {
			return fmt.Errorf("invalid conquest item %d (%s)", r.Item, r.Kind)
		}
		r.Weight, r.Count = 0, 1
		p.items[r.Item] = r
	}
	return nil
}

// Normal groups are encoded as a sequence of counted runs. The count is
// not itself a group, and repeated groups contribute weight only once.
func conquestGroupIDs(tokens []pvf.Token) ([]int32, error) {
	values, err := textBlockInts(tokens)
	if err != nil {
		return nil, err
	}
	var groups []int32
	seen := map[int32]bool{}
	for len(values) > 0 {
		n := int(values[0])
		values = values[1:]
		if n <= 0 || n > len(values) {
			return nil, fmt.Errorf("invalid conquest group extent %d", n)
		}
		for _, id := range values[:n] {
			if id <= 0 {
				return nil, fmt.Errorf("invalid conquest group %d", id)
			}
			if !seen[id] {
				groups = append(groups, id)
				seen[id] = true
			}
		}
		values = values[n:]
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("empty conquest groups")
	}
	return groups, nil
}

// Only the primary, direct equipment pool is filtered by minimum level.
// The additional booster groups retain their own item levels and weights.
func (p *ConquestLoot) directEquipment(idx *raidRewardIndex, groups []int32, levels map[uint32]int32) error {
	for _, group := range groups {
		var rows []pvf.Token
		for _, tag := range []string{"[smart drop item]", "[drop item]"} {
			for _, table := range idx.tables[group] {
				if rows = section(table, tag); len(rows) != 0 {
					break
				}
			}
			if len(rows) != 0 {
				break
			}
		}
		pairs, err := textBlockInts(rows)
		if err != nil || len(pairs)%2 != 0 {
			return fmt.Errorf("malformed conquest drop group %d", group)
		}
		for ; len(pairs) > 0; pairs = pairs[2:] {
			id := uint32(pairs[0])
			if pairs[0] <= 0 || pairs[1] <= 0 || idx.equipment[id] == "" {
				continue
			}
			level, ok := levels[id]
			if !ok {
				item, err := ResolveScript(idx.archive, idx.equipment[id])
				if err != nil {
					return err
				}
				v := section(item.Cells, "[minimum level]")
				if len(v) != 1 || v[0].Type != 0 || v[0].Value < 0 {
					return fmt.Errorf("invalid minimum level for conquest equipment %d", id)
				}
				level = v[0].Value
				levels[id] = level
			}
			if level < p.level {
				continue
			}
			if level > p.level {
				p.level = level
				p.equipment = nil
			}
			p.equipment = append(p.equipment, RaidReward{Item: id, Weight: uint32(pairs[1])})
		}
	}
	if len(p.equipment) == 0 {
		return fmt.Errorf("empty conquest equipment pool")
	}
	for i, r := range p.equipment {
		item, err := idx.item(r.Item, false, true)
		if err != nil {
			return err
		}
		item.Count, item.Weight = 1, r.Weight
		p.equipment[i] = item
	}
	return p.remember(p.equipment)
}

func conquestFixed(idx *raidRewardIndex, custom [][]pvf.Token, mode string) ([]RaidReward, error) {
	for _, g := range custom {
		name := section(g, "[contents]")
		if len(name) != 1 || !strings.EqualFold(name[0].Text, mode) {
			continue
		}
		ids, err := textBlockInts(section(g, "[item index]"))
		if err != nil {
			return nil, err
		}
		var out []RaidReward
		for _, b := range ordinaryBlocks(g) {
			if b.Tag != "[reward multiple info]" {
				continue
			}
			v, err := textBlockInts(b.Values)
			if err != nil || len(v) < 2 || v[0] < 0 || int(v[0]) >= len(ids) || v[1] <= 0 {
				return nil, fmt.Errorf("invalid conquest fixed reward")
			}
			id := uint32(ids[v[0]])
			if idx.stack[id] == "" {
				continue
			}
			src, err := ResolveScript(idx.archive, idx.stack[id])
			if err != nil {
				return nil, err
			}
			kind, icon := section(src.Cells, "[stackable type]"), section(src.Cells, "[icon]")
			// World-map reward buttons describe drops, but cannot be owned.
			if len(kind) > 0 && kind[0].Text == "[etc]" && len(icon) > 0 && strings.Contains(strings.ToLower(strings.ReplaceAll(icon[0].Text, "\\", "/")), "worldmap/rewardbutton.img") {
				continue
			}
			item, err := idx.item(id, true, false)
			if err != nil {
				return nil, err
			}
			item.Count = uint32(v[1])
			out = append(out, item)
		}
		return out, nil
	}
	return nil, nil
}

func (p *ConquestLoot) addBox(idx *raidRewardIndex, id, count uint32) error {
	if count == 0 || count > 1024 || idx.stack[id] == "" {
		return fmt.Errorf("invalid conquest box %d x%d", id, count)
	}
	draws, err := idx.recipe(id)
	if err != nil {
		return fmt.Errorf("conquest box %d: %w", id, err)
	}
	for _, d := range draws {
		if err = p.remember(d.choices); err != nil {
			return err
		}
	}
	for range count {
		p.boxes = append(p.boxes, draws...)
	}
	return nil
}

func (p *ConquestLoot) weekly(idx *raidRewardIndex, c Conquest, path string, levels map[uint32]int32) error {
	if path == "" {
		return fmt.Errorf("missing loot dungeon %d", c.LootDungeon)
	}
	d, err := ResolveScript(idx.archive, path)
	if err != nil {
		return err
	}
	block, err := textSingleBlock(d.Cells, "difficulty dropitem group list")
	if err != nil {
		return err
	}
	group, err := textSingleBlock(block, "group info")
	if err != nil {
		return err
	}
	groups, err := conquestGroupIDs(section(group, "[normal group index]"))
	if err != nil {
		return err
	}
	if err = p.directEquipment(idx, groups, levels); err != nil {
		return err
	}
	custom, err := textBlocks(block, "custom group info")
	if err != nil {
		return err
	}
	p.normal, err = conquestFixed(idx, custom, "normal")
	if err != nil {
		return err
	}
	p.matching, err = conquestFixed(idx, custom, "matching")
	if err != nil {
		return err
	}
	if len(p.matching) == 0 {
		p.matching = p.normal
	}
	if err = p.remember(p.normal); err != nil {
		return err
	}
	if err = p.remember(p.matching); err != nil {
		return err
	}
	if err = p.addBox(idx, c.TingItem, c.TingCount); err != nil {
		return err
	}
	if c.MonsterPiece > 0 {
		return p.addBox(idx, c.MonsterPiece, 1)
	}
	return nil
}

// ImportConquestLoot reports errors per route. A missing challenge table
// must not silently substitute the weekly dungeon's prizes.
func ImportConquestLoot(a *pvf.Archive, routes map[uint16]Conquest) (map[uint16]*ConquestLoot, error) {
	if a == nil || len(routes) == 0 {
		return nil, fmt.Errorf("missing conquest loot source")
	}
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	paths, err := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if err != nil {
		return nil, err
	}
	levels := make(map[uint32]int32)
	out := make(map[uint16]*ConquestLoot)
	var problems []error
	for content, c := range routes {
		p := &ConquestLoot{items: map[uint32]RaidReward{}}
		switch {
		case c.Content != content:
			err = fmt.Errorf("content id mismatch %d", c.Content)
		case content == 32:
			err = p.nightmareChallenge(idx, c)
		default:
			err = p.weekly(idx, c, paths[c.LootDungeon], levels)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("conquest %d loot: %w", content, err))
			continue
		}
		out[content] = p
	}
	if weapons, e := loadConquestWeapons(idx); e != nil {
		return nil, e
	} else {
		for _, p := range out {
			p.weapons = weapons
		}
	}
	return out, errors.Join(problems...)
}

func conquestNumbers(row pvf.CompiledRecord) ([]uint32, error) {
	out := make([]uint32, len(row.Cells))
	for i, c := range row.Cells {
		switch c.Type {
		case 3:
			out[i] = uint32(c.Byte)
		case 4, 5:
			if c.Number < 0 || c.Number > math.MaxInt32 || math.Trunc(c.Number) != c.Number {
				return nil, fmt.Errorf("invalid number in %s", row.Name)
			}
			out[i] = uint32(c.Number)
		default:
			return nil, fmt.Errorf("unexpected cell %d in %s", c.Type, row.Name)
		}
	}
	return out, nil
}

func (p *ConquestLoot) nightmareChallenge(idx *raidRewardIndex, c Conquest) error {
	table, err := idx.archive.CachedCompiledTable(c.Path)
	if err != nil {
		return err
	}
	// Local solo follows the source's first rate bracket and the best
	// reward rows for this month's active stage. It never uses weekly loot.
	var rate []uint32
	best := -1
	for _, r := range table.Records {
		if r.Parent != -1 {
			continue
		}
		switch r.Name {
		case "[rate ranking reward]":
			rate, err = conquestNumbers(r)
			if err != nil {
				return err
			}
		case "[best ranking reward]":
			best = r.Index
		}
	}
	if len(rate) < 3 || len(rate)%3 != 0 || best < 0 {
		return fmt.Errorf("missing nightmare challenge rewards")
	}
	p.challenge = make(map[uint32][]RaidReward)
	for _, row := range table.Records {
		if row.Parent != best || row.Name != "[info]" {
			continue
		}
		var dungeon uint32
		var pairs []uint32
		for _, r := range table.Records {
			if r.Parent != row.Index {
				continue
			}
			switch r.Name {
			case "[dungeon index]":
				v, e := conquestNumbers(r)
				if e != nil || len(v) != 1 {
					return fmt.Errorf("invalid challenge dungeon")
				}
				dungeon = v[0]
			case "[reward]":
				pairs, err = conquestNumbers(r)
				if err != nil {
					return err
				}
			}
		}
		if dungeon == 0 || len(pairs) == 0 || len(pairs)%2 != 0 || p.challenge[dungeon] != nil {
			return fmt.Errorf("invalid challenge reward table %d", dungeon)
		}
		pairs = append([]uint32{rate[1], rate[2]}, pairs...)
		var items []RaidReward
		for ; len(pairs) > 0; pairs = pairs[2:] {
			item, err := idx.item(pairs[0], false, false)
			if err != nil || !item.Stackable || pairs[1] == 0 {
				return fmt.Errorf("invalid challenge reward %d", pairs[0])
			}
			item.Count = pairs[1]
			items = append(items, item)
		}
		if err = p.remember(items); err != nil {
			return err
		}
		p.challenge[dungeon] = items
	}
	for _, stage := range c.Stages {
		if len(p.challenge[stage.DungeonID]) == 0 {
			return fmt.Errorf("missing challenge reward for %d", stage.DungeonID)
		}
	}
	if len(p.challenge) == 0 {
		return fmt.Errorf("empty nightmare challenge table")
	}
	return nil
}

func pickConquestReward(rnd OrdinaryRandom, rows []RaidReward) (RaidReward, error) {
	var total int64
	for _, r := range rows {
		total += int64(r.Weight)
	}
	if total <= 0 {
		return RaidReward{}, fmt.Errorf("empty conquest reward group")
	}
	n, err := rnd.NextInt(total)
	if err != nil {
		return RaidReward{}, err
	}
	if n < 0 || n >= total {
		return RaidReward{}, fmt.Errorf("conquest ticket outside [0,%d)", total)
	}
	for _, r := range rows {
		n -= int64(r.Weight)
		if n < 0 {
			return r, nil
		}
	}
	return RaidReward{}, fmt.Errorf("missing conquest choice")
}

// Roll returns real item ids only. Pass the selected dungeon id for
// nightmare challenge, where separate maps have distinct monthly prizes.
func (p *ConquestLoot) Roll(rnd OrdinaryRandom, matching bool, activeDungeon ...uint32) ([]OrdinaryReward, error) {
	return p.roll(rnd, matching, nil, activeDungeon...)
}

// RollFor also applies the job and growth rule for smart-drop weapons.
func (p *ConquestLoot) RollFor(rnd OrdinaryRandom, matching bool, activeDungeon uint32, profession, growth byte) ([]OrdinaryReward, error) {
	var job *conquestJob
	if p != nil && p.weapons != nil {
		job = p.weapons.jobs[[2]byte{profession, growth}]
	}
	return p.roll(rnd, matching, job, activeDungeon)
}

func (p *ConquestLoot) roll(rnd OrdinaryRandom, matching bool, job *conquestJob, activeDungeon ...uint32) ([]OrdinaryReward, error) {
	if p == nil || len(activeDungeon) > 1 {
		return nil, fmt.Errorf("invalid conquest loot request")
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	var picked []RaidReward
	if p.challenge != nil {
		if len(activeDungeon) != 1 || len(p.challenge[activeDungeon[0]]) == 0 {
			return nil, fmt.Errorf("missing nightmare challenge selection")
		}
		picked = p.challenge[activeDungeon[0]]
	} else {
		for range 2 {
			r, err := pickConquestReward(rnd, p.equipment)
			if err != nil {
				return nil, err
			}
			picked = append(picked, r)
		}
		if matching {
			picked = append(picked, p.matching...)
		} else {
			picked = append(picked, p.normal...)
		}
		for _, group := range p.boxes {
			for range group.times {
				item, err := pickConquestReward(rnd, group.choices)
				if err != nil {
					return nil, err
				}
				if item.Item == conquestEmptyDraw || item.Item == 0 && len(item.draws) == 0 {
					continue
				}
				picked = append(picked, item)
			}
		}
	}
	var out []OrdinaryReward
	for _, r := range picked {
		count := r.Count
		if r.Stackable {
			count = 1
		}
		if count == 0 || uint64(len(out))+uint64(count) > 1024 {
			return nil, fmt.Errorf("invalid conquest draw count")
		}
		for range count {
			item := r
			if len(r.draws) > 0 {
				var err error
				item, err = pickConquestReward(rnd, r.draws[0].choices)
				if err != nil {
					return nil, err
				}
				if job != nil {
					item, err = p.weapons.prefer(rnd, job, item, r.draws[0].choices)
					if err != nil {
						return nil, err
					}
				}
			}
			if _, ok := p.Reward(item.Item); !ok {
				return nil, fmt.Errorf("unresolved conquest item %d", item.Item)
			}
			if !item.Stackable {
				item.Count = 1
			}
			out = append(out, OrdinaryReward{Item: item.Item, Count: item.Count})
		}
	}
	return out, nil
}
