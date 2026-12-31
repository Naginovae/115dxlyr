package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

type legionStageLife struct {
	coins int
	wait  bool
}

func readLegionStageLife(content uint16, boss uint32, cells []pvf.Token) (legionStageLife, error) {
	limit := section(cells, "[coin limit]")
	if len(limit) != 1 || limit[0].Type != 0 || limit[0].Value < 0 {
		return legionStageLife{}, fmt.Errorf("invalid coin limit")
	}
	life := legionStageLife{coins: int(limit[0].Value)}
	// PvfLegionPhaseRecovery.SingleTag binds specific bosses to a single
	// scripted transition. Other DGN files can carry the same tag without
	// a matching action. This flag only delays defeat, never grants a revive.
	tags := section(cells, "[player revive when phase change tag max count]")
	if len(tags) == 1 && tags[0].Type == 0 && tags[0].Value == 1 {
		switch content {
		case 102:
			life.wait = boss == 109014940
		case 103:
			life.wait = boss == 109016117 || boss == 109016118 || boss == 109016119
		case 104:
			life.wait = boss == 109016759 || boss == 109016760 || boss == 109016916
		case 106:
			life.wait = true
		case 107:
			life.wait = boss == 109019062 || boss == 109019066 || boss == 109019061
		}
	}
	return life, nil
}

// Ispins uses a scalar. Other card tables contain (stage, limit) pairs,
// with -1 as the fallback. Venus uses a party/solo selector instead.
func legionCoinRules(content uint16, keys int, rows []pvf.Token) (map[int]int, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	if content == 101 {
		if len(rows) != 1 || rows[0].Type != 0 || rows[0].Value < 0 {
			return nil, fmt.Errorf("invalid Ispins coin allowance")
		}
		return map[int]int{-1: int(rows[0].Value)}, nil
	}
	if len(rows)%2 != 0 {
		return nil, fmt.Errorf("truncated coin allowance")
	}
	coins := make(map[int]int, len(rows)/2)
	for ; len(rows) > 0; rows = rows[2:] {
		key, limit := int(rows[0].Value), int(rows[1].Value)
		if rows[0].Type != 0 || rows[1].Type != 0 || key < -1 || key >= keys || content == 106 && key < 0 || limit < 0 {
			return nil, fmt.Errorf("invalid coin allowance %d/%d", key, limit)
		}
		if _, ok := coins[key]; ok {
			return nil, fmt.Errorf("duplicate coin allowance %d", key)
		}
		coins[key] = limit
	}
	return coins, nil
}

// CoinLimit resolves the per-encounter allowance using the script stage
// index (before weekly rotation) and the selected mission ID, if any.
func (l LegionSolo) CoinLimit(stage byte, missionID int16) int {
	if int(stage) >= len(l.life) {
		return 0
	}
	switch l.Content {
	case 101, 102, 103, 104:
		for _, mission := range l.Missions {
			if mission.ID != missionID {
				continue
			}
			if n, ok := mission.coins[int(stage)]; ok {
				return n
			}
			if n, ok := mission.coins[-1]; ok {
				return n
			}
			return l.life[stage].coins
		}
	case 105:
		return l.life[stage].coins
	case 106:
		if int(l.Difficulty) < len(l.modes) {
			return l.modes[l.Difficulty].soloCoins
		}
	case 107:
		// The cache has no apocalypse.ctp operation data. The generic DGN
		// fallback (8 or 99) is not a valid allowance for an Apocalypse run.
		return 0
	}
	return 0
}

// WaitForPhaseRecovery reports whether the encounter has a single phase
// transition that may still restore the player after the last death.
func (l LegionSolo) WaitForPhaseRecovery(stage byte) bool {
	return int(stage) < len(l.life) && l.life[stage].wait
}
