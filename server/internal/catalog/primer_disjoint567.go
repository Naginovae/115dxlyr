package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const primerPiecePath567 = "etc/115lvability2/primercollection.cos"

type PrimerCraftCost567 struct{ ID, Count uint32 }
type PrimerCraftRecipe567 struct {
	Piece, Output, Required uint32
	Routes                  map[uint32][]PrimerCraftCost567
}
type PrimerPieces567 struct {
	ByItem  map[uint32]uint32
	Common  map[uint32]uint32
	Rarity  map[int64]uint32
	Maximum uint32
	Recipes map[uint32]PrimerCraftRecipe567
}

func ImportPrimerPieces567(a *pvf.Archive) (*PrimerPieces567, error) {
	c, e := a.Tokens(primerPiecePath567)
	if e != nil {
		return nil, e
	}
	p := &PrimerPieces567{ByItem: map[uint32]uint32{}, Common: map[uint32]uint32{}, Rarity: map[int64]uint32{}}
	p.Recipes = map[uint32]PrimerCraftRecipe567{}
	craft, e := textSingleBlock(c, "item crafting")
	if e != nil {
		return nil, e
	}
	rarities, e := textBlocks(craft, "rarity")
	if e != nil || len(rarities) != 2 {
		return nil, fmt.Errorf("invalid primer craft rarities")
	}
	type gradeCraft struct {
		need   uint32
		routes map[uint32][]PrimerCraftCost567
	}
	crafts := map[string]gradeCraft{}
	for _, g := range rarities {
		if len(g) == 0 || (g[0].Text != "epic" && g[0].Text != "primeval") {
			return nil, fmt.Errorf("invalid primer craft grade")
		}
		need, ok, e := textOptionalInt(g, "required piece")
		if e != nil || !ok || need <= 0 {
			return nil, fmt.Errorf("invalid craft threshold")
		}
		required, e := textSingleBlock(g, "required item")
		if e != nil {
			return nil, e
		}
		groups, e := textBlocks(required, "group")
		if e != nil || len(groups) != 2 {
			return nil, fmt.Errorf("invalid primer craft alternatives")
		}
		gc := gradeCraft{need: uint32(need), routes: map[uint32][]PrimerCraftCost567{}}
		for _, row := range groups {
			v, e := textBlockInts(row)
			if e != nil || len(v) < 3 || len(v)%2 != 1 || v[0] <= 0 {
				return nil, fmt.Errorf("invalid craft cost row")
			}
			route := uint32(v[0])
			if gc.routes[route] != nil {
				return nil, fmt.Errorf("duplicate craft route")
			}
			for i := 1; i < len(v); i += 2 {
				if v[i] < 0 || v[i+1] <= 0 {
					return nil, fmt.Errorf("invalid craft material")
				}
				gc.routes[route] = append(gc.routes[route], PrimerCraftCost567{uint32(v[i]), uint32(v[i+1])})
			}
		}
		crafts[g[0].Text] = gc
	}

	n, ok, e := textOptionalInt(c, "max piece")
	if e != nil || !ok || n <= 0 {
		return nil, fmt.Errorf("invalid primer piece maximum")
	}
	p.Maximum = uint32(n)
	rates, e := textSingleBlock(c, "primer disjoint")
	if e != nil || len(rates) != 8 {
		return nil, fmt.Errorf("invalid primer disjoint grades")
	}
	names := map[string]int64{"unique": 3, "legendary": 6, "epic": 4, "primeval": 8}
	for i := 0; i < len(rates); i += 2 {
		r, ok := names[rates[i].Text]
		if !ok || rates[i+1].Type != 0 || rates[i+1].Value <= 0 || p.Rarity[r] != 0 {
			return nil, fmt.Errorf("invalid primer grade")
		}
		p.Rarity[r] = uint32(rates[i+1].Value)
	}
	common, e := textSingleBlock(c, "common primer disjoint")
	if e != nil {
		return nil, e
	}
	values, e := textBlockInts(common)
	if e != nil || len(values)%2 != 0 {
		return nil, fmt.Errorf("invalid common primer")
	}
	for i := 0; i < len(values); i += 2 {
		x, y := values[i], values[i+1]
		if x <= 0 || y <= 0 || p.Common[uint32(x)] != 0 {
			return nil, fmt.Errorf("invalid common primer reward")
		}
		p.Common[uint32(x)] = uint32(y)
	}
	// The document contains nested crafting [group] blocks. Only the
	// top-level groups with [piece index] are actual primer identities.
	for i := 0; i < len(c); i++ {
		if c[i].Type != 3 || c[i].Text != "[piece index]" {
			continue
		}
		if i+1 >= len(c) || c[i+1].Type != 0 || c[i+1].Value < 10415214 || c[i+1].Value > 10415226 {
			return nil, fmt.Errorf("unknown primer piece")
		}
		piece := uint32(c[i+1].Value)
		end := i + 2
		for end < len(c) && c[end].Text != "[/group]" {
			end++
		}
		if end == len(c) {
			return nil, fmt.Errorf("unterminated primer group")
		}
		list, e := textSingleBlock(c[i+2:end], "item list")
		if e != nil {
			return nil, e
		}
		ids, e := textBlockInts(list)
		if e != nil {
			return nil, e
		}
		for _, id := range ids {
			if id <= 0 || p.ByItem[uint32(id)] != 0 {
				return nil, fmt.Errorf("duplicate primer")
			}
			p.ByItem[uint32(id)] = piece
		}

		if piece != 10415214 {
			out, e := textSingleBlock(c[i+2:end], "item crafting index")
			if e != nil {
				return nil, e
			}
			outputs, e := textBlockInts(out)
			if e != nil || len(outputs) != 2 {
				return nil, fmt.Errorf("missing primer craft outputs")
			}
			for j, id := range outputs {
				grade := []string{"epic", "primeval"}[j]
				g := crafts[grade]
				if id <= 0 || p.ByItem[uint32(id)] != piece || g.need == 0 || p.Recipes[uint32(id)].Output != 0 {
					return nil, fmt.Errorf("invalid primer craft output")
				}
				p.Recipes[uint32(id)] = PrimerCraftRecipe567{Piece: piece, Output: uint32(id), Required: g.need, Routes: g.routes}
			}
		}
	}
	if len(p.ByItem) != len(p.Common)+48 || len(p.Rarity) != 4 || len(p.Recipes) != 24 {
		return nil, fmt.Errorf("incomplete primer catalog")
	}
	for id := range p.Common {
		if p.ByItem[id] != 10415214 {
			return nil, fmt.Errorf("common primer mismatch")
		}
	}
	return p, nil
}
func (p *PrimerPieces567) Reward(item Item, rarity int64) (DisjointReward, bool, error) {
	if p == nil {
		return DisjointReward{}, false, nil
	}
	id, ok := p.ByItem[item.ID]
	if !ok {
		return DisjointReward{}, false, nil
	}
	if item.Kind != "[primer]" || item.MinimumLevel != 115 {
		return DisjointReward{}, false, fmt.Errorf("invalid primer source")
	}
	n := p.Rarity[rarity]
	if id == 10415214 {
		n = p.Common[item.ID]
	}
	if n == 0 {
		return DisjointReward{}, false, fmt.Errorf("missing primer grade reward")
	}
	return DisjointReward{Template: id, Count: n}, true, nil
}
