package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// Native maps use the same validated conquest import; no generic tutorial
// layout or substitute boss is accepted.
func ImportWorldBossRoute(a *pvf.Archive) (Conquest, *WorldBossRule, error) {
	var c Conquest
	if a == nil {
		return c, nil, fmt.Errorf("missing world boss archive")
	}
	r, err := LoadWorldBoss567(a.Snapshot().Checksum)
	if err != nil {
		return c, nil, err
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return c, nil, err
	}
	area := func(x [4]int) ConquestArea {
		return ConquestArea{Town: uint32(x[0]), Area: uint32(x[1]), X: uint16(x[2]), Y: uint16(x[3])}
	}
	c = Conquest{Content: 33, Channel: 113, Name: "世界领主：感染地", CounterDungeon: r.Counter, MinimumLevel: byte(r.Level), Fame: uint32(r.Fame), Capacity: 4, CoinLimit: 64, TimeLimitSeconds: uint32(r.Duration), StartSeconds: uint32(r.StartSeconds), RewardSeconds: 1, DisconnectSeconds: uint32(r.DisconnectSeconds), Recruiting: area(r.Recruiting), Waiting: area(r.Waiting)}
	for _, rot := range r.Rotations {
		for _, id := range []uint32{rot.Normal, rot.Challenge, rot.PracticeNormal, rot.PracticeChallenge} {
			c.Stages = append(c.Stages, ConquestStage{DungeonID: id, Bosses: []uint32{rot.Boss}})
			if err = c.readStage(idx, len(c.Stages)-1, nil); err != nil {
				return Conquest{}, nil, fmt.Errorf("world boss dungeon %d: %w", id, err)
			}
			for _, m := range c.Stages[len(c.Stages)-1].Mazes {
				if m.ClearMap != rot.ClearMap {
					return Conquest{}, nil, fmt.Errorf("world boss clear map mismatch %d", id)
				}
			}
		}
	}
	if err = c.validateActors(idx); err != nil {
		return Conquest{}, nil, err
	}
	return c, r, nil
}

func worldBossMap567(a *pvf.Archive, id uint32, path string) (Script, error) {
	return exactNativeSupplement567(a, path)
}
