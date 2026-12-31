package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestOrderTickets567(t *testing.T) {
	base, overlay := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || overlay == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE and DNF_TEST_567_CACHE for the 56.7 entry test")
	}
	testItemLifetimeMode(t, true)
	a, err := pvf.OpenScriptCache(base)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	b, err := pvf.OpenInspectionCache(overlay)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.SetPermanentItems(true)
	old, err := catalog.ImportOrderDungeons(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(old.Dungeons) != 6 {
		t.Fatalf("expected 6 maze variants, got %d", len(old.Dungeons))
	}
	broken := old
	broken.Dungeons = slices.Clone(old.Dungeons)
	broken.Dungeons[5].EntryFatigue++
	if err = catalog.ApplyOrderTickets567(&broken, b); err == nil || slices.Contains(broken.Dungeons[0].EntryCosts[0].Items, uint32(490044503)) {
		t.Fatal("partially applied changed fatigue rules")
	}
	updated := old
	if err = catalog.ApplyOrderTickets567(&updated, b); err != nil {
		t.Fatal(err)
	}
	for i, d := range updated.Dungeons {
		before := old.Dungeons[i]
		j := len(d.EntryCosts) - 1
		prior, now := before.EntryCosts[j], d.EntryCosts[j]
		if prior.Item != 10362429 || now.Item != prior.Item || now.Count != prior.Count || d.EntryFatigue != 8 ||
			!slices.Equal(prior.RetainedPasses, now.RetainedPasses) || slices.Contains(prior.Items, uint32(490044503)) ||
			len(now.Items) != 76 || now.Items[0] != 490037503 || now.Items[55] != 490044503 || now.Items[len(now.Items)-1] != 10362429 {
			t.Fatalf("entry rule %d/%d old=%+v new=%+v", d.ID, d.MazeIndex, prior, now)
		}
		if d.MazeIndex != 0 {
			continue
		}
		t.Run(fmt.Sprint(d.ID), func(t *testing.T) {
			ctx := t.Context()
			s, err := characters.Open(filepath.Join(t.TempDir(), "bag.sqlite"), characters.Policy{InitialFatigue: 156})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err = s.OpenGameplay(ctx); err != nil {
				t.Fatal(err)
			}
			r, err := s.Create(ctx, "Ticket", 0, make([]byte, 12))
			if err != nil {
				t.Fatal(err)
			}
			costs := orderEntryCosts(d, nil)
			grant := func(id, n uint32) {
				t.Helper()
				if _, err := s.GrantBagItem(ctx, r.ID, fmt.Sprintf("%d/%d", id, n), id, n, 0, "[material]"); err != nil {
					t.Fatal(err)
				}
			}
			items := func() []characters.Item {
				t.Helper()
				rows, err := s.Items(ctx, r.ID)
				if err != nil {
					t.Fatal(err)
				}
				return rows
			}
			const ordinary, event = 10362429, 490044503
			// Put ordinary tickets earlier in the bag. Only source priority may
			// determine which stack is consumed.
			grant(ordinary, now.Count-8)
			grant(event, 7)
			if j != 0 {
				if d.ID == 100005068 {
					grant(10419203, 3)
					grant(490044730, 1)
				} else {
					grant(10419202, 3)
				}
			}
			before := items()
			checkOrderNotice(t, 1, s.CheckDungeonEntry(ctx, r.ID, d.EntryFatigue, costs), "10362429", "还缺 1 个")
			out, err := s.ChargeDungeonEntry(ctx, r.ID, "first", d.EntryFatigue, costs)
			checkOrderNotice(t, 1, err, "10362429", "还缺 1 个")
			if out.Charged || !reflect.DeepEqual(before, items()) {
				t.Fatal("failed entry debited the bag")
			}
			grant(ordinary, 9)
			before = items()
			if err = s.CheckDungeonEntry(ctx, r.ID, d.EntryFatigue, costs); err != nil || !reflect.DeepEqual(before, items()) {
				t.Fatal("preview", err)
			}
			out, err = s.ChargeDungeonEntry(ctx, r.ID, "first", d.EntryFatigue, costs)
			if err != nil || !out.Charged || out.Spent != 8 || out.Used != 8 {
				t.Fatalf("receipt %+v %v", out, err)
			}
			after := items()
			n := 1
			if d.ID == 100005068 {
				n++
				if len(after) != n || after[1].Template != 10419203 || after[1].Quantity != 1 {
					t.Fatalf("event weight must be consumed before the regular weight: %+v", after)
				}
			}
			if len(after) != n || after[0].Template != ordinary || after[0].Quantity != 8 {
				t.Fatalf("priority or combination failed: %+v", after)
			}
			out, err = s.ChargeDungeonEntry(ctx, r.ID, "first", d.EntryFatigue, costs)
			if err != nil || out.Charged || out.Used != 8 || !reflect.DeepEqual(after, items()) {
				t.Fatal("replay", err, out)
			}
			if d.ID == 100005014 {
				grant(490043310, 1)
				grant(event, now.Count)
				before = items()
				out, err = s.ChargeDungeonEntry(ctx, r.ID, "pass", d.EntryFatigue, costs)
				if err != nil || !out.Charged || out.Spent != 8 || out.Used != 16 || !reflect.DeepEqual(before, items()) {
					t.Fatal("retained pass", err, out)
				}
			}
		})
	}
}
