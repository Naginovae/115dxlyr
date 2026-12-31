package characters

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
)

func TestProperDailyLocal(t *testing.T) {
	ctx := t.Context()
	s, id := cnMailStore(t)
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE characters SET level=115 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 31, 1, 0, 0, 0, time.UTC)
	record := func(role int64, e ProperDailyEvent, want ...uint32) {
		t.Helper()
		got, err := s.RecordProperDaily(ctx, role, e)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%+v: got %v want %v: %v", e, got, want, err)
		}
	}
	for i := 0; i < 3; i++ {
		record(other.ID, ProperDailyEvent{CarnivalEvent: CarnivalEvent{Key: fmt.Sprint(i), At: start, ProperClear: true}})
	}
	e := ProperDailyEvent{Login: true, CarnivalEvent: CarnivalEvent{Key: "login", At: start}}
	record(id, e, 490041771)
	record(other.ID, e)
	e.Login = false
	e.Key = "online"
	e.OnlineSeconds = 1799
	record(id, e)
	record(id, e)
	e.Key = "fatigue"
	e.OnlineSeconds = 1
	e.Fatigue = 100
	record(id, e, 490041777, 490041776)
	e = ProperDailyEvent{Dungeon: 100005014, CarnivalEvent: CarnivalEvent{At: start, ProperClear: true}}
	e.Acquired = []catalog.Item{{ID: 77}}
	e.Key = "pickup"
	record(id, e)
	e.Acquired = nil
	for i := 1; i <= 11; i++ {
		e.Key = fmt.Sprintf("clear:%d", i)
		switch i {
		case 3:
			if _, err = s.db.Exec(`CREATE TRIGGER fail_proper BEFORE INSERT ON mail_text_v106 WHEN NEW.request_key LIKE '%:490041097:%' BEGIN SELECT RAISE(ABORT,'retry'); END`); err != nil {
				t.Fatal(err)
			}
			if _, err = s.RecordProperDaily(ctx, id, e); err == nil {
				t.Fatal("partial grant succeeded")
			}
			if _, err = s.db.Exec("DROP TRIGGER fail_proper"); err != nil {
				t.Fatal(err)
			}
			record(id, e, 490040874, 490041097)
		case 10:
			record(id, e, 490041778)
		default:
			record(id, e)
		}
		record(id, e)
	}
	m, err := s.PendingCNMail(ctx, id, true)
	if err != nil || len(m) != 6 || m[3].Attachment.Count != 30 || m[3].Attachment.Kind != "[material]" {
		t.Fatal(m, err)
	}
	if msg, err := s.ProperDailyStatus(ctx, other.ID, start.Add(24*time.Hour)); err != nil || !strings.Contains(msg, "0/10") || !strings.Contains(msg, "1/3 周") {
		t.Fatal(msg, err)
	}
	for i := 1; i <= 14; i++ {
		e = ProperDailyEvent{Login: true, CarnivalEvent: CarnivalEvent{Key: fmt.Sprintf("login:%d", i), At: start.AddDate(0, 0, i)}}
		switch i {
		case 4:
			record(id, e, 490041779)
		case 14:
			record(id, e, 490041780)
		default:
			record(id, e)
		}
		if i%7 == 0 {
			e.Login = false
			e.ProperClear = true
			e.Key = fmt.Sprintf("clear:%d:a", i)
			record(id, e)
			e.Key = fmt.Sprintf("clear:%d:b", i)
			record(id, e)
			e.Key = fmt.Sprintf("clear:%d:c", i)
			record(id, e, 490040874, 490041097+uint32(i/7))
		}
	}
}
