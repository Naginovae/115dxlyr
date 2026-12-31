package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// CN 56.5.15 /1126_ARENA_S9_Event/Arena_S9_Event.evt, spec 0. These are
// channel types, never channel numbers. Specs 1-3 require actual PVP matches.
func arenaS9Channel(channelType uint32) bool {
	switch channelType {
	case 8, 137, 13, 138:
		return true
	}
	return false
}

const arenaS9Gift uint32 = 490044318 // 决斗币礼袋 (20个)

// ArenaS9Login records a confirmed arrival. Reconnecting on another role or
// moving between qualifying channels cannot repeat the account's weekly gift.
func (s *Store) ArenaS9Login(ctx context.Context, role int64, channelType uint32, at time.Time) (bool, error) {
	if !arenaS9Channel(channelType) {
		return false, nil
	}
	if role <= 0 || at.Unix() <= 0 {
		return false, fmt.Errorf("invalid arena S9 login")
	}
	// Thursday, 06:00 in China. The Unix epoch began on Thursday.
	week := (at.Unix() + 2*3600) / (7 * 86400)
	item := MailAttachment{Template: arenaS9Gift, Kind: "[booster]", Count: 1, StackLimit: catalog.EffectiveStackLimit(0)}
	if !(CNMail{Attachment: item}).Supported() {
		return false, fmt.Errorf("arena S9 mail unavailable")
	}
	payload, err := json.Marshal(MailAssets{Items: []MailAttachment{item}})
	if err != nil {
		return false, err
	}
	if err = s.OpenMail(ctx); err != nil {
		return false, err
	}
	if _, err = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS arena_s9_channel_1126 (
 account TEXT PRIMARY KEY, week INTEGER NOT NULL)`); err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var account string
	err = tx.QueryRowContext(ctx, `INSERT INTO arena_s9_channel_1126(account,week)
    SELECT account,? FROM characters WHERE id=? AND account='local-stage1'
    ON CONFLICT(account) DO UPDATE SET week=excluded.week
    WHERE week<excluded.week RETURNING account`, week, role).Scan(&account)
	if err == sql.ErrNoRows {
		// A stale login cannot move the week backwards. Invalid roles must
		// still be distinguishable from an already granted reward.
		err = tx.QueryRowContext(ctx, `SELECT c.account FROM characters c JOIN arena_s9_channel_1126 a ON c.account=a.account
      WHERE c.id=? AND c.account='local-stage1' AND a.week>=?`, role, week).Scan(&account)
		return false, err
	}
	if err != nil {
		return false, err
	}
	var id int64
	key := fmt.Sprintf("arena-s9-1126:%s:%d", account, week)
	err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
    VALUES(0,?,'荣誉之战','决斗场第9季进入频道奖励，请查收。',?,1,?) RETURNING id`, role, at.Unix(), key).Scan(&id)
	if err != nil {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?) RETURNING mail_id`, id, string(payload)).Scan(&id)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
