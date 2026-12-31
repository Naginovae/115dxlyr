package catalog

import (
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

type primevalRoll int64

func (r primevalRoll) NextInt(limit int64) (int64, error) { return int64(r), nil }

func TestPrimevalRoadGatePools(t *testing.T) {
	var p PrimevalRoadDungeon
	if _, err := p.RollMaze(nil, false); err == nil {
		t.Fatal("empty maze pool accepted")
	}
	for i, w := range []uint32{80, 10, 10, 80, 10, 10} {
		p.Mazes = append(p.Mazes, Dungeon{MazeIndex: byte(i), MazeWeight: w})
	}
	for gate, origin := range []bool{false, true} {
		counts := [6]int{}
		for n := 0; n < 100; n++ {
			d, err := p.RollMaze(primevalRoll(n), origin)
			if err != nil || int(d.MazeIndex/3) != gate {
				t.Fatalf("gate %d rolled maze %d (%v)", gate, d.MazeIndex, err)
			}
			counts[d.MazeIndex]++
		}
		if !slices.Equal(counts[3*gate:3*gate+3], []int{80, 10, 10}) {
			t.Fatal(counts)
		}
		for _, bad := range []primevalRoll{-1, 100} {
			if _, err := p.RollMaze(bad, origin); err == nil {
				t.Errorf("accepted roll %d", bad)
			}
		}
	}
}

func TestPrimevalRoadDungeon(t *testing.T) {
	file := os.Getenv("DNF_TEST_565_CACHE")
	if file == "" {
		t.Skip("requires CN 56.5.15 event snapshot")
	}
	a, err := pvf.OpenInspectionCache(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	road, err := ImportPrimevalRoadDungeon(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(road.Mazes) != 6 || len(road.Warps) != 24 || len(road.Conditional) != 6 || len(road.Monsters) != 13 {
		t.Fatal("incomplete map or monster catalog")
	}
	unique := map[uint32]bool{}
	for i, d := range road.Mazes {
		origin := i >= 3
		if d.ID != PrimevalRoadDungeonID || int(d.MazeIndex) != i || d.MazeWeight != [3]uint32{80, 10, 10}[i%3] ||
			d.MinimumLevel != 115 || d.MinimumFame != 13632 || d.Basis != 145 || d.EntryFatigue != 8 || d.MinimumFatigue != 1 ||
			len(d.EntryCosts) != 0 || d.NoFatigue || !d.FatigueStartOnly || !d.NoExperience || d.Start != [2]byte{} || d.Boss != d.Start {
			t.Fatalf("maze %d entry", i)
		}
		if len(d.Rooms) != [2]int{1, 13}[i/3] || d.ClearMap != [6]uint32{400007764, 400007765, 400007766, 400007771, 400007772, 400007773}[i] {
			t.Fatalf("maze %d rooms", i)
		}
		for _, r := range d.Rooms {
			unique[r.ID] = true
			for j, m := range r.Monsters {
				if m.Level != 145 || m.Team != 100 || m.Row != uint32(j) || m.EventRow != 0 || road.Monsters[m.Template].ID != m.Template {
					t.Errorf("map %d invalid static actor %+v", r.ID, m)
				}
			}
			if r.ID == d.ClearMap {
				if n := len(r.Monsters); n != [6]int{12, 2, 2, 13, 3, 3}[i] {
					t.Fatalf("map %d has %d monsters", r.ID, n)
				}
				boss := r.Monsters[len(r.Monsters)-1-i/3]
				if boss.Rank != 3 || boss.Template != [2]uint32{407005739, 407005658}[i/3] {
					t.Fatalf("wrong boss %v", boss)
				}
				if origin && r.Monsters[len(r.Monsters)-1].Template != 407005740 {
					t.Fatal("missing drop object")
				}
				groups := road.Conditional[r.ID]
				if len(groups) != 4 {
					t.Fatal("conditional monsters")
				}
				for j, m := range groups {
					if m.X != 3097 || m.Y != 193 || m.Z != 0 || m.Template != [4]uint32{407005653, 407005655, 407005656, 407005657}[j] {
						t.Fatalf("map %d wrong summon %v", r.ID, m)
					}
				}
				continue
			}
			pos := [2]byte{r.X, r.Y}
			if !origin || len(r.Monsters) != 1 || r.Monsters[0].Template != 407005898 || r.X > 5 || r.Y < 1 || r.Y > 2 ||
				r.ID != 400007774+uint32(r.X)+6*(uint32(r.Y)-1) || !road.AllowsMove(d.MazeIndex, d.Start, pos) || !road.AllowsMove(d.MazeIndex, pos, d.Start) {
				t.Fatalf("maze %d bad origin branch %v", i, pos)
			}
		}
		if road.AllowsMove(d.MazeIndex, [2]byte{1, 1}, [2]byte{2, 1}) || road.AllowsMove(d.MazeIndex, d.Start, [2]byte{6, 1}) ||
			road.AllowsMove(d.MazeIndex, d.Start, [2]byte{1, 1}) != origin {
			t.Fatal("unlisted warp")
		}
	}
	if len(unique) != 18 || road.AllowsMove(6, [2]byte{}, [2]byte{0, 1}) {
		t.Fatal("unexpected maze coverage")
	}
}

func TestPrimevalRoadRejectsBrokenScript(t *testing.T) {
	file := os.Getenv("DNF_TEST_565_CACHE")
	if file == "" {
		t.Skip("requires CN 56.5.15 event snapshot")
	}
	a, err := pvf.OpenInspectionCache(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		t.Fatal(err)
	}
	src, err := ResolveScript(a, idx.dungeons[PrimevalRoadDungeonID])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tag   string
		value int32
	}{
		{"[maze chance rate]", 1}, {"[default]", 123}, {"[minimum enter fatigue]", 0},
		{"[hunt boss]", 407005658}, {"[dest grid pos]", 10}, {"[use fatigue only start dungeon]", 0},
	} {
		corrupt := src
		corrupt.Cells = slices.Clone(src.Cells)
		at := slices.IndexFunc(corrupt.Cells, func(c pvf.Token) bool { return c.Text == tc.tag })
		if at < 0 {
			t.Fatal(tc.tag)
		}
		corrupt.Cells[at+1].Value = tc.value
		if bad, err := projectPrimevalRoad(idx, corrupt, 13632); err == nil || len(bad.Mazes) != 0 {
			t.Errorf("accepted broken %s", tc.tag)
		}
	}
	delete(idx.monsters, 407005653)
	if _, err := projectPrimevalRoad(idx, src, 13632); err == nil {
		t.Fatal("allowed missing conditional monster")
	}
}
