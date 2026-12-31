package catalog

import (
	"errors"
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

// RaidReward represents an imported card (Item == 0) or a rolled inventory
// item. Recipe always identifies the source card, never the awarded template.
type RaidReward struct {
	Group          string
	Recipe, Weight uint32
	Item, Count    uint32
	Stackable      bool
	Kind           string
	StackLimit     uint32
	Durability     uint16
	draws          []raidRewardDraw
}

type raidRewardDraw struct {
	times   int
	choices []RaidReward
}

type raidRewardGroup struct {
	id        int32
	equipment bool
}

type raidRewardIndex struct {
	archive          *pvf.Archive
	stack, equipment map[uint32]string
	tables           map[int32][][]pvf.Token
	groups           map[raidRewardGroup][]RaidReward
	items            map[uint32]RaidReward
}

func newRaidRewardIndex(a *pvf.Archive) (*raidRewardIndex, error) {
	idx := &raidRewardIndex{
		archive: a, tables: make(map[int32][][]pvf.Token),
		groups: make(map[raidRewardGroup][]RaidReward), items: make(map[uint32]RaidReward),
	}
	var err error
	if idx.stack, err = ordinaryIndexedPaths(a, "list/stackable.lst"); err != nil {
		return nil, err
	}
	if idx.equipment, err = ordinaryIndexedPaths(a, "list/equipment.lst"); err != nil {
		return nil, err
	}
	src, err := a.Tokens("etc/dungeondroptablebygroup.etc")
	if err != nil {
		return nil, err
	}
	tables, err := textBlocks(src, "table")
	if err != nil {
		return nil, err
	}
	for _, g := range tables {
		if key := section(g, "[group]"); len(key) == 1 && key[0].Type == 0 {
			idx.tables[key[0].Value] = append(idx.tables[key[0].Value], g)
		}
	}
	return idx, nil
}

// PvfContentRewardPools.Pool. A group may have separate normal and smart
// tables. Equipment contexts select only the table with smart-drop rows.
func (idx *raidRewardIndex) carrier(group int32, equipment bool) ([]RaidReward, error) {
	key := raidRewardGroup{group, equipment}
	if choices, ok := idx.groups[key]; ok {
		return choices, nil
	}
	var choices []RaidReward
	found := false
	for _, table := range idx.tables[group] {
		if equipment && len(section(table, "[smart drop item]")) == 0 {
			continue
		}
		if found {
			return nil, fmt.Errorf("ambiguous virtual raid group %d", group)
		}
		found = true
		for _, b := range ordinaryBlocks(table) {
			if !strings.EqualFold(b.Tag, "[smart drop item]") && (equipment || !strings.EqualFold(b.Tag, "[drop item]")) {
				continue
			}
			rows, err := textBlockInts(b.Values)
			if err != nil || len(rows)%2 != 0 {
				return nil, fmt.Errorf("invalid raid group %d", group)
			}
			for ; len(rows) > 0; rows = rows[2:] {
				if rows[0] <= 0 || rows[1] < 0 {
					return nil, fmt.Errorf("invalid raid group %d pair", group)
				}
				if rows[1] == 0 {
					continue
				}
				item, err := idx.item(uint32(rows[0]), false, equipment)
				if err != nil {
					return nil, err
				}
				item.Count, item.Weight = 1, uint32(rows[1])
				choices = append(choices, item)
			}
		}
	}
	if len(choices) == 0 {
		return nil, fmt.Errorf("empty raid group %d", group)
	}
	idx.groups[key] = choices
	return choices, nil
}

func (idx *raidRewardIndex) item(id uint32, allowCarrier, equipment bool) (RaidReward, error) {
	if item, ok := idx.items[id]; ok {
		if equipment && item.Stackable {
			return RaidReward{}, fmt.Errorf("raid equipment expected for %d", id)
		}
		return item, nil
	}
	path, isStack := idx.stack[id]
	if !isStack {
		path = idx.equipment[id]
	}
	if path == "" {
		return RaidReward{}, fmt.Errorf("unknown raid item %d", id)
	}
	s, err := ResolveScript(idx.archive, path)
	if err != nil {
		return RaidReward{}, err
	}
	var item Item
	var reason string
	if isStack {
		item, reason = parseGroundStackable(id, s)
		if reason == "" && item.Kind == "[virtual]" {
			group := section(s.Cells, "[smart drop group id]")
			if !allowCarrier || len(group) != 1 || group[0].Type != 0 || group[0].Value <= 0 {
				return RaidReward{}, fmt.Errorf("unresolved raid carrier %d", id)
			}
			choices, err := idx.carrier(group[0].Value, equipment)
			if err != nil {
				return RaidReward{}, err
			}
			return RaidReward{draws: []raidRewardDraw{{times: 1, choices: choices}}}, nil
		}
		if _, _, ok := StackableSlotRange(item.Kind); !ok || equipment {
			return RaidReward{}, fmt.Errorf("unavailable stackable raid reward %d", id)
		}
	} else {
		item, reason = parseGroundEquipment(id, s)
	}
	if reason != "" {
		return RaidReward{}, fmt.Errorf("raid item %d: %s", id, reason)
	}
	result := RaidReward{Item: id, Stackable: isStack, Kind: item.Kind, StackLimit: item.StackLimit, Durability: item.Durability}
	idx.items[id] = result
	return result, nil
}

// The first value is the draw count, followed by item/weight/quantity
// triples. Equipment random-option groups have ten extra context fields.
func (idx *raidRewardIndex) recipe(id uint32) ([]raidRewardDraw, error) {
	src, err := ResolveScript(idx.archive, idx.stack[id])
	if err != nil {
		return nil, err
	}
	kind := section(src.Cells, "[stackable type]")
	if len(kind) < 1 || (kind[0].Text != "[booster]" && kind[0].Text != "[booster random]") {
		return nil, fmt.Errorf("not a raid recipe %d", id)
	}
	cells, err := textSingleBlock(src.Cells, "booster info")
	if err != nil {
		return nil, err
	}
	var draws []raidRewardDraw
	for len(cells) > 0 {
		tag, close, ok := textLabel(cells[0])
		if !ok || close {
			return nil, fmt.Errorf("invalid recipe group for %d", id)
		}
		n := 1
		switch tag {
		case "equipment random option":
			n = 11
		case "etc", "stackable", "equipment":
		default:
			return nil, fmt.Errorf("unrecognized raid group %q", tag)
		}
		stop := 1
		for stop < len(cells) && cells[stop].Type != 3 {
			stop++
		}
		if stop == len(cells) || !strings.EqualFold(cells[stop].Text, "[/"+tag+"]") {
			return nil, fmt.Errorf("unterminated raid recipe %d", id)
		}
		rows, err := textBlockInts(cells[1:stop])
		if err != nil || len(rows) <= n || (len(rows)-n)%3 != 0 || rows[n-1] <= 0 || rows[n-1] > 1024 {
			return nil, fmt.Errorf("invalid raid recipe %d", id)
		}
		draw := raidRewardDraw{times: int(rows[n-1])}
		for rows = rows[n:]; len(rows) > 0; rows = rows[3:] {
			if rows[0] < -1 || rows[1] < 0 || rows[2] <= 0 {
				return nil, fmt.Errorf("invalid raid recipe %d triple", id)
			}
			if rows[1] == 0 {
				continue
			}
			var item RaidReward
			if rows[0] > 0 {
				item, err = idx.item(uint32(rows[0]), true, n == 11)
				if err != nil {
					return nil, err
				}
				if !item.Stackable && rows[2] > 1024 {
					return nil, fmt.Errorf("excessive raid draw %d", id)
				}
			}
			// Nonpositive item IDs are weighted empty draws. Keep their mass.
			item.Weight, item.Count = uint32(rows[1]), uint32(rows[2])
			draw.choices = append(draw.choices, item)
		}
		if len(draw.choices) == 0 {
			return nil, fmt.Errorf("empty raid recipe %d", id)
		}
		draws = append(draws, draw)
		cells = cells[stop+1:]
	}
	if len(draws) == 0 {
		return nil, fmt.Errorf("missing groups for raid recipe %d", id)
	}
	return draws, nil
}

// The named difficulty block overrides phase rows. Only final clearance
// is paid here. Earlier phase, PC room, auction and retry rewards are separate.
func (idx *raidRewardIndex) finalCards(id byte, raid []pvf.Token, hard bool) ([]RaidReward, error) {
	if hard {
		return idx.modeCards(id, raid, "hard")
	}
	return idx.modeCards(id, raid, "normal")
}

func (idx *raidRewardIndex) modeCards(id byte, raid []pvf.Token, difficulty string) ([]RaidReward, error) {
	var phases [][]pvf.Token
	var tag string
	switch difficulty {
	case "hard":
		tag = "raid phase of hardmode"
	case "single":
		tag = "single raid phase"
	case "apc":
		tag = "single apc raid phase"
	case "normal":
		tag = "phase"
	case "match", "heroes":
		// These have named difficulty blocks only, never generic [phase].
	default:
		return nil, fmt.Errorf("unknown difficulty %s", difficulty)
	}
	modes, err := textBlocks(raid, "phase difficulty")
	if err != nil {
		return nil, err
	}
	for _, mode := range modes {
		if len(mode) > 0 && strings.EqualFold(mode[0].Text, difficulty) {
			if len(phases) > 0 {
				return nil, fmt.Errorf("duplicate %s rewards for raid %d", difficulty, id)
			}
			phases = [][]pvf.Token{mode[1:]}
		}
	}
	if len(phases) == 0 && tag != "" {
		phases, err = textBlocks(raid, tag)
		if err != nil {
			return nil, err
		}
	}
	if len(phases) == 0 {
		return nil, fmt.Errorf("no %s clear reward for raid %d", difficulty, id)
	}
	clear, err := textSingleBlock(phases[len(phases)-1], "clear reward item")
	if err != nil {
		return nil, err
	}
	var pool []RaidReward
	for _, row := range ordinaryBlocks(clear) {
		if !strings.EqualFold(row.Tag, "[state reward]") {
			continue
		}
		v := row.Values
		if len(v) != 5 && len(v) != 6 {
			return nil, fmt.Errorf("invalid raid %d reward row", id)
		}
		group := v[0].Text
		if group != "party_card" && group != "squad_item" {
			continue
		}
		cols, err := textBlockInts(v[1:])
		if err != nil || cols[1] < 0 || cols[2] <= 0 {
			return nil, fmt.Errorf("invalid raid %d recipe weight", id)
		}
		// Ozma's chaos tiers 1–3 only select bidding_item rows. The
		// non-auction party and squad cards share the same index (-1).
		if cols[1] == 0 || id == 7 && cols[0] > 0 {
			continue
		}
		card := RaidReward{Group: group, Recipe: uint32(cols[2]), Weight: uint32(cols[1])}
		card.draws, err = idx.recipe(card.Recipe)
		if err != nil {
			return nil, fmt.Errorf("raid %d recipe %d: %w", id, card.Recipe, err)
		}
		pool = append(pool, card)
	}
	if len(pool) == 0 {
		return nil, fmt.Errorf("missing cards for raid %d", id)
	}
	return pool, nil
}

func raidRewardTables(a *pvf.Archive) (map[byte][]pvf.Token, error) {
	if a == nil {
		return nil, fmt.Errorf("missing raid reward source")
	}
	source, err := a.Tokens("contents/system/raidsystem/raidreward.etc")
	if err != nil {
		return nil, err
	}
	groups, err := textBlocks(source, "raid")
	if err != nil {
		return nil, err
	}
	tables := map[byte][]pvf.Token{}
	for _, g := range groups {
		if len(g) == 0 || g[0].Type != 0 || g[0].Value < 0 || g[0].Value > 255 || tables[byte(g[0].Value)] != nil {
			return nil, fmt.Errorf("invalid or duplicate raid reward id")
		}
		tables[byte(g[0].Value)] = g[1:]
	}
	return tables, nil
}

// ImportMistHardRewards reads Asrahan's hard-mode cards independently.
// These share a combat route and a weekly cap with normal, but no recipes.
func ImportMistHardRewards(a *pvf.Archive) ([]RaidReward, error) {
	tables, err := raidRewardTables(a)
	if err != nil {
		return nil, err
	}
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	return idx.finalCards(11, tables[11], true)
}

func raidClearTables(a *pvf.Archive) (map[byte][]pvf.Token, error) {
	tables, err := raidRewardTables(a)
	if err != nil {
		return nil, err
	}
	// Fiend War still stores its normal card table inside the raid script.
	if tables[2] == nil {
		index, err := ordinaryIndexedPaths(a, "etc/raid/raid.lst")
		if err != nil {
			return nil, err
		}
		s, err := ResolveScript(a, index[2])
		if err != nil {
			return nil, err
		}
		tables[2] = s.Cells
	}
	return tables, nil
}

func michaelaCardModes() []string {
	return []string{"normal", "single", "match", "hard"}
}

// ImportRaidDifficultyRewards resolves final clear cards for each authored
// mode. Keep a failure local to that mode so an incomplete table never
// causes a different difficulty to be paid for the same raid.
func ImportRaidDifficultyRewards(a *pvf.Archive) (map[byte]map[string][]RaidReward, error) {
	tables, err := raidClearTables(a)
	if err != nil {
		return nil, err
	}
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	all := make(map[byte]map[string][]RaidReward)
	var problems []error
	for _, spec := range []struct {
		raid  byte
		modes []string
	}{
		{2, []string{"normal", "single"}},
		{3, []string{"normal", "single"}},
		{6, []string{"normal", "single", "apc", "hard"}},
		{7, []string{"normal", "single", "apc"}},
		{8, []string{"normal", "hard"}},
		{11, []string{"normal", "hard"}},
		{12, []string{"normal", "single", "match", "hard"}},
		{13, []string{"normal"}},
		{14, []string{"normal", "single", "match", "hard", "heroes"}},
		{15, michaelaCardModes()},
	} {
		pools := make(map[string][]RaidReward)
		for _, mode := range spec.modes {
			pool, err := idx.modeCards(spec.raid, tables[spec.raid], mode)
			if err != nil {
				problems = append(problems, fmt.Errorf("raid %d %s: %w", spec.raid, mode, err))
				continue
			}
			pools[mode] = pool
		}
		all[spec.raid] = pools
	}
	return all, errors.Join(problems...)
}

// ImportRaidRewards loads the final, normal-mode cards for supported raids.
// Resolve the cards with RollRaidRewards before granting any inventory items.
func ImportRaidRewards(a *pvf.Archive) (map[byte][]RaidReward, error) {
	tables, err := raidClearTables(a)
	if err != nil {
		return nil, err
	}
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	pools := map[byte][]RaidReward{}
	for _, id := range []byte{2, 3, 6, 7, 8, 11, 12, 13, 14, 15} {
		pools[id], err = idx.finalCards(id, tables[id], false)
		if err != nil {
			return nil, err
		}
	}
	return pools, nil
}

func pickRaidReward(pool []RaidReward, roll func(uint64) uint64) (RaidReward, error) {
	var total uint64
	for _, item := range pool {
		total += uint64(item.Weight)
	}
	if total == 0 || roll == nil {
		return RaidReward{}, fmt.Errorf("empty raid draw or missing random source")
	}
	ticket := roll(total)
	for _, item := range pool {
		if ticket < uint64(item.Weight) {
			return item, nil
		}
		ticket -= uint64(item.Weight)
	}
	return RaidReward{}, fmt.Errorf("raid roll outside [0,%d)", total)
}

// RollRaidRewards selects one card per available category, then performs
// the specified number of independent draws in each group of that card.
// roll(n) must return a value in [0,n). Equipment instances stay separate.
func RollRaidRewards(pool []RaidReward, roll func(uint64) uint64) ([]RaidReward, error) {
	if len(pool) == 0 {
		return nil, fmt.Errorf("missing raid reward table")
	}
	var result []RaidReward
	found := false
	for _, kind := range []string{"party_card", "squad_item"} {
		var cards []RaidReward
		for _, card := range pool {
			if card.Group == kind {
				cards = append(cards, card)
			}
		}
		if len(cards) == 0 {
			continue
		}
		found = true
		card, err := pickRaidReward(cards, roll)
		if err != nil {
			return nil, err
		}
		result, err = appendRaidCard(result, card, roll)
		if err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, fmt.Errorf("missing ordinary raid reward cards")
	}
	return result, nil
}

func appendRaidCard(result []RaidReward, card RaidReward, roll func(uint64) uint64) ([]RaidReward, error) {
	if len(card.draws) == 0 {
		return nil, fmt.Errorf("empty raid card %d", card.Recipe)
	}
	for _, draw := range card.draws {
		for i := 0; i < draw.times; i++ {
			pick, err := pickRaidReward(draw.choices, roll)
			if err != nil {
				return nil, err
			}
			if pick.Item == 0 && len(pick.draws) == 0 {
				continue
			}
			count := pick.Count
			if pick.Stackable {
				count = 1
			}
			if uint64(len(result))+uint64(count) > 1024 {
				return nil, fmt.Errorf("excessive raid rewards")
			}
			for j := uint32(0); j < count; j++ {
				item := pick
				if len(pick.draws) > 0 {
					item, err = pickRaidReward(pick.draws[0].choices, roll)
					if err != nil {
						return nil, err
					}
				}
				if !item.Stackable {
					item.Count = 1
				}
				item.Group, item.Recipe = card.Group, card.Recipe
				result = append(result, item)
			}
		}
	}
	return result, nil
}
