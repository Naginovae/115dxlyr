package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestRaidRewardRoll(t *testing.T) {
	pool := []RaidReward{
		{Group: "party_card", Recipe: 10, Weight: 5, draws: []raidRewardDraw{
			{times: 2, choices: []RaidReward{
				{Weight: 9, Count: 1}, // weighted no-drop
				{Item: 123, Weight: 1, Stackable: true, Count: 20},
			}},
		}},
		{Group: "squad_item", Recipe: 11, Weight: 5, draws: []raidRewardDraw{
			{times: 1, choices: []RaidReward{{Weight: 1, Count: 2, draws: []raidRewardDraw{
				{times: 1, choices: []RaidReward{{Item: 234, Weight: 2}, {Item: 345, Weight: 5}}},
			}}}},
		}},
	}
	// Two independent item draws from one virtual group. The first party
	// draw lands on the last ticket of the empty range.
	tickets := [][2]uint64{{5, 0}, {10, 8}, {10, 9}, {5, 4}, {1, 0}, {7, 1}, {7, 2}}
	items, err := RollRaidRewards(pool, func(n uint64) uint64 {
		if len(tickets) == 0 || tickets[0][0] != n {
			t.Fatalf("unexpected draw, bound %d tickets %v", n, tickets)
		}
		ticket := tickets[0][1]
		tickets = tickets[1:]
		return ticket
	})
	if err != nil || len(tickets) != 0 || len(items) != 3 || items[0].Item != 123 || items[0].Count != 20 || items[0].Recipe != 10 ||
		items[1].Item != 234 || items[2].Item != 345 || items[2].Count != 1 || items[2].Recipe != 11 {
		t.Fatalf("items %+v tickets %v err %v", items, tickets, err)
	}
	for _, bad := range []func(uint64) uint64{nil, func(n uint64) uint64 { return n }} {
		if rewards, err := RollRaidRewards(pool, bad); err == nil || rewards != nil {
			t.Fatal("accepted invalid random source")
		}
	}
	if _, err := ImportRaidRewards(nil); err == nil {
		t.Fatal("accepted missing source")
	}
}

func TestRaidRewardsFromCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	pools, err := ImportRaidRewards(a)
	if err != nil {
		t.Fatal(err)
	}
	hard, err := ImportMistHardRewards(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(hard) != 10 || hard[0].Recipe != 10403217 || hard[4].Recipe != 10362928 || hard[9].Recipe != 10362936 {
		t.Fatal("wrong Asrahan hard-mode cards")
	}
	for _, card := range hard {
		for _, normal := range pools[11] {
			if card.Recipe == normal.Recipe {
				t.Fatal("mixed normal and hard-mode recipes")
			}
		}
	}
	if items, err := RollRaidRewards(hard, func(uint64) uint64 { return 0 }); err != nil || len(items) == 0 || items[0].Recipe != 10403217 || items[len(items)-1].Recipe != 10362928 {
		t.Fatalf("unexpected Asrahan hard rewards %v, err %v", items, err)
	}
	want := map[byte][3]uint32{
		2: {10, 10000, 10000}, 3: {12, 10000, 10000}, 6: {18, 10000, 10000}, 7: {22, 100000, 10180},
		8: {10, 1000000, 100000}, 11: {11, 1000000, 1000000}, 12: {3, 100000, 1000000},
		13: {8, 1000000, 1000000}, 14: {6, 100000, 1000000}, 15: {5, 100000, 100000},
	}
	if len(pools) != len(want) {
		t.Fatal("unexpected raid count", len(pools))
	}
	for id, expected := range want {
		pool := pools[id]
		stats := [3]uint32{uint32(len(pool))}
		for _, card := range pool {
			if card.Item != 0 || card.Recipe == 0 || len(card.draws) == 0 || card.Weight == 0 {
				t.Fatalf("invalid raid %d reward card %d", id, card.Recipe)
			}
			switch card.Group {
			case "party_card":
				stats[1] += card.Weight
			case "squad_item":
				stats[2] += card.Weight
			default:
				t.Fatal("unexpected raid card category", card.Group)
			}
		}
		if stats != expected {
			t.Errorf("raid %d count/party/squad = %v, want %v", id, stats, expected)
		}
		for _, roll := range []func(uint64) uint64{func(uint64) uint64 { return 0 }, func(n uint64) uint64 { return n - 1 }} {
			items, err := RollRaidRewards(pool, roll)
			if err != nil || len(items) == 0 {
				t.Fatalf("raid %d: %v", id, err)
			}
			for _, item := range items {
				if item.Item == 0 || item.Item == item.Recipe || item.Kind == "[virtual]" || item.Kind == "" || item.Count == 0 || (!item.Stackable && item.Count != 1) {
					t.Fatalf("invalid raid %d reward %+v", id, item)
				}
			}
		}
	}
	for id, expected := range map[byte][][2]uint32{
		13: {{101001149, 3}, {10409360, 90}},
		14: {{101001149, 3}, {100401592, 2}, {10407640, 180}, {10413524, 100}, {10413525, 20}, {10407640, 15}, {10413522, 4}},
		15: {{101001149, 5}, {100401592, 6}, {10424499, 220}, {10424500, 20}, {10424879, 40}, {10362429, 460}, {10424498, 8}},
	} {
		items, err := RollRaidRewards(pools[id], func(uint64) uint64 { return 0 })
		if err != nil {
			t.Fatal(err)
		}
		for _, pair := range expected {
			wantID, remaining := pair[0], pair[1]
			for remaining != 0 {
				if len(items) == 0 || items[0].Item != wantID || items[0].Count == 0 || items[0].Count > remaining {
					t.Fatalf("raid %d expected %d x %d, remaining %v", id, wantID, remaining, items)
				}
				remaining -= items[0].Count
				items = items[1:]
			}
		}
		if len(items) != 0 {
			t.Fatalf("raid %d excess rewards %v", id, items)
		}
	}
	items, err := RollRaidRewards(pools[14], func(n uint64) uint64 { return n - 1 })
	if err != nil || len(items) == 0 {
		t.Fatal("no fallback card", err)
	}
	if last := items[len(items)-1]; last.Item != 10414965 || last.Recipe != 10413529 || !last.Stackable || last.Kind != "[booster]" || last.Count != 1 {
		t.Fatalf("physical booster was replaced: %+v", last)
	}
}
