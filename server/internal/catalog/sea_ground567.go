package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// The scene reward slots in dungeondropinfo.cos are independent Bernoulli
// trials; the group table supplies relative candidate weights, not another
// creation probability. A stackable booster is a server-side recipe, never
// itself a ground reward (old PvfSpecialGroundDrops/Cn115SpecialGroundRewards).
type seaGroundSlot567 struct {
	rank       string
	group      int32
	rates      [5]int64
	weaponRate int64
}
type seaGroundGroup567 struct {
	equipment  bool
	candidates []RaidReward
}
type seaGround567 struct {
	basis  int64
	slots  []seaGroundSlot567
	groups map[int32]seaGroundGroup567
}
type SeaGroundReward567 struct {
	Item  Item
	Count uint32
}

func seaGroundTables567(a *pvf.Archive) (map[uint32]*seaGround567, error) {
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	cells, err := a.Tokens("etc/dungeondropinfo.cos")
	if err != nil {
		return nil, err
	}
	basis, present, ok := ordinarySingleInt(cells, "[basic rate]")
	if !present || !ok || basis <= 0 {
		return nil, fmt.Errorf("sea ground probability basis")
	}
	blocks, err := textBlocks(cells, "dungeon")
	if err != nil {
		return nil, err
	}
	out := map[uint32]*seaGround567{}
	for _, b := range blocks {
		keys, e := textSingleBlock(b, "index")
		if e != nil {
			return nil, e
		}
		for _, k := range keys {
			if k.Type != 0 || !SeaDungeon567(uint32(k.Value)) {
				continue
			}
			id := uint32(k.Value)
			if out[id] != nil {
				return nil, fmt.Errorf("duplicate sea ground %d", id)
			}
			rule := &seaGround567{basis: basis, groups: map[int32]seaGroundGroup567{}}
			rows, e := textSingleBlock(b, "monster drop rate info")
			if e != nil {
				return nil, e
			}
			drops, e := textBlocks(rows, "drop rate")
			if e != nil {
				return nil, e
			}
			for _, dr := range drops {
				kind := section(dr, "[type]")
				if len(kind) != 1 {
					return nil, fmt.Errorf("sea ground type")
				}
				switch kind[0].Text {
				case "stackable", "rare", "unique", "legendary":
				default:
					return nil, fmt.Errorf("unverified sea ground slot %s", kind[0].Text)
				}
				rates, e := textBlocks(dr, "rate info")
				if e != nil {
					return nil, e
				}
				for _, r := range rates {
					channel := section(r, "[dungeon type]")
					if len(channel) != 1 {
						return nil, fmt.Errorf("sea ground channel")
					}
					if channel[0].Text != "dgn_normal" {
						continue
					}
					g, has, ok := ordinarySingleInt(r, "[drop group]")
					w, wh, wok := ordinarySingleInt(r, "[drop weapon rate]")
					if !has || !ok || g <= 0 || g > 2147483647 || !wh || !wok || w < 0 || w > basis {
						return nil, fmt.Errorf("sea ground group")
					}
					group := int32(g)
					if _, exists := rule.groups[group]; !exists {
						pool, e := seaGroundPool567(idx, group, kind[0].Text != "stackable")
						if e != nil {
							return nil, fmt.Errorf("sea %d group %d: %w", id, group, e)
						}
						rule.groups[group] = pool
					}
					list, e := textSingleBlock(r, "rate list")
					if e != nil || len(list) == 0 || len(list)%6 != 0 {
						return nil, fmt.Errorf("sea ground rate list")
					}
					for len(list) > 0 {
						s := seaGroundSlot567{rank: list[0].Text, group: group, weaponRate: w}
						switch s.rank {
						case "normal", "named", "boss":
						default:
							return nil, fmt.Errorf("sea ground rank %q", s.rank)
						}
						for i, t := range list[1:6] {
							if t.Type != 0 || t.Value < 0 || int64(t.Value) > basis {
								return nil, fmt.Errorf("sea ground rate")
							}
							s.rates[i] = int64(t.Value)
						}
						rule.slots = append(rule.slots, s)
						list = list[6:]
					}
				}
			}
			if len(rule.slots) == 0 {
				return nil, fmt.Errorf("empty sea ground %d", id)
			}
			out[id] = rule
		}
	}
	for _, id := range []uint32{100005062, 100005063, 100005064} {
		if out[id] == nil {
			return nil, fmt.Errorf("missing sea ground source %d", id)
		}
	}
	return out, nil
}

func seaGroundPool567(idx *raidRewardIndex, group int32, equipment bool) (seaGroundGroup567, error) {
	g := seaGroundGroup567{equipment: equipment}
	tag := "[drop item]"
	if equipment {
		tag = "[smart drop item]"
	}
	for _, t := range idx.tables[group] {
		for _, b := range ordinaryBlocks(t) {
			if b.Tag != tag {
				continue
			}
			rows, e := textBlockInts(b.Values)
			if e != nil || len(rows)%2 != 0 {
				return g, fmt.Errorf("invalid pool")
			}
			for len(rows) > 0 {
				id, w := rows[0], rows[1]
				rows = rows[2:]
				if id < -1 || w < 0 {
					return g, fmt.Errorf("invalid candidate")
				}
				if w == 0 {
					continue
				}
				v := RaidReward{Count: 1, Weight: uint32(w)}
				if id > 0 {
					var e error
					if !equipment && idx.stack[uint32(id)] != "" {
						src, err := ResolveScript(idx.archive, idx.stack[uint32(id)])
						if err != nil {
							return g, err
						}
						kind := section(src.Cells, "[stackable type]")
						if len(kind) > 0 && (kind[0].Text == "[booster]" || kind[0].Text == "[booster random]") {
							v.draws, e = idx.recipe(uint32(id))
						} else {
							v, e = idx.item(uint32(id), false, false)
						}
					} else {
						v, e = idx.item(uint32(id), false, equipment)
					}
					if e != nil {
						return g, e
					}
					v.Weight, v.Count = uint32(w), 1
				}
				g.candidates = append(g.candidates, v)
			}
		}
	}
	if len(g.candidates) == 0 {
		return g, fmt.Errorf("empty pool")
	}
	return g, nil
}
func seaChoose567(pool []RaidReward, r OrdinaryRandom) (RaidReward, error) {
	var total int64
	for _, v := range pool {
		total += int64(v.Weight)
	}
	if total <= 0 {
		return RaidReward{}, fmt.Errorf("empty sea draw")
	}
	n, e := r.NextInt(total)
	if e != nil {
		return RaidReward{}, e
	}
	for _, v := range pool {
		if n < int64(v.Weight) {
			return v, nil
		}
		n -= int64(v.Weight)
	}
	return RaidReward{}, fmt.Errorf("sea draw range")
}
func resolveSeaDraw567(v RaidReward, r OrdinaryRandom, out *[]SeaGroundReward567, depth int) error {
	if depth > 4 || len(*out) > 1024 {
		return fmt.Errorf("sea reward expansion limit")
	}
	if len(v.draws) > 0 {
		for n := uint32(0); n < v.Count; n++ {
			for _, d := range v.draws {
				for i := 0; i < d.times; i++ {
					pick, e := seaChoose567(d.choices, r)
					if e != nil {
						return e
					}
					if e = resolveSeaDraw567(pick, r, out, depth+1); e != nil {
						return e
					}
				}
			}
		}
		return nil
	}
	if v.Item == 0 {
		return nil
	}
	if v.Count == 0 {
		return fmt.Errorf("zero sea reward")
	}
	item := Item{ID: v.Item, Kind: v.Kind, Durability: v.Durability, Stackable: v.Stackable, StackLimit: v.StackLimit}
	if v.Stackable {
		*out = append(*out, SeaGroundReward567{item, v.Count})
	} else {
		for n := uint32(0); n < v.Count; n++ {
			*out = append(*out, SeaGroundReward567{item, 1})
		}
	}
	return nil
}

// Only source monster rank/pseudo-boss classification controls drops. The
// client cannot name a reward, quantity, group or chance in its death request.
func (d Dungeon) SeaGroundRewards567(m Monster, def MonsterDefinition, r OrdinaryRandom) ([]SeaGroundReward567, error) {
	if d.seaGround567 == nil || m.Team == 0 {
		return nil, nil
	}
	if d.Difficulty > 4 || m.Rank > 3 {
		return nil, fmt.Errorf("sea ground rank/difficulty")
	}
	if r == nil {
		r = cryptoOrdinaryRandom{}
	}
	rule := d.seaGround567
	rank := "normal"
	if m.Rank == 3 {
		rank = "boss"
	} else if m.Rank == 2 || hasSection(def.Source.Cells, "[pseudo boss]") {
		rank = "named"
	}
	var out []SeaGroundReward567
	for _, s := range rule.slots {
		rate := s.rates[d.Difficulty]
		if s.rank != rank || rate == 0 {
			continue
		}
		n, e := r.NextInt(rule.basis)
		if e != nil {
			return nil, e
		}
		if n >= rate {
			continue
		}
		g := rule.groups[s.group]
		pool := g.candidates
		if g.equipment {
			x, e := r.NextInt(rule.basis)
			if e != nil {
				return nil, e
			}
			weapon := x < s.weaponRate
			pool = nil
			for _, v := range g.candidates {
				if (v.Kind == "[weapon]") == weapon {
					pool = append(pool, v)
				}
			}
			if len(pool) == 0 {
				continue
			}
		}
		v, e := seaChoose567(pool, r)
		if e != nil {
			return nil, e
		}
		if e = resolveSeaDraw567(v, r, &out, 0); e != nil {
			return nil, e
		}
	}
	return out, nil
}
