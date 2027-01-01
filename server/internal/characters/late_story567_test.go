package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLateStoryActualCatalogAndAccount(t *testing.T) {
	path, extra := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_LATESTORY_CACHE")
	if path == "" || extra == "" {
		t.Skip("requires actual base and current story cache")
	}
	dir := filepath.Dir(path)
	a, e := pvf.OpenScriptCache(extra)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	q, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	src := q.Source.Checksum
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	if e != nil {
		t.Fatal(e)
	}
	d, e := catalog.LoadDungeons(filepath.Join(dir, "quest-dungeons.json"), src)
	if e != nil {
		t.Fatal(e)
	}
	stscene, e := catalog.InstallLateStory567(a, &q, &g, &d)
	if e != nil {
		t.Fatal(e)
	}
	if stscene.ID != 100005855 || d.Dungeons[len(d.Dungeons)-1].ClearMap != 100019627 {
		t.Fatal("actual scene mismatch")
	}
	rules, e := catalog.LoadOathReinforceRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	if !rules.Allows(9, make([]byte, 9)) || rules.Allows(10, make([]byte, 9)) {
		t.Fatal("oath limit mismatch")
	}
	ctx := context.Background()
	s, e := Open(filepath.Join(t.TempDir(), "late.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	r1, e := s.Create(ctx, "LateA", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	r2, e := s.Create(ctx, "LateB", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	r3, e := s.Create(ctx, "LateC", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`UPDATE characters SET account='other' WHERE id=?`, r3.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`CREATE TABLE legacy_character(character_id INTEGER,name TEXT); CREATE TABLE legacy_character_oath_reinforce(character_id INTEGER,level INTEGER,choices BLOB)`); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO legacy_character VALUES(?,?)`, r1.ID, r1.Name); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO legacy_character_oath_reinforce VALUES(?,?,?)`, r1.ID, 9, make([]byte, 9)); e != nil {
		t.Fatal(e)
	}
	if e = s.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	if e = s.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	if v, e := s.OathReinforceLevel567(ctx, r1.ID); e != nil || v != 9 {
		t.Fatal(v, e)
	}
	if v, e := s.OathReinforceLevel567(ctx, r2.ID); e != nil || v != 0 {
		t.Fatal("oath copied to another character", v, e)
	}
	if e = s.EnableEpilogueQuest567(&q); e != nil {
		t.Fatal(e)
	}
	for _, r := range []Role{r1, r2, r3} {
		if e = s.AcceptQuest(ctx, r.ID, 23159, src, 1); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.ProgressQuest(ctx, r1.ID, 23159, src); e != nil {
		t.Fatal(e)
	}
	reward := catalog.QuestReward{Gold: 50}
	if _, e = s.FinishQuest(ctx, r1.ID, 23159, src, reward, g.Level); e != nil {
		t.Fatal(e)
	}
	for _, r := range []Role{r1, r2} {
		v, e := s.Quests(ctx, r.ID, src)
		if e != nil || !slices.Contains(v, QuestState{ID: 23159, Status: "completed"}) {
			t.Fatal(v, e)
		}
	}
	if v, e := s.Quests(ctx, r3.ID, src); e != nil || !slices.Contains(v, QuestState{ID: 23159, Status: "accepted", Remaining: 1}) {
		t.Fatal("account leaked", v, e)
	}
	if e = s.ProgressQuest(ctx, r2.ID, 23159, src); e != nil {
		t.Fatal(e)
	}
	if _, e = s.FinishQuest(ctx, r2.ID, 23159, src, reward, g.Level); e == nil {
		t.Fatal("duplicate account reward")
	}
	if e = s.EnableEpilogueQuest567(&q); e != nil {
		t.Fatal(e)
	}
}
