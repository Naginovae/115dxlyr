package catalog

import (
	"encoding/json"
	"fmt"
	"math"

	"dnflocal/internal/pvf"
)

// The optional equipment roll selects a carrier, then an actual equipment
// record inside that carrier. The carrier itself never enters the inventory.
type orderChoice struct {
	Item     int32
	Weight   int32
	Quantity uint32
	Grade    int
}

type orderPool []orderChoice

type orderLootSource struct {
	Version, Dungeon, ClearBoss, AuxiliaryBoss uint32
	Mode                                       string
	Base, Primer, Bonus                        orderPool
	Virtual                                    map[int32]orderPool
}

type orderLootTables struct {
	primer, bonus orderPool
}

// OrderLoot holds the validated CN compensation tables for the current cache.
// Its immutable tables can be shared between sessions.
type OrderLoot struct {
	native          *nativeBoost
	couponNative    *nativeBoost
	source          orderLootSource
	legendary, epic orderLootTables
}

// OrderLootRoll is prepared once per run before sending the grade display.
// Only Boss drops Rewards. AuxiliaryBoss uses the same death notification.
type OrderLootRoll struct {
	Rewards                                  []OrdinaryReward
	Boss, AuxiliaryBoss                      uint32
	PrimerGrade, OathGrade, RewardBoostIndex int
}

const (
	orderLegendary uint32 = 100005067
	orderEpic      uint32 = 100005068
	orderSoul      uint32 = 10400396
	orderStarlight uint32 = 10409489
)

func (pool orderPool) validate(allowEmptyRoll bool) error {
	var sum int64
	for _, r := range pool {
		if r.Weight < 1 || r.Quantity == 0 || (r.Item <= 0 && !(allowEmptyRoll && r.Item == -1)) {
			return fmt.Errorf("invalid abyss choice %+v", r)
		}
		sum += int64(r.Weight)
	}
	if sum < 1 || sum > math.MaxInt32 {
		return fmt.Errorf("invalid abyss total weight %d", sum)
	}
	return nil
}

func orderRandom(rnd OrdinaryRandom, limit int64) (int64, error) {
	n, err := rnd.NextInt(limit)
	if err != nil {
		return 0, err
	}
	if n < 0 || n >= limit {
		return 0, fmt.Errorf("invalid abyss roll %d of %d", n, limit)
	}
	return n, nil
}

func (pool orderPool) pick(rnd OrdinaryRandom) (orderChoice, error) {
	var n int64
	for _, r := range pool {
		n += int64(r.Weight)
	}
	roll, err := orderRandom(rnd, n)
	if err != nil {
		return orderChoice{}, err
	}
	for _, r := range pool {
		roll -= int64(r.Weight)
		if roll < 0 {
			return r, nil
		}
	}
	return orderChoice{}, fmt.Errorf("empty abyss pool")
}

// ImportOrderLoot validates the cached rule and resolves its physical items
// against the same source as the rest of the dungeon. Commit the extra item
// definitions only after all possible rolls have been checked.
func ImportOrderLoot(a *pvf.Archive, g *Gameplay, native567 ...bool) (*OrderLoot, error) {
	if a == nil || g == nil || g.Source.Checksum != a.Snapshot().Checksum {
		return nil, fmt.Errorf("abyss loot source mismatch")
	}
	raw, err := a.CachedRule("abyss-rewards")
	if err != nil {
		return nil, err
	}
	l := new(OrderLoot)
	if err = json.Unmarshal(raw, &l.source); err != nil {
		return nil, err
	}
	data := &l.source
	if data.Version != 1 || data.Mode != "pvf-compensation-normal" || data.Dungeon != endkeeperDungeonID ||
		data.ClearBoss == 0 || data.AuxiliaryBoss == data.ClearBoss || len(data.Base) != 1 {
		return nil, fmt.Errorf("invalid abyss reward catalog")
	}
	for _, pool := range []orderPool{data.Base, data.Primer} {
		if err = pool.validate(false); err != nil {
			return nil, err
		}
	}
	if err = data.Bonus.validate(true); err != nil {
		return nil, err
	}
	idx, err := readGameplayIndex(a)
	if err != nil {
		return nil, err
	}
	extra := make(map[uint32]Item)
	base := data.Base[0]
	if base.Quantity > math.MaxUint32/12 {
		return nil, fmt.Errorf("abyss material overflow")
	}
	for id, maximum := range map[uint32]uint32{uint32(base.Item): base.Quantity * 12, orderSoul: 10, orderStarlight: 1} {
		s, err := ResolveScript(a, idx.stackables[id])
		if err != nil {
			return nil, fmt.Errorf("abyss material %d: %w", id, err)
		}
		item, reason := parseGroundStackable(id, s)
		if _, _, ok := StackableSlotRange(item.Kind); reason != "" || !ok || item.Kind == "[virtual]" || item.StackLimit < maximum {
			return nil, fmt.Errorf("invalid abyss material %d (%s)", id, reason)
		}
		extra[id] = item
	}
	// The carrier tiers in PvfAbyssRewards.PrepareBorder correspond to
	// homogeneous equipment rarity groups in this cache. Derive the tier
	// from the actual equipment instead of treating an ID range as a tier.
	grade := func(c orderChoice, primer bool) (int, error) {
		id := uint32(c.Item)
		s, err := ResolveScript(a, idx.equipment[id])
		if err != nil {
			return 0, fmt.Errorf("abyss equipment %d: %w", id, err)
		}
		item, reason := parseGroundEquipment(id, s)
		if reason != "" || c.Quantity != 1 || (primer && item.Kind != "[primer]") || (!primer && !ordinaryEquipmentCandidateKinds[item.Kind]) {
			return 0, fmt.Errorf("invalid abyss equipment %d (%s)", id, reason)
		}
		r, present, valid := ordinarySingleInt(s.Cells, "[rarity]")
		v := map[int64]int{2: 41, 3: 42, 6: 43, 4: 44, 8: 45}[r]
		if !present || !valid || v == 0 {
			return 0, fmt.Errorf("invalid abyss equipment rarity %d", id)
		}
		extra[id] = item
		return v, nil
	}
	addBorder := func(row orderChoice, legendary, epic *orderPool) {
		if row.Grade >= 43 {
			*legendary = append(*legendary, row)
		}
		if row.Grade >= 44 {
			*epic = append(*epic, row)
		}
	}
	seen := map[int]bool{}
	for _, row := range data.Primer {
		if row.Grade == 40 && row.Item == base.Item {
			seen[40] = true
			continue
		}
		v, err := grade(row, true)
		if err != nil {
			return nil, err
		}
		if v != row.Grade {
			return nil, fmt.Errorf("incorrect primer grade for %d", row.Item)
		}
		seen[v] = true
		addBorder(row, &l.legendary.primer, &l.epic.primer)
	}
	if len(seen) != 6 {
		return nil, fmt.Errorf("incomplete abyss primer grades")
	}
	for _, carrier := range data.Bonus {
		if carrier.Item == -1 {
			continue
		}
		pool := data.Virtual[carrier.Item]
		if err := pool.validate(false); err != nil || carrier.Quantity != 1 {
			return nil, fmt.Errorf("invalid abyss equipment pool %d", carrier.Item)
		}
		for _, row := range pool {
			v, err := grade(row, false)
			if err != nil {
				return nil, err
			}
			if carrier.Grade != 0 && carrier.Grade != v {
				return nil, fmt.Errorf("mixed abyss equipment grades in %d", carrier.Item)
			}
			carrier.Grade = v
		}
		addBorder(carrier, &l.legendary.bonus, &l.epic.bonus)
	}
	if len(l.epic.bonus) == 0 {
		return nil, fmt.Errorf("missing border equipment pools")
	}
	if g.Items == nil {
		g.Items = make(map[uint32]Item)
	}
	for id, item := range extra {
		g.Items[id] = item
	}
	// Nonzero notices/new reward tables remain opt-in. Existing physical coupons
	// stay usable on the exact 56.7.15 source even when that option is disabled.
	enableNative := len(native567) > 0 && native567[0]
	enableCoupons := enableNative || len(native567) > 1 && native567[1]
	if enableNative && a.Snapshot().Checksum != rewardBoost567Cache {
		return nil, fmt.Errorf("native abyss 56.7.15 source mismatch")
	}
	if enableCoupons && a.Snapshot().Checksum == rewardBoost567Cache {
		var definitions Gameplay
		b, err := loadNativeBoost(&definitions)
		if err != nil {
			return nil, err
		}
		l.couponNative = b
		if enableNative {
			l.native = b
			for id, it := range definitions.Items {
				if _, ok := g.Items[id]; !ok {
					g.Items[id] = it
				}
			}
		} else {
			for id := range b.couponLeafIDs() {
				if _, ok := g.Items[id]; !ok {
					g.Items[id] = definitions.Items[id]
				}
			}
		}
	}
	return l, nil
}

func (l *OrderLoot) Supports(id uint32) bool {
	return l != nil && l.source.Dungeon == endkeeperDungeonID && (id == endkeeperDungeonID || id == orderLegendary || id == orderEpic)
}

func (l *OrderLoot) Roll(d Dungeon, rnd OrdinaryRandom) (OrderLootRoll, error) {
	if !l.Supports(d.ID) || len(d.Rooms) != 1 || d.QuestID != 0 {
		return OrderLootRoll{}, fmt.Errorf("unsupported abyss dungeon %d", d.ID)
	}
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	var out OrderLootRoll
	for _, m := range d.Rooms[0].Monsters {
		if m.Rank == 3 && m.Team != 0 {
			if out.Boss != 0 {
				return OrderLootRoll{}, fmt.Errorf("ambiguous abyss boss")
			}
			out.Boss = m.Template
		}
	}
	if out.Boss == 0 || (d.ID == endkeeperDungeonID && out.Boss != l.source.ClearBoss) {
		return OrderLootRoll{}, fmt.Errorf("abyss boss mismatch")
	}
	if l.native != nil {
		if d.ID == endkeeperDungeonID {
			out.AuxiliaryBoss = l.source.AuxiliaryBoss
		}
		return l.native.roll(d, rnd, out)
	}
	// 1.1.0 script caches do not contain the separate rewardboostinfo CTP
	// files. Use the local reference server's PrepareBorder fallback only.
	tables := orderLootTables{l.source.Primer, l.source.Bonus}
	multiplier := uint32(1)
	switch d.ID {
	case orderLegendary:
		tables, multiplier = l.legendary, 6
	case orderEpic:
		tables, multiplier = l.epic, 12
	default:
		out.AuxiliaryBoss = l.source.AuxiliaryBoss
	}
	base := l.source.Base[0]
	out.Rewards = []OrdinaryReward{{Item: uint32(base.Item), Count: base.Quantity * multiplier}}
	emit := func(r orderChoice) {
		out.Rewards = append(out.Rewards, OrdinaryReward{Item: uint32(r.Item), Count: r.Quantity})
	}
	primer, err := tables.primer.pick(rnd)
	if err != nil {
		return OrderLootRoll{}, err
	}
	out.PrimerGrade, out.OathGrade = primer.Grade, 40
	if primer.Grade > 40 {
		emit(primer)
	}
	equipment := func() error {
		carrier, err := tables.bonus.pick(rnd)
		if err != nil || carrier.Item == -1 {
			return err
		}
		row, err := l.source.Virtual[carrier.Item].pick(rnd)
		if err != nil {
			return err
		}
		emit(row)
		if d.ID != endkeeperDungeonID {
			out.PrimerGrade = max(out.PrimerGrade, carrier.Grade)
		}
		return nil
	}
	if err = equipment(); err != nil {
		return OrderLootRoll{}, err
	}
	if d.ID == endkeeperDungeonID {
		return out, nil
	}
	extra, err := orderRandom(rnd, 100)
	if err != nil {
		return OrderLootRoll{}, err
	}
	epic := d.ID == orderEpic
	switch {
	case (epic && extra < 55) || (!epic && extra < 60):
		if err = equipment(); err != nil {
			return OrderLootRoll{}, err
		}
	case epic && extra < 80:
		out.Rewards = append(out.Rewards, OrdinaryReward{Item: orderStarlight, Count: 1})
	default:
		lo, span := uint32(3), int64(3)
		if epic {
			lo, span = 5, 6
		}
		bonus, err := orderRandom(rnd, span)
		if err != nil {
			return OrderLootRoll{}, err
		}
		out.Rewards = append(out.Rewards, OrdinaryReward{Item: orderSoul, Count: lo + uint32(bonus)})
	}
	if d.MazeIndex >= 2 {
		out.PrimerGrade = 45
	} else if d.MazeIndex == 1 {
		out.PrimerGrade = max(44, out.PrimerGrade)
	}
	out.OathGrade = out.PrimerGrade
	return out, nil
}
