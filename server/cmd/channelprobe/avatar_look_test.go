package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

const (
	cloneWeaponCN = 401500535
	lookWeaponCN  = 101600018
)

func TestAvatarCloneWeaponPVF(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires local CN equipment scripts")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	eq, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	previous := itemByTemplate
	defer func() { itemByTemplate = previous }()
	// A lightweight shop row doesn't have the full category section.
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[weapon avatar]"}, true
	}
	for id, expected := range map[uint32]bool{cloneWeaponCN: true, lookWeaponCN: false} {
		it, ok := eq.Item(id)
		part, clone, known := avatarRuleFor(eq)(id)
		if !ok || !known || clone != expected || part != 10 {
			t.Fatalf("id=%d pvf=%v kind=%q category=%v part=%d clone=%t", id, ok, it.Kind, catalog.SectionTokens(it.Source, "[item category]"), part, clone)
		}
	}
	// Complete the local 56.7.15 kind-14 set through a linked appearance.
	clothes := []uint32{401550235, 401560163, 401570127, 401500203, 401510172, 401540172, 401520151, 401530138}
	var worn []characters.Item
	for slot, template := range clothes {
		worn = append(worn, characters.Item{ID: int64(slot + 1), Slot: uint16(slot), Template: template, Space: 3})
	}
	base, err := gamewire.UserInfoBasic565WithEquipment(3, "ABC", 0, 0x31, 115, worn)
	if err != nil {
		t.Fatal(err)
	}
	// Use an actual same-part clone from the current native PVF,
	// and its owned source instance. The local implementation rejects fake
	// containers and stale source IDs rather than rendering from a naked ID.
	var clone uint32
	for _, id := range []uint32{401500167, 401500576, 101500824} {
		if part, cl, ok := avatarRuleFor(eq)(id); ok && cl && part == 3 {
			clone = id
			break
		}
	}
	if clone == 0 {
		t.Fatal("no known local coat clone in real PVF")
	}
	worn[3].AvatarLook = &characters.AvatarLook{Instance: 9, Template: clothes[3], Slot: 3}
	worn[3].Template = clone
	worn = append(worn, characters.Item{ID: 9, Space: 1, Slot: 3, Template: clothes[3]})

	linked, err := gamewire.UserInfoBasic565WithEquipment(3, "ABC", 0, 0x31, 115, worn)
	if err != nil {
		t.Fatal(err)
	}
	var session artifactSession567
	r := characters.Role{ID: 3, Profession: 0, Level: 115}
	session.syncOutfit(eq, r, worn)
	visual, err := session.project(linked, true)
	base[138], base[139] = 1, 14
	if err != nil || !bytes.Equal(visual, base) || bytes.Equal(visual, linked) {
		t.Fatal("cloned artifact outfit lost its visual or summon", err)
	}
	session.form = 3
	worn[3].AvatarLook.Instance++
	worn[8].ID++
	session.syncOutfit(eq, r, worn)
	if session.form != 1 {
		t.Fatal("new clone source inherited the prior mount")
	}
}

func TestAvatarCloneWeaponMoveRelogAndClear(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "avatars.sqlite")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	prior := itemByTemplate
	defer func() { itemByTemplate = prior }()
	const coat = 412500081
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		item := catalog.Item{ID: id, Kind: "[weapon avatar]"}
		switch id {
		case cloneWeaponCN:
			item.Source.Cells = []pvf.Token{{Type: 3, Text: "[item category]"}, {Type: 7, Text: "clear avatar"}}
		case lookWeaponCN:
		case coat:
			item.Kind = "[coat avatar]"
		default:
			return catalog.Item{}, false
		}
		return item, true
	}
	db, err := characters.Open(path)
	check(err)
	defer func() { db.Close() }()
	check(db.OpenGameplay(ctx))
	check(db.OpenAdmin(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	r, err := db.Create(ctx, "克隆重登", 0, make([]byte, 10))
	check(err)
	_, err = db.EnsureInitial(ctx, r, catalog.Starter{Professions: []catalog.Profession{{ID: 0}}})
	check(err)
	_, err = db.AdminGrant(ctx, "avatar-clone-case-567", r.ID, []characters.AdminGift{
		{Template: cloneWeaponCN, Count: 2, Kind: "[weapon avatar]", Avatar: true},
		{Template: lookWeaponCN, Count: 2, Kind: "[weapon avatar]", Avatar: true},
		{Template: coat, Count: 1, Kind: "[coat avatar]", Avatar: true},
	})
	check(err)
	for slot, id := range map[uint16]uint32{0: cloneWeaponCN, 2: lookWeaponCN} {
		_, err = db.SwapEquipmentSlots(ctx, r.ID, 1, slot, 1, 23+slot/2, id, 0)
		check(err)
	}
	var trees [2][]gamewire.Skill
	entry, err := gamewire.UserInfoAddition565(uint16(r.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480}, trees)
	check(err)
	wear := func(slot uint16, id, old uint32) equipmentMoveView {
		t.Helper()
		m, ok := normalizeMoveEndpoints(characters.BagMove{FromSpace: 1, FromSlot: slot, FromID: id, ToSpace: 3, ToSlot: 10, ToID: old, Amount: 1})
		if !ok {
			t.Fatal("invalid endpoints")
		}
		v, err := moveAvatarWithPreview(db, r, m, entry, trees, true)
		check(err)
		return v
	}
	current := func() []characters.Item {
		t.Helper()
		its, err := db.Items(ctx, r.ID)
		check(err)
		if len(its) != 5 {
			t.Fatalf("unexpected instance count %d", len(its))
		}
		return its
	}
	// Real 56.7.15 sequence: wear the sword from 24, then the clone from 23.
	before := current()
	sourceID, cloneID := before[4].ID, before[3].ID
	wear(24, lookWeaponCN, 0)
	v := wear(23, cloneWeaponCN, lookWeaponCN)
	packet := func(view equipmentMoveView, name string) []byte {
		for _, p := range view.frames {
			if p.Name == name {
				return p.Body
			}
		}
		t.Fatalf("missing packet %s: %v", name, packetNames(view.frames))
		return nil
	}
	marker := packet(v, "migrated_avatar_source_positions")
	if len(marker) != 37 || binary.LittleEndian.Uint16(marker[32:]) != 35 {
		t.Fatalf("source marker missing: %v", packetNames(v.frames))
	}
	expected := characters.AvatarLook{Instance: sourceID, Template: lookWeaponCN, Slot: 23}
	checkWorn := func() {
		t.Helper()
		w := current()[4]
		if w.Space != 3 || w.Slot != 10 || w.Template != cloneWeaponCN || w.ID != cloneID || (expected == (characters.AvatarLook{}) && w.AvatarLook != nil || expected != (characters.AvatarLook{}) && (w.AvatarLook == nil || *w.AvatarLook != expected)) {
			t.Fatalf("stale clone %+v, want instance %d with %+v", w, cloneID, expected)
		}
	}
	checkWorn()
	check(db.Close())
	db, err = characters.Open(path)
	check(err)
	checkWorn()
	items := current()
	r.Worn = items
	roster, err := characters.ListWithChannelUnlocks567([]characters.Role{r}, nil)
	check(err)
	basic, err := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, items)
	check(err)
	detail, err := equipmentDetailBody(entry, r.ID, items, trees, 0)
	check(err)
	row := make([]byte, 35)
	row[0] = 10
	binary.LittleEndian.PutUint32(row[1:], cloneWeaponCN)
	binary.LittleEndian.PutUint32(row[22:], lookWeaponCN)
	head := detail[gamewire.ActorDetail565EquipmentOffset+1:]
	if !bytes.Contains(roster, row) || !bytes.Contains(basic, row) || !bytes.Equal(basic, packet(v, "actor_basic565_appearance_refreshed")) ||
		!bytes.Equal(detail, packet(v, "avatar_body_refreshed")) || binary.LittleEndian.Uint32(head[1:]) != cloneWeaponCN ||
		binary.LittleEndian.Uint32(head[24:]) != lookWeaponCN || binary.LittleEndian.Uint32(head[28:]) != 0 {
		t.Fatal("roster, appearance and equipment detail disagree after reselect")
	}
	if p := syncItemSpacePackets(1, items, 0, true); len(p) != 2 || !bytes.Equal(p[1].Body, packet(v, "migrated_avatar_source_positions")) {
		t.Fatal("lost the linked bag marker on resync")
	}
	// Reorder two identical swords, inherit on a second clone, then change
	// look to the other sword. The worn clone and its stats must not move.
	_, err = db.SwapEquipmentSlots(ctx, r.ID, 1, 23, 1, 3, lookWeaponCN, lookWeaponCN)
	check(err)
	expected.Slot = 3
	checkWorn()
	cloneID = before[0].ID
	wear(1, cloneWeaponCN, cloneWeaponCN)
	checkWorn()
	bad := characters.BagMove{FromSpace: 1, FromSlot: 4, FromID: coat, ToSpace: 3, ToSlot: 10, ToID: cloneWeaponCN}
	if _, err := moveAvatarWithPreview(db, r, bad, entry, trees, true); err == nil {
		t.Fatal("accepted a coat on a weapon clone")
	}
	bad.FromSlot, bad.FromID = 23, lookWeaponCN
	fail := errors.New("bad appearance packet")
	if err := db.MoveAvatar(ctx, r.ID, bad, avatarRuleFor(nil), func(characters.EquipmentSwapResult, []characters.Item) error { return fail }); !errors.Is(err, fail) {
		t.Fatal("did not reject failed appearance preview", err)
	}
	checkWorn()
	wear(23, lookWeaponCN, cloneWeaponCN)
	expected.Slot, expected.Instance = 23, before[1].ID
	checkWorn()
	raw := make([]byte, 32)
	raw[0], raw[1], raw[7], raw[11], raw[12], raw[28] = 1, 3, 1, 3, 10, 1
	binary.LittleEndian.PutUint32(raw[14:], lookWeaponCN)
	binary.LittleEndian.PutUint32(raw[22:], ^uint32(0))
	clearLook := func() (equipmentMoveView, error) {
		m, err := characters.DecodeBagMove(raw)
		check(err)
		m, ok := normalizeMoveEndpoints(m)
		if !ok || !m.ClearAppearance || gamewire.AvatarMoveAck(m)[15] != 1 {
			t.Fatal("missing appearance flag")
		}
		return moveAvatarWithPreview(db, r, m, entry, trees, true)
	}
	if _, err := clearLook(); err == nil {
		t.Fatal("released the wrong sword instance")
	}
	checkWorn()
	raw[1] = 23
	v, err = clearLook()
	check(err)
	expected = characters.AvatarLook{}
	checkWorn()
	if !bytes.Equal(packet(v, "migrated_avatar_source_positions"), gamewire.AvatarSourcePositions(nil, true)) {
		t.Fatal("release did not clear the client marker")
	}
	wear(23, lookWeaponCN, cloneWeaponCN)
	wear(24, 0, cloneWeaponCN)
	wear(24, cloneWeaponCN, 0)
	checkWorn()
}
