package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestDreamTower567Monthly(t *testing.T) {
	p, d := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_DREAM_SOURCE")
	if p == "" || d == "" {
		t.Skip("current source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportDreamTower567(a, d)
	if e != nil {
		t.Fatal(e)
	}
	s, id := dungeonEntryStore(t, 156)
	ctx := t.Context()
	now := time.Now()
	clear := func(floor uint32, key string, at time.Time) []Item {
		run, e := s.BeginDream567(ctx, id, key, floor, r, at)
		if e != nil {
			t.Fatal(e)
		}
		fl := r.Floors[floor-1]
		if _, e = s.ClaimDream567(ctx, id, key, r); e == nil {
			t.Fatal("premature award")
		}
		at = at.Add(3 * time.Second)
		if _, e = s.UpdateDream567(ctx, id, key, r, "kill", 0, 0, 0, 0, at); e == nil {
			t.Fatal("false boss")
		}
		for _, boss := range fl.Bosses {
			found := false
			for _, room := range fl.Dungeon.Rooms {
				for i, m := range room.Monsters {
					if m.Template == boss {
						run, e = s.UpdateDream567(ctx, id, key, r, "kill", room.ID, uint32(i), boss, 0, at)
						if e != nil {
							t.Fatal(e)
						}
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				t.Fatal("source target missing")
			}
		}
		if run.Phase != 3 || run.Progress != 100 || run.Score != uint64(fl.Score) {
			t.Fatal("unverified score")
		}
		items, e := s.ClaimDream567(ctx, id, key, r)
		if e != nil {
			t.Fatal(e)
		}
		if dup, e := s.ClaimDream567(ctx, id, key, r); e != nil || len(dup) != 0 {
			t.Fatal("repeat claim")
		}
		return items
	}
	for f := uint32(1); f <= 10; f++ {
		key := string(rune(64 + f))
		items := clear(f, key, now)
		if len(items) != 1 || items[0].Template != 10401446 {
			t.Fatal("wrong reward")
		}
	}
	if len(clear(1, "same-month", now)) != 0 {
		t.Fatal("monthly dup")
	}
	rows, e := s.DreamMonthly567(ctx, id, now)
	if e != nil || len(rows) != 10 {
		t.Fatal("monthly ledger")
	}
	if len(clear(1, "next-month", now.AddDate(0, 1, 0))) != 1 {
		t.Fatal("month reset")
	}
	q, e := s.BeginDream567(ctx, id, "coin", 1, r, now)
	if e != nil {
		t.Fatal(e)
	}
	at := now.Add(3 * time.Second)
	q2, e := s.UpdateDream567(ctx, id, "coin", r, "coin", 0, 0, 0, 1, at)
	if e != nil || q.Deadline.Sub(q2.Deadline) != 20*time.Second {
		t.Fatal("coin penalty")
	}
	if _, e = s.UpdateDream567(ctx, id, "coin", r, "coin", 0, 0, 0, 1, at); e == nil {
		t.Fatal("duplicate coin")
	}
	q2, e = s.UpdateDream567(ctx, id, "coin", r, "tick", 0, 0, 0, 0, q2.Deadline)
	if e != nil || q2.Phase != 5 {
		t.Fatal("timeout")
	}
	if _, e = s.ClaimDream567(ctx, id, "coin", r); e == nil {
		t.Fatal("timeout award")
	}
}
