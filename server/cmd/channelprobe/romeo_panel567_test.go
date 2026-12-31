package main

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestRomeoPanel567LoginSyncAndClaim(t *testing.T) {
	store, role := cnMailboxFixture(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 30, 6, 0, 0, 0, time.UTC)
	type packet struct {
		kind byte
		op   uint16
		body []byte
	}
	var sent []packet
	s := activitySession{store: store, role: role.ID, v567: true, attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send: func(k byte, op uint16, b []byte) error {
			sent = append(sent, packet{k, op, b})
			return nil
		}}
	want := make([]byte, 64)
	want[0] = 7
	for i := byte(0); i < 7; i++ {
		want[1+i*8] = i
	}
	checkList := func(n int) {
		t.Helper()
		if len(sent) != n || sent[0].kind != 0 || sent[0].op != romeoPanelOpcode567 || !bytes.Equal(sent[0].body, want) {
			t.Fatalf("bad LightSpec packet %+v", sent)
		}
	}
	if err := s.pushRomeoPanel567(now); err != nil {
		t.Fatal(err)
	}
	checkList(1)
	for _, e := range []characters.MiracleNoteEvent{
		{Dungeon: catalog.PrimevalRoadDungeonID, CarnivalEvent: characters.CarnivalEvent{Key: "road", At: now, PrimevalClear: true}},
		{Raid: 15, CarnivalEvent: characters.CarnivalEvent{Key: "raid", At: now, RaidClear: true}},
	} {
		if _, err := store.RecordRomeo567(ctx, role.ID, e); err != nil {
			t.Fatal(err)
		}
	}
	want[2], want[26] = 1, 1
	want[34], want[42], want[50] = 1, 1, 1
	exchange := func(op uint16, data []byte, success bool) {
		t.Helper()
		sent = nil
		if handled, err := s.handleRomeoPanel567(op, data, now); !handled || err != nil {
			t.Fatalf("C%d handled=%v err=%v", op, handled, err)
		}
		checkList(2)
		p := sent[1]
		reply := []byte{0, 8, 0, 0x6a, 0x0a, 0, 0, 0}
		if success {
			reply = make([]byte, 48)
			reply[0] = 1
			copy(reply[1:], data)
		}
		if p.kind != 1 || p.op != op || !bytes.Equal(p.body, reply) {
			t.Fatalf("bad C%d callback %x, want %x", op, p.body, reply)
		}
	}
	req := []byte{0x6a, 0x0a, 0, 0, 3, 0, 0, 0, 7, 0, 0, 0, 9, 0, 0, 0}
	exchange(681, req, true)
	exchange(680, req[:8], true)
	mail, err := store.PendingCNMail(ctx, role.ID, true)
	if err != nil || len(mail) != 1 || mail[0].Attachment.Template != 10413522 {
		t.Fatal("duplicate or missing mail", mail, err)
	}
	if err = store.ClaimCNMail(ctx, role.ID, []uint64{mail[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	exchange(680, req[:8], true)
	for _, index := range []uint32{0, 4, 7, ^uint32(0)} {
		binary.LittleEndian.PutUint32(req[4:], index)
		exchange(680, req[:8], false)
	}
	if mail, err = store.PendingCNMail(ctx, role.ID, true); err != nil || len(mail) != 0 {
		t.Fatal("claim request created extra mail", mail, err)
	}
}

func TestRomeoPanel567Guards(t *testing.T) {
	store, role := cnMailboxFixture(t)
	now := time.Date(2026, 12, 30, 6, 0, 0, 0, time.UTC)
	request := make([]byte, 16)
	binary.LittleEndian.PutUint32(request, 2666)
	var responses int
	s := activitySession{store: store, role: role.ID, attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send: func(kind byte, op uint16, p []byte) error {
			responses++
			if kind != 1 || op != 681 || len(p) != 48 || p[0] != 0 || binary.LittleEndian.Uint16(p[1:]) != 8 || binary.LittleEndian.Uint32(p[3:]) != 2666 {
				t.Fatalf("bad rejection %d %d %x", kind, op, p)
			}
			return nil
		}}
	check := func(op uint16, p []byte, handled bool) {
		t.Helper()
		if ok, err := s.handleRomeoPanel567(op, p, now); ok != handled || err != nil {
			t.Fatalf("C%d: %v %v", op, ok, err)
		}
	}
	check(681, request, false)
	s.v567 = true
	check(682, request, false)
	check(681, request[:3], false)
	check(681, make([]byte, 16), false)
	check(681, request[:8], true)
	now = time.Date(2027, 1, 6, 22, 0, 0, 0, time.UTC)
	check(681, request, true)
	if err := s.pushRomeoPanel567(now); err != nil || responses != 2 {
		t.Fatal("unexpected sends after close", responses, err)
	}
}
