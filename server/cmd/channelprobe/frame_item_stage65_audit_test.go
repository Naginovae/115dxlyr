package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

const nightmareProfileCoupon567 uint32 = 10407670
const nightmareProfileSkin567 uint32 = 60009

func TestFrameCouponStage65ExistingOwnership567(t *testing.T) {
	tickets := frameFontActualTickets(t)
	src := os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" {
		t.Skip("real checkpoint required")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	fonts, e := loadFrameFontCatalog567(tickets)
	check(e)
	def, matched, e := tickets.FrameFontUnlock567(nightmareProfileCoupon567, fonts.frames, fonts.skins)
	check(e)
	if !matched || def.Account || def.Page != 0 || def.PeriodDays != 30 || !slices.Equal(def.IDs, []uint32{nightmareProfileSkin567}) {
		t.Fatalf("wrong actual PVF %+v", def)
	}
	raw, e := os.ReadFile(src)
	check(e)
	p := filepath.Join(t.TempDir(), "copy.sqlite")
	check(os.WriteFile(p, raw, 0600))
	db, e := characters.Open(p)
	check(e)
	defer db.Close()
	ctx := t.Context()
	check(db.OpenGameplay(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	roles, e := db.List(ctx)
	check(e)
	var role characters.Role
	for _, r := range roles {
		if r.ID == 1 {
			role = r
		}
	}
	if role.ID != 1 {
		t.Fatal("actual role absent")
	}
	template, e := db.BagStackableTemplate567(ctx, role.ID, 99)
	check(e)
	if template != nightmareProfileCoupon567 {
		t.Fatal("actual slot99 not matching coupon", template)
	}
	state, e := db.FrameSkins567(ctx, role.ID, fonts.frames.Defaults, fonts.frames.RaidDefault, fonts.frames.Family)
	check(e)
	if !slices.Contains(state.Account, nightmareProfileSkin567) || state.Expiry[nightmareProfileSkin567] != 0 {
		t.Fatal("historical account skin not preserved", state)
	}
	use := make([]byte, 80)
	binary.LittleEndian.PutUint16(use, 99)
	binary.LittleEndian.PutUint32(use[7:], 199)
	use[63] = 1
	packets, handled, e := fonts.handle(db, role, 507, use, true, false)
	if !handled || e == nil || len(packets) != 2 || packets[0].ID != 507 || packets[0].Body[0] != 0 || packets[1].ID != 12 {
		t.Fatalf("duplicate should retain item and explain owned %+v %v", packets, e)
	}
	notice, e := gamewire.SystemNotice(uint16(role.ID), "已拥有该个人信息边框，未消耗道具，可在皮肤仓库直接应用。")
	check(e)
	if !bytes.Equal(packets[1].Body, notice) {
		t.Fatal("wrong duplicate notice")
	}
	template, e = db.BagStackableTemplate567(ctx, role.ID, 99)
	check(e)
	if template != nightmareProfileCoupon567 {
		t.Fatal("duplicate consumed coupon")
	}
	// Real family ordering: clicked personal frame first, then other two.
	var ids [20]uint32
	ids[0] = nightmareProfileSkin567
	ids[1] = state.Selected[0]
	ids[2] = state.Selected[1]
	applied, e := db.SelectFrameSkins567(ctx, role.ID, fonts.frames.Defaults, fonts.frames.RaidDefault, fonts.frames.Family, 0, ids)
	check(e)
	if applied.Selected[2] != nightmareProfileSkin567 {
		t.Fatal("existing historical frame cannot apply")
	}
	ids[0] = fonts.frames.Defaults[2]
	canceled, e := db.SelectFrameSkins567(ctx, role.ID, fonts.frames.Defaults, fonts.frames.RaidDefault, fonts.frames.Family, 0, ids)
	check(e)
	if canceled.Selected[2] != fonts.frames.Defaults[2] || !slices.Contains(canceled.Account, nightmareProfileSkin567) {
		t.Fatal("cancel removed owned right")
	}
}

func TestFrameCouponStage65TimedRegistration567(t *testing.T) {
	tickets := frameFontActualTickets(t)
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	fonts, e := loadFrameFontCatalog567(tickets)
	check(e)
	f := fonts.frames
	p := filepath.Join(t.TempDir(), "timed.sqlite")
	db, e := characters.Open(p)
	check(e)
	defer func() { db.Close() }()
	role, e := db.Create(ctx, "Timed", 0, make([]byte, 12))
	check(e)
	other, e := db.Create(ctx, "Other", 0, make([]byte, 12))
	check(e)
	check(db.OpenGameplay(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	grant := func(key string) uint16 {
		t.Helper()
		item, e := db.GrantBagItem(ctx, role.ID, key, nightmareProfileCoupon567, 1, 1, "[waste]")
		check(e)
		return item.Slot
	}
	use := func(slot uint16) ([]entryPacket, bool, error) {
		b := make([]byte, 80)
		binary.LittleEndian.PutUint16(b, slot)
		binary.LittleEndian.PutUint32(b[7:], 199)
		b[63] = 1
		return fonts.handle(db, role, 507, b, true, false)
	}
	slot := grant("first-time")
	lo := time.Now().Add(30 * 24 * time.Hour).Unix()
	packets, handled, e := use(slot)
	check(e)
	if !handled || len(packets) != 3 || packets[0].ID != 1545 || packets[1].ID != 507 || packets[2].ID != 13 || packets[1].Body[0] != 1 {
		t.Fatal("wrong registration responses", packets)
	}
	hi := time.Now().Add(30 * 24 * time.Hour).Unix()
	state, e := db.FrameSkins567(ctx, role.ID, f.Defaults, f.RaidDefault, f.Family)
	check(e)
	expiry := state.Expiry[nightmareProfileSkin567]
	if int64(expiry) < lo || int64(expiry) > hi || !slices.Contains(state.Character, nightmareProfileSkin567) || slices.Contains(state.Account, nightmareProfileSkin567) {
		t.Fatal("incorrect 30-day character right", state)
	}
	body := packets[0].Body
	n := int(binary.LittleEndian.Uint16(body[1:]))
	found := false
	for i := 0; i < n; i++ {
		pos := 3 + i*8
		if binary.LittleEndian.Uint32(body[pos:]) == nightmareProfileSkin567 {
			found = binary.LittleEndian.Uint32(body[pos+4:]) == expiry
		}
	}
	if !found {
		t.Fatal("missing native expiry in registration")
	}
	template, e := db.BagStackableTemplate567(ctx, role.ID, slot)
	check(e)
	if template != 0 {
		t.Fatal("coupon not consumed")
	}
	otherState, e := db.FrameSkins567(ctx, other.ID, f.Defaults, f.RaidDefault, f.Family)
	check(e)
	if slices.Contains(otherState.Character, nightmareProfileSkin567) || slices.Contains(otherState.Account, nightmareProfileSkin567) {
		t.Fatal("timed skin leaked")
	}
	selectFrame := func(id uint32, want bool) {
		t.Helper()
		var ids [20]uint32
		ids[0] = id
		ids[1] = f.Defaults[0]
		ids[2] = f.Defaults[1]
		got, e := db.SelectFrameSkins567(ctx, role.ID, f.Defaults, f.RaidDefault, f.Family, 0, ids)
		if (e == nil) != want || want && got.Selected[2] != id {
			t.Fatalf("apply %d %+v %v", id, got, e)
		}
	}
	selectFrame(nightmareProfileSkin567, true)
	selectFrame(f.Defaults[2], true)
	selectFrame(nightmareProfileSkin567, true)
	slot = grant("repeat")
	packets, handled, e = use(slot)
	if !handled || e == nil || len(packets) != 2 {
		t.Fatal("duplicate wrongly accepted", e)
	}
	template, e = db.BagStackableTemplate567(ctx, role.ID, slot)
	check(e)
	if template != nightmareProfileCoupon567 {
		t.Fatal("duplicate consumed")
	}
	check(db.Close())
	db, e = characters.Open(p)
	check(e)
	check(db.OpenGameplay(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	state, e = db.FrameSkins567(ctx, role.ID, f.Defaults, f.RaidDefault, f.Family)
	check(e)
	if state.Selected[2] != nightmareProfileSkin567 || state.Expiry[nightmareProfileSkin567] != expiry {
		t.Fatal("expiry/selection lost after relog")
	}
	snapshot, e := gamewire.FrameSkinOwned567(state.Character, state.Account, state.Expiry)
	check(e)
	found = false
	n = int(binary.LittleEndian.Uint16(snapshot[1:]))
	for i := 0; i < n; i++ {
		pos := 3 + i*8
		if binary.LittleEndian.Uint32(snapshot[pos:]) == nightmareProfileSkin567 {
			found = binary.LittleEndian.Uint32(snapshot[pos+4:]) == expiry
		}
	}
	if !found {
		t.Fatal("expiry lost in login ownership packet")
	}
	// Advance only the isolated entitlement clock relative to its stored
	// dates. Keep the original record, simulate its actual expiration.
	check(db.Close())
	sqlDB, e := sql.Open("sqlite", p)
	check(e)
	now := time.Now().Unix()
	_, e = sqlDB.Exec(`UPDATE frame_font_timed_567 SET registered_at=?,expires_at=? WHERE role=? AND skin=?`, now-31*86400, now-86400, role.ID, nightmareProfileSkin567)
	check(e)
	check(sqlDB.Close())
	db, e = characters.Open(p)
	check(e)
	check(db.OpenGameplay(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	state, e = db.FrameSkins567(ctx, role.ID, f.Defaults, f.RaidDefault, f.Family)
	check(e)
	if state.Selected[2] != f.Defaults[2] || state.Expiry[nightmareProfileSkin567] != 0 || slices.Contains(state.Character, nightmareProfileSkin567) {
		t.Fatal("expired frame remained active")
	}
	selectFrame(nightmareProfileSkin567, false)
	packets, handled, e = use(slot)
	check(e)
	if !handled || len(packets) != 3 {
		t.Fatal("fresh period after expiry rejected")
	}
}
