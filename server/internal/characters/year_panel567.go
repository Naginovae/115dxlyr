package characters

import (
	"context"
	"math/bits"
	"slices"
	"time"
)

// YearPanel567 uses calendar days numbered from one. Day zero is outside
// the event, and Target zero means all available days have been completed.
type YearPanel567 struct {
	Day, Target                            byte
	Progress                               [len(year567Daily)]uint32
	Completed, OnTime, Claimed, Milestones uint32
}

// YearPanel567 reads the existing account without recording a login,
// crediting a clear or creating a receipt. A new account may not yet
// have a progress table.
func (s *Store) YearPanel567(ctx context.Context, role int64, at time.Time) (YearPanel567, error) {
	var p YearPanel567
	elapsed := at.Unix() - year567Start
	if elapsed < 0 || elapsed >= int64(len(p.Progress))*year567Day {
		return p, nil
	}
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM sqlite_schema WHERE type='table' AND name='year567_2027')
 FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%' AND level>=1`, role).Scan(&exists)
	if err != nil {
		return p, err
	}
	var v year567State
	if exists {
		_, v, err = readYear567(s.db.QueryRowContext(ctx, year567Read, role))
		if err != nil {
			return p, err
		}
	}
	day := int(elapsed / year567Day)
	p.Day = byte(day + 1)
	// Mirror sign(): credit today first, then the earliest missing day.
	p.Target = p.Day
	if v.Checks[day] != 0 {
		p.Target = byte(1 + slices.Index(v.Checks[:day], 0))
	}
	for i, flag := range v.Checks[:day+1] {
		if flag == 0 {
			continue
		}
		// The event script requires one clear for both normal and make-up days.
		p.Progress[i] = 1
		p.Completed |= 1 << i
		if flag == 1 {
			p.OnTime |= 1 << i
		}
	}
	// All corresponding mail and progress commit together in RecordYear567.
	p.Claimed = p.Completed
	for threshold := range year567Totals {
		if bits.OnesCount32(p.OnTime) >= threshold {
			p.Milestones |= 1 << (threshold - 1)
		}
	}
	return p, nil
}
