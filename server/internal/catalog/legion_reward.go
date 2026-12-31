package catalog

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/pvf"
)

var legionModes = [...]string{"normal", "expert", "master"}

func (l *LegionSolo) readModes(a *pvf.Archive, block []pvf.Token, stack map[uint32]string) error {
	rewards, err := textBlocks(block, "reward data")
	if err != nil {
		return err
	}
	for i, name := range legionModes {
		if i > 0 && l.Content < 106 {
			break
		}
		m := &l.modes[i]
		for v := section(block, "[enter data]"); len(v) >= 6; v = v[6:] {
			if v[0].Text != name || v[1].Text != "solo" {
				continue
			}
			if v[2].Value != 0 || v[3].Value != 0 || v[4].Value <= 0 {
				return fmt.Errorf("unresolved %s legion admission", name)
			}
			m.fame = uint32(v[4].Value)
			break
		}
		bucket := "solo"
		if l.Content == 104 || l.Content == 105 {
			// Forest uses its party reward table even for a party of one.
			// Normal has only the phase-three award and operation cards.
			bucket = "party"
		}
		for _, r := range rewards {
			if p := section(r, "[party type]"); len(p) != 1 || p[0].Text != bucket {
				continue
			}
			for v := section(r, "[data]"); len(v) >= 5; v = v[5:] {
				if v[0].Text != name || v[2].Value <= 0 || v[3].Value <= 0 || v[4].Value <= 0 {
					continue
				}
				kind := v[1].Text
				if l.Content == 105 && (kind == "account" || kind == "phase3") && v[2].Value == 1000000 && v[4].Value == 1 {
					m.extra = append(m.extra, uint32(v[3].Value))
				}
				if kind == "basic" || l.Content == 104 && kind == "phase3" {
					if m.quantity != 0 && m.quantity != uint32(v[4].Value) {
						return fmt.Errorf("inconsistent legion reward quantities")
					}
					m.basic = append(m.basic, RaidReward{Group: "party_card", Recipe: uint32(v[3].Value), Weight: uint32(v[2].Value)})
					m.reward, m.quantity = m.basic[0].Recipe, uint32(v[4].Value)
				}
			}
			if m.reward != 0 {
				break
			}
		}
		if m.fame == 0 || m.reward == 0 || m.quantity > 100 {
			return fmt.Errorf("invalid %s legion fame %d or reward %d x%d", name, m.fame, m.reward, m.quantity)
		}
		s, err := ResolveScript(a, stack[m.reward])
		if err != nil {
			return fmt.Errorf("legion reward %d: %w", m.reward, err)
		}
		item, reason := parseGroundStackable(m.reward, s)
		if reason != "" || !item.Stackable {
			return fmt.Errorf("invalid legion reward %d: %s", m.reward, reason)
		}
		m.kind, m.stackLimit = item.Kind, item.StackLimit
	}
	return nil
}

func (l *LegionSolo) readVenusOperations(cells []pvf.Token) error {
	for _, v := range section(cells, "[hp multiple table]") {
		if v.Value <= 0 || v.Value > 255 {
			return fmt.Errorf("invalid Venus HP multiplier %d", v.Value)
		}
		l.HPMultiples = append(l.HPMultiples, byte(v.Value))
	}
	if !slices.Contains(l.HPMultiples, 1) {
		return fmt.Errorf("missing default Venus HP multiplier")
	}
	ops, err := textBlocks(cells, "operation data set")
	if err != nil {
		return err
	}
	for _, op := range ops {
		for _, key := range []string{"[reward data]", "[honor reward data]"} {
			row := section(op, key)
			if len(row) == 0 {
				continue
			}
			mode := slices.Index(legionModes[:], row[0].Text)
			if mode < 0 || key == "[honor reward data]" && mode != 2 {
				continue // matchmaking, or an honor award outside the final master phase
			}
			if len(row) != 6 || row[1].Value <= 0 || row[2].Value != 1 || row[3].Value != 1000000 {
				return fmt.Errorf("invalid Venus %s %s", row[0].Text, key)
			}
			if key == "[reward data]" {
				// Venus keys 0 and 1 designate party and solo, respectively.
				coins, err := legionCoinRules(106, 2, section(op, "[allow coin]"))
				if err != nil {
					return fmt.Errorf("Venus %s: %w", row[0].Text, err)
				}
				l.modes[mode].soloCoins = coins[1]
			}
			l.modes[mode].extra = append(l.modes[mode].extra, uint32(row[1].Value))
		}
	}
	return nil
}

// The basic reward shown on the legion result screen is a recipe ID.
// Resolve its groups on the server, including weighted empty outcomes.
// Some of these recipes cannot be opened by the normal item use command.
func ImportLegionRewards(a *pvf.Archive, rules map[uint16]LegionSolo) (map[uint16][]RaidReward, error) {
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	out := make(map[uint16][]RaidReward)
	var issues []error
	for content, rule := range rules {
		if err := idx.legionMissionRewards(rule.Missions); err != nil {
			issues = append(issues, fmt.Errorf("legion %d: %w", content, err))
			continue
		}
		for i, m := range rule.modes {
			if m.fame == 0 {
				continue
			}
			pool, err := idx.legionModeRewards(m)
			if err != nil {
				issues = append(issues, fmt.Errorf("legion %d %s: %w", content, legionModes[i], err))
				rule.modes[i] = legionMode{}
				continue
			}
			rule.modes[i].pool = pool
			if i == 0 {
				out[content] = pool
			}
		}
		rules[content] = rule
	}
	return out, errors.Join(issues...)
}

func (idx *raidRewardIndex) legionModeRewards(m legionMode) ([]RaidReward, error) {
	var extra []raidRewardDraw
	for _, id := range m.extra {
		groups, err := idx.recipe(id)
		if err != nil {
			return nil, fmt.Errorf("operation reward %d: %w", id, err)
		}
		extra = append(extra, groups...)
	}
	pool := slices.Clone(m.basic)
	var weight uint64
	for i := range pool {
		card := &pool[i]
		weight += uint64(card.Weight)
		groups, err := idx.recipe(card.Recipe)
		if err != nil {
			return nil, fmt.Errorf("basic reward %d: %w", card.Recipe, err)
		}
		for j := uint32(0); j < m.quantity; j++ {
			card.draws = append(card.draws, groups...)
		}
		card.draws = append(card.draws, extra...)
	}
	if weight != 1000000 {
		return nil, fmt.Errorf("invalid basic reward weight %d", weight)
	}
	return pool, nil
}

func (idx *raidRewardIndex) legionMissionRewards(missions []LegionMission) error {
	cache := map[uint32][]raidRewardDraw{}
	for _, m := range missions {
		var weight uint64
		for i := range m.rewards {
			c := &m.rewards[i]
			weight += uint64(c.Weight)
			if _, ok := cache[c.Recipe]; !ok {
				draws, err := idx.recipe(c.Recipe)
				if err != nil {
					return fmt.Errorf("operation %d reward %d: %w", m.ID, c.Recipe, err)
				}
				cache[c.Recipe] = draws
			}
			c.draws = cache[c.Recipe]
		}
		if weight != 1000000 {
			return fmt.Errorf("operation %d: invalid reward weight %d", m.ID, weight)
		}
	}
	return nil
}

func (l LegionSolo) MissionAward(id int16, elapsed time.Duration, roll func(uint64) uint64) (RaidReward, bool, error) {
	for _, m := range l.Missions {
		if m.ID != id {
			continue
		}
		timed := l.Content == 101 && m.kind == 6 || l.Content == 102 && m.kind == 3 || l.Content == 104 && m.kind == 7
		if timed && (m.Fixed <= 0 || elapsed > time.Duration(m.Fixed)*time.Minute) {
			return RaidReward{}, false, nil
		}
		award, err := pickRaidReward(m.rewards, roll)
		return award, err == nil, err
	}
	return RaidReward{}, false, fmt.Errorf("unknown legion operation %d", id)
}

func (l LegionSolo) RewardPool(normal []RaidReward) []RaidReward {
	if l.Difficulty == 0 {
		if len(l.OperationAwards) == 0 {
			return normal
		}
		// Commit once at the last boss. Never edit the shared catalog's
		// backing arrays or carry a previous party's operations forward.
		pool := slices.Clone(normal)
		for i := range pool {
			draws := slices.Clone(pool[i].draws)
			for _, award := range l.OperationAwards {
				draws = append(draws, award.draws...)
			}
			pool[i].draws = draws
		}
		return pool
	}
	if int(l.Difficulty) >= len(l.modes) {
		return nil
	}
	return l.modes[l.Difficulty].pool
}
