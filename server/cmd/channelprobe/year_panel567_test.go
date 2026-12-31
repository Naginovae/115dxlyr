package main

import (
	"bytes"
	"testing"
	"time"

	"dnflocal/internal/characters"
)

func TestYearPanel567Packet(t *testing.T) {
	p := characters.YearPanel567{Day: 14, Target: 2, Completed: 0x2205, OnTime: 0x2201, Claimed: 0x2205, Milestones: 4}
	p.Progress[0], p.Progress[2], p.Progress[9], p.Progress[13] = 1, 1, 1, 1
	want := make([]byte, 80)
	want[0], want[1], want[2] = 14, 2, 14
	want[3], want[11], want[39], want[55] = 1, 1, 1, 1
	want[59], want[60] = 5, 0x22
	want[63], want[64] = 1, 0x22
	want[67], want[68] = 5, 0x22
	want[71] = 4
	if got := yearPanelBody567(p); !bytes.Equal(got, want) {
		t.Fatalf("N1536 got %x, want %x", got, want)
	}
}

func TestYearPanel567Refresh(t *testing.T) {
	store, role := cnMailboxFixture(t)
	at := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	var sent [][]byte
	s := activitySession{role: role.ID, store: store, send: func(k byte, op uint16, b []byte) error {
		if k != 0 || op != 1536 {
			t.Fatalf("unexpected packet %d %d", k, op)
		}
		sent = append(sent, b)
		return nil
	}}
	push := func(when time.Time) {
		t.Helper()
		if err := s.pushYearPanel567(when); err != nil {
			t.Fatal(err)
		}
	}
	s.attendance.plan = &localAttendancePlan{}
	push(at) // old client
	s.v567, s.attendance.plan = true, nil
	push(at) // special channel
	s.attendance.plan = &localAttendancePlan{}
	push(at.AddDate(0, 0, 20)) // closed
	push(at)
	if len(sent) != 1 || !bytes.Equal(sent[0][:3], []byte{7, 7, 14}) {
		t.Fatal("unexpected login panel", sent)
	}
	if _, err := store.RecordYear567(t.Context(), role.ID, characters.CarnivalEvent{Key: "test", At: at, ProperClear: true}); err != nil {
		t.Fatal(err)
	}
	push(at)
	if len(sent) != 2 || sent[1][1] != 1 || sent[1][27] != 1 || sent[1][59] != 64 || sent[1][63] != 64 || sent[1][67] != 64 {
		t.Fatal("wrong post-clear refresh", sent)
	}
}
