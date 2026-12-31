package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestPeriodAvatar567Checkpoint(t *testing.T) {
	path, dir := os.Getenv("DNF_TEST_AVATAR_567"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if path == "" || dir == "" {
		t.Skip("requires 15:52 checkpoint")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "role.sqlite")
	b, err := os.ReadFile(path)
	check(err)
	check(os.WriteFile(file, b, 0600))
	db, err := characters.Open(file)
	check(err)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	roles, err := db.List(ctx)
	check(err)
	var r characters.Role
	for _, v := range roles {
		if v.ID == 4 {
			r = v
		}
	}
	if r.ID == 0 {
		t.Fatal("missing role")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	prior := itemByTemplate
	itemByTemplate = lookup.Item
	defer func() { itemByTemplate = prior; gamewire.SetPermanentItems(false, nil) }()
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), q.Source.Checksum)
	check(err)
	gamewire.SetPermanentItems(true, g.TimedItems)
	xp, err := db.TotalExperience(ctx, r.ID)
	check(err)
	var trees [2][]gamewire.Skill
	entry, err := gamewire.UserInfoAddition565(uint16(r.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480}, trees)
	check(err)
	snapshot := func() []byte {
		items, e := db.Items(ctx, r.ID)
		check(e)
		plan := []entryPacket{{"actor_detail", 0, 2, entry}}
		_, e = withEntryEquipmentCN(plan, r.ID, items, trees, xp)
		check(e)
		return plan[0].Body
	}
	before := snapshot()
	if int(before[gamewire.ActorDetail565EquipmentOffset]) != 14 {
		t.Fatal("missing worn rows")
	}
	ids := []uint32{418550093, 418560072, 418570072, 418520072, 418500081, 418530071, 418510076, 418540072}
	for _, off := range []bool{true, false} {
		for i, id := range ids {
			slot, ok := avatarPartIndex(id)
			if !ok {
				t.Fatal(id)
			}
			m := characters.BagMove{FromSpace: 1, FromSlot: uint16(i), FromID: id, ToSpace: 3, ToSlot: uint16(slot)}
			if off {
				m.FromSpace, m.ToSpace = m.ToSpace, m.FromSpace
				m.FromSlot, m.ToSlot = m.ToSlot, m.FromSlot
			}
			view, e := moveAvatarWithPreview(db, r, m, entry, trees, lookup)
			check(e)
			if len(view.frames) != 5 || len(view.frames[0].Body) != 227 || binary.LittleEndian.Uint32(view.destination[56:]) != math.MaxInt32 || !bytes.Equal(view.frames[3].Body, snapshot()) {
				t.Fatalf("incomplete appearance refresh on slot %d, off=%v", slot, off)
			}
			_, e = gamewire.ActorBasic567(view.frames[2].Body)
			check(e)
		}
	}
	if !bytes.Equal(snapshot(), before) {
		t.Fatal("re-equipping changed the login state")
	}
}
