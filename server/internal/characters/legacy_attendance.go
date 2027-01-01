package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const matchingLegacyAttendanceSHA = "3fc996d9056b4c26c328d9c204d64fe98035a6d43fdf3194e7ae52b944b7579b"

func activityCalendarDay(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	t, e := time.Parse("2006-01-02", value)
	if e != nil {
		return 0, e
	}
	return t.Unix() / 86400, nil
}
func parseActivityBit(value string, limit int) (uint32, error) {
	i, e := strconv.Atoi(value)
	if e != nil || i < 0 || i >= limit || i >= 32 {
		return 0, fmt.Errorf("invalid old activity claim index")
	}
	return uint32(1) << i, nil
}

// Old and current artifact bytes for these three events are exactly equal.
// Never project 388, 2763 or Destiny II into different V7 activity systems.
func restoreLegacyAttendance(ctx context.Context, tx *sql.Tx, account string, p *LocalAttendancePlan, st *LocalAttendanceState, to int64) error {
	if !p.LegacyMatching {
		return nil
	}
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM local_attendance_legacy_import WHERE account=?)", account).Scan(&exists); e != nil || exists {
		return e
	}
	old, e := legacyAccountOwner(ctx, tx, account)
	if e != nil {
		return e
	}
	if old == 0 {
		return nil
	}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_activity_event')").Scan(&exists); e != nil || !exists {
		return e
	}
	rows, e := tx.QueryContext(ctx, "SELECT event_id,edition,state,updated_at FROM legacy_account_activity_event WHERE account_id=? AND event_id IN (331,313,387)", old)
	if e != nil {
		return e
	}
	type event struct {
		id           int
		edition, raw string
		at           int64
	}
	var events []event
	for rows.Next() {
		var v event
		if e = rows.Scan(&v.id, &v.edition, &v.raw, &v.at); e != nil {
			rows.Close()
			return e
		}
		events = append(events, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range events {
		if v.at > to {
			return fmt.Errorf("old attendance state is newer than current clock")
		}
		switch v.id {
		case 331:
			if v.edition != p.Attendance.Edition {
				continue
			}
			var old struct {
				Days, Claimed uint32
				Last          string
			}
			if e = json.Unmarshal([]byte(v.raw), &old); e != nil {
				return e
			}
			day, e := activityCalendarDay(old.Last)
			if e != nil {
				return e
			}
			if old.Days > uint32(len(p.Attendance.Days)) || old.Claimed>>old.Days != 0 {
				return fmt.Errorf("invalid old daily attendance")
			}
			if st.Daily.Edition != "" && st.Daily.Edition != v.edition {
				continue
			}
			st.Daily.Edition = v.edition
			st.Daily.Last = max(st.Daily.Last, day)
			st.Daily.Days = max(st.Daily.Days, old.Days)
			st.Daily.Claimed |= old.Claimed
		case 313:
			if v.edition != p.HoneyTime.Edition {
				continue
			}
			var old struct {
				Day                                  string
				Today, Period, DailyMask, PeriodMask uint32
			}
			if e = json.Unmarshal([]byte(v.raw), &old); e != nil {
				return e
			}
			day, e := activityCalendarDay(old.Day)
			if e != nil {
				return e
			}
			ix := 0
			if weekendAttendance(day) {
				ix = 1
			}
			if old.Today > p.HoneyTime.DailyLimitSeconds[ix] || old.DailyMask>>len(p.HoneyTime.Daily[ix]) != 0 || old.PeriodMask>>len(p.HoneyTime.Period) != 0 || old.Period < old.Today {
				return fmt.Errorf("invalid old honey activity")
			}
			if st.Honey.Edition != "" && st.Honey.Edition != v.edition {
				continue
			}
			st.Honey.Edition = v.edition
			if day > st.Honey.Day {
				st.Honey.Day, st.Honey.Today, st.Honey.DailyMask = day, old.Today, old.DailyMask
			} else if day == st.Honey.Day {
				st.Honey.Today = max(st.Honey.Today, old.Today)
				st.Honey.DailyMask |= old.DailyMask
			}
			st.Honey.Period = max(st.Honey.Period, old.Period)
			st.Honey.PeriodMask |= old.PeriodMask
		case 387:
			if v.edition != p.PeriodConnection.Edition {
				continue
			}
			var old struct {
				First                             string
				Week                              byte
				Seconds, Reached, Signed, Claimed uint32
			}
			if e = json.Unmarshal([]byte(v.raw), &old); e != nil {
				return e
			}
			first, e := activityCalendarDay(old.First)
			if e != nil {
				return e
			}
			if old.Signed&^old.Reached != 0 || old.Reached>>(len(p.PeriodConnection.Weeks)+1) != 0 || old.Week > 0 && int(old.Week) <= len(p.PeriodConnection.Weeks) && old.Seconds > p.PeriodConnection.Weeks[old.Week-1].Seconds {
				return fmt.Errorf("invalid old weekly activity")
			}
			if st.Weekly.Edition != "" && st.Weekly.Edition != v.edition {
				continue
			}
			st.Weekly.Edition = v.edition
			oldFirst := first / 7
			if st.Weekly.First == 0 || oldFirst != 0 && oldFirst < st.Weekly.First {
				st.Weekly.First, st.Weekly.Week, st.Weekly.Seconds = oldFirst, old.Week, old.Seconds
			} else if st.Weekly.First == oldFirst && old.Week > st.Weekly.Week {
				st.Weekly.Week, st.Weekly.Seconds = old.Week, old.Seconds
			} else if st.Weekly.First == oldFirst && old.Week == st.Weekly.Week {
				st.Weekly.Seconds = max(st.Weekly.Seconds, old.Seconds)
			}
			st.Weekly.Reached |= old.Reached
			st.Weekly.Signed |= old.Signed
			st.Weekly.Claimed |= old.Claimed
		}
		st.Through = max(st.Through, v.at)
	}
	// Claims are evidence of already delivered rewards; OR the matching masks
	// even when the old profile was not flushed after the claim. No historical
	// email is reissued; older honey daily receipts remain past-day history.
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_account_activity_event_claim')").Scan(&exists); e != nil {
		return e
	}
	if exists {
		rows, e = tx.QueryContext(ctx, "SELECT event_id,edition,claim_key,character_id FROM legacy_account_activity_event_claim WHERE account_id=? AND event_id IN (331,313,387)", old)
		if e != nil {
			return e
		}
		type oldReceipt struct {
			key       string
			recipient int64
		}
		var receipts []oldReceipt
		for rows.Next() {
			var id int
			var edition, key string
			var recipient int64
			if e = rows.Scan(&id, &edition, &key, &recipient); e != nil {
				rows.Close()
				return e
			}
			parts := strings.Split(key, ":")
			var nativeKey string
			switch {
			case id == 331 && edition == st.Daily.Edition && len(parts) == 2 && parts[0] == "day":
				bit, e := parseActivityBit(parts[1], len(p.Attendance.Days))
				if e != nil {
					rows.Close()
					return e
				}
				st.Daily.Claimed |= bit
				nativeKey = fmt.Sprintf("331:%s:%s", edition, parts[1])
			case id == 313 && edition == st.Honey.Edition && len(parts) == 3 && parts[0] == "daily":
				day, e := activityCalendarDay(parts[1])
				if e != nil {
					rows.Close()
					return e
				}
				nativeKey = fmt.Sprintf("313:%s:1:%s:%d", edition, parts[2], day)
				if day == st.Honey.Day {
					ix := 0
					if weekendAttendance(day) {
						ix = 1
					}
					bit, e := parseActivityBit(parts[2], len(p.HoneyTime.Daily[ix]))
					if e != nil {
						rows.Close()
						return e
					}
					st.Honey.DailyMask |= bit
				}
			case id == 313 && edition == st.Honey.Edition && len(parts) == 2 && parts[0] == "period":
				bit, e := parseActivityBit(parts[1], len(p.HoneyTime.Period))
				if e != nil {
					rows.Close()
					return e
				}
				st.Honey.PeriodMask |= bit
				nativeKey = fmt.Sprintf("313:%s:2:%s", edition, parts[1])
			}
			if nativeKey != "" {
				receipts = append(receipts, oldReceipt{nativeKey, recipient})
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, r := range receipts {
			if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO local_attendance_legacy_receipt VALUES(?,?,?)", account, r.key, r.recipient); e != nil {
				return e
			}
		}
	}
	if st.Daily.Claimed>>st.Daily.Days != 0 {
		return fmt.Errorf("old activity mask exceeds attendance")
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO local_attendance_legacy_import(account) VALUES(?)", account)
	return e
}
