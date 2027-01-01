package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestEmber567PersistentRun(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	dir := os.Getenv("DNF_TEST_EMBER_SOURCE")
	if path == "" || dir == "" {
		t.Skip("actual source required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportEmber567(a, dir)
	if e != nil {
		t.Fatal(e)
	}
	s, id := dungeonEntryStore(t, 156)
	ctx := t.Context()
	now := time.Now()
	for _, bonus := range []bool{false, true} {
		var wanted catalog.EmberRoute567
		for _, g := range r.Routes {
			if (g.Bonus != 0) == bonus {
				wanted = g
				break
			}
		}
		rules := *r
		rules.Routes = []catalog.EmberRoute567{wanted}
		key := "normal"
		if bonus {
			key = "bonus"
		}
		q, e := s.BeginEmber567(ctx, id, key, &rules, now)
		if e != nil {
			t.Fatal(e)
		}
		if q.Phase != EmberPreparing567 || len(q.Route.Dungeons) != (4+int(boolByte(bonus))) {
			t.Fatal("bad route")
		}
		if _, e = s.BeginEmber567(ctx, id, key+"-parallel", &rules, now); e == nil {
			t.Fatal("parallel admitted")
		}
		if _, e = s.EmberClaim567(ctx, id, key, &rules); e == nil {
			t.Fatal("premature claim")
		}
		now = now.Add(3 * time.Second)
		for i, d := range wanted.Dungeons {
			m := rules.Stages[d].Rooms[0].Monsters[0].Template
			if i > 0 {
				q, e = s.EmberUpdate567(ctx, id, key, &rules, "move", d, 0, 0, 0, now)
				if e != nil {
					t.Fatal(e)
				}
				if !q.HasCards {
					t.Fatal("candidate missing")
				}
				q, e = s.EmberUpdate567(ctx, id, key, &rules, "reroll", 0, 0, 0, 0, now)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = s.EmberUpdate567(ctx, id, key, &rules, "reroll", 0, 0, 0, 0, now); e == nil {
					t.Fatal("duplicate reroll")
				}
				if i == 2 && bonus {
					q, e = s.EmberUpdate567(ctx, id, key, &rules, "kill", d, m, 0, 0, now)
					if e != nil || !q.PendingBonus {
						t.Fatalf("bonus selection gate %v", e)
					}
					q, e = s.EmberUpdate567(ctx, id, key, &rules, "pick", 0, 0, 0, q.Candidates[0], now)
					if e != nil || !q.AwaitMove {
						t.Fatalf("bonus select %v", e)
					}
					continue
				}
				q, e = s.EmberUpdate567(ctx, id, key, &rules, "pick", 0, 0, 0, q.Candidates[0], now)
				if e != nil {
					t.Fatal(e)
				}
			}
			if _, e = s.EmberUpdate567(ctx, id, key, &rules, "kill", d, m+1, 0, 0, now); e == nil {
				t.Fatal("wrong actor accepted")
			}
			q, e = s.EmberUpdate567(ctx, id, key, &rules, "kill", d, m, 0, 0, now)
			if e != nil {
				t.Fatal(e)
			}
			if i < len(wanted.Dungeons)-1 && !q.AwaitMove {
				t.Fatal("no stage transition")
			}
		}
		if q.Phase != EmberSucceeded567 || q.ClearCount != len(wanted.Dungeons) {
			t.Fatal("incomplete")
		}
		items, e := s.EmberClaim567(ctx, id, key, &rules)
		if e != nil || len(items) != 2 || items[0].Template != r.Booster || items[1].Template != r.Currency {
			t.Fatalf("award %+v %v", items, e)
		}
		if dup, e := s.EmberClaim567(ctx, id, key, &rules); e != nil || len(dup) != 0 {
			t.Fatal("duplicate payout")
		}
	}
	q, e := s.BeginEmber567(ctx, id, "timeout", r, now)
	if e != nil {
		t.Fatal(e)
	}
	q, e = s.EmberUpdate567(ctx, id, "timeout", r, "tick", 0, 0, 0, 0, q.Deadline)
	if e != nil || q.Phase != EmberFailed567 {
		t.Fatal("timeout")
	}
	if _, e = s.EmberClaim567(ctx, id, "timeout", r); e == nil {
		t.Fatal("timeout award")
	}
	if _, e = s.BeginEmber567(ctx, id, "over", r, now); e == nil {
		t.Fatal("weekly limit")
	}
	if _, e = s.BeginEmber567(ctx, id, "next-week", r, now.AddDate(0, 0, 7)); e != nil {
		t.Fatal(e)
	}
}
func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
