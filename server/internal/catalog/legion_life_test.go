package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestLegionCoinRules(t *testing.T) {
	rows := func(v ...int32) []pvf.Token {
		var cells []pvf.Token
		for _, n := range v {
			cells = append(cells, pvf.Token{Value: n})
		}
		return cells
	}
	for _, tc := range []struct {
		content uint16
		cells   []pvf.Token
	}{
		{101, rows(-1)}, {101, rows(1, 2)}, {102, rows(-1, 2, 1)}, {102, rows(1, 2, 1, 3)},
		{103, rows(3, 2)}, {104, rows(-2, 1)}, {106, rows(-1, 2)}, {106, rows(1, -2)},
		{106, []pvf.Token{{Value: 1}, {Type: 6, Text: "2"}}},
	} {
		if _, err := legionCoinRules(tc.content, 3, tc.cells); err == nil {
			t.Errorf("accepted %d %v", tc.content, tc.cells)
		}
	}
	coins, err := legionCoinRules(102, 2, rows(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	rule := LegionSolo{Content: 102, life: []legionStageLife{{coins: 4}, {coins: 5}}, Missions: []LegionMission{{ID: 7, coins: coins}}}
	if rule.CoinLimit(1, 7) != 0 || rule.CoinLimit(0, 7) != 4 || rule.CoinLimit(0, 1) != 0 || rule.CoinLimit(2, 7) != 0 {
		t.Fatal("wrong explicit zero, dungeon fallback or missing selection")
	}
}

func TestLegionLifeCN(t *testing.T) {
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
	for _, tc := range []struct {
		content   uint16
		wait      string
		coinCards int16
	}{
		{101, "0000", 3}, {102, "00001", 2}, {103, "111", 4}, {104, "1011", 1},
		{105, "000", 0}, {106, "1111", 0}, {107, "010011", 0},
	} {
		base := all[tc.content]
		if len(base.Maps) != len(tc.wait) {
			t.Fatalf("missing stages for %d", tc.content)
		}
		for i, w := range tc.wait {
			stage := byte(i)
			if base.WaitForPhaseRecovery(stage) != (w == '1') {
				t.Errorf("legion %d stage %d incorrect recovery wait", tc.content, stage)
			}
			if tc.content <= 104 {
				for _, m := range base.Missions {
					expected := 0
					if m.ID >= 1 && m.ID <= tc.coinCards && !(tc.content == 102 && i == 1) {
						expected = 2
					}
					if got := base.CoinLimit(stage, m.ID); got != expected {
						t.Errorf("legion %d stage %d card %d coins=%d want %d", tc.content, i, m.ID, got, expected)
					}
				}
				continue
			}
			for d := byte(0); d < 3; d++ {
				if d > 0 && tc.content == 105 {
					break
				}
				selected, ok := base.WithDifficulty(d)
				if !ok {
					t.Fatalf("missing difficulty %d/%d", tc.content, d)
				}
				expected := 0
				if tc.content == 106 && d == 0 {
					expected = 2
				}
				if got := selected.CoinLimit(stage, 0); got != expected {
					t.Errorf("legion %d stage %d difficulty %d coins=%d want %d", tc.content, i, d, got, expected)
				}
			}
		}
		if base.WaitForPhaseRecovery(255) || base.CoinLimit(255, 1) != 0 {
			t.Errorf("invalid stage for %d", tc.content)
		}
	}
}
