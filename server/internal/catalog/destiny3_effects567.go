package catalog

import "fmt"

// Only the event's eight account blessings, not DUD2 or the forty random
// in-run appendages in blessbuffinfo.ctp. Current 2026 EVT and Event.chn.str.
type Destiny3Effects567 struct {
	InitialOracle, ExtraLives, FreeRefresh, EscapeCooldownReduction, RoomRecovery, CombatPercent, SpeedPercent, AbyssIncursionLimitBonus uint32
	RingDoubleChance, RingHalfChance                                                                                                     uint32
	AxeHPReduction, AxeShieldPercent, RandomBlesses                                                                                      uint32
	Equipped                                                                                                                             [3]uint32
}

// Read all eight rows as the source's own rank x effect. Native III runs
// use a distinct event inventory. These are event modifiers, not ordinary
// items in the equipped bracelet slot, and never change saved town stats.
func (r *Destiny3Rewards) Effects567(ranks [8]uint32, equipped [3]uint32) (Destiny3Effects567, error) {
	var out Destiny3Effects567
	if r == nil {
		return out, fmt.Errorf("missing destiny III effects source")
	}
	names := [8]string{"michael", "raphael", "gabriel", "uriel", "raguel", "sariel", "remiel", "carloso"}
	effects := [8]int32{60, 1, 1, 10, 2, 6, 6, 1}
	modes := [8]int32{0, 0, 0, 1, 1, 1, 1, 0}
	caps := [8]uint32{5, 2, 3, 5, 5, 5, 5, 3}
	costs := [8]uint32{1000, 6000, 2800, 1800, 1400, 1400, 1000, 3200}
	var v [8]uint32
	for i, b := range r.Blessing {
		if b.Name != names[i] || b.Effect != effects[i] || b.Mode != modes[i] || b.MaxRank != caps[i] || b.Cost != costs[i] || ranks[i] > b.MaxRank {
			return out, fmt.Errorf("destiny III blessing %d source mismatch", i+1)
		}
		v[i] = ranks[i] * uint32(b.Effect)
	}
	out = Destiny3Effects567{InitialOracle: v[0], ExtraLives: v[1], FreeRefresh: v[2], EscapeCooldownReduction: v[3], RoomRecovery: v[4], CombatPercent: v[5], SpeedPercent: v[6], AbyssIncursionLimitBonus: v[7], Equipped: equipped}
	seen := map[uint32]bool{}
	for _, id := range equipped {
		if id == 0 {
			continue
		}
		if id < 400311069 || id > 400311092 || r.Relics[490042923+id-400311069] != id || seen[id] {
			return Destiny3Effects567{}, fmt.Errorf("invalid destiny III relic %d", id)
		}
		seen[id] = true
		// Current EVT special effect rows and matching Chinese source descriptions.
		switch id {
		case 400311071:
			out.InitialOracle += 300
		case 400311072:
			out.ExtraLives++
		case 400311070:
			out.AxeHPReduction = 70
			out.AxeShieldPercent = 70
		case 400311077:
			out.RandomBlesses = 1
		case 400311081:
			out.RingDoubleChance = 80
			out.RingHalfChance = 20
		}
	}
	return out, nil
}
