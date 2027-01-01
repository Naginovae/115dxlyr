package main

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestArtifactAvatar567CloneNativeCommands(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("requires local matching PVF catalog")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	prev := itemByTemplate
	itemByTemplate = gear.Item
	defer func() { itemByTemplate = prev }()
	source, e := catalog.ResolveScript(a, "stackable/cash/chn_490720304.stk")
	if e != nil {
		t.Fatal(e)
	}
	groups, e := catalog.InspectBoxChoices(source)
	if e != nil || len(groups) != 18 {
		t.Fatal(e)
	}
	var clones [8]uint32
	for _, row := range groups[0].Rows {
		part, ok := avatarPartIndex(uint32(row[0]))
		if !ok || part >= 8 {
			t.Fatal("bad clone fixture")
		}
		clones[part] = uint32(row[0])
	}
	looks := [8]uint32{401550200, 401560131, 401570102, 401500166, 401510139, 401540136, 401520115, 401530109}
	fn := filepath.Join(t.TempDir(), "artifact-clone.sqlite")
	ctx := context.Background()
	st, e := characters.Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	role, e := st.Create(ctx, "ArtifactCloneFixture", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	role.Level = 115
	if e = st.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = st.Close(); e != nil {
		t.Fatal(e)
	}
	sq, e := sql.Open("sqlite", fn)
	if e != nil {
		t.Fatal(e)
	}
	for slot := 0; slot < 8; slot++ {
		for _, r := range []struct {
			space int
			id    int
			tpl   uint32
		}{{3, 100 + slot, clones[slot]}, {1, 200 + slot, looks[slot]}} {
			if _, e = sq.Exec("INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES(?,?,?,?,?,0,?)", r.id, role.ID, r.space, slot, r.tpl, fmt.Sprintf("synthetic-%d", r.id)); e != nil {
				t.Fatal(e)
			}
		}
	}
	if e = sq.Close(); e != nil {
		t.Fatal(e)
	}
	st, e = characters.Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	entry, e := gamewire.UserInfoAddition565(uint16(role.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if e != nil {
		t.Fatal(e)
	}
	for slot := range clones {
		v, e := moveAvatarWithPreview(st, role, characters.BagMove{FromSpace: 1, ToSpace: 3, FromSlot: uint16(slot), ToSlot: uint16(slot), FromID: looks[slot], ToID: clones[slot], Amount: 1}, entry, [2][]gamewire.Skill{}, true)
		if e != nil || !v.appearanceOnly {
			t.Fatal("native attach failed", slot, e)
		}
	}
	items, e := st.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	var state artifactSession567
	state.syncOutfit(gear, role, items)
	if state.form != 1 || state.outfit.kind != 0 || state.outfit.role != role.ID {
		t.Fatal("complete cloned artifact set not enabled")
	}
	for seq, form := range []byte{2, 3, 1} {
		req := make([]byte, 16)
		req[4] = form
		var got []entryPacket
		send := func(kind byte, id uint16, body []byte) error {
			if kind == 0 && id == 2 {
				var e error
				body, e = state.project(body, true)
				if e != nil {
					return e
				}
			}
			got = append(got, entryPacket{Kind: kind, ID: id, Body: body})
			return nil
		}
		if !state.handle(st, gear, role, req, uint16(seq+1), true, send, func(map[string]any) {}) || len(got) != 2 || got[1].ID != 1787 || state.form != form {
			t.Fatal("C1787 rejected cloned outfit", form)
		}
		b := got[0].Body
		off := 195 + int(binary.LittleEndian.Uint32(b[185:189]))
		for slot := 0; slot < 8; slot++ {
			row := b[off+1+35*slot : off+1+35*(slot+1)]
			if binary.LittleEndian.Uint32(row[1:5]) != looks[slot] || binary.LittleEndian.Uint32(row[22:26]) != looks[slot] {
				t.Fatal("C1787 visible model wrong", slot)
			}
		}
	}
	// Removing a source really removes the form; clone items still remain.
	v, e := moveAvatarWithPreview(st, role, characters.BagMove{FromSpace: 1, ToSpace: 3, FromSlot: 3, ToSlot: 3, FromID: 0, ToID: looks[3], Amount: 1, AppearanceFlag: 1}, entry, [2][]gamewire.Skill{}, true)
	if e != nil || !v.appearanceOnly {
		t.Fatal("native clear", e)
	}
	state.syncOutfit(gear, role, v.items)
	if state.form != 0 {
		t.Fatal("old artifact summon survived removing its source")
	}
	for _, it := range v.items {
		if it.Space == 3 && it.Slot < 8 && it.Template != clones[it.Slot] {
			t.Fatal("clone attribute item changed")
		}
	}
}
