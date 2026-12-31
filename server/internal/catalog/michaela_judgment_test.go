package catalog

import (
	"errors"
	"maps"
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func openJudgmentCache(t *testing.T) *pvf.Archive {
	t.Helper()
	path := os.Getenv("DNF_TEST_565_CACHE")
	if path == "" {
		t.Skip("requires the 56.5.15 CN gameplay cache")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func TestJudgmentGameplay(t *testing.T) {
	a := openJudgmentCache(t)
	j, err := ImportMichaelaJudgment(a)
	if err != nil {
		t.Fatal(err)
	}
	if j.Channel != 121 || j.MinimumFame != 98455 || j.MinimumMembers != 1 || j.MaxParties != 3 || j.WeeklyClears != 1 || j.WeeklyRewards != 1 || j.Home != 100005122 || j.Field != 100005125 || j.CoinLimit != 6 || j.MinimumClears != 2 {
		t.Fatal("unexpected judgment admission")
	}
	if j.SymbolIDs["[JUDGMENT TARGET RING]"] != 853 || j.InitialSymbols["[JUDGMENT TARGET RING]"] != 3 || j.Objects["2P_TRUTH_PIERCER"].StateSymbol != 805 {
		t.Fatal("unresolved status symbols")
	}
	if len(j.Dungeons) != 22 || len(j.Objects) != 18 || len(j.Locations) != 31 || !slices.Equal(j.Unindexed, []uint32{100005160, 100005161}) ||
		j.PhasePresets != [3]uint32{10, 20, 30} || j.FinalSeconds != 14 || !slices.Equal(j.Intervals, []uint32{195, 195, 195}) ||
		j.RetrySeconds[100005144] != 360 || j.RetryGroups[100005144] != j.RetryGroups[100005156] || j.BuffLimits["InnerJudgeDamageUp"] != 4 {
		t.Fatal("judgment board mismatch")
	}
	if _, ok := a.FindFile(judgmentBalance); ok {
		if len(j.BossHP) != 18 || j.BossHP[109019379][0] != 3.14 || j.BossHP[109019381][1] != 1.8 {
			t.Fatal("unexpected boss balance")
		}
	} else if j.BossHP != nil {
		t.Fatal("inferred boss multipliers from a different difficulty")
	}
	rooms, actors := 0, 0
	for _, d := range j.Dungeons {
		if d.MinimumLevel != 115 || d.MinimumFame != 98455 || !d.NoFatigue || d.Basis != 145 {
			t.Fatal("invalid stage", d.ID)
		}
		rooms += len(d.Rooms)
		for _, r := range d.Rooms {
			actors += len(r.Monsters)
		}
	}
	if rooms != 115 || actors != 72 || j.Dungeons[100005144].Start != [2]byte{1, 0} || len(j.Dungeons[100005157].Rooms) != 11 {
		t.Fatal("stage data", rooms, actors)
	}
	if len(j.Cards) != 6 || j.Bidding.Recipe != 490043761 || j.BiddingRate != 10000 || len(j.Bidding.draws) == 0 {
		t.Fatal("invalid cards/auction")
	}
	for i, want := range []uint32{490043760, 490043812, 490043813, 490043814, 490043815, 490043816} {
		if j.Cards[i].Recipe != want || len(j.Cards[i].draws) == 0 {
			t.Fatalf("missing judgment card %d", want)
		}
	}
	for _, roll := range []func(uint64) uint64{func(uint64) uint64 { return 0 }, func(n uint64) uint64 { return n - 1 }} {
		items, err := RollRaidRewards(j.Cards, roll)
		if err != nil || len(items) == 0 {
			t.Fatal(items, err)
		}
		for _, item := range items {
			if item.Item <= 1 || item.Count == 0 || item.Kind == "[virtual]" || item.Group == "bidding_item" {
				t.Fatal("invalid settlement", item)
			}
		}
	}
	t.Log("dungeons", len(j.Dungeons), "rooms", rooms, "actors", actors, "objects", len(j.Objects), "locations", len(j.Locations), "cards", len(j.Cards), "hp", len(j.BossHP))
	t.Run("placement", func(t *testing.T) { testJudgmentPlacement(t, j) })
	t.Run("special", func(t *testing.T) { testJudgmentSpecial(t, j) })
}

func testJudgmentSpecial(t *testing.T, j *MichaelaJudgment) {
	if len(j.Special) != 2 || j.Special[0].Weight != 99600 || j.Special[0].Recipe != 0 ||
		j.Special[1].Weight != 400 || j.Special[1].Recipe != 10425308 {
		t.Fatal("wrong independent judgment bonus table")
	}
	ordinaryCalls := 0
	base, err := RollRaidRewards(j.Cards, func(uint64) uint64 { ordinaryCalls++; return 0 })
	if err != nil || len(base) == 0 {
		t.Fatal("missing ordinary rewards", err)
	}
	for _, ticket := range []uint64{0, 99599, 99600, 99999, 100000} {
		calls := 0
		items, err := j.RollRewards(func(n uint64) uint64 {
			calls++
			if calls == ordinaryCalls+1 {
				if n != 100000 {
					t.Fatal("wrong bonus denominator", n)
				}
				return ticket
			}
			return 0
		})
		if ticket >= 100000 {
			if err == nil || items != nil {
				t.Fatal("returned partial rewards after invalid special roll")
			}
			continue
		}
		if err != nil || len(items) < len(base) {
			t.Fatal(ticket, err)
		}
		for n, want := range base {
			got := items[n]
			if got.Item != want.Item || got.Count != want.Count || got.Group != want.Group ||
				got.Recipe != want.Recipe || got.Group == "bidding_item" {
				t.Fatal("bonus interfered with cards", ticket, n)
			}
		}
		if ticket < 99600 {
			if calls != ordinaryCalls+1 || len(items) != len(base) {
				t.Fatal("empty draw paid out", ticket)
			}
			continue
		}
		if len(items) != len(base)+1 || calls != ordinaryCalls+2 {
			t.Fatal("missing or duplicate bonus", ticket)
		}
		pick := items[len(base)]
		if pick.Group != "special_item" || pick.Recipe != 10425308 || pick.Item != 10421342 ||
			pick.Count != 1 || !pick.Stackable || pick.Kind != "[booster selection]" {
			t.Fatal("unresolved special recipe", pick)
		}
	}
	incomplete := *j
	incomplete.Special = slices.Clone(j.Special)
	incomplete.Special[1].draws = nil
	if items, err := incomplete.RollRewards(func(n uint64) uint64 { return n - 1 }); err == nil || items != nil {
		t.Fatal("paid from a missing special recipe")
	}
}

type judgmentRNG int

func (r judgmentRNG) NextInt(n int64) (int64, error) {
	switch r {
	case -1:
		return 0, errors.New("stop")
	case 0:
		return 0, nil
	case 1:
		return n - 1, nil
	default:
		return n, nil
	}
}

func testJudgmentPlacement(t *testing.T, j *MichaelaJudgment) {
	t.Helper()
	first, err := j.Layout(judgmentRNG(0))
	if err != nil || len(first) != 17 {
		t.Fatalf("initial layout %v %v", first, err)
	}
	second, err := j.Layout(judgmentRNG(1))
	if err != nil || len(second) != 17 || slices.Equal(first, second) {
		t.Fatalf("second layout %v %v", second, err)
	}
	again, err := j.Layout(judgmentRNG(0))
	if err != nil || !slices.Equal(first, again) {
		t.Fatal("unstable assignments", err)
	}
	for _, layout := range [][]MichaelaJudgmentPlacement{first, second} {
		used := map[uint32]bool{}
		locs := map[[2]uint32]bool{}
		group := [3]map[string]uint32{{}, {}, {}}
		for _, p := range layout {
			key := [2]uint32{p.Phase, p.Location}
			if used[p.ObjectID] || locs[key] || p.Boss == 0 || p.Locked != (p.Name == "1P_INNER_MICHAELA") {
				t.Fatal("bad placement", p)
			}
			used[p.ObjectID], locs[key] = true, true
			if p.Ring >= 0 {
				if p.Phase != 1 || p.Preset != 10 || !slices.Contains(j.Rings[p.Ring].Locations, p.Location) || !slices.Contains(j.Candidates[p.Category], p.Name) {
					t.Fatal("wrong ring", p)
				}
				group[p.Ring][p.Category]++
				continue
			}
			switch p.ObjectID {
			case 601:
				if p.Preset != 10 || p.Location != 2 || p.Dungeon != 100005144 || p.LockedHP != 5000 {
					t.Fatal(p)
				}
			case 606:
				if p.Preset != 10 || p.Location != 100 || p.Dungeon != 100005159 || p.LockedHP != 5000 {
					t.Fatal(p)
				}
			case 701:
				if p.Preset != 20 || p.Location != 2 || p.Dungeon != 100005157 || p.LockedHP != 100 {
					t.Fatal(p)
				}
			case 801:
				if p.Preset != 30 || p.Location != 300 || p.Dungeon != 100005158 || p.Boss != 109019288 {
					t.Fatal(p)
				}
			default:
				t.Fatal(p)
			}
		}
		for i, counts := range group {
			if !maps.Equal(counts, j.Rings[i].Counts) {
				t.Fatal("category counts", i, counts)
			}
		}
	}
	reject := func(r OrdinaryRandom) {
		t.Helper()
		if v, err := j.Layout(r); err == nil || v != nil {
			t.Fatal("returned partial or invalid layout", v)
		}
	}
	reject(nil)
	reject(judgmentRNG(-1))
	reject(judgmentRNG(2))
	v := j.Candidates["BOSS"]
	original := v[0]
	v[0] = v[1]
	reject(judgmentRNG(0))
	v[0] = original
	v2 := j.Rings[0].Locations
	before := v2[0]
	v2[0] = j.Rings[1].Locations[0]
	reject(judgmentRNG(1))
	v2[0] = before
	delete(j.Presets[10], 100)
	reject(judgmentRNG(0))
	j.Presets[10][100] = "1P_INNER_MICHAELA"
	o := j.Objects["1P_APOSTLE_MICHAELA"]
	o.LockedHP = 1
	j.Objects["1P_APOSTLE_MICHAELA"] = o
	reject(judgmentRNG(0))
}

func TestJudgmentSymbolChecks(t *testing.T) {
	var j MichaelaJudgment
	id := func(n float64) pvf.CompiledCell { return pvf.CompiledCell{Type: 4, Number: n} }
	key := func(v string) pvf.CompiledCell { return pvf.CompiledCell{Type: 1, Text: v} }
	for _, cells := range [][]pvf.CompiledCell{
		{id(1)}, {id(0), key("x")}, {id(1), key("x"), id(1), key("y")},
		{id(2), key("x"), id(3), key("x")}, {id(1.5), key("x")},
	} {
		if err := j.readSymbols(judgmentRows{-1: {{Name: "[SYMBOL]", Cells: cells}}}); err == nil {
			t.Fatal("invalid judgment symbols accepted", cells)
		}
	}
	if _, err := j.Layout(judgmentRNG(0)); err == nil {
		t.Fatal("empty layout accepted")
	}
}

func TestJudgmentRequiresOriginal(t *testing.T) {
	if j, err := ImportMichaelaJudgment(nil); err == nil || j != nil {
		t.Fatal("missing cache accepted")
	}
	path := os.Getenv("DNF_TEST_CTP_CACHE")
	if path == "" {
		return
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if j, err := ImportMichaelaJudgment(a); err == nil || j != nil {
		t.Fatal("old board mistaken for judgment")
	}
}
