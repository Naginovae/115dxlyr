package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func cnMailboxFixture(t *testing.T) (*characters.Store, characters.Role) {
	t.Helper()
	s, err := characters.Open(filepath.Join(t.TempDir(), "mail.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, open := range []func(context.Context) error{s.OpenGameplay, s.OpenQuestsAndWallets, s.OpenMail, s.OpenAdmin} {
		if err := open(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	role, err := s.Create(t.Context(), "测试角色", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	return s, role
}

func cnClaimRequest(ids ...uint64) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{0}, uint32(len(ids)))
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint64(b, id)
	}
	return append(b, 0, 0, 0)
}

// Notifications have kind zero. Only the response to the original client
// command has kind one, and its position differs between C95 and C96.
func cnMailExchange(t *testing.T, s *characters.Store, r characters.Role, cmd uint16, b []byte, want ...uint16) []entryPacket {
	t.Helper()
	packets, err := mailboxCNPackets(t.Context(), s, r, cmd, b)
	if err != nil || len(packets) != len(want) {
		t.Fatalf("C%d received %d packets, want %v, error %v", cmd, len(packets), want, err)
	}
	for i, p := range packets {
		if p.ID != want[i] || p.Kind > 1 || (p.Kind == 1) != (want[i] == cmd) {
			t.Fatalf("C%d packet %d got kind %d, ID %d, want %v", cmd, i, p.Kind, p.ID, want)
		}
	}
	return packets
}

func TestCNMailOpenAndClaimFlow(t *testing.T) {
	s, r := cnMailboxFixture(t)
	ctx := t.Context()
	if p, err := mailboxCNAlarm(ctx, s, r); err != nil || p.ID != 0 {
		t.Fatal(p, err)
	}
	open := make([]byte, 16)
	empty := cnMailExchange(t, s, r, 96, open, 97, 96)
	if !bytes.Equal(empty[0].Body, make([]byte, 8)) || empty[1].Body[0] != 1 || empty[1].Body[1] != 0 {
		t.Fatal(empty)
	}
	gear := characters.MailAttachment{Equipment: true, Kind: "[weapon]", Template: 101010373, Durability: 38, Count: 1}
	stack := characters.MailAttachment{Template: 10362432, Kind: "[material]", Count: 2, StackLimit: 100}
	if _, err := s.GrantBagItem(ctx, r.ID, "test", stack.Template, 6, 100, stack.Kind); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AdminSendMail(ctx, "test-inbox-coins", r.ID, "GM", characters.MailAssets{Gold: 523, Items: []characters.MailAttachment{gear}}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordOrderDrops(ctx, r.ID, "first", 8192, []characters.MailAttachment{stack}); err != nil {
		t.Fatal(err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, r.ID, "first"); err != nil || sent != 1 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
	if p, err := mailboxCNAlarm(ctx, s, r); err != nil || p.Kind != 0 || p.ID != 99 || !bytes.Equal(p.Body, []byte{2, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal(p, err)
	}
	open[0] = 1
	account := cnMailExchange(t, s, r, 96, open, 2337, 96)
	if !bytes.Equal(account[0].Body, make([]byte, 5)) || account[1].Body[0] != 1 || account[1].Body[1] != 1 {
		t.Fatal(account)
	}
	open[0] = 0
	list := cnMailExchange(t, s, r, 96, open, 97, 96)
	if list[0].Body[0] != 2 || len(list[1].Body) != 16 || list[1].Body[0] != 1 || list[1].Body[1] != 0 {
		t.Fatal(list)
	}
	m, err := s.PendingCNMail(ctx, r.ID, true)
	if err != nil || len(m) != 2 || m[0].Attachment != gear || m[1].Attachment != stack || binary.LittleEndian.Uint64(list[0].Body[2:]) != m[0].ID {
		t.Fatal(m, err)
	}
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	request := cnClaimRequest(m[1].ID, m[0].ID)
	wrong := cnMailExchange(t, s, other, 95, request, 95, 97)
	if !bytes.Equal(wrong[0].Body, []byte{0, 21, 0, 0, 0, 0, 0, 0}) || wrong[1].Body[0] != 0 {
		t.Fatal(wrong)
	}
	bad := cnMailExchange(t, s, r, 95, cnClaimRequest(m[0].ID, m[0].ID), 95)
	if !bytes.Equal(bad[0].Body, []byte{0, 19, 0, 0, 0, 0, 0, 0}) {
		t.Fatal(bad)
	}
	p := cnMailExchange(t, s, r, 95, request, 13, 95, 98, 99)
	if len(p[1].Body) != 48 || p[1].Body[0] != 1 || binary.LittleEndian.Uint32(p[1].Body[2:]) != 2 || binary.LittleEndian.Uint64(p[1].Body[14:]) != m[1].ID || binary.LittleEndian.Uint64(p[1].Body[34:]) != m[0].ID {
		t.Fatal("claim did not identify displayed attachments", p[1])
	}
	if binary.LittleEndian.Uint32(p[2].Body) != 2 || binary.LittleEndian.Uint64(p[2].Body[4:]) != m[1].ID || binary.LittleEndian.Uint64(p[2].Body[12:]) != m[0].ID || !bytes.Equal(p[3].Body, make([]byte, 8)) {
		t.Fatal(p[2:])
	}
	replay := cnMailExchange(t, s, r, 95, request, 95, 97)
	if !bytes.Equal(replay[0].Body, wrong[0].Body) || !bytes.Equal(replay[1].Body, empty[0].Body) {
		t.Fatal(replay)
	}
	items, err := s.Items(ctx, r.ID)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	if gold, err := s.Gold(ctx, r.ID); err != nil || gold != 523 || !bytes.Equal(p[0].Body, gamewire.MainInventorySnapshot(items, gold)) {
		t.Fatal("post-claim inventory", gold, err)
	}
	got := map[uint16]characters.Item{}
	for _, i := range items {
		got[i.Slot] = i
	}
	if got[9].Template != gear.Template || got[9].Durability != 38 || got[121].Template != stack.Template || got[121].Quantity != 8 {
		t.Fatal(got)
	}
}

func TestCNMailFullBagKeepsEnvelope(t *testing.T) {
	s, r := cnMailboxFixture(t)
	ctx := t.Context()
	lo, _, _ := characters.StackableSlotRange("[material]")
	// A newly created role owns the first four rows only.
	for n := lo; n < lo+32; n++ {
		if _, err := s.GrantBagItem(ctx, r.ID, fmt.Sprint(n), uint32(2000+n), 1, 1, "[material]"); err != nil {
			t.Fatal(err)
		}
	}
	stack := characters.MailAttachment{Template: 10362432, Kind: "[material]", Count: 2}
	if _, err := s.AdminSendMail(ctx, "test-inbox-full-1", r.ID, "GM", characters.MailAssets{Items: []characters.MailAttachment{stack}, Gold: 123}); err != nil {
		t.Fatal(err)
	}
	p := cnMailExchange(t, s, r, 96, make([]byte, 16), 97, 96)
	id := binary.LittleEndian.Uint64(p[0].Body[2:])
	failed := cnMailExchange(t, s, r, 95, cnClaimRequest(id), 95, 97)
	if !bytes.Equal(failed[0].Body, []byte{0, 4, 0, 0, 0, 0, 0, 0}) || failed[1].Body[0] != 1 || binary.LittleEndian.Uint64(failed[1].Body[2:]) != id {
		t.Fatal(failed)
	}
	if gold, err := s.Gold(ctx, r.ID); err != nil || gold != 0 {
		t.Fatal(gold, err)
	}
	if p, err := mailboxCNAlarm(ctx, s, r); err != nil || p.ID != 99 || binary.LittleEndian.Uint16(p.Body) != 1 {
		t.Fatal(p, err)
	}
}
