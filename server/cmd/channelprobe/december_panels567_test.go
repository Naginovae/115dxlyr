package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/characters"
)

func decemberRequest567(event, group, index uint32) []byte {
	p := make([]byte, 16)
	binary.LittleEndian.PutUint32(p, event)
	binary.LittleEndian.PutUint32(p[4:], group)
	binary.LittleEndian.PutUint32(p[8:], index)
	return p
}

func TestDecember567Board(t *testing.T) {
	now := time.Date(2026, 12, 30, 17, 44, 59, 0, cnTime567)
	var sent []uint16
	var bodies [][]byte
	s := activitySession{role: 3, v567: true, attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send: func(k byte, id uint16, body []byte) error {
			sent = append(sent, id)
			bodies = append(bodies, body)
			return nil
		}}
	request := decemberRequest567(2877, 0, 0)
	ok, err := s.handle(681, request, 5, now)
	if !ok || err != nil || len(sent) != 3 || sent[0] != 3033 || sent[1] != 3035 || sent[2] != 681 || bodies[2][0] != 1 {
		t.Fatal("missing board or callback", sent, err)
	}
	p, votes := bodies[0], bodies[1]
	if len(p) != 539 || len(votes) != 154 || binary.LittleEndian.Uint32(p) != 20 ||
		!bytes.Equal(p[4:11], []byte{1, 1, 1, 1, 0, 0, 0}) || binary.LittleEndian.Uint32(votes) != 2011 {
		t.Fatal("wrong session, phase or remaining time")
	}
	var mask uint32
	for i := 0; i < 8; i++ {
		left, right, win := p[11+2*i], p[12+2*i], p[27+i]
		mask |= 1<<left | 1<<right
		if win != left && win != right || win != p[61+i] {
			t.Fatal("inconsistent advancement", i)
		}
	}
	if mask != 0x1fffe || p[42] == 0 || p[42] != p[60] || !bytes.Equal(p[35:42], make([]byte, 7)) ||
		!bytes.Equal(p[69:91], make([]byte, 22)) || !bytes.Equal(votes[88:134], bytes.Repeat([]byte{255}, 46)) {
		t.Fatal("invalid participants, future results or personal records")
	}
	s.tickPanels567(now)
	if len(sent) != 3 {
		t.Fatal("unnecessary timer packet")
	}
	s.tickPanels567(now.Add(time.Second))
	if len(sent) != 5 || bodies[3][6] != 2 || binary.LittleEndian.Uint32(bodies[3][7:]) != 600 {
		t.Fatal("lock phase")
	}
	s.tickPanels567(now.Add(601 * time.Second))
	if len(sent) != 7 || bodies[5][6] != 3 || binary.LittleEndian.Uint32(bodies[5][7:]) != 300 {
		t.Fatal("fight phase")
	}
	if _, e := s.handle(681, decemberRequest567(2877, 1, 10), 6, now); e != nil || bodies[7][0] != 0 || sent[8] != 12 {
		t.Fatal("unsupported vote acknowledged", e)
	}
	s.v567 = false
	if ok, _ := s.handle(681, request, 7, now); ok {
		t.Fatal("board leaked to 56.5")
	}
}

func TestDecember567YearNoDoubleCredit(t *testing.T) {
	store, r := cnMailboxFixture(t)
	now := time.Date(2026, 12, 30, 19, 10, 0, 0, cnTime567)
	var ack, panel []byte
	s := activitySession{role: r.ID, v567: true, store: store, attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send: func(k byte, op uint16, b []byte) error {
			if op == 1536 {
				panel = b
			}
			if k == 1 {
				ack = b
			}
			return nil
		}}
	chat := make([]byte, 16)
	binary.LittleEndian.PutUint16(chat[1:], uint16(r.ID))
	chat[7] = 4
	copy(chat[11:], "2027")
	exchange := func(op uint16, body []byte, success byte) {
		t.Helper()
		ack = nil
		ok, err := s.handle(op, body, 42, now)
		if !ok || err != nil || len(ack) == 0 || ack[0] != success {
			t.Fatal(op, ok, err, ack)
		}
	}
	exchange(681, decemberRequest567(365, 1, 0), 1)
	if panel[59] != 0 {
		t.Fatal("refresh credited a day")
	}
	if ok, err := s.handle(17, chat, 41, now); !ok || err != nil {
		t.Fatal(ok, err)
	}
	exchange(681, decemberRequest567(365, 1, 0), 1)
	for i := 0; i < 2; i++ {
		exchange(680, decemberRequest567(365, 1, 7), 1)
	}
	exchange(680, decemberRequest567(365, 1, 1), 0)
	exchange(680, decemberRequest567(365, 1, 8), 0)
	exchange(680, decemberRequest567(365, 2, 3), 0)
	exchange(680, decemberRequest567(365, 1, 7)[:8], 0)
	if panel[59] != 64 || panel[63] != 64 || panel[67] != 64 || panel[71] != 0 {
		t.Fatalf("duplicate or invalid sign-in %x", panel)
	}
	mail, err := store.PendingCNMail(t.Context(), r.ID, true)
	if err != nil || len(mail) != 1 || mail[0].Attachment.Template != 490044728 {
		t.Fatal("mail mismatch", mail, err)
	}
}

func TestDecember567ReportedSnapshot(t *testing.T) {
	path := os.Getenv("DNF_TEST_DECEMBER_567")
	if path == "" {
		t.Skip("requires the Dec 30 account snapshot")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(t.TempDir(), "snapshot.sqlite")
	if err = os.WriteFile(db, data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 30, 16, 43, 35, 0, cnTime567)
	got := map[uint16][]byte{}
	s := activitySession{role: 3, v567: true, store: store, attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send: func(_ byte, op uint16, b []byte) error { got[op] = b; return nil },
		log: func(x map[string]any) {
			if x["error"] != nil {
				t.Error(x)
			}
		}}
	s.refreshDay567(now)
	y := got[1536]
	if len(y) != 80 || !bytes.Equal(y[:3], []byte{7, 5, 14}) || y[59] != 79 || y[63] != 64 || y[67] != 79 || y[71] != 0 {
		t.Fatalf("expected 1 sign + 4 makeups: %x", y)
	}
	if len(got[2331]) != 64 || got[2331][2] != 5 {
		t.Fatalf("expected 5 road clears: %x", got[2331])
	}
	if err := s.syncAscension567("pending", now); err != nil || len(got[3036]) != 92 || got[3036][84] != 7 || got[3036][30] != 0 {
		t.Fatal(err, got[3036])
	}
	s.tickPanels567(time.Date(2026, 12, 31, 6, 0, 0, 0, cnTime567))
	if got[1536][0] != 8 || got[1536][1] != 8 || got[2331][2] != 0 {
		t.Fatal("day/week rollover")
	}
}
