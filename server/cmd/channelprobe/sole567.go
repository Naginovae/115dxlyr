package main

import (
	"crypto/rand"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
)

func loadSole567(a *pvf.Archive, eq *catalog.PVFEquipmentLookup) (map[uint32]characters.SoleRule567, error) {
	b, e := a.CachedRule("sole-equipment-v1")
	if e != nil {
		return nil, e
	}
	var root []armorySection
	if e = json.Unmarshal(b, &root); e != nil {
		return nil, e
	}
	return parseSoleRules567(root, func(id uint32) (uint16, bool) { x, ok := eq.Item(id); return x.Durability, ok && !x.Stackable })
}
func parseSoleRules567(root []armorySection, lookup func(uint32) (uint16, bool)) (map[uint32]characters.SoleRule567, error) {
	out := map[uint32]characters.SoleRule567{}
	for _, r := range root {
		if r.Name != "infos" {
			continue
		}
		for _, i := range r.Children {
			if i.Name != "info" {
				return nil, fmt.Errorf("invalid sole info")
			}
			rule := characters.SoleRule567{Options: map[uint16]bool{}}
			var id uint32
			for _, f := range i.Children {
				switch f.Name {
				case "item index":
					if len(f.Values) != 1 || json.Unmarshal(f.Values[0], &id) != nil {
						return nil, fmt.Errorf("sole item")
					}
				case "max quality":
					if len(f.Values) != 1 || json.Unmarshal(f.Values[0], &rule.Maximum) != nil {
						return nil, fmt.Errorf("sole max")
					}
				case "quality ability":
					if len(f.Values)%2 != 0 {
						return nil, fmt.Errorf("sole quality table")
					}
					for j := 1; j < len(f.Values); j += 2 {
						var fame uint32
						if json.Unmarshal(f.Values[j], &fame) != nil {
							return nil, fmt.Errorf("sole fame")
						}
						rule.Fame = append(rule.Fame, fame)
					}
				case "quality need materials", "create need materials":
					groups := map[int32]map[uint32]uint32{}
					for _, g := range f.Children {
						var k int32
						if g.Name != "group" || len(g.Values) < 3 || len(g.Values)%2 != 1 || json.Unmarshal(g.Values[0], &k) != nil || k < 0 || groups[k] != nil {
							return nil, fmt.Errorf("sole group")
						}
						m := map[uint32]uint32{}
						for j := 1; j < len(g.Values); j += 2 {
							var t, q uint32
							if json.Unmarshal(g.Values[j], &t) != nil || json.Unmarshal(g.Values[j+1], &q) != nil || q == 0 || q > ^uint32(0)-m[t] {
								return nil, fmt.Errorf("sole material")
							}
							m[t] += q
						}
						groups[k] = m
					}
					if f.Name == "quality need materials" {
						rule.Quality = groups
					} else {
						rule.Create = groups
					}
				case "selectable option info":
					for _, g := range f.Children {
						if g.Name != "option list" {
							continue
						}
						if len(g.Values)%5 != 0 {
							return nil, fmt.Errorf("sole options")
						}
						for j := 0; j < len(g.Values); j += 5 {
							var opt uint16
							if json.Unmarshal(g.Values[j], &opt) != nil || opt == 0 {
								return nil, fmt.Errorf("sole option")
							}
							rule.Options[opt] = true
						}
					}
				}
			}
			d, ok := lookup(id)
			if !ok || id == 0 || rule.Maximum == 0 || len(rule.Fame) != int(rule.Maximum)+1 || len(rule.Create) == 0 || len(rule.Quality) == 0 || out[id].Maximum != 0 {
				return nil, fmt.Errorf("invalid complete sole recipe %d", id)
			}
			rule.Durability = d
			out[id] = rule
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("missing sole recipes")
	}
	return out, nil
}

func solePrecisionGain567() byte {
	n, e := rand.Int(rand.Reader, big.NewInt(16))
	if e != nil {
		return 0
	}
	return byte(n.Int64() + 5)
}

var soleFameRules567 map[uint32]characters.SoleRule567

func soleWornFame567(it characters.Item) uint32 {
	if it.Space != 3 || len(it.State) != 212 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template {
		return 0
	}
	rule, ok := soleFameRules567[it.Template]
	if !ok || len(rule.Fame) != int(rule.Maximum)+1 {
		return 0
	}
	return rule.Fame[min(it.State[203], rule.Maximum)]
}
