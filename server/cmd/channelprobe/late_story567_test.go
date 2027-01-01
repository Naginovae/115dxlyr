package main

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestLateStoryNativeScenes567(t *testing.T) {
	path, extra := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_LATESTORY_CACHE")
	if path == "" || extra == "" {
		t.Skip("requires installed actual current source")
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
	hash := q.Source.Checksum
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	d, e := catalog.LoadDungeons(filepath.Join(dir, "quest-dungeons.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	w, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	silent, e := catalog.InstallLateStory567(a, &q, &g, &d)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.LoadOathReinforceRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	dbpath := filepath.Join(t.TempDir(), "late.sqlite")
	st, e := characters.Open(dbpath)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	for _, f := range []func(context.Context) error{st.OpenGameplay, st.OpenQuests, st.OpenWorld} {
		if e = f(ctx); e != nil {
			t.Fatal(e)
		}
	}
	if e = st.EnableEpilogueQuest567(&q); e != nil {
		t.Fatal(e)
	}
	opt := make([]byte, 12)
	opt[4] = 255
	opt[6] = 1
	r, e := st.Create(ctx, "LateStory", 0, opt)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = st.AddExperience(ctx, r.ID, "fixture", g.ExperienceForLevel(115), g.Level); e != nil {
		t.Fatal(e)
	}
	r.Level = 115
	if e = st.MarkTutorialComplete(ctx, r.ID, hash); e != nil {
		t.Fatal(e)
	}
	town := &world.Session{Catalog: &w, Store: st, Role: r, Position: characters.Position{Town: 252, Area: 0, X: 500, Y: 250}}
	qs := &quest.Session{Catalog: &q, Gameplay: &g, Starter: &c, Dungeons: &d, Store: st, Role: r, World: town}
	req := func(op, id uint16, n int) []byte {
		b := make([]byte, n)
		binary.LittleEndian.PutUint16(b, op)
		binary.LittleEndian.PutUint16(b[2:], id)
		return b
	}
	finish := func(id uint16) []byte { return append(req(34, id, 4), 255, 255, 1, 0, 255, 255) }
	movie := func(id uint32) []byte { b := make([]byte, 16); binary.LittleEndian.PutUint32(b, id); return b }
	if _, e = qs.Handle(31, req(31, 23159, 4)); e == nil {
		t.Fatal("epilogue accepted without prerequisite")
	}
	if e = st.AcceptQuest(ctx, r.ID, 23130, hash, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = st.FinishQuest(ctx, r.ID, 23130, hash, catalog.QuestReward{}, g.Level); e != nil {
		t.Fatal(e)
	}
	if _, e = qs.Handle(31, req(31, 23159, 4)); e != nil {
		t.Fatal(e)
	}
	ep, e := qs.NextClearMapDungeon(0)
	if e != nil || ep.ID != 100005638 {
		t.Fatal(ep.ID, e)
	}
	scene, e := tutorial.NewQuestDungeon(ep, uint16(r.ID))
	if e != nil {
		t.Fatal(e)
	}
	scene.CinematicOnly = true
	scene.Role = r.ID
	scene.OnClear = qs.ClearMap
	scene.FatigueLimit = r.Fatigue
	scene.FatigueUsed = r.FatigueUsed
	qs.InDungeon = true
	if _, e = scene.Start(); e != nil {
		t.Fatal(e)
	}
	for mapID := uint32(100019621); mapID <= 100019627; mapID++ {
		if scene.Room.ID != mapID {
			t.Fatal("wrong layer", scene.Room.ID)
		}
		if _, e = scene.Handle(37, make([]byte, 16)); e != nil {
			t.Fatal(e)
		}
		layer := make([]byte, 128)
		layer[10] = 1
		layer[104] = 4
		binary.LittleEndian.PutUint32(layer[119:], ep.ID)
		if mapID < 100019627 {
			if _, e = scene.Handle(45, layer); e == nil {
				t.Fatal("unobserved layer advanced", mapID)
			}
		}
		if ok, e := scene.ObserveEpilogueMovie567(movie(catalog.EpilogueMovie567(mapID) + 1)); ok || e != nil {
			t.Fatal("wrong movie accepted", mapID, e)
		}
		if mapID == 100019627 {
			for _, m := range scene.Room.Monsters {
				if m.Rank == 3 {
					b := make([]byte, 64)
					binary.LittleEndian.PutUint32(b, 4096+m.Row)
					if _, e = scene.Handle(39, b); e != nil {
						t.Fatal(e)
					}
				}
			}
			if scene.EpilogueSettled567 {
				t.Fatal("final dummy without movie cleared")
			}
		}
		if ok, e := scene.ObserveEpilogueMovie567(movie(catalog.EpilogueMovie567(mapID))); !ok || e != nil {
			t.Fatal("actual movie refused", mapID, e)
		}
		if mapID < 100019627 {
			for _, m := range scene.Room.Monsters {
				if m.Rank == 3 {
					b := make([]byte, 64)
					binary.LittleEndian.PutUint32(b, 4096+m.Row)
					if _, e = scene.Handle(39, b); e != nil {
						t.Fatal(e)
					}
				}
			}
			if scene.EpilogueSettled567 {
				t.Fatal("early layer cleared")
			}
			if _, e = scene.Handle(45, layer); e != nil {
				t.Fatal("next layer", mapID, e)
			}
		}
	}
	if !scene.EpilogueSettled567 {
		t.Fatal("final observed movie and retired dummy not recorded")
	}
	scene.Exit()
	qs.InDungeon = false
	town.Position = characters.Position{Town: 168, Area: 1}
	if _, e = qs.Handle(34, finish(23159)); e != nil {
		t.Fatal(e)
	}
	if e = st.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	town.Position = characters.Position{Town: 252, Area: 0, X: 500, Y: 250}
	if _, e = qs.Handle(31, req(31, 23161, 4)); e == nil {
		t.Fatal("silent truth accepted without reinforcement")
	}
	// Isolated exact legacy record mirrors the real role1 level9+9 zero choices.
	if e = st.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", dbpath)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`CREATE TABLE legacy_character(character_id INTEGER,name TEXT);CREATE TABLE legacy_character_oath_reinforce(character_id INTEGER,level INTEGER,choices BLOB)`); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO legacy_character VALUES(?,?)`, r.ID, r.Name); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO legacy_character_oath_reinforce VALUES(?,?,?)`, r.ID, 9, make([]byte, 9)); e != nil {
		t.Fatal(e)
	}
	db.Close()
	st, e = characters.Open(dbpath)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	qs.Store = st
	town.Store = st
	if e = st.EnableEpilogueQuest567(&q); e != nil {
		t.Fatal(e)
	}
	if e = st.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	if _, e = qs.Handle(31, req(31, 23161, 4)); e != nil {
		t.Fatal(e)
	}
	if e = qs.SettlePosition(); e != nil {
		t.Fatal(e)
	}
	if _, e = qs.Handle(34, finish(23161)); e == nil {
		t.Fatal("town rectangle skipped movie")
	}
	var proof silentTruthState567
	ss, _, e := proof.tryStart(silent, qs)
	if e != nil || ss == nil {
		t.Fatal("silent scene", e)
	}
	if proof.observe(qs, ss, movie(2877)) {
		t.Fatal("unloaded movie accepted")
	}
	if _, e = ss.Handle(37, make([]byte, 16)); e != nil {
		t.Fatal(e)
	}
	if proof.observe(qs, ss, movie(2878)) {
		t.Fatal("wrong movie accepted")
	}
	if !proof.observe(qs, ss, movie(2877)) {
		t.Fatal("actual movie rejected")
	}
	proof.leave(qs, ss)
	ss.Exit()
	qs.InDungeon = false
	if _, e = proof.confirm(qs, nil, req(33, 23161, 16)); e != nil {
		t.Fatal(e)
	}
	if _, e = proof.confirm(qs, nil, req(33, 23161, 16)); e != nil {
		t.Fatal(e)
	}
	if _, e = qs.Handle(34, finish(23161)); e != nil {
		t.Fatal(e)
	}
	if _, e = qs.Handle(34, finish(23161)); e != nil {
		t.Fatal(e)
	}
	items, e := st.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, it := range items {
		if it.Template == 100333487 {
			n++
		}
	}
	if n != 1 {
		t.Fatal("wrong title count", n)
	}
}
