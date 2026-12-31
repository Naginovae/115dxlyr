package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestSkillChaser567Replay(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		dir = "../../catalogs/cn-permanent"
	}
	if _, err := os.Stat(filepath.Join(dir, "starter.json")); os.IsNotExist(err) {
		t.Skip("requires CN starter and gameplay catalogs")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	const source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	base, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(err)
	c, err := base.WithSkillRules567()
	check(err)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(err)
	h, err := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), source)
	check(err)
	p, err := c.Profession(3)
	check(err)
	total, err := g.LevelSP(115)
	check(err)

	// Model the level-115, unawakened battle mage without touching a player DB.
	path := filepath.Join(t.TempDir(), "chaser.sqlite")
	open := func() *characters.Store {
		t.Helper()
		s, err := characters.Open(path)
		check(err)
		t.Cleanup(func() { s.Close() })
		s.EnableSkillEnhancement567()
		check(s.OpenGameplay(ctx))
		check(s.OpenLearnedSkills(ctx))
		return s
	}
	db := open()
	opts := make([]byte, 12)
	opts[4], opts[6] = 255, 3
	r, err := db.Create(ctx, "Chaser", 3, opts)
	check(err)
	_, err = db.EnsureInitial(ctx, r, c)
	check(err)
	_, _, err = db.AddExperience(ctx, r.ID, "chaser-115", g.ExperienceForLevel(115), g.Level)
	check(err)
	roles, err := db.List(ctx)
	check(err)
	r = roles[0]
	if r.Level != 115 || r.Growth != 3 || r.Awakening != 0 {
		t.Fatalf("unexpected level, growth, awakening: %d %d %d", r.Level, r.Growth, r.Awakening)
	}
	initial, _, err := loadRoleSkillTrees(db, r, c, g, h)
	check(err)
	detail, err := gamewire.UserInfoAddition565(uint16(r.ID), p.Attributes, initial)
	check(err)
	// C29 from the rejected purchase, one increase on page zero.
	request, err := hex.DecodeString("0001a8010001000000007ead07bf0000")
	check(err)
	next, packets, err := skillPagePlan(29, db, r, c, g, h, initial, request, detail)
	check(err)
	if len(packets) != 3 || packets[0].ID != 29 || packets[1].ID != 19 || packets[2].ID != 37 {
		t.Fatal("missing purchase acknowledgement or skill refresh")
	}
	ack := packets[0].Body
	if len(ack) < 12 || ack[0] != 1 || ack[1] != 0 || binary.LittleEndian.Uint16(ack[2:]) != total ||
		ack[6] != 1 || binary.LittleEndian.Uint16(ack[8:]) != 424 || ack[10] != 1 {
		t.Fatalf("incorrect skill 424 receipt %x", ack)
	}
	check(db.Close())
	db = open()
	learned, err := db.LoadLearnedSkills(ctx, r.ID, source)
	check(err)
	if len(learned[0]) != 1 || learned[0][0] != (characters.LearnedSkill{ID: 424, Level: 1, Spent: 0}) || len(learned[1]) != 0 {
		t.Fatalf("incorrect purchase after reconnect: %v", learned)
	}
	reloaded, info, err := loadRoleSkillTrees(db, r, c, g, h)
	check(err)
	if !reflect.DeepEqual(next, reloaded) || !bytes.Equal(info, packets[1].Body) ||
		len(reloaded[0]) != len(initial[0])+1 || !reflect.DeepEqual(initial[1], reloaded[1]) {
		t.Fatal("skill 424 changed layout or disappeared after reconnect")
	}
	reset := []byte{0, 0, 7, 0, 0, 0, 0, 0}
	cleared, replies, err := skillPagePlan(483, db, r, c, g, h, reloaded, reset, detail)
	check(err)
	if !reflect.DeepEqual(cleared, initial) || len(replies) != 3 || replies[0].ID != 483 || replies[0].Body[0] != 1 {
		t.Fatal("reset failed to restore the original skill trees")
	}
	learned, err = db.LoadLearnedSkills(ctx, r.ID, source)
	check(err)
	points, err := db.RemainingSkillPoints(ctx, r.ID, r.Level, g)
	check(err)
	if len(learned[0])+len(learned[1]) != 0 || points != [2]uint16{total, total} {
		t.Fatalf("reset left learned rows or refunded free SP: %v %v", learned, points)
	}
	for _, stage := range []byte{2, 3} {
		r.Awakening = stage
		pages, _, err := loadRoleSkillTrees(db, r, c, g, h)
		check(err)
		for i, page := range pages {
			ranks := map[uint16]byte{}
			for _, sk := range page {
				ranks[sk.ID] = sk.Level
			}
			if ranks[423] != 0 || (stage == 2 && ranks[422] != 0) || (stage == 3 && (ranks[422] != 1 || ranks[397] == 0)) {
				t.Fatalf("incorrect battle mage grants at stage %d, page %d: %v", stage, i, ranks)
			}
		}
	}
}
