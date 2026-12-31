package characters

import (
	"context"
	"encoding/binary"
	"errors"
)

var ErrPresetInUse = errors.New("skill points or customization already in use")

// The 56.7 MageAutoSkill preset for growth 2 normally runs in the client.
// Some builds never submit C29. This explicit opt-in path uses the same
// purchase transaction and never resets an existing build. The two columns
// are increases above free ranks at level 115, with and without a +5 contract.
func (s *Store) SummonerPreset567(ctx context.Context, role int64) SkillPurchase {
	boosted := s.skillContractBonus(ctx, role) >= 5
	r := SkillPurchase{requireUnusedPage: true, FinalMode: 1, Mode: 1}
	for _, row := range []struct {
		id                     uint16
		withContract, standard byte
	}{
		{394, 5, 4}, {393, 3, 3}, {392, 8, 6}, {314, 1, 1}, {94, 12, 12}, {85, 23, 21},
		{71, 15, 13}, {313, 1, 1}, {310, 1, 1}, {75, 24, 22}, {311, 38, 36}, {168, 1, 1},
		{198, 1, 1}, {47, 41, 38}, {46, 1, 1}, {81, 10, 10}, {79, 46, 43}, {78, 46, 43},
		{77, 46, 43}, {76, 46, 43}, {45, 46, 43}, {309, 1, 1}, {50, 1, 1}, {44, 48, 46},
		{186, 10, 10}, {129, 1, 1}, {423, 1, 1}, {308, 6, 6}, {302, 1, 1}, {48, 19, 19},
		{30, 1, 1}, {170, 1, 1}, {20, 37, 36}, {3, 2, 2},
	} {
		n := row.standard
		if boosted {
			n = row.withContract
		}
		r.Changes = append(r.Changes, SkillChange{ID: row.id, Amount: n})
	}
	for _, v := range [][2]uint16{{47, 1}, {311, 1}, {85, 2}} {
		r.Enhancement = binary.LittleEndian.AppendUint16(r.Enhancement, v[0])
		r.Enhancement = append(r.Enhancement, byte(v[1]), 0, 0, 0, 0)
	}
	for _, v := range [][2]uint16{{47, 1}, {311, 2}, {85, 1}, {94, 2}, {313, 2}} {
		r.Evolution = binary.LittleEndian.AppendUint16(r.Evolution, v[0])
		r.Evolution = append(r.Evolution, byte(v[1]), 0, 0, 0, 1, 0)
	}
	return r
}
