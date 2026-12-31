package characters

import (
	"database/sql"
	"testing"
	"time"
)

func attendanceTestPlan(t *testing.T) *LocalAttendancePlan {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE item(id INTEGER PRIMARY KEY,kind TEXT,type TEXT,stack_limit INTEGER);
	INSERT INTO item VALUES(101,'stackable','[waste]',NULL),(102,'stackable','[material]',100)`); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{
	"Attendance":{"Edition":"a","Accumulate":true,"Popup":true,"MailTitle":"daily","Days":[
		{"Index":0,"Items":[{"Item":101,"Count":1},{"Item":102,"Count":11}]},
		{"Index":1,"Items":[{"Item":102,"Count":1}]}
	]},
	"HoneyTime":{"Edition":"h","DailyLimitSeconds":[3600,7200],"Daily":[
		[{"Index":1,"Item":{"Item":101,"Count":1},"DurationMilliseconds":900000},{"Index":2,"Item":{"Item":101,"Count":2},"DurationMilliseconds":900000}],
		[{"Index":1,"Item":{"Item":102,"Count":1},"DurationMilliseconds":900000}]
	],"Period":[{"Index":1,"Item":{"Item":102,"Count":3},"DurationMilliseconds":7200000}]},
	"PeriodConnection":{"Edition":"w","LevelLimit":1,"ClickRewards":true,"DungeonBonusSeconds":60,
		"Weeks":[{"Index":1,"Seconds":3600,"Item":{"Item":101,"Count":5}},{"Index":2,"Seconds":3600,"Item":{"Item":101,"Count":5}}],
		"Rewards":[{"Count":1,"Item":{"Item":102,"Count":6}}]}
	}`)
	p, err := DecodeLocalAttendance(raw, db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DELETE FROM item WHERE id=102"); err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeLocalAttendance(raw, db); err == nil {
		t.Fatal("missing item ignored")
	}
	return p
}

func TestLocalAttendanceAtomicClaim(t *testing.T) {
	p := attendanceTestPlan(t)
	ctx := t.Context()
	s, role := cnMailStore(t)
	if err := s.OpenLocalAttendance(ctx); err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC).Unix()
	do := func(id int64, a LocalAttendanceAction) LocalAttendanceResult {
		t.Helper()
		v, e := s.UpdateLocalAttendance(ctx, p, id, now, now, a)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	login := LocalAttendanceAction{Login: true}
	if got := do(role, login); !got.Popup || got.Daily.Days != 1 {
		t.Fatal(got)
	}
	if got := do(other.ID, login); got.Popup || got.Daily.Days != 1 {
		t.Fatal(got)
	}
	if got := do(role, LocalAttendanceAction{Event: 331, Group: 1}); got.Accepted {
		t.Fatal("unearned day")
	}
	// The second mail write fails. Neither attachment nor the claim bit survives.
	if _, err = s.db.Exec(`CREATE TRIGGER attendance_abort BEFORE INSERT ON mail_assets_v109
		WHEN (SELECT count(*) FROM mail_assets_v109)>0 BEGIN SELECT RAISE(ABORT,'interrupted'); END;`); err != nil {
		t.Fatal(err)
	}
	claim := LocalAttendanceAction{Event: 331}
	if _, err = s.UpdateLocalAttendance(ctx, p, role, now, now, claim); err == nil {
		t.Fatal("expected mail error")
	}
	if _, err = s.db.Exec("DROP TRIGGER attendance_abort"); err != nil {
		t.Fatal(err)
	}
	if mails, err := s.PendingCNMail(ctx, role, true); err != nil || len(mails) != 0 {
		t.Fatal(mails, err)
	}
	if got := do(role, claim); !got.Accepted || !got.Mailed || got.Daily.Claimed != 1 {
		t.Fatal(got)
	}
	if got := do(other.ID, claim); got.Accepted || got.Mailed {
		t.Fatal("other character claimed same day")
	}
	mails, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(mails) != 2 || mails[1].Attachment.Count != 11 || mails[1].Attachment.Kind != "[material]" {
		t.Fatal(mails, err)
	}
	if err = s.ClaimCNMail(ctx, role, []uint64{mails[0].ID, mails[1].ID}, true); err != nil {
		t.Fatal(err)
	}
	if got := do(role, claim); !got.Accepted || got.Mailed {
		t.Fatal("replayed mail", got)
	}
	if mails, err = s.PendingCNMail(ctx, role, true); err != nil || len(mails) != 0 {
		t.Fatal(mails, err)
	}
	now += 86400
	if got := do(role, login); !got.Popup || got.Daily.Days != 2 || got.Daily.Claimed != 1 || got.Honey.Period != 0 {
		t.Fatal(got)
	}
}

func TestLocalAttendanceOnlineAndWeekly(t *testing.T) {
	p := attendanceTestPlan(t)
	ctx := t.Context()
	s, role := cnMailStore(t)
	if err := s.OpenLocalAttendance(ctx); err != nil {
		t.Fatal(err)
	}
	// Wednesday 03:00 China game time, three hours before Thursday reset.
	reset := time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC).Unix()
	from := reset - 10800
	do := func(start, end int64, req LocalAttendanceAction) LocalAttendanceResult {
		t.Helper()
		r, err := s.UpdateLocalAttendance(ctx, p, role, start, end, req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	claim := LocalAttendanceAction{Event: 313, Group: 1, Index: 1}
	if got := do(from, from+1799, claim); got.Accepted || got.Weekend {
		t.Fatal(got)
	}
	if got := do(from, from+1800, claim); !got.Mailed || got.Honey.Today != 1800 || got.Honey.DailyMask != 2 {
		t.Fatal(got)
	}
	if got := do(from, from+1800, claim); got.Mailed || !got.Accepted {
		t.Fatal(got)
	}
	clear := LocalAttendanceAction{ClearRun: "run-abc"}
	if got := do(from, from+3540, clear); got.Weekly.Seconds != 3600 || got.Weekly.Reached != 2 {
		t.Fatal(got)
	}
	weekly := LocalAttendanceAction{Event: 387, Group: 2, Index: 1}
	if got := do(from, from+3540, weekly); !got.Mailed || got.Weekly.Signed != 2 {
		t.Fatal(got)
	}
	weekly.Index = 101
	if got := do(from, from+3540, weekly); got.Accepted {
		t.Fatal("missing milestone confirmation")
	}
	weekly.Confirm = 101
	if got := do(from, from+3540, weekly); !got.Mailed || got.Weekly.Claimed != 2 {
		t.Fatal(got)
	}
	if got := do(from, reset+5, clear); got.Honey.Today != 5 || got.Honey.Period != 3605 || got.Honey.DailyMask != 0 || got.Weekly.Week != 2 || got.Weekly.Seconds != 5 || got.Weekly.Signed != 2 {
		t.Fatal(got)
	}
	clear.ClearRun = "run-2"
	for range 2 {
		if got := do(reset+5, reset+5, clear); got.Weekly.Seconds != 65 {
			t.Fatal(got)
		}
	}
	// No clock credit while offline. On Saturday the 7200 second cap applies.
	sat := reset + 2*86400
	if got := do(sat, sat+7201, LocalAttendanceAction{Event: 313, Group: 2}); !got.Weekend || !got.Mailed || got.Honey.Today != 7200 || got.Honey.Period != 10805 {
		t.Fatal(got)
	}
	if got := do(sat, sat+7201, LocalAttendanceAction{Event: 313, Group: 1}); !got.Mailed {
		t.Fatal(got)
	}
	m, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(m) != 5 || m[4].Attachment.Template != 102 {
		t.Fatal(m, err)
	}
}
