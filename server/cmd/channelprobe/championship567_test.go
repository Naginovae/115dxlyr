package main

import (
	"reflect"
	"testing"
	"time"
)

func TestChampionship567Clock(t *testing.T) {
	for _, tc := range []struct {
		at             string
		phase          championshipPhase567
		session, round int
		seconds        uint32
	}{
		{"2026-12-10 05:59:59", championshipClosed567, 0, 0, 0},
		{"2026-12-10 06:00:00", championshipWait567, 0, 0, 7200},
		{"2026-12-10 08:00:00", championshipWait567, 0, 0, 14400},
		{"2026-12-30 11:59:59", championshipWait567, 0, 0, 1},
		{"2026-12-30 12:00:00", championshipVote567, 0, 0, 2700},
		{"2026-12-30 12:44:59.999999999", championshipVote567, 0, 0, 1},
		{"2026-12-30 12:45:00", championshipLock567, 0, 0, 600},
		{"2026-12-30 12:54:59", championshipLock567, 0, 0, 1},
		{"2026-12-30 12:55:00", championshipFight567, 0, 0, 300},
		{"2026-12-30 12:59:59", championshipFight567, 0, 0, 1},
		{"2026-12-30 13:00:00", championshipVote567, 0, 1, 2700},
		{"2026-12-30 15:55:00", championshipFight567, 0, 3, 300},
		{"2026-12-30 16:00:00", championshipVote567, 1, 0, 2700},
		{"2026-12-30 18:46:00", championshipLock567, 1, 2, 540},
		{"2026-12-30 20:00:00", championshipVote567, 2, 0, 2700},
		{"2026-12-30 23:59:59", championshipFight567, 2, 3, 1},
		{"2026-12-31 00:00:00", championshipResults567, 2, 3, 28800},
		{"2027-01-07 00:00:00", championshipResults567, 2, 3, 21600},
		{"2027-01-07 05:59:59", championshipResults567, 2, 3, 1},
		{"2027-01-07 06:00:00", championshipClosed567, 0, 0, 0},
	} {
		now, err := time.ParseInLocation(time.DateTime, tc.at, cnTime567)
		if err != nil {
			t.Fatal(err)
		}
		b := championshipAt567(now.UTC())
		if b.Active != (tc.phase != championshipClosed567) || b.Phase != tc.phase ||
			b.Round != tc.round || b.Session != tc.session || b.Remain != tc.seconds {
			t.Errorf("%s: active=%v phase=%d session=%d round=%d seconds=%d", tc.at, b.Active, b.Phase, b.Session, b.Round, b.Remain)
		}
		if b.Active && !b.Next.Equal(now.Truncate(time.Second).Add(time.Duration(tc.seconds)*time.Second)) {
			t.Errorf("%s: bad transition time %v", tc.at, b.Next)
		}
		if !b.Active || tc.at == "2026-12-10 06:00:00" {
			if !reflect.DeepEqual(b.Rounds, [4][]championshipMatch567{}) {
				t.Errorf("%s: draw shown before load or outside event", tc.at)
			}
		}
	}
}

func TestChampionship567Draw(t *testing.T) {
	day := time.Date(2026, 12, 30, 0, 0, 0, 0, cnTime567)
	for session := 0; session < 3; session++ {
		draw := championshipDraw567(day, session)
		if !reflect.DeepEqual(draw, championshipDraw567(day.UTC(), session)) ||
			!reflect.DeepEqual(draw, championshipDraw567(day.Add(23*time.Hour), session)) {
			t.Fatal("draw changed with request time or timezone")
		}
		next := championshipDraw567(day.AddDate(0, 0, 1), session)
		same := true
		for i, m := range draw[0] {
			same = same && m.Left == next[0][i].Left && m.Right == next[0][i].Right
		}
		if same {
			t.Fatal("opening pairs unchanged after a daily reset")
		}
		for r, matches := range draw {
			if len(matches) != 8>>r {
				t.Fatalf("round %d has %d matches", r, len(matches))
			}
			var seen [17]bool
			for i, m := range matches {
				start := day.Add(time.Duration(12+4*session+r) * time.Hour)
				if !m.Start.Equal(start) || !m.End.Equal(start.Add(time.Hour)) {
					t.Fatalf("bad match time %+v", m)
				}
				for _, id := range []byte{m.Left, m.Right} {
					if id == 0 || id > 16 || seen[id] {
						t.Fatalf("invalid participant %d in round %d", id, r)
					}
					seen[id] = true
				}
				if m.Winner != m.Left && m.Winner != m.Right {
					t.Fatalf("non-participant winner %+v", m)
				}
				if r > 0 && (m.Left != draw[r-1][2*i].Winner || m.Right != draw[r-1][2*i+1].Winner) {
					t.Fatalf("non-winner advanced %+v", m)
				}
			}
		}
	}
}

func TestChampionship567View(t *testing.T) {
	day := time.Date(2026, 12, 30, 0, 0, 0, 0, cnTime567)
	for h := 8; h <= 24; h++ {
		now := day.Add(time.Duration(h) * time.Hour)
		b := championshipAt567(now)
		draw := championshipDraw567(day, b.Session)
		for r, matches := range draw {
			if len(matches) != len(b.Rounds[r]) {
				t.Fatalf("%v: missing round %d", now, r)
			}
			for i, m := range matches {
				got := b.Rounds[r][i]
				if now.Before(m.End) && got.Winner != 0 || !now.Before(m.End) && got.Winner != m.Winner {
					t.Fatalf("%v: incorrect visible winner %+v", now, got)
				}
				if r == 0 || !now.Before(m.Start) {
					if got.Left != m.Left || got.Right != m.Right {
						t.Fatalf("%v: incorrect pair %+v", now, got)
					}
				} else if got.Left != 0 || got.Right != 0 {
					t.Fatalf("%v: leaked future pair %+v", now, got)
				}
			}
		}
		if !reflect.DeepEqual(b.Rounds, championshipAt567(now.Add(59*time.Minute)).Rounds) {
			t.Fatalf("%v: view changed mid-round", now)
		}
	}
}
