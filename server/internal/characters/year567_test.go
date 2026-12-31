package characters

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestYear567Awards(t *testing.T) {
	ctx := t.Context()
	s, id := dungeonEntryStore(t, 156)
	alt, err := s.Create(ctx, "Second", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 24, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	verify := func(role int64, key string, when time.Time, e CarnivalEvent, want ...uint32) {
		t.Helper()
		e.Key, e.At = key, when
		got, err := s.RecordYear567(ctx, role, e)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%s: %v want %v err %v", key, got, want, err)
		}
	}
	chat := CarnivalEvent{Chat: "祝大家2027新年快乐"}
	proper := CarnivalEvent{ProperClear: true}
	conquest := CarnivalEvent{ConquestClear: true}
	verify(id, "before", at.Add(-time.Second), chat)
	verify(id, "after", at.AddDate(0, 0, 14), proper)
	verify(id, "raid", at, CarnivalEvent{RaidClear: true})
	verify(id, "old", at, CarnivalEvent{Chat: "2026"})
	verify(id, "today", at, chat, 490044727)
	verify(id, "today", at, chat)
	verify(alt.ID, "extra", at, conquest)
	later := at.AddDate(0, 0, 3)
	verify(id, "d4", later, conquest, 490044729)
	verify(alt.ID, "d4", later, conquest)
	verify(alt.ID, "makeup1", later, proper, 490044728)
	verify(id, "makeup2", later, chat, 490044729)
	verify(id, "empty", later, proper)
	status, err := s.Year567Status(ctx, id, later)
	if err != nil || !strings.Contains(status, "累计当日2次，补签2次") {
		t.Fatal(status, err)
	}
	for day := 4; day < 14; day++ {
		want := []uint32{year567Daily[day]}
		if gift := year567Totals[day-1]; gift != 0 {
			want = append(want, gift)
		}
		verify(id, fmt.Sprintf("sign-%d", day), at.AddDate(0, 0, day), proper, want...)
	}
	var ids []uint64
	for _, r := range []int64{id, alt.ID} {
		letters, err := s.PendingCNMail(ctx, r, true)
		if err != nil {
			t.Fatal(err)
		}
		var ready []uint64
		for _, m := range letters {
			ready = append(ready, m.ID)
		}
		if err := s.ClaimCNMail(ctx, r, ready, true); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ready...)
	}
	if len(ids) != 17 {
		t.Fatal("daily or milestone missing", len(ids))
	}
	verify(id, "repeated", at.AddDate(0, 0, 14).Add(-time.Second), chat)
}

func TestYear567Rollback(t *testing.T) {
	ctx := t.Context()
	s, id := dungeonEntryStore(t, 156)
	if err := s.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	sign := func(i int) ([]uint32, error) {
		return s.RecordYear567(ctx, id, CarnivalEvent{At: time.Unix(year567Start+int64(i)*year567Day, 0), Key: fmt.Sprint(i), ProperClear: true})
	}
	for i := range 2 {
		if _, err := sign(i); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.db.Exec("CREATE TRIGGER fail_year_mail BEFORE INSERT ON mail_text_v106 WHEN new.request_key LIKE '%:total:3:0' BEGIN SELECT RAISE(ABORT,'test failure'); END")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sign(2); err == nil {
		t.Fatal("partial mail committed")
	}
	if letters, err := s.PendingCNMail(ctx, id, true); err != nil || len(letters) != 2 {
		t.Fatal("rollback failed", letters, err)
	}
	if _, err = s.db.Exec("DROP TRIGGER fail_year_mail"); err != nil {
		t.Fatal(err)
	}
	if got, err := sign(2); err != nil || !slices.Equal(got, []uint32{490044729, 490044738}) {
		t.Fatal("retry failed", got, err)
	}
}

func TestYear567Weekend(t *testing.T) {
	ctx := t.Context()
	s, id := dungeonEntryStore(t, 156)
	if err := s.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	sat := time.Date(2026, 12, 26, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	record := func(at time.Time, seconds int, key string) {
		t.Helper()
		items, err := s.RecordYear567(ctx, id, CarnivalEvent{At: at, OnlineSeconds: seconds, Key: key})
		if err != nil || len(items) != 0 {
			t.Fatal("unverified weekend reward", items, err)
		}
	}
	check := func(at time.Time, expected ...string) {
		t.Helper()
		status, err := s.Year567Status(ctx, id, at)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := simplifiedchinese.GBK.NewEncoder().String(status)
		if err != nil || len(raw) > 255 {
			t.Fatal(status, err)
		}
		for _, w := range expected {
			if !strings.Contains(status, w) {
				t.Fatal(status, w)
			}
		}
	}
	record(sat.Add(30*time.Second), 60, "cross")
	record(sat.Add(30*time.Second), 60, "other-role")
	record(sat.Add(2*time.Minute), 60, "cross")
	check(sat.Add(2*time.Minute), "0分30秒", "0/3")
	record(sat.Add(30*time.Minute), 1800, "first")
	check(sat.Add(30*time.Minute), "30分0秒", "1/3")
	sun := sat.Add(24 * time.Hour)
	record(sun.Add(time.Minute), 120, "second")
	check(sun.Add(time.Minute), "1分0秒", "1/3")
	record(sun.Add(30*time.Minute), 1740, "finish")
	mon := sun.Add(24 * time.Hour)
	record(mon.Add(24*time.Hour+time.Minute), 1860, "monday")
	check(mon.Add(24*time.Hour+time.Minute), "周六6时至周二6时", "3/3")
	check(mon.Add(72*time.Hour), "0/3")
	next := sat.Add(168 * time.Hour)
	record(next.Add(30*time.Minute), 1800, "week2")
	check(next.Add(30*time.Minute), "30分0秒", "1/3")
	if m, err := s.PendingCNMail(ctx, id, true); err != nil || len(m) != 0 {
		t.Fatal(m, err)
	}
}

func TestYear567Script(t *testing.T) {
	path := os.Getenv("DNF_TEST_567_CACHE")
	if path == "" {
		t.Skip("requires 56.7.15 inspection catalog")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	event, err := catalog.ReadScript(a, "live/event/chn/2026/1224_newyear/dailymissionevent.evt")
	if err != nil {
		t.Fatal(err)
	}
	for tag, size := range map[string]int{"[daily reward]": 14, "[accumulated reward]": 3} {
		entries := catalog.SectionTokens(event, tag)
		if len(entries) != 5*size {
			t.Fatal(tag, len(entries))
		}
		for i := range size {
			r := entries[i*5:]
			n := int(r[0].Value)
			id := year567Totals[n]
			if size == 14 {
				if n != i+1 {
					t.Fatal("bad day", n)
				}
				id = year567Daily[i]
			}
			if id == 0 || uint32(r[1].Value) != id || r[2].Value != 1 {
				t.Fatal("bad reward", n, r[1].Value, id)
			}
			stk, err := catalog.ReadScript(a, fmt.Sprintf("stackable/490044001/chn_%d.stk", id))
			if err != nil {
				t.Fatal(err)
			}
			if year567Reward("test", id).items[0].asset.Kind != catalog.SectionTokens(stk, "[stackable type]")[0].Text {
				t.Fatal("wrong reward type", id)
			}
		}
	}
	week, err := catalog.ReadScript(a, "live/event/chn/2026/1224_weekend/dailyretention.cos")
	if err != nil || catalog.SectionTokens(week, "[target time]")[0].Value != 1800 {
		t.Fatal(err)
	}
	rewards := 0
	for i, v := range week.Cells {
		if v.Type == 3 && v.Text == "[reward]" {
			rewards++
			if week.Cells[i+1].Value != 0 || week.Cells[i+2].Value != 0 {
				t.Fatal("check new weekend reward")
			}
		}
	}
	if rewards != 3 {
		t.Fatal("wrong weekend goals", rewards)
	}
}
