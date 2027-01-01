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

func TestAvatarMailCN95Persists567(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("requires actual PVF")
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
	oldLookup := itemByTemplate
	itemByTemplate = gear.Item
	defer func() { itemByTemplate = oldLookup }()
	const id uint32 = 401560131
	def, ok := gear.Item(id)
	if !ok {
		t.Fatal("actual avatar definition")
	}
	opt, e := gear.DefaultAvatarOption(def)
	if e != nil {
		t.Fatal(e)
	}
	part, _, ok := cloneAvatarClassifier(id)
	if !ok {
		t.Fatal("not native part")
	}
	fn := filepath.Join(t.TempDir(), "avatar-mail.sqlite")
	ctx := t.Context()
	s, e := characters.Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	for _, open := range []func(context.Context) error{s.OpenGameplay, s.OpenQuestsAndWallets, s.OpenMail, s.OpenAdmin} {
		if e = open(ctx); e != nil {
			t.Fatal(e)
		}
	}
	r, e := s.Create(ctx, "Fixture", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	// Exact GM metadata, actual part and selected native option.
	attachment := characters.MailAttachment{Template: id, Count: 1, Kind: def.Kind, Equipment: true, Avatar: true, Space: 1, Durability: opt}
	if _, e = s.AdminSendMail(ctx, "avatar-mail-fixture", r.ID, "GM", characters.MailAssets{Items: []characters.MailAttachment{attachment}}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminSendMail(ctx, "avatar-mail-fixture", r.ID, "GM", characters.MailAssets{Items: []characters.MailAttachment{attachment}}); e != nil {
		t.Fatal(e)
	}
	mails, e := s.PendingCNMail(ctx, r.ID, true)
	if e != nil || len(mails) != 1 {
		t.Fatal(e, len(mails))
	}
	list := cnMailExchange(t, s, r, 96, make([]byte, 16), 97, 96)[0].Body
	// Old native N97 avatar row has 12 bytes of empty blocks/suffix immediately after core.
	senderLen := int(binary.LittleEndian.Uint32(list[14:]))
	off := 18 + senderLen + 4 + 4 + 1 + 4 + 2 + 9
	if !bytes.Equal(list[off+212:off+224], make([]byte, 12)) || binary.LittleEndian.Uint32(list[off+224:]) == 0 {
		t.Fatal("avatar N97 native extension/lifetime misaligned")
	}
	claim := cnMailExchange(t, s, r, 95, cnClaimRequest(mails[0].ID), 13, 13, 95, 98, 99)
	if claim[1].Body[0] != 1 || binary.LittleEndian.Uint16(claim[1].Body[3:]) != 1 {
		t.Fatal("avatar bag omitted")
	}
	cnMailExchange(t, s, r, 95, cnClaimRequest(mails[0].ID), 95, 97)
	rows, e := s.Items(ctx, r.ID)
	if e != nil || len(rows) != 1 {
		t.Fatal(e, len(rows))
	}
	it := rows[0]
	if it.Space != 1 || it.Template != id || len(it.State) != 212 || binary.LittleEndian.Uint16(it.State[11:]) != opt {
		t.Fatal("wrong grant container/option")
	}
	// New direct grant uses the same default state and distinct physical instance.
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", fn)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE character_initial_state(character_id INTEGER PRIMARY KEY);INSERT INTO character_initial_state VALUES(?)", r.ID); e != nil {
		db.Close()
		t.Fatal(e)
	}
	db.Close()
	s, e = characters.Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	gift := characters.AdminGift{Template: id, Kind: def.Kind, Avatar: true, Count: 1, Durability: opt}
	if _, e = s.AdminGrant(ctx, "avatar-direct-fixture", r.ID, []characters.AdminGift{gift}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminGrant(ctx, "avatar-direct-fixture", r.ID, []characters.AdminGift{gift}); e != nil {
		t.Fatal(e)
	}
	move := characters.BagMove{FromSpace: 1, FromSlot: it.Slot, ToSpace: 3, ToSlot: uint16(part), FromID: id, Amount: 1}
	if _, e = s.SwapAvatarSlots(ctx, r.ID, move, cloneAvatarClassifier); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = characters.Open(fn)
	if e != nil {
		t.Fatal(e)
	}
	rows, e = s.Items(ctx, r.ID)
	if e != nil || len(rows) != 2 {
		t.Fatal(e, len(rows))
	}
	var bag, worn int
	for _, row := range rows {
		if row.Template != id || len(row.State) != 212 || binary.LittleEndian.Uint16(row.State[11:]) != opt {
			t.Fatal("lost raw option")
		}
		if row.Space == 1 {
			bag++
		} else if row.Space == 3 && row.ID == it.ID && row.Slot == uint16(part) {
			worn++
		}
	}
	if bag != 1 || worn != 1 {
		t.Fatal("reopen lost worn/bag instance")
	}
	packet := migratedAvatarPackets(rows)
	if len(packet) != 1 || packet[0].ID != 13 || binary.LittleEndian.Uint16(packet[0].Body[3:]) != 1 {
		t.Fatal("login bag projection")
	}
	visuals := wornAvatarsFor(rows)
	if len(visuals) != 1 {
		t.Fatal("dungeon/actor appearance omitted")
	}
	basic, e := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, validatedMigratedLooks(rows))
	if e != nil || len(basic) == 0 {
		t.Fatal("native actor projection", e)
	}
	t.Logf("actual native avatar part %d option %d; GM mail and direct instance survived claim, wear, close, reopen", part, opt)
}
