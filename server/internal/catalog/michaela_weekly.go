package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// The local cache lacks the weekly .map bodies. Each .dgn still gives an
// explicit [boss map], [map specification] and [hunt boss]. Project just
// that encounter. This is independent of the ordinary opening-room loader.
func ImportMichaelaWeekly(a *pvf.Archive) (map[uint32]Dungeon, []RaidReward, error) {
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, nil, err
	}
	out := make(map[uint32]Dungeon)
	for id := uint32(100005226); id <= 100005229; id++ {
		src, err := ResolveScript(a, idx.dungeons[id])
		if err != nil {
			return nil, nil, err
		}
		boss, xy := section(src.Cells, "[hunt boss]"), section(src.Cells, "[boss map]")
		if len(boss) != 2 || boss[0].Value <= 0 || boss[1].Value != 1 || len(xy) != 2 || xy[0].Value < 0 || xy[0].Value >= 255 || xy[1].Value < 0 || xy[1].Value >= 255 {
			return nil, nil, fmt.Errorf("missing weekly boss %d", id)
		}
		d, err := idx.soloEncounter(id, "michaela raid object", &[2]byte{byte(xy[0].Value), byte(xy[1].Value)}, uint32(boss[0].Value), 115, 98455)
		if err != nil {
			return nil, nil, err
		}
		out[id] = d
	}
	tables, err := raidRewardTables(a)
	if err != nil {
		return nil, nil, err
	}
	rewards, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, nil, err
	}
	cards, err := rewards.modeCards(15, tables[15], "single")
	if err != nil {
		return nil, nil, err
	}
	return out, cards, nil
}
