package catalog

import (
	"dnflocal/internal/pvf"
	"embed"
	"encoding/json"
	"fmt"
)

const Arbitrator567ID uint32 = 100003305
const Arbitrator567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

//go:embed arbitrator567/source.json
var arb567FS embed.FS

type ArbitratorPass567 struct {
	Item       uint32
	Free       bool
	SourceHash string
}
type ArbitratorReward567 struct {
	Group, Item, Weight uint32
	Stackable           bool
	Kind                string
	Rarity, Level       uint32
	Durability          uint16
	StackLimit          uint32
	Growth              bool
	SourceHash          string
	Options             [4]uint16
}
type Arbitrator567 struct {
	Stones                                                                                                                    []uint32
	Passes                                                                                                                    []ArbitratorPass567
	Rewards                                                                                                                   []ArbitratorReward567
	Worlds                                                                                                                    []uint32
	Fame, StoneCost, Fatigue, MinimumFatigue, Quest, GaugeGuide, GaugeMax, GaugeBase, SafetyMax, SafetyMinGain, SafetyMaxGain uint32
	GaugeGains                                                                                                                []uint32
	Discounts                                                                                                                 map[string]uint32
	LocalEquipmentPercent, LocalMaterialPercent                                                                               uint32
	SafetyRecipe                                                                                                              [3]uint32
	Mazes                                                                                                                     [4]Dungeon
}

// Current client contains both world directory entries. Keep the old minimum
// level 110, current basis 140, 72 stones and zero discounts; never repurpose
// these entitlement records for the new level-115 Order abyss.
func ImportArbitrator567(a *pvf.Archive) (*Arbitrator567, error) {
	if a == nil || a.Snapshot().Checksum != Arbitrator567Source {
		return nil, fmt.Errorf("arbitrator requires matching 56.7.15 source")
	}
	idx, e := loadRaidStartIndex(a)
	if e != nil {
		return nil, e
	}
	raw, e := arb567FS.ReadFile("arbitrator567/source.json")
	if e != nil {
		return nil, e
	}
	r := new(Arbitrator567)
	if e = json.Unmarshal(raw, r); e != nil {
		return nil, e
	}
	read := func(file, path string) (Script, error) {
		return exactNativeSupplement567(a, path)
	}
	dgn, e := read("arbitrator.dgn.json", idx.dungeons[Arbitrator567ID])
	if e != nil {
		return nil, e
	}
	if conquestValue(dgn.Cells, "minimum required level") != 110 || conquestValue(dgn.Cells, "basis level") != 140 || r.StoneCost != 72 || r.Fatigue != 12 || r.MinimumFatigue != 1 || r.Fame != 18774 || r.Quest != 21237 || len(r.Discounts) != 0 {
		return nil, fmt.Errorf("arbitrator source rules mismatch")
	}
	for i := range r.Mazes {
		d := Dungeon{ID: Arbitrator567ID, Source: dgn, MazeIndex: byte(i), MinimumLevel: 110, MinimumFame: r.Fame, EntryFatigue: uint16(r.Fatigue), MinimumFatigue: uint16(r.MinimumFatigue), FatigueStartOnly: true, NoExperience: true, ExcludeGoldDrop: true, Basis: 140, Start: [2]byte{0, 0}, Boss: [2]byte{1, 0}, ClearMap: 100008762 + uint32(i)}
		for j, id := range []uint32{100008761, d.ClearMap} {
			s, e := read(fmt.Sprintf("%d.map.json", id), idx.maps[id])
			if e != nil {
				return nil, e
			}
			m, e := projectMonsters(s, 140)
			if e != nil {
				return nil, e
			}
			room := Room{ID: id, X: byte(j), Source: s, Monsters: m}
			if j == 1 {
				if len(m) != 20 {
					return nil, fmt.Errorf("arb static monster count %d", len(m))
				}
				for k, template := range []uint32{[]uint32{109015605, 109015606, 109015681, 109015791}[i], 109016039} {
					if idx.monsters[template] == "" {
						return nil, fmt.Errorf("arb unindexed wave actor %d", template)
					}
					room.Monsters = append(room.Monsters, Monster{Template: template, Level: 140, Row: uint32(len(room.Monsters)), Rank: 0, Team: 100, HellOrder: uint16(k + 1)})
				}
				room.BossFocusRows = []uint32{uint32(len(room.Monsters) - 1)}
			}
			d.Rooms = append(d.Rooms, room)
		}
		r.Mazes[i] = d
	}
	return r, nil
}
