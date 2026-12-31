package catalog

import (
	"os"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestLegionDifficultyRewards(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	all, err := ImportLegionSolo(a)
	if err != nil {
		t.Fatal(err)
	}
	pools, err := ImportLegionRewards(a, all)
	if err != nil {
		t.Fatal(err)
	}
	if len(pools) != 7 || !slices.Equal(all[106].HPMultiples, []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}) {
		t.Fatal("incomplete legion catalog")
	}
	if pools[104][0].Recipe != 10359599 || len(pools[105]) != 10 || !slices.Equal(all[105].modes[0].extra, []uint32{10362186, 10359599}) {
		t.Fatal("incorrect Forest party rewards")
	}
	for content := uint16(101); content <= 104; content++ {
		rule := all[content]
		if content <= 103 {
			stages := []int{4, 3, 3}[content-101]
			items, err := RollRaidRewards(pools[content], func(uint64) uint64 { return 0 })
			if err != nil || len(items) != stages {
				t.Fatalf("legion %d: missing per-stage basic awards %d/%d (%v)", content, len(items), stages, err)
			}
		}
		for _, mission := range rule.Missions {
			roll := func(n uint64) uint64 { return n - 1 }
			award, ok, err := rule.MissionAward(mission.ID, time.Second, roll)
			if err != nil || !ok || len(award.draws) == 0 {
				t.Fatalf("legion %d operation %d: %v", content, mission.ID, err)
			}
			n := len(pools[content][0].draws)
			rule.OperationAwards = []RaidReward{award}
			resolved := rule.RewardPool(pools[content])
			if len(resolved[0].draws) <= n || len(pools[content][0].draws) != n {
				t.Fatal("shared operation outcome")
			}
			for _, r := range mission.rewards {
				rule.OperationAwards = []RaidReward{r}
				if _, err := RollRaidRewards(rule.RewardPool(pools[content]), roll); err != nil {
					t.Fatalf("recipe %d: %v", r.Recipe, err)
				}
			}
		}
	}
	for _, test := range []struct {
		content uint16
		id      int16
		limit   time.Duration
	}{{101, 4, 6 * time.Minute}, {101, 11, 4 * time.Minute}, {102, 8, 5 * time.Minute}} {
		rule := all[test.content]
		if _, ok, err := rule.MissionAward(test.id, test.limit, func(uint64) uint64 { return 0 }); !ok || err != nil {
			t.Fatal("mission at deadline", err)
		}
		if _, ok, err := rule.MissionAward(test.id, test.limit+time.Millisecond, func(uint64) uint64 { return 0 }); ok || err != nil {
			t.Fatal("mission after deadline", err)
		}
	}
	for id, recipes := range map[uint16][]uint32{
		106: {10404657, 10404658, 10404659},
		107: {10421368, 10421370, 490042148},
	} {
		for difficulty, recipe := range recipes {
			rule, ok := all[id].WithDifficulty(byte(difficulty))
			pool := rule.RewardPool(pools[id])
			if !ok || rule.Reward != recipe || rule.Fame != all[id].Fame || len(pool) != 1 || pool[0].Recipe != recipe {
				t.Fatalf("legion %d difficulty %d: missing %d", id, difficulty, recipe)
			}
			if id == 106 {
				expected := []uint32{10405237 + uint32(difficulty)}
				if difficulty == 2 {
					expected = append(expected, 10422608)
				}
				if !slices.Equal(rule.modes[difficulty].extra, expected) {
					t.Fatalf("unexpected Venus extra awards %v", rule.modes[difficulty].extra)
				}
			}
			for _, roll := range []func(uint64) uint64{func(uint64) uint64 { return 0 }, func(n uint64) uint64 { return n - 1 }} {
				items, err := RollRaidRewards(pool, roll)
				if err != nil || len(items) == 0 {
					t.Fatalf("legion %d difficulty %d: %v, %d items", id, difficulty, err, len(items))
				}
				for _, item := range items {
					if item.Item == 0 || item.Item == recipe || item.Count == 0 {
						t.Fatalf("unresolved %d: item %d x%d", recipe, item.Item, item.Count)
					}
				}
			}
		}
		if _, ok := all[id].WithDifficulty(3); ok {
			t.Fatal("unavailable mode accepted")
		}
	}
}
