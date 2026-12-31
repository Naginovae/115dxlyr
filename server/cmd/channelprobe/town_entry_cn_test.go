package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/world"
)

func TestTownEntryCNOrder(t *testing.T) {
	plan := []entryPacket{
		{Name: "selection", Kind: 1, ID: 4}, {Name: "actor_basic", ID: 2},
		{Name: "actor_placement", ID: 23}, {Name: "area_actor_binding", ID: 24},
		{Name: "actor_detail", ID: 2}, {Name: "initial_skills", ID: 19},
		{Name: "world_initialization_complete", ID: 124},
	}
	plan, err := withSelectionStateSnapshots(plan, 0, nil, []byte{16})
	if err != nil {
		t.Fatal(err)
	}
	qp := []quest.Packet{{ID: 342}, {ID: 291}, {ID: 21}}
	next, err := townEntryCN(plan, []byte{0}, qp)
	if err != nil {
		t.Fatal(err)
	}
	var ids []uint16
	for _, p := range next {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []uint16{4, 1370, 2, 2310, 426, 19, 1485, 2, 342, 291, 21, 124, 23, 24}) {
		t.Fatal(ids)
	}
	if _, err := townEntryCN(append(plan, plan[3]), []byte{0}, qp); err == nil {
		t.Fatal("duplicate placement")
	}
	if _, err := townEntryCN(plan[:5], []byte{0}, qp); err == nil {
		t.Fatal("truncated plan")
	}
}

// Exercise the full login and the three rejected requests on a private
// checkpoint. No dialogue or progress is completed on the running server.
func TestTownEntryCNCheckpoint(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_LOGIN_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("requires a 214 login checkpoint")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	raw, e := os.ReadFile(save)
	check(e)
	path := filepath.Join(t.TempDir(), "login.sqlite")
	check(os.WriteFile(path, raw, 0600))
	db, e := characters.Open(path)
	check(e)
	defer func() { db.Close() }()
	ctx := t.Context()
	roles, e := db.List(ctx)
	check(e)
	i := slices.IndexFunc(roles, func(r characters.Role) bool { return r.Name == "214" && r.Level == 115 })
	if i < 0 {
		t.Fatal("missing 214")
	}
	r := roles[i]
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(e)
	src := qc.Source.Checksum
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(e)
	hotbar, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	check(e)
	gp, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(e)
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	check(e)
	defer a.Close()
	lookup, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	old, oldFame := itemByTemplate, fameByTemplate
	itemByTemplate = lookup.Item
	fameByTemplate = func(id uint32) (uint32, error) { return gp.EquipmentFame(id, lookup) }
	defer func() { itemByTemplate, fameByTemplate = old, oldFame }()
	s := quest.Session{Store: db, Role: r, Starter: &starter, Gameplay: &gp, Catalog: &qc, World: &world.Session{Role: r, Store: db, Position: characters.Position{Town: 38, Area: 1}}}
	login := func(want byte) {
		t.Helper()
		st, e := db.EnsureInitial(ctx, r, starter)
		check(e)
		if st.BirthStage != "complete" {
			t.Fatal(st.BirthStage)
		}
		st.Learned, e = db.LoadLearnedSkills(ctx, r.ID, src)
		check(e)
		st.SkillOptions, e = db.LoadSkillOptions(ctx, r, src)
		check(e)
		st.RemainingSP, e = db.RemainingSkillPoints(ctx, r.ID, r.Level, gp)
		check(e)
		layout, e := db.LoadSkillLayout(ctx, r.ID, src)
		check(e)
		items, e := db.Items(ctx, r.ID)
		check(e)
		xp, e := db.TotalExperience(ctx, r.ID)
		check(e)
		prof, e := starter.Profession(r.Profession)
		check(e)
		trees, e := skillTreesForRole(r, prof, st, hotbar, layout)
		check(e)
		plan, e := prepareEntryFor(1, 2033, 0, r, st, starter, hotbar, layout)
		check(e)
		plan = withInventory(plan, items, r.Level, xp, vaultContents{Capacity: 8}, st.RemainingSP)
		ui, e := db.UIGuides(ctx, r.ID)
		check(e)
		plan, e = withSelectionStateSnapshots(plan, 0, nil, ui)
		check(e)
		base, e := withEntryEquipmentCN(plan, r.ID, items, trees, xp)
		check(e)
		guide, e := skillGuideSnapshotCN(db, r.ID, st.SkillOptions)
		check(e)
		if guide[0] == 0 || st.SkillOptions[0].Points != 0 {
			t.Fatal("missing completed skill choices")
		}
		qp, e := s.RefreshAfterStorySkip()
		check(e)
		plan, e = townEntryCN(plan, guide, qp)
		check(e)
		flags, e := db.EquipmentSlotFlags(ctx, r.ID)
		check(e)
		if flags != want {
			t.Fatalf("incorrect flags %x", flags)
		}
		var detail []byte
		for _, p := range plan {
			if p.Name == "actor_detail" {
				detail = p.Body
			}
			if p.ID == 124 {
				break
			}
		}
		check(gamewire.SetActorDetailEquipmentSlots565(detail, flags))
		const off = gamewire.ActorDetail565EquipmentOffset
		if detail[off] == 0 || detail[off+1] != 12 || binary.LittleEndian.Uint32(detail[off+2:]) != 101031211 ||
			detail[20] != want>>4 || detail[off-1] != want&3 || base[off] != 0 || !bytes.Equal(guide, plan[slices.IndexFunc(plan, func(p entryPacket) bool { return p.ID == 1485 })].Body) {
			t.Fatal("login lost weapon, skill guide or slot state")
		}
	}
	login(0)
	for _, q := range []uint16{650, 649, 2636} {
		b := make([]byte, 16)
		binary.LittleEndian.PutUint16(b[2:], q)
		b[0] = 31
		_, e = s.Handle(31, b)
		check(e)
		b[0] = 34
		copy(b[4:], []byte{255, 255, 1, 0, 255, 255})
		_, e = s.Handle(34, b)
		check(e)
	}
	db.Close()
	db, e = characters.Open(path)
	check(e)
	s.Store, s.World.Store = db, db
	login(0x13)
}
