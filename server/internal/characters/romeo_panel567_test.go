package characters

import (
	"fmt"
	"testing"
	"time"
)

func TestRomeoPanel567ScopesAndWeeklyReset(t *testing.T) {
	ctx := t.Context()
	s, role := cnMailStore(t)
	other, err := s.Create(ctx, "RomeoB", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	panel := func(id int64, at time.Time) RomeoPanel567 {
		t.Helper()
		p, err := s.RomeoPanel567(ctx, id, at)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	at := romeo567Start
	if panel(role, at.Add(-time.Second)).Active || panel(role, at.Add(28*24*time.Hour)).Active ||
		panel(role, at) != (RomeoPanel567{Active: true}) {
		t.Fatal("wrong opening window or initial panel")
	}
	var count int
	if err = s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name LIKE 'romeo567_%'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("opening an empty panel made changes: %d %v", count, err)
	}
	if _, err = s.RomeoPanel567(ctx, 777, at); err == nil {
		t.Fatal("unknown role")
	}
	for week := 0; week < 3; week++ {
		if week != 0 {
			at = at.AddDate(0, 0, 7)
			p := panel(role, at)
			if p.Progress[2] != 0 || p.Claimed[2] || p.Progress[6] != uint16(week*4) || !p.Claimed[4] {
				t.Fatal("bad weekly reset", p)
			}
		}
		for _, id := range []int64{role, other.ID} {
			for i, e := range []MiracleNoteEvent{
				{Legion: 106, CarnivalEvent: CarnivalEvent{LegionClear: true}},
				{Raid: 14, CarnivalEvent: CarnivalEvent{RaidClear: true}},
			} {
				e.Key, e.At = fmt.Sprintf("clear:%d:%d:%d", id, week, i), at
				if _, err := s.RecordRomeo567(ctx, id, e); err != nil {
					t.Fatal(err)
				}
			}
			if id == role {
				p := panel(other.ID, at)
				if p.Progress[2] != 0 || p.Progress[3] != 0 || p.Progress[6] != uint16(4*week+2) {
					t.Fatal("character progress leaked or shared progress missing", p)
				}
			}
		}
	}
	want := RomeoPanel567{Active: true, Progress: [7]uint16{0, 0, 1, 1, 4, 8, 12}, Claimed: [7]bool{false, false, true, true, true, true, true}}
	if p := panel(role, at); p != want {
		t.Fatal("wrong milestone flags", p)
	}
}
