package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Extracted from the exact current 56.7.15 PVF via existing read-only Pvf library.
// Only the matching formal cache may activate these tables.
//go:embed order_rewardboost_567.json
var rewardBoost567 []byte

const rewardBoost567Cache = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

type boostGroup struct {
	Draws   int
	Entries []struct {
		Item, Weight int32
		Count        uint32
	}
}
type boostNode struct {
	Id         uint32
	Kind       string
	Stackable  bool
	Rarity     int
	Durability uint16
	StackLimit uint32
	Groups     []boostGroup
}
type boostAdditional struct {
	Effect, Probability, Draws int
	Pool                       orderPool
}
type boostCoupon struct {
	Obtain, Drop int
	Pool         orderPool
}
type boostRule struct {
	Fixed      map[byte]orderPool
	Additional []boostAdditional
	Coupons    []boostCoupon
}
type nativeBoost struct {
	Threshold uint32
	Tables    map[uint32]boostRule
	Nodes     map[uint32]boostNode
}

func loadNativeBoost(g *Gameplay) (*nativeBoost, error) {
	var b nativeBoost
	if err := json.Unmarshal(rewardBoost567, &b); err != nil {
		return nil, err
	}
	if len(b.Nodes) != 1005 || b.Threshold != 30 || len(b.Tables) != 3 {
		return nil, fmt.Errorf("invalid native abyss catalog")
	}
	if g.Items == nil {
		g.Items = map[uint32]Item{}
	}
	for id, n := range b.Nodes {
		if id != n.Id || n.Kind == "" {
			return nil, fmt.Errorf("invalid native abyss item %d", id)
		}
		if len(n.Groups) != 0 {
			for _, grp := range n.Groups {
				if grp.Draws < 1 || len(grp.Entries) == 0 {
					return nil, fmt.Errorf("empty native abyss group %d", id)
				}
				for _, e := range grp.Entries {
					if e.Item > 0 {
						if _, ok := b.Nodes[uint32(e.Item)]; !ok {
							return nil, fmt.Errorf("missing native abyss child %d", e.Item)
						}
					}
					if e.Weight < 0 || e.Count == 0 {
						return nil, fmt.Errorf("invalid native abyss weight %d", id)
					}
				}
			}
			continue
		}
		if n.Kind == "[virtual]" || n.Kind == "[booster]" {
			return nil, fmt.Errorf("unexpanded native abyss item %d", id)
		}
		if n.Stackable {
			if _, _, ok := StackableSlotRange(n.Kind); !ok {
				return nil, fmt.Errorf("invalid native abyss page %d", id)
			}
		}
		if old, ok := g.Items[id]; ok && old.Stackable == n.Stackable && old.Kind == n.Kind {
			continue
		}
		g.Items[id] = Item{ID: id, Kind: n.Kind, Stackable: n.Stackable, Durability: n.Durability, StackLimit: n.StackLimit}
	}
	return &b, nil
}
func (b *nativeBoost) expand(id, count uint32, rnd OrdinaryRandom, out *[]OrdinaryReward, depth int) error {
	if depth > 10 || len(*out) > 4096 || count == 0 || count > 10000 {
		return fmt.Errorf("invalid native abyss recursion")
	}
	n, ok := b.Nodes[id]
	if !ok {
		return fmt.Errorf("missing native abyss item %d", id)
	}
	if len(n.Groups) == 0 {
		*out = append(*out, OrdinaryReward{Item: id, Count: count})
		return nil
	}
	for i := uint32(0); i < count; i++ {
		for _, g := range n.Groups {
			p := orderPool{}
			for _, e := range g.Entries {
				if e.Weight > 0 {
					p = append(p, orderChoice{Item: e.Item, Weight: e.Weight, Quantity: e.Count})
				}
			}
			if len(p) == 0 {
				for _, e := range g.Entries {
					p = append(p, orderChoice{Item: e.Item, Weight: 1, Quantity: e.Count})
				}
			}
			for j := 0; j < g.Draws; j++ {
				c, err := p.pick(rnd)
				if err != nil {
					return err
				}
				if c.Item == -1 {
					continue
				}
				if err = b.expand(uint32(c.Item), c.Quantity, rnd, out, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (b *nativeBoost) roll(d Dungeon, rnd OrdinaryRandom, out OrderLootRoll) (OrderLootRoll, error) {
	r, ok := b.Tables[d.ID]
	if !ok {
		return OrderLootRoll{}, fmt.Errorf("missing native abyss table")
	}
	p, ok := r.Fixed[d.MazeIndex]
	if !ok {
		p = r.Fixed[0]
	}
	c, err := p.pick(rnd)
	if err != nil {
		return OrderLootRoll{}, err
	}
	if err = b.expand(uint32(c.Item), c.Quantity, rnd, &out.Rewards, 0); err != nil {
		return OrderLootRoll{}, err
	}
	n, err := orderRandom(rnd, 1000000)
	if err != nil {
		return OrderLootRoll{}, err
	}
	for _, a := range r.Additional {
		n -= int64(a.Probability)
		if n >= 0 {
			continue
		}
		out.RewardBoostIndex = a.Effect
		for i := 0; i < a.Draws; i++ {
			c, err = a.Pool.pick(rnd)
			if err != nil {
				return OrderLootRoll{}, err
			}
			if err = b.expand(uint32(c.Item), c.Quantity, rnd, &out.Rewards, 0); err != nil {
				return OrderLootRoll{}, err
			}
		}
		break
	}
	out.PrimerGrade, out.OathGrade = 40, 40
	for _, reward := range out.Rewards {
		n := b.Nodes[reward.Item]
		grade := map[int]int{2: 41, 3: 42, 6: 43, 4: 44, 8: 45}[n.Rarity]
		if !n.Stackable && (n.Kind == "[primer]" || d.ID != endkeeperDungeonID) {
			out.PrimerGrade = max(out.PrimerGrade, grade)
		}
		if !n.Stackable && n.Kind == "[oath]" {
			out.OathGrade = max(out.OathGrade, grade)
		}
	}
	if d.ID != endkeeperDungeonID {
		minGrade := 43
		if d.ID == orderEpic {
			minGrade = 44
		}
		if d.MazeIndex >= 2 {
			minGrade = 45
		} else if d.MazeIndex == 1 {
			minGrade = max(minGrade, 44)
		}
		out.PrimerGrade = max(minGrade, out.PrimerGrade)
		out.OathGrade = out.PrimerGrade
	}
	merged := map[uint32]int{}
	rewards := []OrdinaryReward{}
	for _, r := range out.Rewards {
		if b.Nodes[r.Item].Stackable {
			if i, ok := merged[r.Item]; ok {
				rewards[i].Count += r.Count
				continue
			}
			merged[r.Item] = len(rewards)
		}
		rewards = append(rewards, r)
	}
	out.Rewards = rewards
	return out, nil
}

type OrderOmenProgress struct {
	Held   [4]uint32
	Clears uint32
	First  bool
}
type OrderOmenDecision struct {
	Before, After OrderOmenProgress
	Rewards       [4]uint32
}

func (l *OrderLoot) NativeOmen() bool { return l != nil && l.native != nil }
func (l *OrderLoot) PrepareOmen(before OrderOmenProgress, rnd OrdinaryRandom) (OrderOmenDecision, []OrdinaryReward, error) {
	d := OrderOmenDecision{Before: before, After: before}
	if !l.NativeOmen() {
		return d, nil, fmt.Errorf("native abyss not loaded")
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	held := 0
	for _, id := range before.Held {
		if id != 0 {
			held++
		}
	}
	if before.Clears == ^uint32(0) {
		return d, nil, fmt.Errorf("omen count overflow")
	}
	d.After.Clears++
	rows := l.native.Tables[endkeeperDungeonID].Coupons
	if len(rows) != 5 {
		return d, nil, fmt.Errorf("invalid native omen rows")
	}
	row := rows[held]
	n, err := orderRandom(rnd, 1000000)
	if err != nil {
		return d, nil, err
	}
	force := !before.First && held == 0 && d.After.Clears >= l.native.Threshold
	if held < 4 && (force || n < int64(row.Obtain)) {
		pool := orderPool{}
		for _, c := range rows[held+1].Pool {
			dup := false
			for _, id := range before.Held {
				if id == uint32(c.Item) {
					dup = true
				}
			}
			if !dup {
				pool = append(pool, c)
			}
		}
		c, err := pool.pick(rnd)
		if err != nil {
			return d, nil, err
		}
		d.After.Held[held] = uint32(c.Item)
		d.After.First = true
	} else if held > 0 && n < int64(row.Obtain+row.Drop) {
		d.Rewards = before.Held
		d.After.Held = [4]uint32{}
	}
	var rewards []OrdinaryReward
	for _, id := range d.Rewards {
		if id > 0 {
			rewards = append(rewards, OrdinaryReward{Item: id, Count: 1})
		}
	}
	return d, rewards, nil
}

// OmenCoupon recognizes the actual stage rewards, not arbitrary booster IDs.
func (l *OrderLoot) couponCatalog() *nativeBoost {
	if l == nil {
		return nil
	}
	if l.couponNative != nil {
		return l.couponNative
	}
	return l.native
}
func (b *nativeBoost) couponLeafIDs() map[uint32]bool {
	leaf := map[uint32]bool{}
	seen := map[uint32]bool{}
	var visit func(uint32)
	visit = func(id uint32) {
		if seen[id] {
			return
		}
		seen[id] = true
		if n, ok := b.Nodes[id]; ok {
			if len(n.Groups) == 0 {
				leaf[id] = true
			}
			for _, g := range n.Groups {
				for _, e := range g.Entries {
					if e.Item > 0 {
						visit(uint32(e.Item))
					}
				}
			}
		}
	}
	for _, r := range b.Tables[endkeeperDungeonID].Coupons {
		for _, c := range r.Pool {
			visit(uint32(c.Item))
		}
	}
	return leaf
}
func (l *OrderLoot) OmenCoupon(id uint32) bool {
	b := l.couponCatalog()
	if b == nil {
		return false
	}
	for _, r := range b.Tables[endkeeperDungeonID].Coupons {
		for _, c := range r.Pool {
			if uint32(c.Item) == id {
				return true
			}
		}
	}
	return false
}
func (l *OrderLoot) RollOmenCoupon(id uint32, rnd OrdinaryRandom) ([]OrdinaryReward, error) {
	if !l.OmenCoupon(id) {
		return nil, fmt.Errorf("not an actual omen coupon")
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	var rewards []OrdinaryReward
	if err := l.couponCatalog().expand(id, 1, rnd, &rewards, 0); err != nil {
		return nil, err
	}
	if len(rewards) == 0 {
		return nil, fmt.Errorf("empty omen coupon")
	}
	return rewards, nil
}
