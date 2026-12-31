package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/characters"
)

func TestChampionshipVote567History(t *testing.T) {
	now := time.Date(2026, 12, 30, 18, 33, 18, 0, cnTime567)
	v := characters.ChampionshipVote567{Key: 2012, Match: 0, Player: 2, Count: 2, Role: 3}
	if w, e := championshipWinner567(v, now); w != 0 || e != nil {
		t.Fatal(w, e)
	}
	b := championshipAt567(now)
	board, p := championshipPanels567(b)
	fillChampionshipVotes567(b, board, p, []characters.ChampionshipVote567{v})
	if p[8] != 2 || board[95] != 2 || p[68] != 2 || p[72] != 0 || p[76] != 0 || p[115] != 2 {
		t.Fatal("incorrect current votes")
	}
	now = now.Add(time.Hour)
	w, e := championshipWinner567(v, now)
	if w == 0 || e != nil {
		t.Fatal(w, e)
	}
	b = championshipAt567(now)
	board, p = championshipPanels567(b)
	fillChampionshipVotes567(b, board, p, []characters.ChampionshipVote567{v})
	if p[8] != 0 || p[115] != 2 || p[72]+p[76] != 2 || p[80] != p[72] || int(board[73]) != w {
		t.Fatal("incorrect history")
	}
}

func TestChampionshipVote567Reported(t *testing.T) {
	path := os.Getenv("DNF_TEST_VOTE_567")
	if path == "" {
		t.Skip("offline copy of Dec 30 role 3")
	}
	copyDB := filepath.Join(t.TempDir(), "votes.sqlite")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(copyDB, raw, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(copyDB)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 30, 18, 33, 18, 0, cnTime567)
	sent := map[uint16][]byte{}
	s := activitySession{role: 3, v567: true, store: store, championshipLevel567: 115, championshipLogin567: now.UnixNano(),
		attendance: localAttendanceSession{plan: &localAttendancePlan{}},
		send:       func(_ byte, id uint16, p []byte) error { sent[id] = p; return nil }}
	call := func(p []byte, seq uint16, success byte) {
		t.Helper()
		delete(sent, 681)
		ok, err := s.handle(681, p, seq, now)
		if err != nil || !ok || len(sent[681]) != 48 || sent[681][0] != success {
			t.Fatalf("seq=%d, err=%v, reply=%x", seq, err, sent[681])
		}
	}
	p := append(decemberRequest567(2877, 1, 0), make([]byte, 16)...)
	p[12], p[16] = 2, 2
	call(p, 70, 0)
	call(decemberRequest567(2877, 0, 0), 70, 1)
	p[12] = 6
	call(p, 70, 0)
	p[12] = 2
	call(p, 71, 1)
	call(p, 71, 1)
	if len(sent[13]) == 0 || sent[3035][8] != 2 || sent[3033][95] != 2 {
		t.Fatal("missing inventory or votes")
	}
	p[16] = 1
	call(p, 324, 0)
	now = now.Add(12 * time.Minute)
	call(p, 325, 0)
	votes, err := store.ChampionshipVotes567(t.Context(), 3, 20)
	if err != nil || len(votes) != 1 || votes[0].Count != 2 {
		t.Fatal(votes, err)
	}
	s.tickPanels567(now.Add(15 * time.Minute))
	if sent[3035][115] != 2 || sent[3035][72]+sent[3035][76] != 2 {
		t.Fatal("missing results")
	}
}
