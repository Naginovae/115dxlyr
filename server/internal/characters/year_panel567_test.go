package characters

import (
	"fmt"
	"testing"
	"time"
)

func TestYearPanel567AccountAndMakeup(t *testing.T) {
	ctx := t.Context()
	s, id := cnMailStore(t)
	alt, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Unix(year567Start, 0)
	read := func(at time.Time) YearPanel567 {
		t.Helper()
		p, err := s.YearPanel567(ctx, alt.ID, at)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if read(start.Add(-time.Second)).Day != 0 || read(start.AddDate(0, 0, 14)).Day != 0 {
		t.Fatal("outside event window")
	}
	if p := read(start); p != (YearPanel567{Day: 1, Target: 1}) {
		t.Fatal("first day", p)
	}
	var tables int
	if err := s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name LIKE 'year567_%'").Scan(&tables); err != nil || tables != 0 {
		t.Fatal("read modified an empty database", tables, err)
	}
	d4 := start.AddDate(0, 0, 3)
	if p := read(d4.Add(-time.Second)); p.Day != 3 || p.Target != 3 {
		t.Fatal("last second of day three", p)
	}
	if p := read(d4); p.Day != 4 || p.Target != 4 {
		t.Fatal("target today before missed days", p)
	}
	sign := func(at time.Time, key string) {
		t.Helper()
		_, err := s.RecordYear567(ctx, id, CarnivalEvent{Chat: "2027", At: at, Key: key})
		if err != nil {
			t.Fatal(err)
		}
	}
	sign(d4, "today")
	sign(d4, "first makeup")
	if p := read(d4); p.Day != 4 || p.Target != 2 || p.Completed != 9 || p.OnTime != 8 || p.Claimed != 9 ||
		p.Progress != ([14]uint32{1, 0, 0, 1}) || p.Milestones != 0 {
		t.Fatal("wrong day bits after partial makeup", p)
	}
	sign(d4, "second makeup")
	sign(d4, "third makeup")
	if p := read(d4); p.Target != 0 || p.Completed != 15 || p.Milestones != 0 {
		t.Fatal("makeups must not count toward milestones", p)
	}
	for i := 4; i < 14; i++ {
		sign(start.AddDate(0, 0, i), fmt.Sprintf("day%d", i+1))
	}
	last := start.AddDate(0, 0, 14).Add(-time.Second)
	p := read(last)
	if p.Day != 14 || p.Target != 0 || p.Completed != 0x3fff || p.Claimed != 0x3fff ||
		p.OnTime != 0x3ff8 || p.Milestones != (1<<2|1<<5|1<<9) {
		t.Fatal("wrong final panel", p)
	}
	if p != read(last) {
		t.Fatal("reading the panel changed progress")
	}
	if mail, err := s.PendingCNMail(ctx, id, true); err != nil || len(mail) != 17 {
		t.Fatal("mail count changed", len(mail), err)
	}
}
