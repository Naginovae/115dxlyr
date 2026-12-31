package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Sequence seen on the 56.7.15 stage-one board (grid 0, preset 0).
// Identical strong-attack choices in separate rooms each count.
func TestDestiny3Mission567ObservedRoute(t *testing.T) {
	now := time.Now()
	r := destiny3Trial567(t, now)
	var panel []byte
	s := activitySession{role: r.scene.Role, store: r.scene.Store, v567: true, trialMissions567: true,
		send: func(_ byte, id uint16, p []byte) error {
			if id == 2331 {
				panel = p
			}
			return nil
		},
		log: func(e map[string]any) {
			if e["error"] != nil {
				t.Fatal(e)
			}
		}}
	choice := func(kind, id uint32) {
		p := make([]byte, 16)
		binary.LittleEndian.PutUint32(p[4:], kind)
		binary.LittleEndian.PutUint32(p[8:], id)
		s.trialChoice567(r, p)
	}
	choice(3, 103)
	for i, id := range []int{0, 3, 5, 7, 9, 10} {
		p := destiny3NodeReport(0, id)
		binary.LittleEndian.PutUint32(p[3:], []uint32{0, 108, 216, 324, 432, 462}[i])
		if err := r.node(p, now); err != nil {
			t.Fatal(id, err)
		}
		if id == 10 && !r.rules.syncGrowth(s.store, s.role, now, s.send, s.log) {
			t.Fatal("no growth packet")
		}
		s.trialNode567(r, p)
		if id == 3 || id == 7 {
			choice(0, 0)
			choice(0, 0)
		}
		if id == 5 || id == 9 {
			choice(1, 103)
		}
	}
	if len(panel) != 88 {
		t.Fatal("no missions", panel)
	}
	for i, want := range []uint16{1, 1, 3, 200, 4, 0, 0, 1, 600, 0} {
		row := panel[1+8*i:]
		if binary.LittleEndian.Uint16(row[1:]) != want || (row[4] != 0) != (i < 5) {
			t.Fatalf("mission %d got %v, want %d", i, row[:8], want)
		}
	}
}

func TestDestiny3Mission567Binding(t *testing.T) {
	dir := t.TempDir()
	a := localActivities{v567: true, calendar: map[uint16]gamewire.CalendarEntry565{2666: {Title: "Romeo"}}}
	if err := a.installTrialMissions567(dir); err != nil || a.trialMissions567 || a.calendar[2666].Title != "Romeo" {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "destiny3-missions-567.txt"), []byte("1022_DUD3_Mission\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.installTrialMissions567(dir); err != nil || !a.trialMissions567 || a.calendar[2666].Title == "Romeo" {
		t.Fatal(err)
	}
	store, err := characters.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "March", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	sent := map[uint16][]byte{}
	s := activitySession{role: role.ID, v567: true, trialMissions567: true, store: store, attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send: func(_ byte, id uint16, p []byte) error { sent[id] = p; return nil }}
	now := time.Date(2026, 12, 30, 20, 0, 0, 0, cnTime567)
	check := func(op uint16, id uint32, want byte) {
		t.Helper()
		ok, err := s.handle(op, decemberRequest567(2666, id, 0), 10, now)
		if err != nil || !ok || len(sent[op]) == 0 || sent[op][0] != want {
			t.Fatal(ok, err, sent[op])
		}
	}
	check(681, 0, 1)
	p := sent[2331]
	if len(p) != 88 || p[0] != 10 || binary.LittleEndian.Uint16(p[2:]) != 1 || p[5] != 1 || p[73] != 9 {
		t.Fatal(p)
	}
	check(680, 0, 1)
	if sent[2331][5] != 0 || sent[2331][2] != 1 {
		t.Fatal("claimed row still lit", sent[2331])
	}
	check(680, 0, 1)
	mail, err := store.PendingCNMail(ctx, role.ID, true)
	if err != nil || len(mail) != 1 || mail[0].Attachment.Template != 490043214 || mail[0].Attachment.Count != 300 {
		t.Fatal("missing or duplicated login grant", mail, err)
	}
	check(680, 1, 0)
	check(680, 10, 0)
	if err = s.pushRomeoPanel567(now); err != nil || sent[2331][0] != 10 {
		t.Fatal("Romeo overwrote the trial panel", err)
	}
}
