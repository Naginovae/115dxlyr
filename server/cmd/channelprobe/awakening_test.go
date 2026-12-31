package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestAwakeningCNRequest(t *testing.T) {
	for _, body := range [][]byte{nil, {255, 1}, {255, 1, 0, 0, 0, 0, 0, 0, 0}, {255, 1, 0, 0, 0, 0, 0, 1}, {255, 0, 0, 0, 0, 0, 0, 0}, {255, 4, 0, 0, 0, 0, 0, 0}, {255, 1, 1, 0, 0, 0, 0, 0}} {
		if _, err := awakeningTarget(body); err == nil {
			t.Fatalf("accepted %x", body)
		}
	}
	stage, e := awakeningTarget([]byte{255, 1, 0, 0, 0, 0, 0, 0})
	if e != nil || stage != 1 {
		t.Fatalf("first awakening: %d %v", stage, e)
	}
}

// The input file must be a checkpoint, not a live SQLite file. Every
// transition, including the observed GM title move, uses a temporary copy.
func TestAwakeningAndGMTitleCheckpoint(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_AWAKENING_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("supply a post-story level 115 checkpoint with 100331747 in bag 15")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	raw, e := os.ReadFile(save)
	check(e)
	path := filepath.Join(t.TempDir(), "temp.sqlite")
	check(os.WriteFile(path, raw, 0600))
	store, e := characters.Open(path)
	check(e)
	defer store.Close()
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(e)
	src := qc.Source.Checksum
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(e)
	gp, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	check(e)
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	check(e)
	defer a.Close()
	a.SetPermanentItems(true)
	eq, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	old := itemByTemplate
	itemByTemplate = eq.Item
	defer func() { itemByTemplate = old }()
	roles, e := store.List(ctx)
	check(e)
	pos := slices.IndexFunc(roles, func(r characters.Role) bool {
		return r.Profession == 11 && r.Growth == 1 && r.Level == 115 && r.Awakening == 0
	})
	if pos < 0 {
		t.Fatal("expected unawakened 115 female slayer")
	}
	r := roles[pos]
	p, e := starter.Profession(r.Profession)
	check(e)
	before, e := store.Items(ctx, r.ID)
	check(e)
	title, ok := findSlotItem(before, 0, 15)
	if !ok || title.Template != 100331747 {
		t.Fatal("missing GM title")
	}
	points, e := store.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
	check(e)
	oldTrees, _, e := loadRoleSkillTrees(store, r, starter, gp, h)
	check(e)
	base, e := gamewire.UserInfoAddition565(uint16(r.ID), p.Attributes, oldTrees)
	check(e)
	start, e := store.Quests(ctx, r.ID, src)
	check(e)
	if _, e = awakenInTown(store, r, starter, &qc, gp, h, base, []byte{255, 2, 0, 0, 0, 0, 0, 0}); e == nil {
		t.Fatal("skipped first awakening")
	}
	if _, e = awakenInTown(store, r, starter, &qc, gp, h, nil, []byte{255, 1, 0, 0, 0, 0, 0, 0}); e == nil {
		t.Fatal("invalid detail baseline accepted")
	}
	roles, e = store.List(ctx)
	check(e)
	if roles[pos].Awakening != 0 {
		t.Fatal("failure modified role")
	}
	var current [2][]gamewire.Skill
	for stage := byte(1); stage <= 3; stage++ {
		req := []byte{255, stage, 0, 0, 0, 0, 0, 0}
		up, e := awakenInTown(store, r, starter, &qc, gp, h, base, req)
		check(e)
		pk := up.packets
		if len(pk) != 4 || pk[0].ID != 2 || pk[1].ID != 19 || pk[2].ID != 2 || pk[3].ID != 2177 || pk[3].Kind != 1 ||
			!bytes.Equal(pk[3].Body, []byte{1, 0, 0, 0, 0, 0, 0, 0}) || !gamewire.IsEntry565ActorDetail(pk[2].Body) {
			t.Fatal("incorrect refresh sequence")
		}
		basic := pk[0].Body
		if !gamewire.IsEntry565ActorBasic(basic) || basic[190+int(binary.LittleEndian.Uint32(basic[185:]))] != stage<<4|1 {
			t.Fatal("incorrect awakened display")
		}
		r = up.role
		current = up.trees
		again, e := awakenInTown(store, r, starter, &qc, gp, h, base, req)
		check(e)
		if !reflect.DeepEqual(current, again.trees) || again.role.Awakening != stage {
			t.Fatal("retry altered grants")
		}
		for ti, tree := range current {
			levels := map[uint16]byte{}
			for _, sk := range tree {
				levels[sk.ID] = sk.Level
			}
			if levels[52] != 1 || levels[54] != 14 || stage >= 2 && (levels[103] != 1 || levels[100] != 7) || stage >= 3 && levels[53] != 1 || levels[149] != 0 || levels[260] != 0 {
				t.Fatalf("incorrect CN stage %d tree %d: %v", stage, ti, levels)
			}
			for _, sk := range oldTrees[ti] {
				if !slices.ContainsFunc(tree, func(s gamewire.Skill) bool { return s.ID == sk.ID && s.Slot == sk.Slot && s.Level >= sk.Level }) {
					t.Fatalf("lost existing skill %+v", sk)
				}
			}
		}
		t.Logf("stage=%d growth=%02x skills=%d/%d", stage, r.PackedGrowth(), len(current[0]), len(current[1]))
		if stage == 2 {
			// The level 95 transitional passive is only available before
			// third awakening. Check the real purchase and SP refund path.
			req := []byte{255, 1, 4, 1, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
			next, _, e := purchaseSkillPlan(store, r, starter, gp, h, current, req)
			check(e)
			reduced, e := store.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
			check(e)
			if !slices.ContainsFunc(next[0], func(s gamewire.Skill) bool { return s.ID == 260 && s.Level == 1 }) ||
				reduced != [2]uint16{points[0] - 60, points[1] - 60} {
				t.Fatalf("second awakening skill not charged correctly: %v", reduced)
			}
		}
	}
	updated, e := store.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
	check(e)
	after, e := store.Quests(ctx, r.ID, src)
	check(e)
	if points != updated || !reflect.DeepEqual(start, after) {
		t.Fatal("awakening spent SP or changed quests")
	}
	packet, e := hex.DecodeString("000f00e3f0fa0501000000030d000000000000000000ffffffff000000000000")
	check(e)
	move, e := characters.DecodeBagMove(packet)
	check(e)
	if move.FromID != title.Template || move.FromSlot != 15 || move.ToSlot != 13 {
		t.Fatal("incorrect captured move")
	}
	def, ok := eq.Item(move.FromID)
	if !ok || def.Kind != "[title name]" {
		t.Fatal("title metadata unavailable")
	}
	check(checkEquipmentSlotFit(def, true, move.FromSlot, move.ToSlot))
	result, e := store.SwapEquipmentSlots(ctx, r.ID, move.FromSpace, move.FromSlot, move.ToSpace, move.ToSlot, move.FromID, move.ToID)
	check(e)
	worn, e := store.Items(ctx, r.ID)
	check(e)
	_, row, e := equipmentMoveRecords(result, worn, 15, 13)
	check(e)
	if binary.LittleEndian.Uint32(row[2:]) != title.Template || binary.LittleEndian.Uint16(row[:]) != 13 {
		t.Fatal("wrong title record")
	}
	basic, e := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, worn)
	check(e)
	if basic[190+int(binary.LittleEndian.Uint32(basic[185:]))] != 0x31 {
		t.Fatal("wearing reset awakening")
	}
	xp, e := store.TotalExperience(ctx, r.ID)
	check(e)
	_, e = equipmentDetailBody(base, r.ID, worn, current, xp)
	check(e)
	check(store.Close())
	reopened, e := characters.Open(path)
	check(e)
	defer reopened.Close()
	roles, e = reopened.List(ctx)
	check(e)
	r = roles[pos]
	learned, _, e := loadRoleSkillTrees(reopened, r, starter, gp, h)
	check(e)
	if r.Awakening != 3 || !reflect.DeepEqual(learned, current) {
		t.Fatal("stage or skills lost on relogin")
	}
	worn, e = reopened.Items(ctx, r.ID)
	check(e)
	found, ok := findSlotItem(worn, 3, 13)
	if !ok || found.ID != title.ID || found.Template != title.Template {
		t.Fatal("worn title lost")
	}
	check(checkEquipmentSlotFit(def, false, 13, 15))
	_, e = reopened.SwapEquipmentSlots(ctx, r.ID, 3, 13, 0, 15, title.Template, 0)
	check(e)
	restored, e := reopened.Items(ctx, r.ID)
	check(e)
	if !reflect.DeepEqual(before, restored) {
		t.Fatal("title roundtrip changed inventory")
	}
	purchase := []byte{255, 1, 149, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	advanced, _, e := purchaseSkillPlan(reopened, r, starter, gp, h, learned, purchase)
	check(e)
	paid, e := reopened.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
	check(e)
	if !slices.ContainsFunc(advanced[0], func(s gamewire.Skill) bool { return s.ID == 149 && s.Level == 4 }) || paid != [2]uint16{points[0] - 500, points[1] - 500} {
		t.Fatalf("third awakening skill cost or level incorrect: %v", paid)
	}
	purchase[4] = 1
	_, _, e = purchaseSkillPlan(reopened, r, starter, gp, h, advanced, purchase)
	check(e)
	repaid, e := reopened.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
	check(e)
	if repaid != points {
		t.Fatal("SP mismatch after skill reset")
	}
	t.Logf("title %d bag 15 -> worn 13 -> relog -> bag 15, unchanged SP=%v", title.Template, points)
	// First-ever automatic allocation from the CN client after awakening.
	all, e := hex.DecodeString("001995000004350000063000000b650000126700000d2100002b66000015f8000017f600001c340000161b000024120000260f00001b09000029990000051a0000020e00000a0c00002e0500000cba00000a0d0000011100000a1000001302000002aa0000010101010f0001000000001b000100000000660001000000000109000100000001000f000200000001001b000200000001006600020000000100f8000100000001000d6a8b070000000000")
	check(e)
	next, ack, e := purchaseSkillPlan(reopened, r, starter, gp, h, learned, all)
	check(e)
	left, e := reopened.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
	check(e)
	options, e := reopened.LoadSkillOptions(ctx, r, src)
	check(e)
	if len(next[0]) <= len(learned[0]) || ack[0].Body[6] != 25 || left != [2]uint16{10, 10} || options[0].Points != 0 || options[1].Points != 5 {
		t.Fatalf("first allocation failed: SP %v, VP %d/%d", left, options[0].Points, options[1].Points)
	}
	t.Logf("first automatic allocation: 25 changes, SP %v -> %v", points, left)
}
