package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

type oathClearCategory567 struct {
	kind, penalty, scalar uint32
	difficulty            map[byte]uint32
}

type oathClearPenalty567 struct {
	minLevel, maxLevel uint32
	fallback           uint32
	bands              [][3]uint32
	rule               uint32
}

type OathClearRules567 struct {
	categories map[[2]uint32]oathClearCategory567
	penalties  []oathClearPenalty567
}

func LoadOathClearRules567(a *pvf.Archive) (OathClearRules567, error) {
	var out OathClearRules567
	cells, err := a.Tokens("contents/system/seasonlevel/main.cos")
	if err != nil {
		return out, err
	}
	// The PVF UI slot index combines higher dungeons and legions.
	// Weekly rows use the distinct native season source types.
	kinds := map[string]uint32{"normal dungeon": 1, "higher dungeon": 2, "legion": 3, "raid": 4}
	blocks, err := textBlocks(cells, "dungeon category")
	if err != nil {
		return out, err
	}
	out.categories = make(map[[2]uint32]oathClearCategory567)
	for _, block := range blocks {
		if slices.ContainsFunc(block, func(t pvf.Token) bool { return t.Type == 3 && t.Text == "[cs only]" }) {
			continue
		}
		name := section(block, "[type]")
		if len(name) != 1 {
			return out, fmt.Errorf("invalid season category type")
		}
		kind := kinds[name[0].Text]
		if kind < 1 || kind > 4 {
			continue
		}
		rule, _, ok := ordinarySingleInt(block, "[enable penalty rule set]")
		if !ok || rule < 0 {
			return out, fmt.Errorf("invalid season category penalty")
		}
		values, err := textBlockInts(section(block, "[default exp]"))
		if err != nil || len(values) == 0 {
			return out, fmt.Errorf("invalid season clear experience")
		}
		category := oathClearCategory567{kind: kind, penalty: uint32(rule)}
		if len(values) == 1 && values[0] >= 0 {
			category.scalar = uint32(values[0])
		} else if len(values) > 1 && len(values)%2 == 1 && values[0] == -1 {
			category.difficulty = make(map[byte]uint32)
			for i := 1; i < len(values); i += 2 {
				if values[i] < 0 || values[i] > 255 {
					return out, fmt.Errorf("invalid season difficulty")
				}
				category.difficulty[byte(values[i])] = uint32(max(0, values[i+1]))
			}
		} else {
			return out, fmt.Errorf("invalid season difficulty experience")
		}
		tag := "[dungeon index]"
		if kind >= 3 {
			tag = "[raid area]"
		}
		for _, token := range section(block, tag) {
			if token.Type == 0 && token.Value > 0 {
				out.categories[[2]uint32{kind, uint32(token.Value)}] = category
			}
		}
	}
	penaltyEnd := slices.IndexFunc(cells, func(token pvf.Token) bool {
		return token.Type == 3 && token.Text == "[/penalty rule set]"
	})
	if penaltyEnd < 0 {
		return out, fmt.Errorf("missing season penalty rule set")
	}
	penalties, err := textSingleBlock(cells[:penaltyEnd+1], "penalty rule set")
	if err != nil {
		return out, err
	}
	levels, err := textBlocks(penalties, "level")
	if err != nil {
		return out, err
	}
	for _, level := range levels {
		if len(level) < 2 || level[0].Type != 0 || level[1].Type != 0 || level[0].Value < 0 || level[1].Value < level[0].Value {
			return out, fmt.Errorf("invalid season penalty level band")
		}
		rules, err := textBlocks(level, "rule")
		if err != nil {
			return out, err
		}
		for _, raw := range rules {
			id, hasID, okID := ordinarySingleInt(raw, "[no]")
			ratio, hasRatio, okRatio := ordinarySingleInt(raw, "[default exp ratio]")
			values, err := textBlockInts(section(raw, "[exp ratio]"))
			if err != nil || len(values)%3 != 0 || !hasID || !okID || id <= 0 || !hasRatio || !okRatio || ratio < 0 || ratio > 100 {
				return out, fmt.Errorf("invalid season clear penalty rule %d", id)
			}
			p := oathClearPenalty567{minLevel: uint32(level[0].Value), maxLevel: uint32(level[1].Value), rule: uint32(id), fallback: uint32(ratio)}
			for i := 0; i < len(values); i += 3 {
				if values[i] < 0 || values[i+1] < values[i] || values[i+2] < 0 || values[i+2] > 100 {
					return out, fmt.Errorf("invalid season fame band")
				}
				p.bands = append(p.bands, [3]uint32{uint32(values[i]), uint32(values[i+1]), uint32(values[i+2])})
			}
			out.penalties = append(out.penalties, p)
		}
	}
	if len(out.categories) == 0 || len(out.penalties) == 0 {
		return out, fmt.Errorf("missing season clear rules")
	}
	return out, nil
}

func (r OathClearRules567) Experience(kind, source uint32, difficulty, level byte, fame uint32) (sourceType, gain uint32) {
	category, ok := r.categories[[2]uint32{kind, source}]
	if !ok && kind == 1 {
		category, ok = r.categories[[2]uint32{2, source}]
	}
	if !ok {
		return 0, 0
	}
	base, ok := category.difficulty[difficulty]
	if !ok {
		base = category.scalar
	}
	ratio := uint32(100)
	for _, penalty := range r.penalties {
		if penalty.rule != category.penalty || uint32(level) < penalty.minLevel || uint32(level) > penalty.maxLevel {
			continue
		}
		ratio = penalty.fallback
		for _, band := range penalty.bands {
			if fame >= band[0] && fame <= band[1] {
				ratio = band[2]
				break
			}
		}
		break
	}
	return category.kind, uint32(uint64(base) * uint64(ratio) / 100)
}
