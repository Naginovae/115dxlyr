package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestEsperar567PurchaseRelog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	migrated := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || migrated == "" {
		t.Skip("current and migrated fixtures required")
	}
	ck := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	const src = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	ck(e)
	c, e = c.WithSkillRules567()
	ck(e)
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	ck(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	ck(e)
	ctx := t.Context()
	for _, actual := range []bool{false, true} {
		name := "new"
		if actual {
			name = "migrated"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "skills.sqlite")
			if actual {
				in, e := os.Open(migrated)
				ck(e)
				out, e := os.Create(path)
				ck(e)
				_, e = io.Copy(out, in)
				ck(e)
				ck(out.Close())
				ck(in.Close())
			}
			db, e := characters.Open(path)
			ck(e)
			db.EnableSkillEnhancement567()
			ck(db.OpenGameplay(ctx))
			ck(db.OpenLearnedSkills(ctx))
			var r characters.Role
			if !actual {
				opt := make([]byte, 12)
				opt[4], opt[6] = 255, 3
				r, e = db.Create(ctx, "Esperar", 3, opt)
				ck(e)
				_, e = db.EnsureInitial(ctx, r, c)
				ck(e)
				_, _, e = db.AddExperience(ctx, r.ID, "esperar115", g.ExperienceForLevel(115), g.Level)
				ck(e)
				ck(db.Close())
				raw, e := sql.Open("sqlite", path)
				ck(e)
				_, e = raw.Exec("UPDATE characters SET awakening=3 WHERE id=?", r.ID)
				ck(e)
				ck(raw.Close())
				db, e = characters.Open(path)
				ck(e)
				db.EnableSkillEnhancement567()
			}
			roles, e := db.List(ctx)
			ck(e)
			for _, x := range roles {
				if x.Profession == 3 && x.Growth == 3 {
					r = x
					break
				}
			}
			if r.Level != 115 || r.Awakening != 3 {
				t.Fatal(r.ID, r.Level, r.Awakening)
			}
			trees, _, e := loadRoleSkillTrees(db, r, c, g, h)
			ck(e)
			var prereq, already bool
			for _, s := range trees[0] {
				if s.ID == 397 && s.Level >= 1 {
					prereq = true
				}
				if s.ID == 422 {
					already = true
				}
			}
			if !prereq || already {
				t.Fatal("fixture lacks 397 or already has 422", prereq, already)
			}
			p, e := c.Profession(3)
			ck(e)
			baseline, e := gamewire.UserInfoAddition565(uint16(r.ID), p.Attributes, trees)
			ck(e)
			before, e := db.RemainingSkillPoints(ctx, r.ID, r.Level, g)
			ck(e)
			req, e := hex.DecodeString("0001a6010001000000007ead07bf0000")
			ck(e)
			next, packets, e := skillPagePlan(29, db, r, c, g, h, trees, req, baseline)
			ck(e)
			if len(packets) != 3 || packets[0].Body[0] != 1 {
				t.Fatal("no purchase ack")
			}
			found := false
			for _, s := range next[0] {
				if s.ID == 422 && s.Level == 1 {
					found = true
				}
			}
			if !found {
				t.Fatal("passive missing")
			}
			ck(db.Close())
			db, e = characters.Open(path)
			ck(e)
			defer db.Close()
			db.EnableSkillEnhancement567()
			_, body, e := loadRoleSkillTrees(db, r, c, g, h)
			ck(e)
			if !bytes.Equal(body, packets[1].Body) {
				t.Fatal("skill change missing after reconnect")
			}
			after, e := db.RemainingSkillPoints(ctx, r.ID, r.Level, g)
			ck(e)
			if before != after {
				t.Fatalf("0SP skill changed points %v %v", before, after)
			}
		})
	}
}
