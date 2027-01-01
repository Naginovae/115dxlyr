package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type AdventureBookReward567 struct {
	Type      int32
	ID, Count uint32
}
type AdventureBookGroup567 struct {
	ID        uint32
	Need      int
	Items     []uint32
	NoConvert bool
	Rewards   []AdventureBookReward567
}
type AdventureBook567 struct {
	Groups      []AdventureBookGroup567
	Conversions map[uint32]uint32
}
type AdventureBooks567 struct {
	Consume bool
	Books   [2]AdventureBook567
}

func (b AdventureBook567) Resolve(id uint32) (uint32, bool) {
	for _, g := range b.Groups {
		if g.NoConvert {
			for _, v := range g.Items {
				if v == id {
					return id, true
				}
			}
		}
	}
	if v, ok := b.Conversions[id]; ok {
		id = v
	}
	for _, g := range b.Groups {
		for _, v := range g.Items {
			if v == id {
				return id, true
			}
		}
	}
	return 0, false
}
func ImportAdventureBooks567(a *pvf.Archive) (*AdventureBooks567, error) {
	cells, e := a.Tokens(adventureCollectionPath)
	if e != nil {
		return nil, e
	}
	c := &AdventureBooks567{}
	v, ok, e := textOptionalInt(cells, "delete material item")
	if e != nil || !ok || v < 0 || v > 1 {
		return nil, fmt.Errorf("invalid adventure consume rule")
	}
	c.Consume = v == 1
	for i, label := range []string{"monster card collection", "equip item collection"} {
		block, e := textSingleBlock(cells, label)
		if e != nil {
			return nil, e
		}
		groups, e := textBlocks(block, "group")
		if e != nil {
			return nil, e
		}
		b := &c.Books[i]
		b.Conversions = map[uint32]uint32{}
		seen := map[uint32]bool{}
		for _, g := range groups {
			index, ok, e := textOptionalInt(g, "index")
			if e != nil || !ok || index < 0 || seen[uint32(index)] {
				return nil, fmt.Errorf("invalid book group")
			}
			seen[uint32(index)] = true
			need, ok, e := textOptionalInt(g, "need registered item index count")
			if e != nil || !ok || need <= 0 {
				return nil, fmt.Errorf("invalid book threshold")
			}
			list, e := textSingleBlock(g, "need item index")
			if e != nil {
				return nil, e
			}
			ints, e := textBlockInts(list)
			if e != nil || int(need) > len(ints) {
				return nil, fmt.Errorf("invalid book items")
			}
			x := AdventureBookGroup567{ID: uint32(index), Need: int(need)}
			ids := map[uint32]bool{}
			for _, n := range ints {
				if n <= 0 || ids[uint32(n)] {
					return nil, fmt.Errorf("duplicate book item")
				}
				ids[uint32(n)] = true
				x.Items = append(x.Items, uint32(n))
			}
			for _, v := range g {
				if v.Type == 3 && v.Text == "[not convert item index]" {
					x.NoConvert = true
				}
			}
			rewards, e := textSingleBlock(g, "rewards")
			if e != nil {
				return nil, e
			}
			ints, e = textBlockInts(rewards)
			if e != nil {
				return nil, e
			}
			for len(ints) > 0 {
				k := ints[0]
				ints = ints[1:]
				n := 2
				if k == 2 {
					n = 1
				}
				if (k < 0 || k > 2) || len(ints) < n || ints[0] < 0 {
					return nil, fmt.Errorf("invalid book reward")
				}
				r := AdventureBookReward567{Type: k, ID: uint32(ints[0]), Count: 1}
				if n == 2 {
					if ints[1] < 0 {
						return nil, fmt.Errorf("invalid book count")
					}
					r.Count = uint32(ints[1])
				}
				if k == 0 && (r.ID == 0 || r.Count == 0) {
					return nil, fmt.Errorf("empty book award")
				}
				x.Rewards = append(x.Rewards, r)
				ints = ints[n:]
			}
			b.Groups = append(b.Groups, x)
		}
		list, e := textSingleBlock(block, "forced convert table")
		if e != nil {
			return nil, e
		}
		pairs, e := textBlockInts(list)
		if e != nil || len(pairs)%2 != 0 {
			return nil, fmt.Errorf("invalid book conversions")
		}
		for j := 0; j < len(pairs); j += 2 {
			x, y := pairs[j], pairs[j+1]
			if x <= 0 || y <= 0 || b.Conversions[uint32(x)] != 0 {
				return nil, fmt.Errorf("duplicate book conversion")
			}
			if _, ok := b.Resolve(uint32(y)); !ok {
				return nil, fmt.Errorf("unknown conversion target")
			}
			b.Conversions[uint32(x)] = uint32(y)
		}
	}
	return c, nil
}
