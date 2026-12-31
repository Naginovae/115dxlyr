package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestShopMegaphoneLocalChannels(t *testing.T) {
	ctx := t.Context()
	s, id := shopMedicineStore(t)
	if _, _, err := s.AddExperience(ctx, id, "speaker", 1, func(uint64) byte { return 50 }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GrantBagItem(ctx, id, "horn", characters.ServerMegaphone, 2, 100, "[waste]"); err != nil {
		t.Fatal(err)
	}
	var bus localMegaphones
	sender := shopMegaphoneSession{server: 2, channel: 33}
	left := shopMegaphoneSession{server: 2, channel: 34}
	reader := shopMegaphoneSession{server: 2, channel: 80}
	for _, m := range []*shopMegaphoneSession{&sender, &left, &reader} {
		m.join(&bus)
		defer m.leave()
	}
	r := characters.Role{ID: id, Name: "Medicine"}
	send := func(seq uint16, kind byte, text string) {
		t.Helper()
		handled, err := sender.handle(s, r, 17, megaphoneRequest(t, kind, uint16(id), text), seq, func(byte, uint16, []byte) error { return nil })
		if !handled || err != nil {
			t.Fatal(err)
		}
	}
	send(1, 0, "#喇叭 跨频道")
	send(1, 0, "#喇叭 跨频道")
	left.leave()
	send(2, gamewire.ServerMegaphoneChat, "第二条")
	send(3, gamewire.ServerMegaphoneChat, "没有喇叭")
	left.join(&bus)
	if len(reader.inbox) != 2 || len(left.inbox) != 0 || len(sender.inbox) != 0 {
		t.Fatal("wrong recipients or duplicate message")
	}
	var received []uint16
	err := reader.flush(42, func(kind byte, op uint16, msg []byte) error {
		received = append(received, op)
		if kind != 0 {
			t.Fatal(kind)
		}
		switch op {
		case 12:
			want, err := gamewire.SystemNotice(42, "[服务器喇叭] Medicine：跨频道")
			if err != nil || !bytes.Equal(msg, want) {
				t.Fatal("incorrect local notice", err)
			}
		case 118:
			if msg[2] != 2 || msg[3] != 33 || binary.LittleEndian.Uint16(msg[4:]) != uint16(id) {
				t.Fatal("incorrect origin")
			}
		default:
			t.Fatal(op)
		}
		return nil
	})
	if err != nil || len(received) != 2 || received[0] != 12 || received[1] != 118 || len(reader.inbox) != 0 {
		t.Fatal(received, err)
	}
}
