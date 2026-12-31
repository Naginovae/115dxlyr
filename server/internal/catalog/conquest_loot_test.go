package catalog

import (
	"fmt"
	"os"
	"reflect"
	"testing"

	"dnflocal/internal/pvf"
)

type conquestRoll int

func (r conquestRoll) NextInt(max int64) (int64, error) {
	switch r {
	case -1:
		return max - 1, nil
	case -2:
		return max, nil
	case -3:
		return 0, fmt.Errorf("random source unavailable")
	}
	return int64(r), nil
}

func TestConquestLootGroupExtents(t *testing.T) {
	cells := func(ns ...int32) []pvf.Token {
		var out []pvf.Token
		for _, n := range ns {
			out = append(out, pvf.Token{Value: n})
		}
		return out
	}
	got, err := conquestGroupIDs(cells(2, 21251, 3, 2, 21291, 3))
	if err != nil || !reflect.DeepEqual(got, []int32{21251, 3, 21291}) {
		t.Fatal(got, err)
	}
	for _, bad := range [][]pvf.Token{nil, cells(0), cells(2, 1), cells(1, -2), cells(1, 1, 1), {{Type: 6, Text: "1"}}} {
		if _, err := conquestGroupIDs(bad); err == nil {
			t.Fatal("invalid group accepted", bad)
		}
	}
}

func TestConquestLootCarrierAndWeightedEmpty(t *testing.T) {
	first := RaidReward{Item: 101, Weight: 5, Count: 1, Kind: "[coat]"}
	last := RaidReward{Item: 102, Weight: 1, Count: 1, Kind: "[ring]"}
	carrier := RaidReward{Weight: 1, Count: 2, draws: []raidRewardDraw{{times: 1, choices: []RaidReward{first, last}}}}
	p := &ConquestLoot{equipment: []RaidReward{first, last}, items: map[uint32]RaidReward{101: first, 102: last},
		boxes: []raidRewardDraw{{times: 1, choices: []RaidReward{{Item: conquestEmptyDraw, Weight: 9, Count: 1}, carrier}}}}
	for r, want := range map[conquestRoll][]OrdinaryReward{0: {{101, 1}, {101, 1}}, -1: {{102, 1}, {102, 1}, {102, 1}, {102, 1}}} {
		got, err := p.Roll(r, false)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(r, got, err)
		}
	}
	for _, r := range []conquestRoll{-2, -3} {
		if got, err := p.Roll(r, true); err == nil || got != nil {
			t.Fatal("accepted invalid random source", got)
		}
	}
}

func TestConquestLootFromCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_CONQUEST_CACHE to the CN conquest script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	routes, err := ImportConquest(a)
	if err != nil {
		t.Error(err)
	}
	pools, err := ImportConquestLoot(a, routes)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint16][2]uint32{24: {140, 60}, 25: {160, 100}, 26: {180, 140}, 31: {180, 180}, 35: {200, 220}, 36: {220, 240}, 37: {260, 280}}
	for content, materials := range want {
		p := pools[content]
		if p == nil {
			t.Errorf("missing pool %d", content)
			continue
		}
		if p.level != 115 || len(p.equipment) != 11 || len(p.normal) != 0 || len(p.matching) != 0 {
			t.Errorf("conquest %d level %d direct %d fixed %d/%d", content, p.level, len(p.equipment), len(p.normal), len(p.matching))
		}
		if p.weapons == nil || p.weapons.jobs[[2]byte{11, 1}] == nil || len(p.weapons.gear) == 0 {
			t.Fatal("missing weapon job data", content)
		}
		for _, prof := range []byte{0, 11, 17, 255} {
			drops, err := p.RollFor(conquestRoll(0), false, routes[content].LootDungeon, prof, 1)
			if err != nil || len(drops) < 5 {
				t.Fatal(content, prof, drops, err)
			}
			weapon, ok := p.weapons.gear[drops[4].Item]
			if !ok {
				t.Fatal("unresolved smart weapon", content, prof, drops[4])
			}
			if prof == 17 && weapon.kind != "anchor" {
				t.Fatal("wrong imperial knight weapon", weapon)
			}
			if prof == 255 && weapon.kind != "ssword" {
				t.Fatal("missing job should retain original draw", weapon)
			}
		}
		for _, matching := range []bool{false, true} {
			for _, r := range []conquestRoll{0, -1} {
				drops, err := p.Roll(r, matching)
				if err != nil || len(drops) < 4 || drops[2] != (OrdinaryReward{10362432, materials[0]}) || drops[3] != (OrdinaryReward{10362429, materials[1]}) {
					t.Fatalf("conquest %d draw %v: %v", content, drops, err)
				}
				for _, d := range drops {
					item, ok := p.Reward(d.Item)
					if !ok || d.Item == 0 || d.Item == conquestEmptyDraw || item.Kind == "[virtual]" || d.Count == 0 || !item.Stackable && d.Count != 1 {
						t.Fatal("invalid grant", content, d, item)
					}
				}
			}
		}
		t.Logf("content=%d level=%d equipment=%d real_items=%d groups=%d", content, p.level, len(p.equipment), len(p.items), len(p.boxes))
	}
	for dungeon, id := range map[uint32]uint32{100004530: 10407669, 100004531: 10407670} {
		drops, err := pools[32].Roll(nil, false, dungeon)
		if err != nil || !reflect.DeepEqual(drops, []OrdinaryReward{{10407666, 70}, {id, 1}, {10407725, 1}}) {
			t.Fatal("wrong challenge prizes", dungeon, drops, err)
		}
	}
	if _, err := pools[32].Roll(nil, false, 100004520); err == nil {
		t.Fatal("accepted weekly dungeon in challenge mode")
	}
}

func TestConquestWeaponDoesNotChangeClass(t *testing.T) {
	job := &conquestJob{tag: "[swordman]", normal: []string{"ssword"}, legacy: []string{"katana"}}
	weapons := &conquestWeapons{gear: map[uint32]conquestWeapon{
		1: {kind: "katana", jobs: []string{"[swordman]"}, rarity: 7, legacy: true},
		2: {kind: "ssword", jobs: []string{"[swordman]"}, rarity: 7, legacy: true},
		3: {kind: "ssword", jobs: []string{"[swordman]"}, rarity: 7},
		4: {kind: "katana", jobs: []string{"[swordman]"}, rarity: 8, legacy: true},
	}}
	rows := []RaidReward{{Item: 1, Weight: 1}, {Item: 2, Weight: 2}, {Item: 3, Weight: 1}, {Item: 4, Weight: 2}}
	for r, id := range map[conquestRoll]uint32{0: 1, -1: 2} {
		got, err := weapons.prefer(r, job, rows[0], rows)
		if err != nil || got.Item != id {
			t.Fatal(got, err)
		}
	}
	if got, err := weapons.prefer(conquestRoll(-3), job, rows[2], rows); err != nil || got.Item != 3 {
		t.Fatal("single category rerolled", got, err)
	}
}
