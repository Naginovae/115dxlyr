package catalog

// ResumeMissionAward resolves an already drawn card back to this mission's
// private draw table. Neither the draw table nor a concrete item list should
// be supplied by a saved run. Never reroll a card during reconnect.
func (l LegionSolo) ResumeMissionAward(mission int16, recipe, weight uint32) (RaidReward, bool) {
	for _, m := range l.Missions {
		if m.ID != mission {
			continue
		}
		for _, reward := range m.rewards {
			if reward.Recipe == recipe && reward.Weight == weight && weight > 0 && len(reward.draws) != 0 {
				return reward, true
			}
		}
	}
	return RaidReward{}, false
}
