package catalog

import (
	"slices"
	"testing"
	"time"
)

func TestJudgmentInstance(t *testing.T) {
	j, err := ImportMichaelaJudgment(openJudgmentCache(t))
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := j.NewInstance(judgmentRNG(0))
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Phase != 1 || len(fresh.Nodes) != 15 || fresh.Clears != 0 || fresh.CanSettle() ||
		fresh.NextJudgment() != 195*time.Second || fresh.Symbols[102] != 1 || fresh.Symbols[105] != 1 ||
		fresh.Symbols[977] != 10 || j.Objects["1P_APOSTLE_MICHAELA"].Face != 24 ||
		j.Objects["1P_PYTHON"].Face != 0 || j.Objects["2P_TRUTH_PIERCER"].Face != -1 {
		t.Fatal("invalid starting board")
	}
	clear := func(i *MichaelaJudgmentInstance, loc, dungeon uint32) *MichaelaJudgmentInstance {
		t.Helper()
		n, e := i.Clear(loc, dungeon)
		if e != nil || n == nil || n == i {
			t.Fatal("clear", loc, dungeon, e)
		}
		return n
	}
	reject := func(i *MichaelaJudgmentInstance, loc, dungeon uint32) {
		t.Helper()
		if n, e := i.Clear(loc, dungeon); n != nil || e == nil {
			t.Fatal("invalid clear accepted", loc, dungeon)
		}
	}
	advance := func(i *MichaelaJudgmentInstance, sec int) *MichaelaJudgmentInstance {
		t.Helper()
		n, e := i.Advance(time.Duration(sec) * time.Second)
		if e != nil || n == nil {
			t.Fatal("clock", sec, e)
		}
		return n
	}
	for _, loc := range []uint32{0, 1, 100, 300, 100005144} {
		if _, ok := fresh.Target(loc); ok {
			t.Fatal("bad destination accepted", loc)
		}
	}
	reject(fresh, 100, 100005159)
	reject(fresh, 2, 100005157)
	if _, e := fresh.FinishShow(); e == nil {
		t.Fatal("skipped combat")
	}
	if _, e := fresh.Advance(-1); e == nil {
		t.Fatal("negative elapsed time accepted")
	}
	for _, p := range fresh.Nodes {
		if p.Ring < 0 {
			continue
		}
		n := clear(fresh, p.Location, p.Dungeon)
		reject(n, p.Location, p.Dungeon)
		if n.Clears != 1 || !n.Cleared[p.ObjectID] || fresh.Cleared[p.ObjectID] || n.Phase != 1 {
			t.Fatal("invalid ring completion", p)
		}
		if _, ok := n.Target(100); ok != (p.Category == "ANGEL_BOSS") {
			t.Fatal("incorrect inner gate", p)
		}
		if p.Category == "ANGEL_BOSS" {
			inside := clear(n, 100, 100005159)
			reject(inside, 100, 100005159)
			centre, _ := inside.target(2)
			if centre.HP != 5000 || centre.LockedHP != 1000 || inside.CanSettle() || inside.Clears != 2 {
				t.Fatal("inner fight did not respect shared HP", centre)
			}
			centre, _ = advance(inside, 195).target(2)
			if centre.ObjectID != 999 || centre.HP != 5000 || centre.LockedHP != 1000 {
				t.Fatal("replacement lost HP floor")
			}
		}
	}
	if fresh.Symbols[870] != 0 || fresh.Nodes[0].HP != 10000 || len(fresh.Cleared) != 0 || !fresh.Nodes[len(fresh.Nodes)-1].Locked {
		t.Fatal("retry snapshot was mutated")
	}
	if advance(fresh, 194) != fresh {
		t.Fatal("premature replacement")
	}
	replaced := advance(fresh, 195)
	if d, ok := replaced.Target(2); !ok || d.ID != 100005156 || replaced.NextJudgment() != 390*time.Second ||
		replaced.Symbols[852] != 1 || !slices.Equal(fresh.Nodes[1:], replaced.Nodes[1:]) {
		t.Fatal("bad replacement")
	}
	reject(replaced, 2, 100005144)
	if advance(replaced, 0) != replaced || advance(replaced, 389) != replaced {
		t.Fatal("clock ran backwards or repeated")
	}
	second := advance(replaced, 390)
	third := advance(fresh, 585)
	if second.Symbols[852] != 2 || third.Symbols[852] != 3 || third.NextJudgment() != 0 ||
		advance(third, 9999) != third || third.Clears != 0 || third.Phase != 1 {
		t.Fatal("delayed timer advanced combat")
	}
	for _, first := range []*MichaelaJudgmentInstance{fresh, third} {
		d, _ := first.Target(2)
		truth := clear(first, 2, d.ID)
		if truth.Phase != 2 || truth.Clears != 1 || len(truth.Nodes) != 1 || truth.Nodes[0].ObjectID != 701 ||
			truth.Symbols[977] != 20 || truth.NextJudgment() != 0 || truth.CanSettle() {
			t.Fatal("invalid phase two")
		}
		reject(truth, 2, d.ID)
		show := clear(truth, 2, 100005157)
		if show.Phase != 3 || show.Symbols[105] != 2 || show.Symbols[102] != 3 || show.Symbols[977] != 30 ||
			show.Symbols[999] != 1 || show.Clears != 2 || show.CanSettle() || show.Finished() {
			t.Fatal("invalid last show")
		}
		reject(show, 2, 100005157)
		timed, e := show.FinishShow()
		if e != nil {
			t.Fatal(e)
		}
		for _, result := range []*MichaelaJudgmentInstance{timed, clear(show, 300, 100005158)} {
			if !result.CanSettle() || result.Clears != 2 || !result.Finished() || !result.Cleared[801] {
				t.Fatal("missing final result")
			}
			if _, e := result.FinishShow(); e == nil {
				t.Fatal("double finish")
			}
			reject(result, 300, 100005158)
		}
	}
	j.BossHP = nil
	if _, e := j.NewInstance(judgmentRNG(0)); e == nil {
		t.Fatal("accepted unverified boss balance")
	}
}
