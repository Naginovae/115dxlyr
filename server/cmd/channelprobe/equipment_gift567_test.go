package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Actual endpoints of the C19 immediately following 490043207 in CN 56.7.
// Exercise both the mode 1 login snapshot and the post-move updates.
func TestEquipmentGift567(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "weapons.sqlite")
	db, err := characters.Open(path)
	check(err)
	check(db.OpenGameplay(ctx))
	r, err := db.Create(ctx, "Blade", 0, make([]byte, 12))
	check(err)
	check(db.Close())
	const oldID = 101030782
	const newID = 101011322
	raw, err := sql.Open("sqlite", path)
	check(err)
	for i, x := range []struct {
		space    byte
		slot     uint16
		template uint32
	}{{0, 9, newID}, {3, 12, oldID}} {
		v, e := raw.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,?,?,?,48,?)", r.ID, x.space, x.slot, x.template, []string{"gift", "old"}[i])
		check(e)
		k, e := v.LastInsertId()
		check(e)
		state := gamewire.EquipmentRecord(x.slot, x.template, 48)
		if i == 0 {
			state[123] = 128
		} else {
			binary.LittleEndian.PutUint32(state[14:], 490705784)
		}
		_, e = raw.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,CURRENT_TIMESTAMP)", k, r.ID, state[:])
		check(e)
	}
	defer raw.Close()
	db, err = characters.Open(path)
	check(err)
	defer db.Close()
	prior := itemByTemplate
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[weapon]"}, id == oldID || id == newID
	}
	defer func() { itemByTemplate = prior }()
	entry, err := gamewire.UserInfoAddition565(uint16(r.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
	check(err)
	var trees [2][]gamewire.Skill
	move := func(src, dst uint32) (equipmentMoveView, error) {
		var view equipmentMoveView
		_, e := db.SwapEquipmentSlotsCN(ctx, r.ID, 0, 9, 3, 12, src, dst, view.prepare(9, 12, r, entry, trees, 47))
		return view, e
	}
	v, err := move(newID, oldID)
	check(err)
	if len(v.frames) != 3 || v.destination[123] != 128 || binary.LittleEndian.Uint16(v.destination[:]) != 12 || binary.LittleEndian.Uint32(v.source[14:]) != 490705784 || !bytes.Contains(v.frames[2].Body, v.destination[:]) {
		t.Fatal("lost gift restriction or previous weapon enchant")
	}
	items, err := db.Items(ctx, r.ID)
	check(err)
	plan := []entryPacket{{"actor_detail", 0, 2, entry}}
	_, err = withEntryEquipmentCN(plan, r.ID, items, trees, 47)
	check(err)
	if !bytes.Equal(plan[0].Body, v.frames[1].Body) {
		t.Fatal("login and equip detail differ")
	}
	v, err = move(oldID, newID)
	check(err)
	if v.source[123] != 128 || binary.LittleEndian.Uint16(v.source[:]) != 9 {
		t.Fatal("lost restriction on return to bag")
	}
	// Unknown bits must still be rejected before commit. Both endpoints and
	// the previously cached view remain valid for subsequent requests.
	bad := v.source
	bad[123] |= 1
	_, err = raw.Exec("UPDATE item_growth SET state=? WHERE item_id=(SELECT id FROM items WHERE origin='gift')", bad[:])
	check(err)
	v, err = move(newID, oldID)
	if err == nil || !strings.Contains(err.Error(), "unmodelled") || len(v.frames) != 0 {
		t.Fatalf("inconsistent preview: %v", err)
	}
	items, err = db.Items(ctx, r.ID)
	check(err)
	if len(items) != 2 || items[0].Template != newID || items[0].Slot != 9 || items[1].Template != oldID || items[1].Slot != 12 {
		t.Fatal("preview failure committed the exchange")
	}
}

// Use a backup of the 15:41 session, never a live writable save.
func TestEquipmentGift567Checkpoint(t *testing.T) {
	path, dir := os.Getenv("DNF_TEST_SWAP_567"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if path == "" || dir == "" {
		t.Skip("requires the 15:41 checkpoint and matching local catalog")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(t.TempDir(), "copy.sqlite")
	data, err := os.ReadFile(path)
	check(err)
	check(os.WriteFile(file, data, 0600))
	db, err := characters.Open(file)
	check(err)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	db.EnableSkillEnhancement567()
	roles, err := db.List(ctx)
	check(err)
	var r characters.Role
	for _, v := range roles {
		if v.ID == 3 {
			r = v
		}
	}
	if r.ID == 0 {
		t.Fatal("missing character")
	}
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	src := q.Source.Checksum
	st, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(err)
	gp, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(err)
	h, err := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	check(err)
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	prior, priorFame := itemByTemplate, fameByTemplate
	itemByTemplate = lookup.Item
	fameByTemplate = func(id uint32) (uint32, error) { return gp.EquipmentFame(id, lookup) }
	defer func() { itemByTemplate = prior; fameByTemplate = priorFame; gamewire.SetPermanentItems(false, nil) }()
	gamewire.SetPermanentItems(true, gp.TimedItems)
	xp, err := db.TotalExperience(ctx, r.ID)
	check(err)
	prof, err := st.Profession(r.Profession)
	check(err)
	trees, _, err := loadRoleSkillTrees(db, r, st, gp, h)
	check(err)
	opts, err := db.LoadSkillOptions(ctx, r, src)
	check(err)
	entry, err := gamewire.UserInfoAddition565(uint16(r.ID), prof.Attributes, trees)
	check(err)
	check(gamewire.SetActorDetailSkillOptions565(entry, opts))
	login := func() []byte {
		t.Helper()
		items, e := db.Items(ctx, r.ID)
		check(e)
		plan := []entryPacket{{"actor_detail", 0, 2, entry}}
		_, e = withEntryEquipmentCN(plan, r.ID, items, trees, xp)
		check(e)
		if plan[0].Body[gamewire.ActorDetail565EquipmentOffset] != 25 {
			t.Fatal("incomplete worn set")
		}
		return plan[0].Body
	}
	before := login()
	for _, pair := range [][2]uint32{{101030782, 101011322}, {101011322, 101030782}} {
		var v equipmentMoveView
		_, err = db.SwapEquipmentSlotsCN(ctx, r.ID, 0, 9, 3, 12, pair[0], pair[1], v.prepare(9, 12, r, entry, trees, xp))
		check(err)
		if len(v.frames) != 3 || !bytes.Equal(login(), v.frames[1].Body) {
			t.Fatal("post-move role changed at login")
		}
		_, err = gamewire.ActorBasic567(v.frames[0].Body)
		check(err)
		if v.destination[123]|v.source[123] != 0x80 {
			t.Fatal("missing armory flag")
		}
	}
	if !bytes.Equal(before, login()) {
		t.Fatal("re-equipping changed town state")
	}
}
