package characters

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
)

// The account owns progress. Only a successful claim chooses a recipient.
// The three editions reset independently when their respective scripts change.
type attendanceItem struct {
	Item, Count uint32
	asset       MailAttachment
}

type honeyTier struct {
	Index                int
	Item                 attendanceItem
	DurationMilliseconds uint32
}

type LocalAttendancePlan struct {
	LegacyMatching bool           `json:"-"`
	Band           *LocalBandPlan `json:"-"`
	Attendance     struct {
		Edition, MailTitle string
		Accumulate, Popup  bool
		LevelLimit         byte
		Days               []struct {
			Index int
			Items []attendanceItem
		}
	}
	HoneyTime struct {
		Edition           string
		AutoGet           bool
		Daily             [][]honeyTier
		DailyLimitSeconds []uint32
		Period            []honeyTier
	}
	PeriodConnection struct {
		Edition             string
		LevelLimit          byte
		DungeonBonusSeconds uint32
		ClickRewards        bool
		Weeks               []struct {
			Index   int
			Seconds uint32
			Item    attendanceItem
			Title   string
		}
		Rewards []struct {
			Count uint32
			Item  attendanceItem
			Title string
		}
	}
}

// Decode the exported rules once. Reject unsupported variants before sending
// the calendar, so a player cannot earn an item that the mail reader rejects.
func DecodeLocalAttendance(raw []byte, items *sql.DB) (*LocalAttendancePlan, error) {
	var p LocalAttendancePlan
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	p.LegacyMatching = hex.EncodeToString(digest[:]) == matchingLegacyAttendanceSHA
	a, h, w := &p.Attendance, &p.HoneyTime, &p.PeriodConnection
	if items == nil || a.Edition == "" || !a.Accumulate || len(a.Days) == 0 || len(a.Days) > 28 ||
		h.Edition == "" || h.AutoGet || len(h.Daily) != 2 || len(h.DailyLimitSeconds) != 2 ||
		w.Edition == "" || len(w.Weeks) == 0 || len(w.Weeks) > 31 || !w.ClickRewards {
		return nil, errors.New("unsupported local attendance script")
	}
	for i, d := range a.Days {
		if d.Index != i || len(d.Items) == 0 || len(d.Items) > CNMailLimit {
			return nil, errors.New("invalid attendance day")
		}
		for j := range d.Items {
			if err := d.Items[j].resolve(items); err != nil {
				return nil, err
			}
		}
	}
	for i, tiers := range [][]honeyTier{h.Daily[0], h.Daily[1], h.Period} {
		if len(tiers) == 0 || len(tiers) > 32 || i < 2 && (h.DailyLimitSeconds[i] == 0 || h.DailyLimitSeconds[i] > 86400) {
			return nil, errors.New("invalid honey time groups")
		}
		for j, tier := range tiers {
			if tier.Index != j+1 || tier.DurationMilliseconds == 0 {
				return nil, errors.New("invalid honey time tier")
			}
			if err := tiers[j].Item.resolve(items); err != nil {
				return nil, err
			}
		}
	}
	for i, v := range w.Weeks {
		if v.Index != i+1 || v.Seconds == 0 || v.Seconds > 7*86400 {
			return nil, errors.New("invalid weekly attendance target")
		}
		if err := w.Weeks[i].Item.resolve(items); err != nil {
			return nil, err
		}
	}
	var seen uint32
	for i, v := range w.Rewards {
		if v.Count == 0 || int(v.Count) > len(w.Weeks) || seen&(1<<v.Count) != 0 {
			return nil, errors.New("invalid weekly attendance milestone")
		}
		seen |= 1 << v.Count
		if err := w.Rewards[i].Item.resolve(items); err != nil {
			return nil, err
		}
	}
	return &p, nil
}

func (item *attendanceItem) resolve(items *sql.DB) error {
	m := MailAttachment{Template: item.Item, Count: item.Count}
	err := items.QueryRow("SELECT type, COALESCE(stack_limit,0) FROM item WHERE kind='stackable' AND id=?", m.Template).Scan(&m.Kind, &m.StackLimit)
	if err != nil {
		return fmt.Errorf("attendance item %d: %w", m.Template, err)
	}
	if !(CNMail{Attachment: m}).Supported() {
		return fmt.Errorf("unsupported attendance reward %d x%d", m.Template, m.Count)
	}
	item.asset = m
	return nil
}

type LocalAttendanceAction struct {
	Login                        bool
	ClearRun                     string
	Event, Group, Index, Confirm uint32
	ExchangeKey                  string
}

type LocalAttendanceState struct {
	Through int64
	Band    LocalBandState
	Daily   struct {
		Edition       string
		Last          int64
		Days, Claimed uint32
	}
	Honey struct {
		Edition                              string
		Day                                  int64
		Today, Period, DailyMask, PeriodMask uint32
	}
	Weekly struct {
		Edition                           string
		First                             int64
		Week                              byte
		Seconds, Reached, Signed, Claimed uint32
	}
}

type LocalAttendanceResult struct {
	LocalAttendanceState
	Popup, Weekend, WeeklyEnabled, Accepted, Mailed bool
}

// The Unix epoch is Thursday, also the in-game weekly reset day. Day here
// means the local calendar after subtracting the configured reset hour.
func weekendAttendance(day int64) bool { return day%7 == 2 || day%7 == 3 }

func (s *LocalAttendanceState) addWeekly(p *LocalAttendancePlan, seconds uint32) {
	w := &s.Weekly
	if w.Week == 0 || int(w.Week) > len(p.PeriodConnection.Weeks) {
		return
	}
	target := p.PeriodConnection.Weeks[w.Week-1].Seconds
	w.Seconds += min(seconds, target-w.Seconds)
	if w.Seconds >= target {
		w.Reached |= 1 << w.Week
	}
}

func (s *LocalAttendanceState) advance(p *LocalAttendancePlan, day int64, seconds uint32, weekly bool) {
	h, w := &s.Honey, &s.Weekly
	if h.Day != day {
		h.Day, h.Today, h.DailyMask = day, 0, 0
	}
	idx := 0
	if weekendAttendance(day) {
		idx = 1
	}
	limit := p.HoneyTime.DailyLimitSeconds[idx]
	gain := min(seconds, limit-min(limit, h.Today))
	h.Today += gain
	h.Period += min(gain, ^uint32(0)-h.Period)
	if weekly {
		if w.First == 0 {
			w.First = day / 7
		}
		week := byte(min(int64(255), day/7-w.First+1))
		if w.Week != week {
			w.Week, w.Seconds = week, 0
		}
		s.addWeekly(p, seconds)
	}
}

type attendanceClaim struct {
	key, title string
	items      []attendanceItem
	replay     bool
}

func (s *LocalAttendanceResult) claim(p *LocalAttendancePlan, req LocalAttendanceAction) attendanceClaim {
	d, h, w := &s.Daily, &s.Honey, &s.Weekly
	g, i := req.Group, req.Index
	var c attendanceClaim
	switch req.Event {
	case 331:
		// C680 uses a zero-based day index, not a client-supplied item ID.
		if g >= d.Days {
			return c
		}
		c.key = fmt.Sprintf("331:%s:%d", d.Edition, g)
		c.items, c.title = p.Attendance.Days[g].Items, p.Attendance.MailTitle
		c.replay = d.Claimed&(1<<g) != 0
		d.Claimed |= 1 << g
	case 313:
		if g == 0 {
			s.Accepted = true
			return c
		}
		var tiers []honeyTier
		var seconds uint32
		var mask *uint32
		switch g {
		case 1:
			idx := 0
			if s.Weekend {
				idx = 1
			}
			tiers, seconds, mask = p.HoneyTime.Daily[idx], h.Today, &h.DailyMask
		case 2:
			tiers, seconds, mask = p.HoneyTime.Period, h.Period, &h.PeriodMask
		default:
			return c
		}
		if i >= uint32(len(tiers)) {
			return c
		}
		var required uint64
		for _, t := range tiers[:i+1] {
			required += uint64(t.DurationMilliseconds)
		}
		if uint64(seconds)*1000 < required {
			return c
		}
		c.key = fmt.Sprintf("313:%s:%d:%d", h.Edition, g, i)
		if g == 1 {
			c.key += fmt.Sprintf(":%d", h.Day)
		}
		c.title, c.items = "畅享时光", []attendanceItem{tiers[i].Item}
		c.replay = *mask&(1<<i) != 0
		*mask |= 1 << i
	case 387:
		if !s.WeeklyEnabled {
			return c
		}
		if g == 1 {
			s.Accepted = true
			return c
		}
		if g != 2 {
			return c
		}
		switch {
		case i > 0 && i <= uint32(len(p.PeriodConnection.Weeks)) && w.Reached&(1<<i) != 0:
			reward := p.PeriodConnection.Weeks[i-1]
			c.title, c.items = reward.Title, []attendanceItem{reward.Item}
			c.replay = w.Signed&(1<<i) != 0
			w.Signed |= 1 << i
		case i > 100 && req.Confirm == i && i-100 <= uint32(bits.OnesCount32(w.Signed)):
			for _, reward := range p.PeriodConnection.Rewards {
				if reward.Count != i-100 {
					continue
				}
				c.title, c.items = reward.Title, []attendanceItem{reward.Item}
				c.replay = w.Claimed&(1<<reward.Count) != 0
				w.Claimed |= 1 << reward.Count
				break
			}
		}
		if len(c.items) > 0 {
			c.key = fmt.Sprintf("387:%s:%d", w.Edition, i)
		}
	}
	return c
}

func (s *Store) OpenLocalAttendance(ctx context.Context) error {
	if err := s.OpenMail(ctx); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS local_attendance_565(
		account TEXT PRIMARY KEY, profile TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS local_attendance_legacy_import(account TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS local_attendance_legacy_receipt(account TEXT NOT NULL,claim_key TEXT NOT NULL,recipient INTEGER NOT NULL,PRIMARY KEY(account,claim_key));
CREATE TABLE IF NOT EXISTS local_attendance_clears_565(
			edition TEXT NOT NULL,role INTEGER NOT NULL,run TEXT NOT NULL,PRIMARY KEY(edition,role,run))`)
	return err
}

// Every interval is measured by a live session. Through excludes overlap from
// reconnects or concurrent roles, and never fills in time spent logged out.
func (s *Store) UpdateLocalAttendance(ctx context.Context, p *LocalAttendancePlan, role int64, from, to int64, req LocalAttendanceAction) (LocalAttendanceResult, error) {
	var out LocalAttendanceResult
	if p == nil || role <= 0 || from < 86400*7 || to < from || to-from > 366*86400 {
		return out, errors.New("invalid local attendance interval")
	}
	offset := int64(2 * 3600) // UTC+8, reset at 06:00.
	if policy := s.policy.DailyFatigueReset; policy != nil {
		offset = int64(policy.UTCOffsetMinutes*60 - policy.Hour*3600)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	// Acquire the write lock before examining account-wide masks.
	if _, err = tx.ExecContext(ctx, `INSERT INTO local_attendance_565(account,profile)
		SELECT account,'{}' FROM characters WHERE id=? AND account='local-stage1' ON CONFLICT(account) DO NOTHING`, role); err != nil {
		return out, err
	}
	var account, raw string
	var level byte
	if err = tx.QueryRowContext(ctx, `SELECT c.account,c.level,a.profile FROM characters c JOIN local_attendance_565 a ON a.account=c.account
		WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&account, &level, &raw); err != nil {
		return out, err
	}
	st := &out.LocalAttendanceState
	if err = json.Unmarshal([]byte(raw), &st); err != nil || st == nil || st.Through > to {
		return out, errors.New("invalid or stale attendance state")
	}
	if err = restoreLegacyAttendance(ctx, tx, account, p, st, to); err != nil {
		return out, err
	}
	d, h, w := &st.Daily, &st.Honey, &st.Weekly
	a, b, c := &p.Attendance, &p.HoneyTime, &p.PeriodConnection
	if d.Edition != a.Edition {
		d.Edition, d.Last, d.Days, d.Claimed = a.Edition, 0, 0, 0
	}
	if h.Edition != b.Edition {
		h.Edition, h.Day, h.Today, h.Period, h.DailyMask, h.PeriodMask = b.Edition, 0, 0, 0, 0, 0
	}
	if w.Edition != c.Edition {
		w.Edition, w.First, w.Week, w.Seconds, w.Reached, w.Signed, w.Claimed = c.Edition, 0, 0, 0, 0, 0, 0
	}
	day := (to + offset) / 86400
	if d.Days > uint32(len(a.Days)) || d.Last > day || h.Day > day || w.First > day/7 || w.Signed&^w.Reached != 0 ||
		w.Week > 0 && int(w.Week) <= len(c.Weeks) && w.Seconds > c.Weeks[w.Week-1].Seconds {
		return out, errors.New("invalid saved attendance progress")
	}
	out.startDay(p, day, level, req.Login)
	for t := max(from, st.Through) + offset; t < to+offset; {
		end := min(to+offset, (t/86400+1)*86400)
		st.advance(p, t/86400, uint32(end-t), out.WeeklyEnabled)
		t = end
	}
	st.advance(p, day, 0, out.WeeklyEnabled)
	st.Through = to
	if req.ClearRun != "" && out.WeeklyEnabled && w.Week > 0 && int(w.Week) <= len(c.Weeks) && w.Seconds < c.Weeks[w.Week-1].Seconds {
		r, err := tx.ExecContext(ctx, `INSERT INTO local_attendance_clears_565(edition,role,run) VALUES(?,?,?) ON CONFLICT DO NOTHING`, w.Edition, role, req.ClearRun)
		if err != nil {
			return out, err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return out, err
		}
		if n == 1 {
			st.addWeekly(p, c.DungeonBonusSeconds)
		}
	}
	claim := out.claim(p, req)
	if p.Band != nil && level >= p.Band.LevelLimit {
		if err := out.Band.roll(p.Band, day, req.Login, req.Event == 313 && req.Group == 1 && len(claim.items) > 0 && !claim.replay); err != nil {
			return out, err
		}
		switch req.Event {
		case 388:
			out.Accepted = out.Band.collect(p.Band, req.Group, role)
		case 2833:
			if req.Group == 1 {
				out.Band.Entered = true
				out.Accepted = true
			}
			if req.Group == 0 {
				claim = out.Band.exchange(p.Band, req)
			}
		}
	}
	if len(claim.items) > 0 {
		if err = out.deliver(ctx, tx, role, account, claim); err != nil {
			return out, err
		}
	}
	encoded, err := json.Marshal(st)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE local_attendance_565 SET profile=? WHERE account=?", string(encoded), account); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (r *LocalAttendanceResult) startDay(p *LocalAttendancePlan, day int64, level byte, login bool) {
	r.Weekend = weekendAttendance(day)
	r.WeeklyEnabled = level >= p.PeriodConnection.LevelLimit
	a := &p.Attendance
	if login && r.Daily.Last < day && level >= a.LevelLimit && r.Daily.Days < uint32(len(a.Days)) {
		r.Daily.Days++
		r.Daily.Last = day
		r.Popup = a.Popup
	}
}

// N97 carries only one asset per envelope. Store every envelope and the claim
// bit in one transaction. On retry the original recipient can recover an ACK
// even if they already emptied the mailbox.
func (r *LocalAttendanceResult) deliver(ctx context.Context, tx *sql.Tx, role int64, account string, c attendanceClaim) error {
	key := "attendance:" + account + ":" + c.key + ":"
	if c.replay {
		var recipient int64
		err := tx.QueryRowContext(ctx, "SELECT recipient_id FROM mail_text_v106 WHERE request_key=?", key+"0").Scan(&recipient)
		if err == sql.ErrNoRows {
			err = tx.QueryRowContext(ctx, "SELECT recipient FROM local_attendance_legacy_receipt WHERE account=? AND claim_key=?", account, c.key).Scan(&recipient)
			if err == sql.ErrNoRows {
				return nil
			} // already claimed mask, no recoverable old envelope
		}

		if err != nil {
			return err
		}
		r.Accepted = recipient == role
		return nil
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM mail_text_v106 WHERE recipient_id=? AND state IN (1,2)", role).Scan(&count); err != nil {
		return err
	}
	if count+len(c.items) > v5QueueLimit {
		return ErrCNMailCapacity
	}
	// N97 displays the sender, but not the text body. Preserve the activity
	// name there within the client's 30-byte limit.
	sender := c.title
	if sender == "" || len(sender) > 30 {
		sender = "活动奖励"
	}
	for i, item := range c.items {
		payload, err := json.Marshal(MailAssets{Items: []MailAttachment{item.asset}})
		if err != nil {
			return err
		}
		var id int64
		if err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
			VALUES(0,?,?,?,?,1,?) RETURNING id`, role, sender, c.title, r.Through, fmt.Sprintf("%s%d", key, i)).Scan(&id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(payload)); err != nil {
			return err
		}
	}
	r.Accepted, r.Mailed = true, true
	return nil
}
