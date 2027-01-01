package catalog

import (
	"fmt"
	"math/rand/v2"
)

type ExpertDisjointRoll567 struct {
	Rewards               []DisjointReward
	Experience, Endurance uint32
}

// Personal disassembly uses the same current-PVF material calculation as
// NPC disassembly. Its registration capability is preserved (matching an
// NPC that can register equipment); profession, protected-source checks,
// experience and machine endurance remain independently validated.
// No separate expert cube/additional/soul table can drift from NPC rewards.
func (c *CNDisjoint) ExpertDisjoint567(item Item, state []byte, machine ExpertInitial, draw func(int) int) (ExpertDisjointRoll567, error) {
	var out ExpertDisjointRoll567
	if c == nil || machine.Type != 3 || machine.Level < 1 || machine.Level > 11 || machine.Endurance == 0 {
		return out, fmt.Errorf("invalid personal disassembler")
	}
	if len(state) != 0 && len(state) != 212 {
		return out, fmt.Errorf("invalid equipment state")
	}
	if len(state) == 212 && (state[123]&16 != 0 || state[109] != 0 || state[96] != 0 || state[13] != 0 || state[124] != 0 || state[125] != 0 || state[126] != 0 || state[127] != 0) {
		return out, fmt.Errorf("journal-only source")
	}
	if draw == nil {
		draw = rand.IntN
	}
	sourceDraw := draw
	badDraw := false
	draw = func(n int) int {
		if n <= 0 {
			badDraw = true
			return 0
		}
		v := sourceDraw(n)
		if v < 0 || v >= n {
			badDraw = true
			return 0
		}
		return v
	}
	rewards, e := c.roll(item, state, true, draw)
	if e != nil {
		return out, e
	}
	out.Rewards = rewards
	out.Experience = uint32(draw(2))
	out.Endurance = 1 + uint32(draw(3))
	if badDraw {
		return ExpertDisjointRoll567{}, fmt.Errorf("invalid personal disjoint draw")
	}
	if machine.Endurance < out.Endurance {
		return ExpertDisjointRoll567{}, fmt.Errorf("disassembler endurance insufficient")
	}
	return out, nil
}
