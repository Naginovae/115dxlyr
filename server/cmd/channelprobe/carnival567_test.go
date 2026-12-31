package main

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/characters"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestCarnival567ClaimProgressAndAccountMail(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	first, err := store.Create(ctx, "Dawn", 0, make([]byte, 12))
	check(err)
	second, err := store.Create(ctx, "Dusk", 0, make([]byte, 12))
	check(err)
	now := time.Date(2026, 12, 30, 6, 47, 24, 0, time.UTC)
	var sent []entryPacket
	s := activitySession{
		v567: true, role: first.ID, store: store, observed: now,
		attendance: localAttendanceSession{plan: new(localAttendancePlan), observed: now.Unix()},
		send: func(kind byte, id uint16, body []byte) error {
			sent = append(sent, entryPacket{Kind: kind, ID: id, Body: body})
			return nil
		},
		log: func(v map[string]any) {
			if v["kind"] == "local_activity_error" {
				t.Error(v)
			}
		},
	}
	// Actual short C680 from the 30-minute mission, repeated after switching roles.
	req := []byte{0x6e, 3, 0, 0, 1, 0, 0, 0}
	claim := func(ok bool, contains string) {
		t.Helper()
		sent = nil
		handled, err := s.handle(680, req, 1, now)
		check(err)
		if !handled || len(sent) != 2 || sent[0].Kind != 1 || sent[0].ID != 680 || sent[1].Kind != 0 || sent[1].ID != 12 {
			t.Fatal("expected action reply and visible system message", sent)
		}
		ack, notice := sent[0].Body, sent[1].Body
		offset := 3
		if ok {
			offset = 1
		}
		if len(ack) < 8 || (ack[0] == 1) != ok || binary.LittleEndian.Uint32(ack[offset:]) != 878 {
			t.Fatalf("wrong C680 result %x", ack)
		}
		if len(notice) < 8 || binary.LittleEndian.Uint16(notice[1:]) != uint16(s.role) {
			t.Fatalf("misdirected notice %x", notice)
		}
		msg, err := simplifiedchinese.GBK.NewDecoder().String(string(notice[8 : 8+binary.LittleEndian.Uint32(notice[4:])]))
		check(err)
		if !strings.Contains(msg, contains) {
			t.Fatalf("got %q, expected %q", msg, contains)
		}
	}
	_, err = store.RecordCarnival(ctx, first.ID, characters.CarnivalEvent{At: now, Key: "before", OnlineSeconds: 1799})
	check(err)
	claim(false, "29分59秒")
	now = now.Add(time.Second)
	claim(true, "已寄到角色「Dawn」")
	s.role = second.ID
	claim(true, "已寄到角色「Dawn」")
	find := func(role int64) []uint64 {
		t.Helper()
		mails, err := store.PendingCNMail(ctx, role, true)
		check(err)
		var ids []uint64
		for _, mail := range mails {
			if mail.Attachment.Template == 490044379 {
				ids = append(ids, mail.ID)
			}
		}
		return ids
	}
	ids := find(first.ID)
	if len(ids) != 1 || len(find(second.ID)) != 0 {
		t.Fatal("wrong original recipient or duplicate award")
	}
	check(store.ClaimCNMail(ctx, first.ID, ids, true))
	for i := 0; i < 3; i++ {
		claim(true, "角色「Dawn」已领取")
	}
	if len(find(first.ID))+len(find(second.ID)) != 0 {
		t.Fatal("claim replay reissued a collected reward")
	}
	req[4] = 9
	claim(false, "编号无效")
	req[4] = 1
	sent = nil
	if handled, err := s.handle(681, append(req, make([]byte, 8)...), 1, now); err != nil || handled {
		t.Fatal("incorrectly handled C681", err)
	}
	s.v567 = false
	if handled, err := s.handle(680, req, 1, now); err != nil || handled || len(sent) != 0 {
		t.Fatal("changed legacy session", err)
	}
}
