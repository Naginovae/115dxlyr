package catalog

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"time"
)

// Exact 56.7.15 resources: main.ctp SHA C93862C3...E31B691, all authored
// dungeon paths and reward definitions. The [test ranking info] is excluded.
const WorldBoss567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

//go:embed worldboss_567.json
var worldBoss567Bytes []byte

type WorldBossReward struct{ Item, Count uint32 }
type WorldBossTier struct {
	Score uint64
	Stage int
	WorldBossReward
}
type WorldBossRankRange struct {
	From, To int
	WorldBossReward
}
type WorldBossContribution struct {
	Factor, Cap uint64
	Tiers       []WorldBossTier
}
type WorldBossRotation struct {
	Rotation                                                             int
	Boss, Normal, Challenge, PracticeNormal, PracticeChallenge, ClearMap uint32
}
type WorldBossRule struct {
	CTPSHA, SourcePVF                                                                               string
	Counter                                                                                         uint32
	Level, Fame, BasisLevel, Fatigue, Duration, StartSeconds, DisconnectSeconds, CoinPenaltySeconds int
	BossHP                                                                                          uint64
	Recruiting, Waiting                                                                             [4]int
	Rotations                                                                                       []WorldBossRotation
	Contribution                                                                                    map[int]WorldBossContribution
	Rate                                                                                            map[int][]WorldBossRankRange
	Minimum, Best                                                                                   map[string][]WorldBossRankRange
	Population                                                                                      [2]int
	Kill                                                                                            WorldBossReward
	Boxes                                                                                           map[uint32][]orderPool
	BoxItems                                                                                        map[uint32]struct {
		Kind       string
		StackLimit uint32
	}
	Items map[uint32]struct {
		Kind       string
		StackLimit uint32
	}
}

func LoadWorldBoss567(source string) (*WorldBossRule, error) {
	if source != WorldBoss567Source {
		return nil, fmt.Errorf("world boss 56.7.15 source mismatch")
	}
	var r WorldBossRule
	if err := json.Unmarshal(worldBoss567Bytes, &r); err != nil {
		return nil, err
	}
	if r.CTPSHA != "c93862c33ef541c4bf217558a2594f458e89c883c16c2e8ad7db4ad63e31b691" || len(r.Rotations) != 3 || len(r.Items) != 23 || len(r.Boxes) != 22 || len(r.BoxItems) != 13 || r.BossHP != 100000000000 || r.Duration != 300 || r.CoinPenaltySeconds != 20 {
		return nil, fmt.Errorf("invalid world boss rule")
	}
	check := func(w WorldBossReward) bool { _, ok := r.Items[w.Item]; return ok && w.Count > 0 }
	if !check(r.Kill) {
		return nil, fmt.Errorf("invalid kill reward")
	}
	seen := map[uint32]bool{}
	for _, rot := range r.Rotations {
		if rot.Boss == 0 || rot.ClearMap == 0 || rot.Rotation < 1 {
			return nil, fmt.Errorf("invalid rotation")
		}
		for _, id := range []uint32{rot.Normal, rot.Challenge, rot.PracticeNormal, rot.PracticeChallenge} {
			if id == 0 || seen[id] {
				return nil, fmt.Errorf("duplicate dungeon")
			}
			seen[id] = true
		}
	}
	for _, c := range r.Contribution {
		if c.Factor == 0 || c.Cap == 0 {
			return nil, fmt.Errorf("invalid score")
		}
		for _, t := range c.Tiers {
			if !check(t.WorldBossReward) {
				return nil, fmt.Errorf("invalid contribution reward")
			}
		}
	}
	for _, rs := range r.Rate {
		for _, v := range rs {
			if !check(v.WorldBossReward) {
				return nil, fmt.Errorf("invalid rate reward")
			}
		}
	}
	for _, set := range []map[string][]WorldBossRankRange{r.Minimum, r.Best} {
		for _, rs := range set {
			for _, v := range rs {
				if v.From < 1 || v.To < v.From || !check(v.WorldBossReward) {
					return nil, fmt.Errorf("invalid rank reward")
				}
			}
		}
	}
	for id, groups := range r.Boxes {
		if _, ok := r.Items[id]; !ok || len(groups) == 0 {
			return nil, fmt.Errorf("unknown world boss box %d", id)
		}
		for _, g := range groups {
			if err := g.validate(false); err != nil {
				return nil, err
			}
			for _, v := range g {
				if _, ok := r.BoxItems[uint32(v.Item)]; !ok {
					return nil, fmt.Errorf("unknown world boss box leaf")
				}
			}
		}
	}
	return &r, nil
}
func (r *WorldBossRule) Dungeon(id uint32) (WorldBossRotation, int, bool, bool) {
	if r != nil {
		for _, rot := range r.Rotations {
			switch id {
			case rot.Normal:
				return rot, 0, false, true
			case rot.Challenge:
				return rot, 1, false, true
			case rot.PracticeNormal:
				return rot, 0, true, true
			case rot.PracticeChallenge:
				return rot, 1, true, true
			}
		}
	}
	return WorldBossRotation{}, 0, false, false
}
func worldBossType(mode int) int {
	if mode == 1 {
		return 4
	}
	return 0
}
func (r *WorldBossRule) Score(mode int, damage uint64) uint64 {
	if mode < 0 || mode > 1 {
		return 0
	}
	c := r.Contribution[worldBossType(mode)]
	if r.BossHP == 0 || c.Factor == 0 {
		return 0
	}
	n := new(big.Int).SetUint64(damage)
	n.Mul(n, new(big.Int).SetUint64(c.Factor))
	n.Div(n, new(big.Int).SetUint64(r.BossHP))
	if !n.IsUint64() {
		return c.Cap
	}
	return min(n.Uint64(), c.Cap)
}
func (r *WorldBossRule) ContributionRewards(mode int, damage uint64) []WorldBossReward {
	score := r.Score(mode, damage)
	var out []WorldBossReward
	for _, t := range r.Contribution[worldBossType(mode)].Tiers {
		if t.Score <= score {
			out = append(out, t.WorldBossReward)
		}
	}
	return out
}
func (r *WorldBossRule) RankReward(rotation, mode, rank, total int) (WorldBossReward, bool) {
	if mode < 0 || mode > 1 || rank < 1 || total < rank {
		return WorldBossReward{}, false
	}
	key := fmt.Sprintf("%d:%d", rotation, worldBossType(mode))
	if _, ok := r.Minimum[key]; !ok {
		return WorldBossReward{}, false
	}
	ranges := r.Best[key]
	if total < r.Population[mode] {
		ranges = r.Minimum[key]
	}
	for _, rr := range ranges {
		if rank >= rr.From && rank <= rr.To {
			return rr.WorldBossReward, true
		}
	}
	if total >= r.Population[mode] {
		for _, rr := range r.Rate[worldBossType(mode)] {
			if int64(rank)*100 <= int64(total)*int64(rr.To) {
				return rr.WorldBossReward, true
			}
		}
	}
	return WorldBossReward{}, false
}

var worldBossCN = time.FixedZone("CN", 8*3600)

func WorldBossDaily(t time.Time) string {
	return t.In(worldBossCN).Add(-6 * time.Hour).Format("2006-01-02")
}
func WorldBossWeek(t time.Time) string {
	t = t.In(worldBossCN).Add(-6 * time.Hour)
	return t.AddDate(0, 0, -((int(t.Weekday()-time.Thursday) + 7) % 7)).Format("2006-01-02")
}
func WorldBossAwardAt(week string) (time.Time, error) {
	t, e := time.ParseInLocation("2006-01-02", week, worldBossCN)
	if e != nil || t.Weekday() != time.Thursday {
		return time.Time{}, fmt.Errorf("invalid world boss week")
	}
	return t.AddDate(0, 0, 9).Add(6 * time.Hour), nil
}

// Local date salt is the actual 12/29 self-repair schedule, not a claim of
// an official remote-server calendar.
func (r *WorldBossRule) ActiveRotation(now time.Time) WorldBossRotation {
	rot := append([]WorldBossRotation(nil), r.Rotations...)
	sort.Slice(rot, func(i, j int) bool { return rot[i].Normal < rot[j].Normal })
	h := sha256.Sum256([]byte("DNF115CN/worldboss/" + now.In(worldBossCN).Format("2006-01-02")))
	return rot[binary.LittleEndian.Uint32(h[:4])%uint32(len(rot))]
}

func (r *WorldBossRule) IsPrizeBox(id uint32) bool { return r != nil && len(r.Boxes[id]) > 0 }
func (r *WorldBossRule) RollPrizeBox(id uint32, rnd OrdinaryRandom) ([]WorldBossReward, error) {
	if !r.IsPrizeBox(id) {
		return nil, fmt.Errorf("unknown world boss prize box")
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	out := []WorldBossReward{}
	for _, g := range r.Boxes[id] {
		v, err := g.pick(rnd)
		if err != nil {
			return nil, err
		}
		out = append(out, WorldBossReward{Item: uint32(v.Item), Count: v.Quantity})
	}
	return out, nil
}
