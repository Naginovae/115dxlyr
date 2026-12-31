package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/world"
)

func TestPrimevalRoadJournalSelector(t *testing.T) {
	p, _ := hex.DecodeString("2100dd67100000000100000000000000")
	if q, e := gamewire.QuestID(33, p); e != nil || q != catalog.PrimevalRoadMaterialQuest {
		t.Fatal(q, e)
	}
	for _, i := range []int{2, 4, 8, 9, 15} {
		b := append([]byte{}, p...)
		b[i]++
		if _, e := gamewire.QuestID(33, b); e == nil {
			t.Fatalf("accepted bad field %d", i)
		}
	}
}

// Replay the CN complete button against disposable copies only. The script
// intentionally returns the same one-slot fragment it requires.
func TestPrimevalRoadJournalCheckpoint(t *testing.T) {
	save := os.Getenv("DNF_TEST_ROAD_JOURNAL_SAVE")
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("requires an accepted, ready 26589 checkpoint")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "primeval-56515.db"))
	check(e)
	defer a.Close()
	a.SetPermanentItems(true)
	w, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(e)
	src := w.Source.Checksum
	q, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(e)
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(e)
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(e)
	_, e = loadRoadBattle(a, &g)
	check(e)
	check(installRoadTown(a, &w, &q))
	gamewire.SetPermanentItems(true, g.TimedItems)
	defer gamewire.SetPermanentItems(false, nil)
	raw, e := os.ReadFile(save)
	check(e)
	login, _ := hex.DecodeString("2100dd67100000000100000000000000")
	finish, _ := hex.DecodeString("2200dd67ffff0100ffff000000000000")
	for _, pos := range []characters.Position{{Town: 38, Area: 1, X: 561, Y: 234}, {Town: 261, Area: 0, X: 672, Y: 357}} {
		tmp := filepath.Join(t.TempDir(), "trial.sqlite")
		check(os.WriteFile(tmp, raw, 0600))
		db, e := characters.Open(tmp)
		check(e)
		defer db.Close()
		ctx := t.Context()
		check(db.OpenQuestsAndWallets(ctx))
		check(db.OpenGameplay(ctx))
		check(db.OpenWorld(ctx))
		check(db.EnablePrimevalRoadQuests(&q))
		roles, e := db.List(ctx)
		check(e)
		found := false
		for _, role := range roles {
			states, e := db.Quests(ctx, role.ID, src)
			check(e)
			ready := false
			for _, state := range states {
				if state.ID == 26589 && state.Status == "accepted" && state.Remaining == 0 {
					ready = true
				}
			}
			if !ready {
				continue
			}
			found = true
			town := &world.Session{Role: role, Position: pos, Catalog: &w, Store: db}
			s := quest.Session{Store: db, Role: role, World: town, Catalog: &q, Starter: &starter, Gameplay: &g}
			_, e = s.Handle(33, login)
			check(e)
			reject := func() {
				t.Helper()
				if _, err := s.Handle(34, finish); err == nil {
					t.Fatal("unexpected journal hand-in")
				}
			}
			s.InDungeon = true
			reject()
			s.InDungeon = false
			town.Transient = true
			reject()
			town.Transient = false
			town.Position = characters.Position{Town: 269, Area: 1}
			reject()
			town.Position = pos
			gold, e := db.Gold(ctx, role.ID)
			check(e)
			// [0,100] is the full table value at the current level.
			expected, e := catalog.QuestRewards(g.Rules["n_quest/questparameter.etc"], q.Quests[catalog.PrimevalRoadMaterialQuest], role.Level, role.Profession, role.Growth, g)
			check(e)
			if expected.Gold == 0 {
				t.Fatal("missing gold table reward")
			}
			for attempt := 0; attempt < 2; attempt++ {
				packets, e := s.Handle(34, finish)
				check(e)
				if len(packets) == 0 || packets[0].ID != 34 || packets[0].Body[0] != 1 {
					t.Fatal("missing S34")
				}
				items, e := db.Items(ctx, role.ID)
				check(e)
				var n uint32
				for _, it := range items {
					if it.Template == catalog.RoadQuestItem && it.Space == 0 {
						n += it.Quantity
					}
				}
				now, e := db.Gold(ctx, role.ID)
				check(e)
				if n != 1 || now != gold+expected.Gold {
					t.Fatalf("town %d, attempt %d fragments=%d gold delta=%d", pos.Town, attempt, n, now-gold)
				}
			}
			after, e := db.Quests(ctx, role.ID, src)
			check(e)
			done := false
			for _, state := range after {
				if state.ID == 26589 && state.Status == "completed" {
					done = true
				}
			}
			if !done {
				t.Fatal("completion missing")
			}
			t.Logf("town %d/%d, S34 confirmed twice, fragment x1, gold +%d, committed once", pos.Town, pos.Area, expected.Gold)
			break
		}
		if !found {
			t.Fatal("missing material quest")
		}
	}
}
