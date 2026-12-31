package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

const roadTable = "live/event/chn/2026/1126_primevalroad/etc/primevalroad.ctp"
const RoadQuestItem uint32 = 490044104
const RoadUnlimitedPass = 490044164
const RoadReturnCoupon = 490044337
const RoadReturnedBox = 490044338
const RoadEquipmentChoice = 490044341

// The event owns its own slot and family indices. Keep all 12 families,
// including repeated primer rows. Weapon slots point to virtual drop groups.
type PrimevalRoadLoot struct {
	OneShot                                   Script
	Search                                    *RoadSearch
	Slots                                     [25]map[string][]uint32
	Weapons                                   map[uint32][]RaidReward
	Items                                     map[uint32]Item
	Grade                                     []RaidReward
	Gate, Primer, Additional, AdditionalCount uint32
	ExtraItem, ExtraCount, ExtraRate          uint32
	Crack                                     [2]uint32
	BonusMonsters                             []uint32
	SummonRate, SummonMax                     uint32
}

func ImportPrimevalRoadLoot(a *pvf.Archive) (*PrimevalRoadLoot, error) {
	t, err := a.CachedCompiledTable(roadTable)
	if err != nil {
		return nil, err
	}
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return nil, err
	}
	l := &PrimevalRoadLoot{Items: make(map[uint32]Item), Weapons: make(map[uint32][]RaidReward)}
	slots := map[int]int{}
	tags := map[string][]uint32{}
	for _, r := range t.Records {
		if r.Name == "[grade rate]" {
			if len(r.Cells) != 10 || len(l.Grade) != 0 {
				return nil, fmt.Errorf("invalid road grade rates")
			}
			var total uint32
			for j, label := range []string{"legendary", "epic", "unique", "primeval weapon", "primeval accessory"} {
				v := r.Cells[2*j+1]
				w := uint32(v.Number)
				if r.Cells[2*j].Text != label || w == 0 || w > 10000 || float64(w) != v.Number {
					return nil, fmt.Errorf("invalid road grade %s", label)
				}
				l.Grade = append(l.Grade, RaidReward{Group: label, Weight: w})
				total += w
			}
			if total != 10000 {
				return nil, fmt.Errorf("invalid road total %d", total)
			}
			continue
		}
		nums, err := conquestNumbers(r)
		if err != nil {
			return nil, err
		}
		if r.Name == "[equip slot]" {
			if r.Parent != -1 || len(nums) != 1 || nums[0] >= 25 || l.Slots[nums[0]] != nil {
				return nil, fmt.Errorf("invalid road slot")
			}
			slots[r.Index] = int(nums[0])
			l.Slots[nums[0]] = make(map[string][]uint32)
			continue
		}
		if slot, ok := slots[r.Parent]; ok {
			grade := strings.Trim(r.Name, "[]")
			n := 12
			if slot == 11 || slot == 12 {
				n = 1
			}
			if len(nums) != n*2 || l.Slots[slot][grade] != nil {
				return nil, fmt.Errorf("invalid road slot %d grade %s", slot, grade)
			}
			ids := make([]uint32, n)
			for i := 0; i < n; i++ {
				id := nums[2*i+1]
				if nums[2*i] != uint32(i) || id == 0 {
					return nil, fmt.Errorf("invalid road set %d", i)
				}
				if n == 1 {
					s, err := a.Tokens(idx.stack[id])
					if err != nil {
						return nil, err
					}
					key := section(s, "[smart drop group id]")
					if len(key) != 1 || key[0].Value <= 0 {
						return nil, fmt.Errorf("no road weapon group %d", id)
					}
					rows, err := idx.carrier(key[0].Value, true)
					if err != nil {
						return nil, err
					}
					for _, weapon := range rows {
						if err := l.importItem(idx, weapon.Item, false); err != nil {
							return nil, err
						}
					}
					l.Weapons[id] = rows
				} else if err := l.importItem(idx, id, false); err != nil {
					return nil, err
				}
				ids[i] = id
			}
			l.Slots[slot][grade] = ids
			continue
		}
		if _, ok := tags[r.Name]; ok {
			return nil, fmt.Errorf("duplicate road rule %s", r.Name)
		}
		tags[r.Name] = nums
	}
	for label, n := range map[string]int{"[dungeon index]": 1, "[base rate]": 1, "[primer rate]": 1, "[extra drop]": 3, "[boss monster]": 4, "[boss summon rate]": 1, "[boss summon max]": 1, "[additional rate]": 1, "[additional count]": 1, "[crack object]": 2} {
		if len(tags[label]) != n {
			return nil, fmt.Errorf("incomplete road rule %s", label)
		}
	}
	if tags["[dungeon index]"][0] != 400002340 || !slices.Equal(tags["[normal maze index]"], []uint32{0, 1, 2}) || !slices.Equal(tags["[primeval maze index]"], []uint32{3, 4, 5}) {
		return nil, fmt.Errorf("road maze mismatch")
	}
	for i, slot := range l.Slots {
		for _, g := range []string{"epic", "legendary", "unique", "primeval"} {
			if g == "unique" && i == 12 || g == "primeval" && i >= 3 && i <= 10 || g == "primeval" && i >= 14 && i <= 21 {
				continue
			}
			if len(slot[g]) == 0 {
				return nil, fmt.Errorf("missing road slot %d grade %s", i, g)
			}
		}
	}
	l.Gate, l.Primer = tags["[base rate]"][0], tags["[primer rate]"][0]
	l.Additional, l.AdditionalCount = tags["[additional rate]"][0], tags["[additional count]"][0]
	l.SummonRate, l.SummonMax = tags["[boss summon rate]"][0], tags["[boss summon max]"][0]
	l.BonusMonsters = tags["[boss monster]"]
	copy(l.Crack[:], tags["[crack object]"])
	extra := tags["[extra drop]"]
	l.ExtraItem, l.ExtraCount, l.ExtraRate = extra[0], extra[1], extra[2]
	if max(l.Gate, l.Primer, l.Additional, l.SummonRate, l.ExtraRate) > 10000 || l.SummonMax > 3 || l.AdditionalCount > 10 || l.ExtraCount == 0 || l.Crack != [2]uint32{407005739, 407005658} {
		return nil, fmt.Errorf("invalid road roll limits")
	}
	for _, id := range []uint32{l.ExtraItem, RoadQuestItem, 490044321, RoadUnlimitedPass, 490044335, 490044336, RoadReturnCoupon, RoadReturnedBox, 490044339, 490044340, RoadEquipmentChoice, 490044342, 490044343, 490044344, 490044345, 490044346, 490044347, 490044362, 490044363, 490044364, 490044365, 490044366, 490044367,
		490044348, 490044355, 490044358, 490044359, 490044360, 490044361, 490044462, 490044463, 490044464} {
		if err := l.importItem(idx, id, true); err != nil {
			return nil, err
		}
	}
	if l.OneShot, err = ResolveScript(a, "etc/oneshotequipmentbox.cos"); err != nil {
		return nil, err
	}
	// Both job branches use all equipment choices in the event archive.
	// Some categories list multiple weapons in one section.
	for _, box := range []uint32{490044342, 490044345} {
		cells := l.Items[box].Source.Cells
		for i, c := range cells {
			if c.Text != "[equipment]" {
				continue
			}
			for j := i + 1; ; j += 2 {
				if j >= len(cells) {
					return nil, fmt.Errorf("unclosed weapon choice %d", box)
				}
				if cells[j].Text == "[/equipment]" {
					break
				}
				if j+1 >= len(cells) || cells[j].Value <= 0 || cells[j+1].Value != 1 {
					return nil, fmt.Errorf("invalid weapon choice %d", box)
				}
				if err := l.importItem(idx, uint32(cells[j].Value), false); err != nil {
					return nil, err
				}
			}
		}
	}
	// One-shot group 58, companion accessories and the creature/title/aura bundle.
	for _, id := range []uint32{100051280, 100151104, 100101163, 100251116, 100201076, 100301823, 100313526, 100323416, 100345961, 100354136, 100391014,
		400950047, 400950048, 400950049, 400950050, 400950051, 400960044, 400960045, 400960046, 400960047, 400960048, 400970049, 400991606, 400331130, 401590577} {
		if err := l.importItem(idx, id, false); err != nil {
			return nil, err
		}
	}
	if _, ok := a.FindFile(roadSearchScript); ok {
		if l.Search, err = l.importRoadSearch(idx); err != nil {
			return nil, err
		}
	}
	coupon := l.Items[RoadReturnCoupon].Source.Cells
	// The optional common export contains the two freepass variants. The
	// compensation ticket is consumed by the original rules, unlike 164.
	// Local unlimited entry waives both without removing either inventory item.
	if _, found := a.FindFile("etc/freepassitem.etc"); found {
		passes, err := a.Tokens("etc/freepassitem.etc")
		if err != nil || !roadInts(section(passes, "[primeval road inf freepass item]"), RoadUnlimitedPass, 1, 0, 490044582, 1, 1) {
			return nil, fmt.Errorf("invalid primeval road freepass table")
		}
		if err := l.importItem(idx, 490044582, true); err != nil {
			return nil, err
		}
	}
	action := section(coupon, "[action type]")
	if len(action) != 2 || action[0].Text != "[item change]" || !roadInts(action[1:], 283) ||
		!roadInts(section(coupon, "[transformation input]"), 1, RoadUnlimitedPass) ||
		!roadInts(section(coupon, "[transformation output]"), 1, RoadReturnedBox, 1000) ||
		!roadInts(section(l.Items[RoadReturnedBox].Source.Cells, "[package data]"), RoadUnlimitedPass, 1) ||
		!roadInts(section(l.Items[490044336].Source.Cells, "[package data]"), RoadUnlimitedPass, 1, RoadReturnCoupon, 1) {
		return nil, fmt.Errorf("invalid primeval road pass exchange")
	}
	return l, nil
}

func (l *PrimevalRoadLoot) importItem(idx *raidRewardIndex, id uint32, stack bool) error {
	if _, ok := l.Items[id]; ok {
		return nil
	}
	path := idx.equipment[id]
	if stack {
		path = idx.stack[id]
	}
	if path == "" {
		return fmt.Errorf("road item %d missing", id)
	}
	s, err := ResolveScript(idx.archive, path)
	if err != nil {
		return err
	}
	parse := parseGroundEquipment
	if stack {
		parse = parseGroundStackable
	}
	item, reason := parse(id, s)
	if reason != "" || item.Kind == "[virtual]" {
		return fmt.Errorf("road item %d invalid %s", id, reason)
	}
	l.Items[id] = item
	return nil
}

func (l *PrimevalRoadLoot) Origin(r OrdinaryRandom) (bool, error) {
	if r == nil {
		r = cryptoOrdinaryRandom{}
	}
	v, e := orderRandom(r, 10000)
	return v < int64(l.Gate), e
}

// Interpret the weights on the local solo server. Every choice is made
// before spending fatigue. Never hand a carrier or a zero template to a player.
func (l *PrimevalRoadLoot) Roll(maze byte, r OrdinaryRandom) (OrderLootRoll, error) {
	var out OrderLootRoll
	if l == nil || maze >= 6 {
		return out, fmt.Errorf("unknown road maze")
	}
	if r == nil {
		r = cryptoOrdinaryRandom{}
	}
	origin := maze >= 3
	out.Boss = l.Crack[0]
	if origin {
		out.Boss = l.Crack[1]
	}
	chance, err := orderRandom(r, 10000)
	if err != nil {
		return out, err
	}
	count := uint32(1)
	if chance < int64(l.Additional) {
		count += l.AdditionalCount
	}
	for n := uint32(0); n < count; n++ {
		row, err := pickConquestReward(r, l.Grade)
		if err != nil {
			return out, err
		}
		grade := row.Group
		var slots []int
		switch grade {
		case "primeval weapon":
			grade = "primeval"
			slots = []int{11, 12}
		case "primeval accessory":
			grade = "primeval"
			slots = []int{0, 1, 2}
		default:
			for i, slot := range l.Slots {
				if len(slot[grade]) > 0 {
					slots = append(slots, i)
				}
			}
		}
		if origin && n == 0 {
			p, err := orderRandom(r, 10000)
			if err != nil {
				return out, err
			}
			grade = "primeval"
			if p < int64(l.Primer) {
				slots = []int{22, 23, 24}
			} else {
				slots = []int{0, 1, 2, 13}
			}
		}
		i, err := orderRandom(r, int64(len(slots)))
		if err != nil {
			return out, err
		}
		choices := l.Slots[slots[i]][grade]
		if len(choices) == 0 {
			return out, fmt.Errorf("empty road grade %s", grade)
		}
		j, err := orderRandom(r, int64(len(choices)))
		if err != nil {
			return out, err
		}
		id := choices[j]
		if rows := l.Weapons[id]; len(rows) > 0 {
			w, err := pickConquestReward(r, rows)
			if err != nil {
				return out, err
			}
			id = w.Item
		}
		if _, ok := l.Items[id]; !ok {
			return out, fmt.Errorf("no payout for road item %d", id)
		}
		out.Rewards = append(out.Rewards, OrdinaryReward{Item: id, Count: 1})
	}
	extra, err := orderRandom(r, 10000)
	if err != nil {
		return out, err
	}
	if extra < int64(l.ExtraRate) {
		out.Rewards = append(out.Rewards, OrdinaryReward{Item: l.ExtraItem, Count: l.ExtraCount})
	}
	return out, nil
}
