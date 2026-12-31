package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestRaidDifficultyRewardsFromCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	pools, err := ImportRaidDifficultyRewards(a)
	if err != nil {
		t.Fatal(err)
	}
	// Total rows and endpoint recipes from each final [clear reward item].
	// Single, matching and heroes can share the same last squad card while
	// selecting an entirely different party card.
	want := map[byte]map[string][3]uint32{
		2:  {"normal": {10, 490037547, 10306759}, "single": {11, 490037550, 10309168}},
		3:  {"normal": {12, 490037543, 10308713}, "single": {12, 490037539, 10309351}},
		6:  {"normal": {18, 490037553, 10316098}, "hard": {19, 490037553, 490018243}, "single": {19, 490037558, 10316437}, "apc": {19, 490037560, 10316909}},
		7:  {"normal": {22, 490037564, 490024595}, "single": {20, 490037570, 490024599}, "apc": {20, 490037573, 490024597}},
		8:  {"normal": {10, 10337792, 10355176}, "hard": {15, 10342638, 10355179}},
		11: {"normal": {11, 10403221, 10361640}, "hard": {10, 10403217, 10362936}},
		12: {"normal": {3, 10406848, 10407068}, "hard": {3, 10406848, 10407070}, "single": {4, 10406846, 10406855}, "match": {4, 10406847, 10406855}},
		13: {"normal": {8, 10409364, 10410707}},
		14: {"normal": {6, 10413521, 10413529}, "hard": {6, 10417573, 10413529}, "single": {4, 10413958, 10414733}, "match": {4, 10413959, 10414733}, "heroes": {6, 490041318, 10413529}},
		15: {"normal": {5, 10425294, 10425309}, "hard": {6, 10425297, 10425310}, "single": {4, 10425295, 10425304}, "match": {4, 10425296, 10425304}},
	}
	if len(pools) != len(want) {
		t.Fatalf("unexpected raid count %d", len(pools))
	}
	totalModes, totalCards := 0, 0
	for id, modes := range want {
		if len(pools[id]) != len(modes) {
			t.Fatalf("raid %d has %d modes, want %d", id, len(pools[id]), len(modes))
		}
		for mode, spec := range modes {
			pool := pools[id][mode]
			if uint32(len(pool)) != spec[0] || pool[0].Recipe != spec[1] || pool[len(pool)-1].Recipe != spec[2] {
				t.Fatalf("raid %d %s wrong card table, expected %v", id, mode, spec)
			}
			totalModes++
			for _, card := range pool {
				if card.Weight == 0 || card.Group != "party_card" && card.Group != "squad_item" {
					t.Fatalf("raid %d %s invalid card group %q weight %d", id, mode, card.Group, card.Weight)
				}
				totalCards++
				for _, roll := range []func(uint64) uint64{func(uint64) uint64 { return 0 }, func(n uint64) uint64 { return n - 1 }} {
					items, err := RollRaidRewards([]RaidReward{card}, roll)
					if err != nil {
						t.Fatalf("raid %d %s recipe %d: %v", id, mode, card.Recipe, err)
					}
					for _, item := range items {
						if item.Item <= 1 || item.Kind == "" || item.Kind == "[virtual]" || item.Count == 0 || item.Recipe != card.Recipe || !item.Stackable && item.Count != 1 {
							t.Fatalf("raid %d %s invalid physical reward %+v", id, mode, item)
						}
					}
				}
			}
		}
	}
	t.Logf("validated %d modes and %d cards", totalModes, totalCards)
	// Diregie heroes and hard use the same squad table. Their guaranteed
	// materials differ in the party recipe even when the roll is identical.
	for mode, want := range map[string][2]uint32{"normal": {100, 20}, "hard": {120, 40}, "heroes": {80, 80}} {
		items, err := RollRaidRewards(pools[14][mode], func(uint64) uint64 { return 0 })
		if err != nil {
			t.Fatal(err)
		}
		var got [2]uint32
		for _, item := range items {
			if item.Group == "party_card" && (item.Item == 10413524 || item.Item == 10413525) {
				got[item.Item-10413524] += item.Count
			}
		}
		if got != want {
			t.Errorf("Diregie %s guaranteed materials %v, want %v", mode, got, want)
		}
	}
}

func TestRaidDifficultyRejectsMissingMode(t *testing.T) {
	if pools, err := ImportRaidDifficultyRewards(nil); err == nil || pools != nil {
		t.Fatal("missing source accepted")
	}
	idx := raidRewardIndex{}
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	mode := func(s string) pvf.Token { return pvf.Token{Type: 6, Text: s} }
	tokens := []pvf.Token{tag("[phase difficulty]"), mode("normal"), tag("[/phase difficulty]"),
		tag("[phase difficulty]"), mode("hard"), tag("[/phase difficulty]")}
	for _, name := range []string{"apc", "match", "heroes", "unknown"} {
		if _, err := idx.modeCards(15, tokens, name); err == nil {
			t.Fatalf("absent difficulty %s accepted", name)
		}
	}
	tokens = append(tokens, tokens...)
	if _, err := idx.modeCards(15, tokens, "hard"); err == nil {
		t.Fatal("duplicate hard difficulty accepted")
	}
}
