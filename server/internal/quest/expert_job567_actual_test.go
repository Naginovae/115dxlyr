package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestAllFourExpertEntryQuestsConsumeAndPersist567Actual(t *testing.T) {
	const hash = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("actual CN 567 catalog")
	}
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	experts, e := catalog.LoadExpertJobs(filepath.Join(dir, "expert-jobs.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []uint16{2702, 2708, 2710, 2712} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "expert.db")
			s, e := characters.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { s.Close() }()
			ctx := context.Background()
			for _, open := range []func(context.Context) error{s.OpenGameplay, s.OpenQuests} {
				if e = open(ctx); e != nil {
					t.Fatal(e)
				}
			}
			r, e := s.Create(ctx, "Expert", 11, make([]byte, 12))
			if e != nil {
				t.Fatal(e)
			}
			if e = s.MarkTutorialComplete(ctx, r.ID, hash); e != nil {
				t.Fatal(e)
			}
			r.Level = 20
			if _, _, e = s.AddExperience(ctx, r.ID, "fixture-level", g.ExperienceForLevel(20), g.Level); e != nil {
				t.Fatal(e)
			}
			session := Session{ExpertJobs: &experts, Store: s, Role: r, Starter: &c, Gameplay: &g, Catalog: &qc}
			accept := append(binary.LittleEndian.AppendUint16([]byte{31, 0}, id), make([]byte, 12)...)
			session.Role.Level = 19
			if _, e = session.Handle(31, accept); e == nil {
				t.Fatal("underlevel accepted")
			}
			session.Role.Level = 20
			if _, e = session.Handle(31, accept); e != nil {
				t.Fatal(e)
			}
			finish := append(binary.LittleEndian.AppendUint16([]byte{34, 0}, id), 255, 255, 0, 0, 255, 255)
			if _, e = session.Handle(34, finish); e == nil {
				t.Fatal("missing materials accepted")
			}
			state, e := s.ExpertJob(ctx, r.ID)
			if e != nil || state.Type != 0 {
				t.Fatal(state, e)
			}
			materials, _, e := catalog.QuestDelivery(qc.Quests[uint32(id)])
			if e != nil {
				t.Fatal(e)
			}
			for _, m := range materials {
				if _, e = s.GrantBagItem(ctx, r.ID, fmt.Sprint(m.Template), m.Template, m.Amount+1, 0, "[material]"); e != nil {
					t.Fatal(e)
				}
			}
			packets, e := session.Handle(34, finish)
			if e != nil {
				t.Fatal(e)
			}
			if len(packets) < 3 || packets[0].ID != 2 || packets[1].ID != 205 || packets[2].ID != 34 {
				t.Fatal("missing expert initialization before completion")
			}
			state, e = s.ExpertJob(ctx, r.ID)
			if e != nil || state.Type == 0 || state.Level != 1 {
				t.Fatal(state, e)
			}
			if len(state.Skills) == 0 {
				t.Fatal("expert skill absent")
			}
			learned, err := s.LoadLearnedSkills(ctx, r.ID, hash)
			if err != nil {
				t.Fatal(err)
			}
			for _, tree := range learned {
				found := false
				for _, sk := range tree {
					found = found || sk.ID == state.Skills[0].ID && sk.Level == state.Skills[0].Level && sk.Spent == 0
				}
				if !found {
					t.Fatal("expert skill not committed")
				}
			}
			if _, e = session.Handle(34, finish); e != nil {
				t.Fatal("receipt replay", e)
			}
			items, e := s.Items(ctx, r.ID)
			if e != nil {
				t.Fatal(e)
			}
			for _, m := range materials {
				var total uint32
				for _, item := range items {
					if item.Template == m.Template {
						total += item.Quantity
					}
				}
				if total != 1 {
					t.Fatal("material debit", m, total)
				}
			}
			s.Close()
			s, e = characters.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			restored, e := s.ExpertJob(ctx, r.ID)
			if e != nil || restored.Type != state.Type {
				t.Fatal("reopen", restored, e)
			}
			session.Store = s
			other := uint16(2702)
			if other == id {
				other = 2712
			}
			if _, e = session.Handle(31, append(binary.LittleEndian.AppendUint16([]byte{31, 0}, other), make([]byte, 12)...)); e == nil {
				t.Fatal("second profession accepted")
			}
		})
	}
}
