package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// ConquestAdmission is the server's PVF quote, never a client-supplied cost.
// The weekly reward counter is shared across all seven conquest routes.
// Nightmare challenge has unlimited entries and a separate monthly award.
type ConquestAdmission struct {
	Content                               uint16
	CounterDungeon                        uint32
	WeeklyEntries, WeeklyRewards, Fatigue uint16
	Costs                                 []DungeonEntryCost
}

const (
	conquestChallenge   = 32
	conquestSharedLimit = 2
)

// ConquestWeekStart is shared by the entry transaction and the live panel.
func ConquestWeekStart(now time.Time) time.Time {
	t := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	day := t.AddDate(0, 0, -((int(t.Weekday()-time.Thursday) + 7) % 7))
	return time.Date(day.Year(), day.Month(), day.Day(), 6, 0, 0, 0, day.Location())
}

func (a ConquestAdmission) period(now time.Time) (string, error) {
	if a.CounterDungeon == 0 || now.IsZero() {
		return "", fmt.Errorf("invalid conquest counter or calendar")
	}
	switch a.Content {
	case conquestChallenge:
		return now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour).Format("M:2006-01"), nil
	case 24, 25, 26, 31, 35, 36, 37:
		if a.WeeklyEntries == 0 || a.WeeklyEntries > 255 {
			return "", fmt.Errorf("invalid weekly conquest entry limit")
		}
		return ConquestWeekStart(now).Format("W:2006-01-02"), nil
	default:
		return "", fmt.Errorf("unsupported conquest content %d", a.Content)
	}
}

// WeeklyConquestCounts reads all normal courses in one snapshot. The
// challenge has a separate monthly award and no weekly entry counter.
func (s *Store) WeeklyConquestCounts(ctx context.Context, role int64, rules []ConquestAdmission, now time.Time) (map[uint16]byte, byte, error) {
	if err := s.openConquest(ctx); err != nil {
		return nil, 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	available := make(map[uint16]byte, len(rules))
	var rewards byte
	for _, rule := range rules {
		period, err := rule.period(now)
		if err != nil {
			return nil, 0, err
		}
		if rule.Content == conquestChallenge {
			continue
		}
		entries, left, err := conquestCounts(ctx, tx, role, rule, period)
		if err != nil {
			return nil, 0, err
		}
		available[rule.Content], rewards = entries, left
	}
	return available, rewards, nil
}

func (s *Store) openConquest(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS conquest_runs(
		character_id INTEGER NOT NULL, run TEXT NOT NULL, content INTEGER NOT NULL, dungeon INTEGER NOT NULL,
		period TEXT NOT NULL, admission TEXT NOT NULL, settled INTEGER NOT NULL DEFAULT 0,
		rewarded INTEGER NOT NULL DEFAULT 0, awards TEXT NOT NULL DEFAULT 'null',
		PRIMARY KEY(character_id,run));
		CREATE INDEX IF NOT EXISTS conquest_period ON conquest_runs(character_id,period,content)`)
	return err
}

func conquestCounts(ctx context.Context, tx *sql.Tx, role int64, rule ConquestAdmission, period string) (byte, byte, error) {
	var entries, rewards int
	// Both rotating weekly nightmare maps share a single content id.
	err := tx.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM conquest_runs WHERE character_id=c.id AND period=? AND content=?),
		(SELECT count(*) FROM conquest_runs WHERE character_id=c.id AND period=? AND rewarded=1)
		FROM characters c WHERE c.id=? AND c.account='local-stage1'`, period, rule.Content, period, role).Scan(&entries, &rewards)
	if err != nil {
		return 0, 0, err
	}
	if rule.Content == conquestChallenge {
		return 99, byte(max(0, 1-rewards)), nil
	}
	return byte(max(0, int(rule.WeeklyEntries)-entries)), byte(max(0, conquestSharedLimit-rewards)), nil
}

// ConquestRemaining is a display snapshot. An empty shared reward counter
// does not prevent an otherwise eligible character from entering.
func (s *Store) ConquestRemaining(ctx context.Context, role int64, rule ConquestAdmission, now time.Time) (byte, byte, error) {
	period, err := rule.period(now)
	if err != nil {
		return 0, 0, err
	}
	if err = s.openConquest(ctx); err != nil {
		return 0, 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	return conquestCounts(ctx, tx, role, rule, period)
}

func (s *Store) CheckConquestEntry(ctx context.Context, role int64, rule ConquestAdmission, now time.Time) error {
	_, err := s.conquestEntry(ctx, role, "", rule, now)
	return err
}

func (s *Store) ChargeConquestEntry(ctx context.Context, role int64, run string, rule ConquestAdmission, now time.Time) (DungeonEntryReceipt, error) {
	if strings.TrimSpace(run) == "" {
		return DungeonEntryReceipt{}, fmt.Errorf("missing conquest run")
	}
	return s.conquestEntry(ctx, role, run, rule, now)
}

func (s *Store) conquestEntry(ctx context.Context, role int64, run string, rule ConquestAdmission, now time.Time) (DungeonEntryReceipt, error) {
	var out DungeonEntryReceipt
	period, err := rule.period(now)
	if err != nil {
		return out, err
	}
	if err = s.RefreshDailyFatigue(ctx, now); err != nil {
		return out, err
	}
	if err = s.openConquest(ctx); err != nil {
		return out, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if run != "" {
		// Obtain SQLite's write lock before reading any balances. A replay
		// across a weekly reset must not reserve a second attempt.
		quote, err := json.Marshal(rule)
		if err != nil {
			return out, err
		}
		if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS fatigue_events(event_key TEXT PRIMARY KEY,character_id INTEGER NOT NULL,amount INTEGER NOT NULL)`); err != nil {
			return out, err
		}
		key := fmt.Sprintf("conquest-entry:%d:%s", role, run)
		r, err := tx.ExecContext(ctx, `INSERT INTO fatigue_events(event_key,character_id,amount) VALUES(?,?,?) ON CONFLICT(event_key) DO NOTHING`, key, role, rule.Fatigue)
		if err != nil {
			return out, err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return out, err
		}
		if n == 0 {
			var previous string
			err = tx.QueryRowContext(ctx, `SELECT r.admission,c.fatigue_used,c.fatigue FROM conquest_runs r
				JOIN characters c ON c.id=r.character_id WHERE r.character_id=? AND r.run=? AND c.account='local-stage1'`, role, run).Scan(&previous, &out.Used, &out.Limit)
			if err != nil {
				return out, err
			}
			if previous != string(quote) {
				return out, fmt.Errorf("conquest run admission changed")
			}
			return out, nil
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO conquest_runs(character_id,run,content,dungeon,period,admission) VALUES(?,?,?,?,?,?)`, role, run, rule.Content, rule.CounterDungeon, period, string(quote)); err != nil {
			return out, err
		}
	}
	// Count only earlier admissions. A charged reservation above already
	// occupies one slot in the period, so test the raw count for overflow.
	var used int
	err = tx.QueryRowContext(ctx, `SELECT c.fatigue_used,c.fatigue,
		(SELECT count(*) FROM conquest_runs WHERE character_id=c.id AND period=? AND content=? AND run<>?)
		FROM characters c WHERE c.id=? AND c.account='local-stage1'`, period, rule.Content, run, role).Scan(&out.Used, &out.Limit, &used)
	if err != nil {
		return out, err
	}
	if rule.Content != conquestChallenge && used >= int(rule.WeeklyEntries) {
		return out, &DungeonEntryDenied{Message: "本周该征讨地下城入场次数已用完。"}
	}
	// Conquest uses the full quoted cost, unlike ordinary dungeons which
	// accept a partial final point.
	if available := max(0, int(out.Limit)-int(out.Used)); int(rule.Fatigue) > available {
		return out, &DungeonEntryDenied{Message: fmt.Sprintf("疲劳值不足，入场需要 %d 点，当前还缺 %d 点。", rule.Fatigue, int(rule.Fatigue)-available)}
	}
	if len(rule.Costs) != 0 {
		items, err := planDungeonMaterials(ctx, tx, role, rule.Costs, run != "")
		if err != nil {
			return out, err
		}
		if run != "" {
			out.Items = items
		}
	}
	if run == "" {
		return out, nil
	}
	out.Used += rule.Fatigue
	if _, err = tx.ExecContext(ctx, `UPDATE characters SET fatigue_used=? WHERE id=?`, out.Used, role); err != nil {
		return DungeonEntryReceipt{}, err
	}
	if err = s.grantCreatureExperienceTx(ctx, tx, role, rule.Fatigue); err != nil {
		return DungeonEntryReceipt{}, err
	}
	if err = tx.Commit(); err != nil {
		return DungeonEntryReceipt{}, err
	}
	out.Spent, out.Charged = rule.Fatigue, true
	return out, nil
}

// One CN envelope carries one equipment instance or one legal stack. Keep
// the order of the draws and use the exact same split for the replay and UI.
func conquestAttachments(items []MailAttachment) ([]MailAttachment, error) {
	if len(items) == 0 || len(items) > 1024 {
		return nil, fmt.Errorf("invalid conquest award count %d", len(items))
	}
	out := make([]MailAttachment, 0, len(items))
	for _, item := range items {
		if item.Count == 0 || item.Kind == "[virtual]" || item.Template == 10330673 {
			return nil, fmt.Errorf("unsupported conquest award %d", item.Template)
		}
		limit := catalog.EffectiveStackLimit(item.StackLimit)
		if item.Equipment {
			limit = 1
		}
		for remain := item.Count; remain > 0; remain -= item.Count {
			item.Count = min(remain, limit)
			if len(out) >= 1024 || !(CNMail{Attachment: item}).Supported() {
				return nil, fmt.Errorf("unsupported conquest award %d", item.Template)
			}
			out = append(out, item)
		}
	}
	return out, nil
}

// SettleConquest atomically closes a paid run, claims a slot in its original
// reward period and places each attachment into CN mail. A no-reward clear
// is final too. The receipt is independent of mail collection or deletion.
func (s *Store) SettleConquest(ctx context.Context, role int64, run string, items []MailAttachment) ([]MailAttachment, bool, error) {
	if role <= 0 || strings.TrimSpace(run) == "" {
		return nil, false, fmt.Errorf("invalid conquest settlement")
	}
	if err := s.openConquest(ctx); err != nil {
		return nil, false, err
	}
	if err := s.OpenMail(ctx); err != nil {
		return nil, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	var rule ConquestAdmission
	var period string
	err = tx.QueryRowContext(ctx, `UPDATE conquest_runs SET settled=1 WHERE character_id=? AND run=? AND settled=0
		AND EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1') RETURNING content,period`, role, run, role).Scan(&rule.Content, &period)
	if errors.Is(err, sql.ErrNoRows) {
		var saved string
		err = tx.QueryRowContext(ctx, `SELECT r.awards FROM conquest_runs r JOIN characters c ON c.id=r.character_id
			WHERE r.character_id=? AND r.run=? AND r.settled=1 AND c.account='local-stage1'`, role, run).Scan(&saved)
		if err != nil {
			return nil, false, err
		}
		var previous []MailAttachment
		if err = json.Unmarshal([]byte(saved), &previous); err != nil {
			return nil, false, err
		}
		return previous, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	if rule.Content == conquestChallenge {
		// No challenge clear can consume a scarce monthly ranking prize.
		return nil, false, tx.Commit()
	}
	_, remaining, err := conquestCounts(ctx, tx, role, rule, period)
	if err != nil {
		return nil, false, err
	}
	if remaining == 0 {
		return nil, false, tx.Commit()
	}
	items, err = conquestAttachments(items)
	if err != nil {
		return nil, false, err
	}
	now := time.Now().Unix()
	for i, item := range items {
		b, err := json.Marshal(MailAssets{Items: []MailAttachment{item}})
		if err != nil {
			return nil, false, err
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
			VALUES(0,?,'征讨地下城','请领取本次征讨通关奖励。',?,1,?) RETURNING id`, role, now, fmt.Sprintf("conquest:%d:%s:%d", role, run, i)).Scan(&id)
		if err != nil {
			return nil, false, err
		}
		if err = tx.QueryRowContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?) RETURNING mail_id`, id, string(b)).Scan(&id); err != nil {
			return nil, false, err
		}
	}
	awards, err := json.Marshal(items)
	if err != nil {
		return nil, false, err
	}
	if err = tx.QueryRowContext(ctx, `UPDATE conquest_runs SET rewarded=1,awards=? WHERE character_id=? AND run=? RETURNING period`, string(awards), role, run).Scan(&period); err != nil {
		return nil, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	return items, false, nil
}
