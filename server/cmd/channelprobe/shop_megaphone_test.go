package main

import (
	"bytes"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"golang.org/x/text/encoding/simplifiedchinese"
	"strings"
	"testing"
)

func megaphoneRequest(t *testing.T, kind byte, speaker uint16, message string) []byte {
	t.Helper()
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(message))
	if err != nil {
		t.Fatal(err)
	}
	p := make([]byte, (11+len(b)+15)&^15)
	p[0] = kind
	binary.LittleEndian.PutUint16(p[1:], speaker)
	binary.LittleEndian.PutUint32(p[7:], uint32(len(b)))
	copy(p[11:], b)
	return p
}

func TestShopMegaphoneLocalChat(t *testing.T) {
	s, id := shopMedicineStore(t)
	ctx := t.Context()
	speaker := characters.Role{ID: id, Name: "Medicine"}
	item, err := s.GrantBagItem(ctx, id, "speaker-test", characters.ServerMegaphone, 2, 100, "[waste]")
	if err != nil {
		t.Fatal(err)
	}
	session := shopMegaphoneSession{server: 2, channel: 33}
	var out []entryPacket
	send := func(kind byte, id uint16, p []byte) error {
		out = append(out, entryPacket{"test", kind, id, p})
		return nil
	}
	check := func(cmd, seq uint16, req []byte, qty uint32, ids ...uint16) {
		t.Helper()
		out = nil
		handled, err := session.handle(s, speaker, cmd, req, seq, send)
		if err != nil || handled != (len(ids) > 0) || len(out) != len(ids) {
			t.Fatalf("cmd=%d seq=%d handled=%v err=%v output=%v", cmd, seq, handled, err, out)
		}
		for i, id := range ids {
			if out[i].ID != id || (out[i].Kind == 1) != (id == cmd) {
				t.Fatalf("unexpected output: %v", out)
			}
		}
		rows, err := s.Items(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := findSlotItem(rows, 0, item.Slot)
		if ok != (qty > 0) || got.Quantity != qty {
			t.Fatalf("slot=%d item=%+v, expected %d", item.Slot, got, qty)
		}
	}
	actor := uint16(id)
	request := megaphoneRequest(t, 0x4e, actor, "测试")
	check(44, 1, shopMedicine44(item.Slot, characters.ServerMegaphone), 2, 44, 12)
	check(44, 2, shopMedicine44(item.Slot, 8), 2)
	check(17, 3, request, 2, 17, 12) // below level 50
	if _, _, err := s.AddExperience(ctx, id, "speaker-level", 1, func(uint64) byte { return 50 }); err != nil {
		t.Fatal(err)
	}
	check(17, 4, megaphoneRequest(t, 3, actor, "#4171"), 2)
	check(17, 4, megaphoneRequest(t, 0x3e, actor, "测试"), 2)
	check(17, 5, megaphoneRequest(t, 0, actor, "#喇叭声"), 2)
	check(17, 6, megaphoneRequest(t, 1, actor, "#喇叭 测试"), 2)
	check(17, 7, megaphoneRequest(t, 0x4e, actor+1, "测试"), 2, 17, 12)
	check(17, 8, megaphoneRequest(t, 3, actor, "#喇叭 "), 2, 17, 12)
	check(17, 9, request, 1, 118, 17, 14)
	want := []byte{0x4e, 1, 2, 33, byte(id), byte(id >> 8), 8, 0, 0, 0, 'M', 'e', 'd', 'i', 'c', 'i', 'n', 'e', 4, 0, 0, 0, 0xb2, 0xe2, 0xca, 0xd4, 0, 0, 0, 0}
	item.Quantity = 1
	row := gamewire.StoredItemRecord(item)
	if !bytes.Equal(out[0].Body, want) || !bytes.Equal(out[1].Body, []byte{1}) || !bytes.Equal(out[2].Body, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)) {
		t.Fatalf("unexpected megaphone response %+v", out)
	}
	check(17, 9, request, 1, 17) // retry of the same request
	check(17, 10, megaphoneRequest(t, 3, 0, "#喇叭 测试\x00"), 0, 12, 17, 14)
	want, err = gamewire.SystemNotice(actor, "[服务器喇叭] Medicine：测试")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out[0].Body, want) || !bytes.Equal(out[2].Body, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.EmptyItemRecord(item.Slot)}, false)) {
		t.Fatal("local command leaked its prefix or did not empty the last stack")
	}
	check(17, 11, request, 0, 17, 12)
}

func TestShopMegaphoneInvalidTextNeverDebits(t *testing.T) {
	var session shopMegaphoneSession
	r := characters.Role{ID: 1, Name: "Speaker"}
	oversized := megaphoneRequest(t, 0x4e, 1, "a")
	binary.LittleEndian.PutUint32(oversized[7:], 0xffffffff)
	badPadding := megaphoneRequest(t, 0x4e, 1, "a")
	badPadding[15] = 1
	for _, p := range [][]byte{
		{0x4e}, oversized, badPadding,
		megaphoneRequest(t, 0x4e, 1, "a\x00b"),
		megaphoneRequest(t, 0x4e, 1, "x\ny"),
		megaphoneRequest(t, 0x4e, 1, strings.Repeat("a", 256)),
		megaphoneRequest(t, 0, 1, "#喇叭 "+strings.Repeat("a", 250)),
	} {
		var ids []uint16
		// Validation must finish before any attempt to access the store.
		handled, err := session.handle(nil, r, 17, p, 1, func(kind byte, id uint16, p []byte) error { ids = append(ids, id); return nil })
		if err != nil || !handled || len(ids) != 2 || ids[0] != 17 || ids[1] != 12 {
			t.Fatalf("invalid request %x: %v %v", p, ids, err)
		}
	}
}
