package characters

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

const ascensionKey567 = "ascension567:2799"

// Use the same eligibility check for the panel and for delivery. Neither a
// client counter nor a finished objective without a quest receipt is enough.
const ascensionComplete567 = `EXISTS (
  SELECT 1 FROM characters owner JOIN quests q ON q.character_id=owner.id
  JOIN quest_receipts r ON r.character_id=q.character_id AND r.quest_id=q.quest_id AND r.source=q.source
  WHERE owner.account=c.account AND q.quest_id=26609 AND q.source=?
    AND q.status='completed' AND q.remaining=0)`

// Ascension567Progress reads the quest and the committed account claim in one
// snapshot. An empty quest log is normal. Collecting or deleting the mail does
// not make a delivered reward claimable again.
func (s *Store) Ascension567Progress(ctx context.Context, role int64, source string) (complete, mailed bool, err error) {
	if role <= 0 || strings.TrimSpace(source) == "" {
		return false, false, errors.New("invalid ascension progress role or quest source")
	}
	if err = s.OpenQuests(ctx); err != nil {
		return false, false, err
	}
	if err = s.OpenLocalAttendance(ctx); err != nil {
		return false, false, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT `+ascensionComplete567+`,
		EXISTS (SELECT 1 FROM local_attendance_clears_565
		        WHERE edition=? AND role=0 AND run=c.account)
		FROM characters c WHERE c.id=? AND c.account='local-stage1'`,
		source, ascensionKey567, role).Scan(&complete, &mailed)
	return complete, mailed, err
}

// ClaimAscension567 sends event 2799's account reward to the active role.
// A login may retry a failed delivery, but cannot complete quest 26609.
// Check both the objective and the receipt of its owning role in the same
// catalog as the session. A second character may receive the shared reward.
func (s *Store) ClaimAscension567(ctx context.Context, role int64, source string) (bool, error) {
	if role <= 0 || strings.TrimSpace(source) == "" {
		return false, errors.New("invalid ascension reward recipient or quest source")
	}
	if err := s.OpenQuests(ctx); err != nil {
		return false, err
	}
	if err := s.OpenLocalAttendance(ctx); err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	// Reserve the account's single claim in the attendance ledger. Role 0
	// denotes account scope, so switching roles or catalogs cannot reissue it.
	var account string
	err = tx.QueryRowContext(ctx, `INSERT INTO local_attendance_clears_565(edition,role,run)
 SELECT ?,0,c.account FROM characters c
 WHERE c.id=? AND c.account='local-stage1' AND `+ascensionComplete567+`
 ON CONFLICT DO NOTHING RETURNING run`, ascensionKey567, role, source).Scan(&account)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	claim := attendanceClaim{
		key: ascensionKey567, title: "登仙录·引途秘卷",
		items: []attendanceItem{{asset: MailAttachment{Template: 490044794, Count: 1, Kind: "[booster selection]"}}},
	}
	out := LocalAttendanceResult{LocalAttendanceState: LocalAttendanceState{Through: time.Now().Unix()}}
	if err = out.deliver(ctx, tx, role, account, claim); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return out.Mailed, nil
}
