package main

import (
	"bytes"
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestMigratedAvatarWearRemoveAndShuffleRefresh(t *testing.T) {
	ctx := context.Background()
	fn := filepath.Join(t.TempDir(), "fixture.sqlite")
	st, e := characters.Open(fn, characters.Policy{InitialFatigue: 156})
	if e != nil {
		t.Fatal(e)
	}
	role, e := st.Create(ctx, "AvatarFixture", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if e = st.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = st.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", fn)
	if e != nil {
		t.Fatal(e)
	}
	const clone, look, alt, weapon uint32 = 70001, 70002, 70003, 70004
	prev := itemByTemplate
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		switch id {
		case clone:
			return catalog.Item{ID: id, Kind: "[coat avatar]", Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[item category]"}, {Type: 6, Text: "clear avatar"}}}}, true
		case look, alt:
			return catalog.Item{ID: id, Kind: "[coat avatar]"}, true
		case weapon:
			return catalog.Item{ID: id, Kind: "[weapon]"}, true
		}
		return catalog.Item{}, false
	}
	defer func() { itemByTemplate = prev }()
	statements := []string{
		"CREATE TABLE legacy_character_item(instance_id INTEGER, character_id INTEGER, space INTEGER, slot INTEGER)",
		"CREATE TABLE legacy_character_item_appearance(base_instance INTEGER, look_instance INTEGER)",
	}
	for _, q := range statements {
		if _, e = db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	// The historical positions are intentionally not current: use stable ownership/instance IDs.
	for _, row := range []struct {
		id          int64
		space, slot uint16
		template    uint32
		origin      string
	}{
		{11, 3, 3, clone, "csharp-migration:11"},
		{12, 1, 4, look, "csharp-migration:12"},
		{13, 1, 5, alt, "native:13"},
		{14, 3, 12, weapon, "csharp-migration:14"},
	} {
		if _, e = db.Exec("INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES(?,?,?,?,?,0,?)", row.id, role.ID, row.space, row.slot, row.template, row.origin); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = db.Exec("INSERT INTO legacy_character_item VALUES(11,?,1,8),(12,?,3,3)", role.ID, role.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO legacy_character_item_appearance VALUES(11,12)"); e != nil {
		t.Fatal(e)
	}
	raw := gamewire.EquipmentRecord(12, weapon, 0)
	raw[197] = 3
	if _, e = db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(14,?,?,'fixture')", role.ID, raw[:]); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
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
	check := func(frames []entryPacket, source uint16, count uint16) {
		t.Helper()
		var bag, positions, basic, detail []byte
		var psrc, pmodel int = -1, -1
		for index, p := range frames {
			switch p.Name {
			case "migrated_avatar_bag":
				bag = p.Body
			case "migrated_avatar_source_positions":
				positions = p.Body
				psrc = index
			case "actor_basic565_appearance_refreshed":
				basic = p.Body
				pmodel = index
			case "avatar_body_refreshed":
				detail = p.Body
			}
		}
		if len(bag) != 5+int(count)*224 || binary.LittleEndian.Uint16(bag[3:5]) != count {
			t.Fatalf("bag count/shape mismatch: %d", len(bag))
		}
		if len(positions) != 37 || binary.LittleEndian.Uint16(positions[2+3*3:]) != source {
			t.Fatalf("source mismatch: %x want %d", positions, source)
		}
		if psrc < 0 || pmodel < 0 || psrc >= pmodel {
			t.Fatal("source positions must arrive before model")
		}
		if len(basic) == 0 || len(detail) == 0 {
			t.Fatal("missing complete avatar appearance/body")
		}
		if detail[gamewire.ActorDetail565EquipmentOffset] == 0 {
			t.Fatal("weapon state caused empty worn detail")
		}
	}
	wear := func(fromSpace byte, fromSlot uint16, fromID uint32, toSpace byte, toSlot uint16, toID uint32, source, count uint16) {
		t.Helper()
		v, e := moveAvatarWithPreview(st, role, characters.BagMove{FromSpace: fromSpace, FromSlot: fromSlot, FromID: fromID, ToSpace: toSpace, ToSlot: toSlot, ToID: toID}, entry, [2][]gamewire.Skill{})
		if e != nil {
			t.Fatal(e)
		}
		check(v.frames, source, count)
		saved, e := st.Items(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		for _, i := range saved {
			if i.ID == 14 && !bytes.Equal(i.State, raw[:]) {
				t.Fatal("original weapon raw modified")
			}
		}
	}
	// Reordering the source does not change its stable link.
	wear(1, 4, look, 1, 7, 0, 19, 2)
	// Native CMD19 flag0 assigns the new look without swapping actual clone.
	wear(1, 5, alt, 3, 3, clone, 17, 2)
	// Actual captured packet shape uses from_id=0 but destination ID is the
	// visible source's template and byte28=1. Both owned items remain.
	clearRaw := make([]byte, 32)
	clearRaw[0] = 1
	clearRaw[11] = 3
	clearRaw[28] = 1
	binary.LittleEndian.PutUint16(clearRaw[1:], 5)
	binary.LittleEndian.PutUint32(clearRaw[7:], 1)
	binary.LittleEndian.PutUint16(clearRaw[12:], 3)
	binary.LittleEndian.PutUint32(clearRaw[14:], alt)
	binary.LittleEndian.PutUint32(clearRaw[22:], ^uint32(0))
	clearMove, e := characters.DecodeBagMove(clearRaw)
	if e != nil {
		t.Fatal(e)
	}
	v, e := moveAvatarWithPreview(st, role, clearMove, entry, [2][]gamewire.Skill{})
	if e != nil || !v.appearanceOnly {
		t.Fatal("native clear rejected", e)
	}
	check(v.frames, 0xffff, 2)
	// After reload legacy link must not resurrect.
	if e = st.Close(); e != nil {
		t.Fatal(e)
	}
	st, e = characters.Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	items, e := st.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, i := range items {
		if i.ID == 11 && i.AvatarLook != nil {
			t.Fatal("clear tombstone lost")
		}
	}
	// Attach original, remove clone (actual swap); wear normal avatar,
	// then wear clone over it: previous normal item becomes linked look.
	wear(1, 7, look, 3, 3, clone, 19, 2)
	wear(3, 3, clone, 1, 6, 0, 0xffff, 3)
	wear(1, 5, alt, 3, 3, 0, 0xffff, 2)
	wear(1, 6, clone, 3, 3, alt, 18, 2)
	// Same committed source persists through actual database reload.
	items, e = st.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	frames, e := equipmentRefreshFramesCN(role, items, entry, [2][]gamewire.Skill{}, 0)
	if e != nil {
		t.Fatal(e)
	}
	frames = append(migratedAvatarPackets(items), frames...)
	check(frames, 18, 2)
	// Actor row must keep genuine clone template and carry source template.
	for _, frame := range frames {
		if frame.Name == "actor_basic565_appearance_refreshed" {
			off := 195 + int(binary.LittleEndian.Uint32(frame.Body[185:189]))
			row := frame.Body[off+1 : off+36]
			if row[0] != 3 || binary.LittleEndian.Uint32(row[1:5]) != clone || binary.LittleEndian.Uint32(row[22:26]) != alt {
				t.Fatal("clone display/attribute identity conflated")
			}
		}
	}
	// Native-only inventory is also restored, without invented legacy source positions.
	native := migratedAvatarPackets([]characters.Item{{ID: 1, Space: 1, Slot: 0, Template: alt}})
	if len(native) != 1 || native[0].ID != 13 || len(native[0].Body) != 229 {
		t.Fatal("native avatar bag refresh missing")
	}
}

// Opt-in external fixture. No user records are committed; the supplied DB is only
// read and copied to Go's temporary workspace before opening.
func TestMigratedAvatarRealSaveAllRoles(t *testing.T) {
	src, cache := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if src == "" || cache == "" {
		t.Skip("requires caller-supplied save and script cache")
	}
	data, e := os.ReadFile(src)
	if e != nil {
		t.Fatal(e)
	}
	f := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(f, data, 0600); e != nil {
		t.Fatal(e)
	}
	st, e := characters.Open(f)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if e = st.OpenGameplay(context.Background()); e != nil {
		t.Fatal(e)
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	prev := itemByTemplate
	itemByTemplate = eq.Item
	defer func() { itemByTemplate = prev }()
	roles, e := st.List(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	var all, valid, withBag, bodyOK int
	for _, r := range roles {
		items, e := st.Items(context.Background(), r.ID)
		if e != nil {
			t.Fatal(e)
		}
		for _, i := range items {
			if i.AvatarLook != nil {
				all++
				if validMigratedAvatarLook(i) != 0 {
					valid++
				}
			}
		}
		packets := migratedAvatarPackets(items)
		if len(packets) > 0 {
			bagCount := 0
			for _, i := range items {
				if i.Space == 1 {
					bagCount++
				}
			}
			if len(packets[0].Body) != 5+224*bagCount {
				t.Fatal("avatar bag layout mismatch")
			}
			withBag++
		}
		rows := spaceRowsFor(items, 3)
		if _, e := gamewire.EquipmentDetailSection(rows); e != nil {
			t.Fatalf("role %d: %v", r.ID, e)
		}
		if _, e := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, validatedMigratedLooks(items)); e != nil {
			t.Fatalf("role %d: %v", r.ID, e)
		}
		bodyOK++
	}
	t.Logf("roles=%d body refresh=%d avatar bag snapshots=%d clone links=%d validated=%d", len(roles), bodyOK, withBag, all, valid)
	if all == 0 || all != valid || bodyOK != len(roles) {
		t.Fatal("missing clone source or actor body")
	}
}
