package catalog

import (
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestDestiny3GridValidation(t *testing.T) {
	tokens := func(v ...int32) []pvf.Token {
		var out []pvf.Token
		for _, n := range v {
			out = append(out, num(n))
		}
		return out
	}
	edges, err := destiny3Edges(tokens(0, 2, 1, 2, 1, 1, 2, 2, 0))
	if err != nil || len(edges) != 3 || !slices.Equal(edges[0], []int{1, 2}) {
		t.Fatalf("bad successors: %v %v", edges, err)
	}
	for _, c := range [][]pvf.Token{
		nil, tokens(0, 2, 1), tokens(0, -1), tokens(0, 1, 2, 1, 0),
		tokens(0, 2, 1, 1, 1, 0), tokens(0, 1, 1, 1, 1, 0),
		tokens(0, 1, 2, 1, 1, 2, 2, 0), tokens(0, 0, 1, 0),
		tokens(0, 1, 1, 2, 0), {num(0), num(1), str("1"), num(1), num(0)},
	} {
		if _, err := destiny3Edges(c); err == nil {
			t.Fatalf("accepted invalid graph %v", c)
		}
	}
	boss := []pvf.Token{tag("[id]"), num(2), tag("[type]"), num(3), tag("[default wave count]"), num(1)}
	if _, err := destiny3Node(boss, 2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := destiny3Node(boss, 2, 3); err == nil {
		t.Fatal("accepted boss before end")
	}
	boss[3] = num(4)
	if _, err := destiny3Node(boss, 2, 2); err == nil {
		t.Fatal("accepted non-boss endpoint")
	}
}

func TestDestiny3Grids(t *testing.T) {
	cache := os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if cache == "" {
		t.Skip("set DNF_TEST_DESTINY3_CACHE for the 2026 event cache")
	}
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	g, err := ImportDestiny3Grids(a)
	if err != nil {
		t.Fatal(err)
	}
	valid := [][]int{{0, 1}, {2, 3}, {4, 5, 8, 9}, {6, 7}, {4, 5, 8, 9}}
	ends := []int{10, 9, 12, 10, 13, 13, 12, 10, 15, 15}
	for index, ids := range valid {
		phase := index + 1
		for grid, end := range ends {
			for preset := 0; preset < 5; preset++ {
				for id := 0; id <= end+1; id++ {
					n, ok := g.Node(phase, grid, preset, id)
					if ok != (slices.Contains(ids, grid) && id <= end) {
						t.Fatalf("phase/grid/preset/node %d/%d/%d/%d: %v", phase, grid, preset, id, ok)
					}
					if ok && ((n.Type == 1) != (id == 0) || (n.Type == 3) != (id == end) ||
						(len(n.Next) == 0) != (id == end) || (id == end && n.MapPhase != 4+index*3)) {
						t.Fatalf("invalid node %+v", n)
					}
				}
			}
		}
	}
	for _, v := range [][4]int{{0, 0, 0, 0}, {6, 8, 0, 0}, {1, -1, 0, 0}, {1, 10, 0, 0}, {1, 0, -1, 0}, {1, 0, 5, 0}, {1, 0, 0, -1}} {
		if _, ok := g.Node(v[0], v[1], v[2], v[3]); ok {
			t.Fatalf("accepted invalid indices %v", v)
		}
	}
	n, _ := g.Node(1, 0, 0, 1)
	if n.Type != 2 || n.Waves != 3 || !slices.Equal(n.Next, []int{4}) || !slices.Equal(n.WaveIDs, []uint32{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("wrong normal node %+v", n)
	}
	n.Next[0] = 10
	if !g.CanMove(1, 0, 0, 1, 4) || g.CanMove(1, 0, 0, 1, 10) || g.CanMove(1, 0, 0, 4, 1) {
		t.Fatal("accepted boss shortcut or backwards edge")
	}
	n, _ = g.Node(1, 0, 1, 9)
	if n.Type != 7 || !n.Hidden || n.MapPhase != 18 || !slices.Equal(n.WaveIDs, []uint32{57}) {
		t.Fatalf("wrong hidden treasure %+v", n)
	}
	if !g.Boss(1, 0, 0, 10, 13, 109013394) || !g.Boss(2, 2, 0, 12, 27, 109013883) ||
		!g.Boss(3, 8, 4, 15, 34, 109006540) || !g.Boss(4, 7, 1, 10, 46, 109013882) ||
		!g.Boss(5, 8, 4, 15, 55, 109014930) || !g.Boss(5, 8, 4, 15, 56, 109014940) ||
		g.Boss(5, 8, 4, 15, 56, 109014930) || g.Boss(5, 8, 4, 15, 82, 109014940) ||
		g.Boss(5, 8, 4, 14, 56, 109014940) || g.Boss(3, 8, 4, 15, 56, 109014940) {
		t.Fatal("wrong boss phase, terminal node, wave or monster")
	}
}
