package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestAssaultBattleActual567(t *testing.T) {
	path := os.Getenv("DNF_TEST_ASSAULT_BATTLE_567")
	if path == "" {
		t.Skip("actual source needed")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p, e := catalog.LoadAssaultBattlePlan567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Scenes) != 11 {
		t.Fatal(len(p.Scenes))
	}
	ctx, s, x, y, _ := guildFixture(t)
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	at := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	pos := Position{Town: 54, Area: 2}
	if _, e = s.db.Exec("UPDATE characters SET level=95,fatigue=100,fatigue_used=0 WHERE id IN(?,?)", x.ID, y.ID); e != nil {
		t.Fatal(e)
	}
	for _, id := range []int64{x.ID, y.ID} {
		if e = s.MarkTutorialComplete(ctx, id, "source"); e != nil {
			t.Fatal(e)
		}
		if _, e = s.db.Exec("INSERT INTO quests VALUES(?,6119,'source','completed',0)", id); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,121,10161610,50)", x.ID); e != nil {
		t.Fatal(e)
	}
	readEconomy := func() (int, int) {
		var quantity, used int
		s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND template=10161610", x.ID).Scan(&quantity)
		s.db.QueryRow("SELECT fatigue_used FROM characters WHERE id=?", x.ID).Scan(&used)
		return quantity, used
	}
	if _, e = s.BeginAssault567(ctx, x.ID, p, "source", pos, at, "missing", "bad", "conn"); e == nil {
		t.Fatal("unselected admission")
	}
	for i := 0; i < 5; i++ {
		key := fmt.Sprint("choose-", i)
		id := fmt.Sprint("run-", i)
		root := uint32(7300)
		if i == 4 {
			root = 7327
		}
		chosen, e := s.ChooseAssault567(ctx, x.ID, p.Plan, "source", pos, at, root, key)
		if e != nil {
			t.Fatal(e)
		}
		r, e := s.BeginAssault567(ctx, x.ID, p, "source", pos, at, key, id, "conn")
		if e != nil {
			t.Fatal(e)
		}
		if r.Dungeon != chosen.Mission.Dungeon || r.Spent != 10 {
			t.Fatal(r)
		}
		q, u := readEconomy()
		if q != 40-10*i || u != 10+10*i {
			t.Fatal(q, u)
		}
		again, e := s.BeginAssault567(ctx, x.ID, p, "source", pos, at, key, id, "conn")
		if e != nil || !again.Replay {
			t.Fatal(again, e)
		}
		if _, e = s.BeginAssault567(ctx, x.ID, p, "source", pos, at, key, id+"dup", "conn"); e == nil {
			t.Fatal("duplicate selection admitted")
		}
		act := func(key string, v AssaultAction567) AssaultRun567 {
			z, e := s.AssaultAction567(ctx, x.ID, p, id, "conn", key, 1, at.Add(time.Second), v)
			if e != nil {
				t.Fatalf("%s %v", key, e)
			}
			return z
		}
		if i == 0 {
			if dead := act("death", AssaultAction567{Kind: "death", Map: r.Map}); dead.State != "dead" {
				t.Fatal(dead)
			}
			if _, e = s.AssaultAction567(ctx, x.ID, p, id, "conn", "dead-claim", 1, at.Add(time.Second), AssaultAction567{Kind: "claim"}); e == nil {
				t.Fatal("dead card")
			}
			act("abandon", AssaultAction567{Kind: "abandon"})
			st, e := s.AssaultStatus567(ctx, x.ID, p.Plan, "source", pos, at)
			if e != nil || st.Normal != 0 {
				t.Fatal(st, e)
			}
			continue
		}
		if _, e = s.AssaultAction567(ctx, y.ID, p, id, "conn", "foreign", 1, at, AssaultAction567{Kind: "claim"}); e == nil {
			t.Fatal("foreign run")
		}
		if _, e = s.AssaultAction567(ctx, x.ID, p, id, "other", "wrong-session", 1, at, AssaultAction567{Kind: "claim"}); e == nil {
			t.Fatal("bad session")
		}
		scene := p.Scenes[r.Dungeon]
		prev := map[uint32]uint32{r.Map: 0}
		queue := []uint32{r.Map}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, rr := range scene.Dungeon.Rooms {
				if _, seen := prev[rr.ID]; !seen && scene.Move(cur, rr.ID) {
					prev[rr.ID] = cur
					queue = append(queue, rr.ID)
				}
			}
		}
		var route []uint32
		for cur := scene.Dungeon.ClearMap; cur != 0; cur = prev[cur] {
			route = append(route, cur)
		}
		if route[len(route)-1] != r.Map {
			t.Fatal("unreachable route")
		}
		for j := len(route) - 1; j >= 0; j-- {
			mid := route[j]
			room, _ := scene.Room(mid)
			if j != len(route)-1 {
				r = act(fmt.Sprint("move-", mid), AssaultAction567{Kind: "move", Map: r.Map, Destination: mid})
			}
			for _, m := range room.Monsters {
				if m.Team == 0 {
					continue
				}
				v := AssaultAction567{Kind: "kill", Map: mid, Row: m.Row, Monster: m.Template}
				k := fmt.Sprintf("kill-%d-%d", mid, m.Row)
				r = act(k, v)
				again, e := s.AssaultAction567(ctx, x.ID, p, id, "conn", k, 1, at.Add(time.Second), v)
				if e != nil || !again.Replay {
					t.Fatal(again, e)
				}
				if r.State == "succeeded" {
					break
				}
			}
		}
		if r.State != "succeeded" || r.CardGold == 0 {
			t.Fatal(r)
		}
		var before int64
		s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", x.ID).Scan(&before)
		z := act("claim", AssaultAction567{Kind: "claim"})
		if z.State != "complete" {
			t.Fatal(z)
		}
		var after int64
		s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", x.ID).Scan(&after)
		if after-before != int64(z.CardGold) {
			t.Fatal(before, after, z.CardGold)
		}
		if z := act("claim", AssaultAction567{Kind: "claim"}); !z.Replay {
			t.Fatal(z)
		}
		if _, e = s.AssaultAction567(ctx, x.ID, p, id, "conn", "other-claim", 1, at, AssaultAction567{Kind: "claim"}); e == nil {
			t.Fatal("double card")
		}
	}
	st, e := s.AssaultStatus567(ctx, x.ID, p.Plan, "source", pos, at)
	if e != nil || st.Normal != 3 || st.Hidden != 1 {
		t.Fatal(st, e)
	}
	if _, e = s.ChooseAssault567(ctx, x.ID, p.Plan, "source", pos, at, 7300, "limit"); e == nil {
		t.Fatal("normal cap bypass")
	}
	if _, e = s.ChooseAssault567(ctx, x.ID, p.Plan, "source", pos, at, 7327, "hidden"); e == nil {
		t.Fatal(e)
	}
}
