package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"dnflocal/internal/characters"
)

func TestLocalAttendanceLiveCatalog(t *testing.T) {
	cache := filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		t.Skip("local CN catalog unavailable")
	}
	p, err := loadLocalAttendance(cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Attendance.Days) != 8 || len(p.HoneyTime.Period) != 4 || len(p.PeriodConnection.Weeks) != 5 || p.Band == nil {
		t.Fatal("wrong attendance edition")
	}
	ctx := t.Context()
	db, err := characters.Open(filepath.Join(t.TempDir(), "attendance.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := db.Create(ctx, "Test", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	var session localAttendanceSession
	var log []entryPacket
	send := func(k byte, id uint16, b []byte) error {
		log = append(log, entryPacket{Kind: k, ID: id, Body: b})
		return nil
	}
	check := func(ids ...uint16) {
		t.Helper()
		if len(ids) != len(log) {
			t.Fatalf("packet count: %#v", log)
		}
		for i, id := range ids {
			if log[i].ID != id {
				t.Fatalf("expected %v, got %#v", ids, log)
			}
		}
	}
	now := time.Date(2026, 12, 30, 3, 30, 0, 0, time.UTC)
	if err = session.login(p, db, r, now, send); err != nil {
		t.Fatal(err)
	}
	check(1294, 1379, 1753, 1775)
	read := binary.LittleEndian.Uint32
	if len(log[0].Body) != 64 || log[0].Body[18] != 1 || len(log[1].Body) != 40 || log[1].Body[0] != 1 ||
		read(log[1].Body[1:]) != 1 || log[1].Body[5] != 1 || len(log[2].Body) != 32 || log[2].Body[4] != 1 {
		t.Fatal(log)
	}
	body := func(words ...uint32) []byte {
		var b []byte
		for _, v := range words {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
		return b
	}
	request := func(op uint16, w ...uint32) {
		t.Helper()
		log = nil
		if handled, err := session.handle(op, body(w...), now, send); err != nil || !handled {
			t.Fatal(handled, err)
		}
	}
	for _, id := range []uint32{801, 4171, 878} {
		if handled, err := session.handle(681, body(id, 0, 0, 0), now, send); handled || err != nil {
			t.Fatal("intercepted another event")
		}
	}
	request(680, 331, 0)
	check(1379, 680)
	if log[0].Body[5] != 2 || log[0].Body[0] != 0 || log[1].Kind != 1 || len(log[1].Body) != 48 || read(log[1].Body[1:]) != 331 || log[1].Body[0] != 1 {
		t.Fatal(log)
	}
	request(680, 331, 0)
	check(1379, 680)
	request(680, 331, 1)
	check(1379, 680)
	if len(log[1].Body) != 8 || log[1].Body[0] != 0 || read(log[1].Body[3:]) != 331 {
		t.Fatal(log)
	}
	log = nil
	for _, sec := range []int{29, 30, 30, 59} {
		if err = session.tick(now.Add(time.Duration(sec)*time.Second), send); err != nil {
			t.Fatal(err)
		}
		if sec < 30 {
			check()
		}
	}
	check(1294)
	if read(log[0].Body) != 30 || read(log[0].Body[52:]) != 30 {
		t.Fatal("wrong online clock")
	}
	if err = session.tick(now.Add(time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	check(1294)
	now = now.Add(900 * time.Second)
	request(681, 313, 1, 0, 0)
	check(1294, 681, 1775)
	if read(log[0].Body) != 900 || read(log[0].Body[5:]) != 1 || read(log[0].Body[35:]) != 1 || read(log[0].Body[52:]) != 900 || read(log[1].Body[5:]) != 1 {
		t.Fatal(log)
	}
	request(680, 313, 1, 1, 0)
	if log[1].Body[0] != 0 {
		t.Fatal("second tier granted early")
	}
	now = now.Add(2640 * time.Second)
	log = nil
	if err = session.clear("ordinary", now, send); err != nil {
		t.Fatal(err)
	}
	check(1753)
	if read(log[0].Body) != 2 || read(log[0].Body[5:]) != 3600 {
		t.Fatal(log)
	}
	request(680, 387, 2, 1, 0)
	check(1753, 680)
	if read(log[0].Body[9:]) != 2 || read(log[1].Body[9:]) != 1 {
		t.Fatal(log)
	}
	request(680, 387, 2, 101, 101)
	check(1753, 680)
	mails, err := db.PendingCNMail(ctx, r.ID, true)
	if err != nil || len(mails) != 5 {
		t.Fatal(mails, err)
	}
	if packet, err := cnMailList(ctx, db, r.ID); err != nil || packet.ID != 97 || mails[0].Sender != "金秋8日丰收之旅" || mails[2].Sender != "畅享时光" {
		t.Fatal("activity mail envelope", err, mails)
	}
	for i, id := range []uint32{490043199, 490043200, 490043324, 490043311, 490043312} {
		if mails[i].Attachment.Template != id {
			t.Fatal(mails)
		}
	}
	if err = session.stop(now.Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if ok, err := session.handle(680, body(331, 0), now, send); ok || err != nil {
		t.Fatal(ok, err)
	}
	log = nil
	if err = session.login(p, db, r, now.Add(time.Hour), send); err != nil {
		t.Fatal(err)
	}
	if read(log[0].Body) != 3560 || log[1].Body[0] != 0 || log[1].Body[5] != 2 {
		t.Fatal(log)
	}
}

func TestLocalBandNativeAndChatShareClaims(t *testing.T) {
	cache := filepath.Join("..", "..", "catalogs", "cn-permanent", "scripts-conquest.db")
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		t.Skip("local CN catalog unavailable")
	}
	p, err := loadLocalAttendance(cache)
	if err != nil {
		t.Fatal(err)
	}
	if p.Band == nil {
		t.Fatal("missing 388/2833")
	}
	ctx := t.Context()
	db, err := characters.Open(filepath.Join(t.TempDir(), "band.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := db.Create(ctx, "Band", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	var s localAttendanceSession
	var packets []entryPacket
	send := func(k byte, id uint16, b []byte) error {
		packets = append(packets, entryPacket{Kind: k, ID: id, Body: b})
		return nil
	}
	start := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	now := start
	request := func(op uint16, ok bool, words ...uint32) {
		t.Helper()
		packets = nil
		var b []byte
		for _, w := range words {
			b = binary.LittleEndian.AppendUint32(b, w)
		}
		if handled, err := s.handle(op, b, now, send, 123); err != nil || !handled {
			t.Fatal(handled, err)
		}
		for _, pkt := range packets {
			if pkt.Kind == 1 && pkt.ID == op {
				if (pkt.Body[0] == 1) != ok {
					t.Fatalf("C%d %v unexpected reply %x", op, words, pkt.Body)
				}
				return
			}
		}
		t.Fatal("missing reply", packets)
	}
	chat := func(msg string) {
		t.Helper()
		packets = nil
		if handled, err := s.chat(msg, now, send); !handled || err != nil || packets[len(packets)-1].ID != 12 {
			t.Fatal(msg, handled, err, packets)
		}
	}
	state := func() characters.LocalAttendanceResult {
		t.Helper()
		v, err := s.update(now, characters.LocalAttendanceAction{})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for day := 0; day < 3; day++ {
		now = start.Add(time.Duration(day) * 24 * time.Hour)
		if err = s.login(p, db, r, now, send); err != nil {
			t.Fatal(err)
		}
		request(681, true, 2833, 1, 0, 0)
		if packets[0].ID != 3007 || len(packets[0].Body) != 40 || packets[0].Body[28] != 1 || binary.LittleEndian.Uint32(packets[0].Body[4:]) != ^uint32(0) {
			t.Fatal(packets)
		}
		request(680, true, 388, 0)
		if packets[0].ID != 1775 || len(packets[0].Body) != 64 || packets[0].Body[2] != 1 || packets[1].ID != 1776 || len(packets[1].Body) != 48 || packets[3].ID != 3007 {
			t.Fatal(packets)
		}
		chat("/乐团 1")
		request(680, false, 388, 1)
		now = now.Add(time.Hour)
		for i := 1; i <= 4; i++ {
			chat("在线 " + strconv.Itoa(i))
		}
		chat("在线 1")
		chat("乐团 2")
		if got := state().Band; got.Progress[6] != min(10, uint32(day+1)*4) || got.Energy != uint32(day+1)*30 || got.Progress[2] != 0 || got.Progress[3] != 0 || got.Progress[4] != 2 {
			t.Fatal(got)
		}
		if day < 2 {
			if err = s.stop(now); err != nil {
				t.Fatal(err)
			}
		}
	}
	request(680, true, 388, 5)
	if got := state().Band; got.Energy != 240 {
		t.Fatal(got)
	}
	request(681, false, 2833, 0, 0, 1)
	request(681, false, 2833, 0, 4, 0)
	request(681, true, 2833, 0, 0, 0)
	chat("乐团 兑换 1 1")
	if got := state().Band; got.Energy != 140 || got.Unlocked[0] != 1 {
		t.Fatal(got)
	}
	request(681, false, 2833, 0, 0, 1)
	chat("乐团 7")
	chat("乐团 兑换 1 2")
	request(681, true, 2833, 0, 0, 1)
	if got := state().Band; got.Energy != 140 || got.Unlocked[0] != 2 {
		t.Fatal(got)
	}
	for _, m := range []string{"签到", "在线", "周签", "乐团", "签到 1", "在线 累计 1", "周签 1", "周签 累计 1", "乐团 兑换 0 1"} {
		chat(m)
	}
	request(680, true, 331, 0)
	request(680, true, 387, 2, 101, 101)
	if ok, err := s.chat("不是命令", now, send); ok || err != nil {
		t.Fatal(ok, err)
	}
	mails, err := db.PendingCNMail(ctx, r.ID, true)
	if err != nil || len(mails) != 18 || mails[12].Attachment.Template != 490043230 || mails[13].Attachment.Template != 490043233 {
		t.Fatal(mails, err)
	}
	if packet, err := cnMailList(ctx, db, r.ID); err != nil || packet.ID != 97 || mails[12].Sender != "流浪乐团大合奏" {
		t.Fatal("band mail envelope", err)
	}
}
