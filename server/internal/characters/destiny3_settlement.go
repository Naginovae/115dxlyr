package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// Paid and Points describe only this commit. Total is the account balance.
// Destiny3Status instead returns the full payment mask for the current day.
type Destiny3Settlement struct {
	Paid      [5]bool
	Points    uint32
	Total     uint32
	Relic     uint32 // exact III collection item committed for this stage, or zero
	Duplicate bool
}

// Event number 4171 was reused. III has its own cap, day and run receipts.
const destiny3SettlementSchema = `
	CREATE TABLE IF NOT EXISTS destiny3_accounts(
		account TEXT PRIMARY KEY, day TEXT NOT NULL, paid INTEGER NOT NULL CHECK(paid BETWEEN 0 AND 31),
		total INTEGER NOT NULL CHECK(total >= 0));
	CREATE TABLE IF NOT EXISTS destiny3_runs(
		run TEXT PRIMARY KEY, account TEXT NOT NULL, role INTEGER NOT NULL,
		stages INTEGER NOT NULL CHECK(stages BETWEEN 0 AND 5), points INTEGER NOT NULL CHECK(points >= 0));
	CREATE TABLE IF NOT EXISTS destiny3_stage_sources(
		run TEXT PRIMARY KEY REFERENCES destiny3_runs(run), source TEXT NOT NULL);` + destiny3GrowthSchema

func (s *Store) openDestiny3Settlement(ctx context.Context, now time.Time) (string, error) {
	p := s.policy.DailyFatigueReset
	if p == nil {
		p = &FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480}
	}
	if now.Unix() <= 0 || p.Hour < 0 || p.Hour > 23 || p.UTCOffsetMinutes < -720 || p.UTCOffsetMinutes > 840 {
		return "", fmt.Errorf("invalid destiny III calendar")
	}
	if _, err := s.db.ExecContext(ctx, destiny3SettlementSchema); err != nil {
		return "", err
	}
	return p.day(now), nil
}

const destiny3AccountQuery = `SELECT c.account,coalesce(d.day,''),coalesce(d.paid,0),coalesce(d.total,0)
	FROM characters c LEFT JOIN destiny3_accounts d ON d.account=c.account
	WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'`

type destiny3Account struct {
	name  string
	paid  int
	total uint32
}

func readDestiny3Account(row *sql.Row, today string) (destiny3Account, error) {
	var a destiny3Account
	var day string
	if err := row.Scan(&a.name, &day, &a.paid, &a.total); err != nil {
		return a, err
	}
	if day > today || a.paid < 0 || a.paid > 31 {
		return a, fmt.Errorf("invalid destiny III day or payment mask")
	}
	if day != today {
		a.paid = 0
	}
	return a, nil
}

func (s *Store) Destiny3Status(ctx context.Context, role int64, now time.Time) (Destiny3Settlement, error) {
	var out Destiny3Settlement
	day, err := s.openDestiny3Settlement(ctx, now)
	if err != nil {
		return out, err
	}
	a, err := readDestiny3Account(s.db.QueryRowContext(ctx, destiny3AccountQuery, role), day)
	if err != nil {
		return out, err
	}
	out.Total = a.total
	for i := range out.Paid {
		out.Paid[i] = a.paid&(1<<i) != 0
	}
	return out, nil
}

// stages and points are cumulative server-verified run values. A receipt
// survives both the daily reset and mail collection, including at the cap.
func (s *Store) SettleDestiny3(ctx context.Context, role int64, run string, stages int, points uint32, now time.Time, rewards *catalog.Destiny3Rewards) (Destiny3Settlement, error) {
	return s.settleDestiny3(ctx, role, run, stages, points, now, rewards, "")
}

// SettleDestiny3Stage accepts one verified boss clear at a time. Bind the
// whole run to the quest catalog so legacy cumulative receipts cannot be
// used to skip earlier stages or advance a quest under another source.
func (s *Store) SettleDestiny3Stage(ctx context.Context, role int64, run string, stages int, points uint32, now time.Time, rewards *catalog.Destiny3Rewards, source string) (Destiny3Settlement, error) {
	if !s.accountQuestEvents(source).destiny3 {
		return Destiny3Settlement{}, fmt.Errorf("inactive destiny III quest source")
	}
	return s.settleDestiny3(ctx, role, run, stages, points, now, rewards, source)
}

func (s *Store) settleDestiny3(ctx context.Context, role int64, run string, stages int, points uint32, now time.Time, rewards *catalog.Destiny3Rewards, source string) (Destiny3Settlement, error) {
	var empty Destiny3Settlement
	if role <= 0 || strings.TrimSpace(run) == "" || rewards == nil || rewards.MaxAngel == 0 ||
		stages < 1 || stages > len(rewards.Phases) || points == 0 {
		return empty, fmt.Errorf("invalid destiny III settlement")
	}
	for _, p := range rewards.Phases {
		if p.Item != 490043860 || p.Count != 2 || !p.Stackable || p.Kind != "[waste]" ||
			p.StackLimit < p.Count {
			return empty, fmt.Errorf("invalid destiny III phase reward")
		}
	}
	day, err := s.openDestiny3Settlement(ctx, now)
	if err != nil {
		return empty, err
	}
	if err := s.OpenMail(ctx); err != nil {
		return empty, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	// Reserve the server run ID and take the SQLite write lock before
	// reading account state, even when another role has the same account.
	_, err = tx.ExecContext(ctx, `INSERT INTO destiny3_runs(run,account,role,stages,points)
		SELECT ?,account,id,0,0 FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'
		ON CONFLICT(run) DO NOTHING`, run, role)
	if err != nil {
		return empty, err
	}
	a, err := readDestiny3Account(tx.QueryRowContext(ctx, destiny3AccountQuery, role), day)
	if err != nil {
		return empty, err
	}
	var completed int
	var credited uint32
	var boundSource string
	if err = tx.QueryRowContext(ctx, `SELECT stages,points,coalesce(source,'') FROM destiny3_runs
		LEFT JOIN destiny3_stage_sources USING(run) WHERE run=? AND role=? AND account=?`,
		run, role, a.name).Scan(&completed, &credited, &boundSource); err != nil {
		return empty, err
	}
	if completed != 0 && source != boundSource {
		return empty, fmt.Errorf("destiny III run source mismatch")
	}
	if a.total > rewards.MaxAngel || stages < completed || points < credited {
		return empty, fmt.Errorf("invalid destiny III progression")
	}
	if stages == completed && points == credited {
		return Destiny3Settlement{Duplicate: true, Total: a.total}, nil
	}
	if stages == completed || points == credited {
		return empty, fmt.Errorf("destiny III requires a new stage and score")
	}
	if source != "" {
		if stages != completed+1 {
			return empty, fmt.Errorf("nonconsecutive destiny III stage")
		}
		if completed == 0 {
			if err = tx.QueryRowContext(ctx, `INSERT INTO destiny3_stage_sources(run,source) VALUES(?,?) RETURNING source`,
				run, source).Scan(&boundSource); err != nil {
				return empty, err
			}
		}
	}
	out := Destiny3Settlement{Points: min(points-credited, rewards.MaxAngel-a.total)}
	if source != "" && len(rewards.Relics) > 0 {
		// The III catalog has its own weekly allowance and collection.
		// Count the verified run only once, even on a repeat of a paid phase.
		weekly, err := destiny3Weekly(ctx, tx, a, day)
		if err != nil {
			return empty, err
		}
		out.Points = min(out.Points, destiny3WeeklyLimit-weekly)
		if err = saveDestiny3Weekly(ctx, tx, a.name, day, weekly+out.Points); err != nil {
			return empty, err
		}
	}
	out.Total = a.total + out.Points
	for i := completed; i < stages; i++ {
		if a.paid&(1<<i) != 0 {
			continue
		}
		p := rewards.Phases[i]
		item := MailAttachment{Template: p.Item, Kind: p.Kind, Count: p.Count, StackLimit: p.StackLimit}
		payload, err := json.Marshal(MailAssets{Items: []MailAttachment{item}})
		if err != nil {
			return empty, err
		}
		var id int64
		err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
			VALUES(0,?,'地下城系统',?,?,1,?) RETURNING id`, role,
			fmt.Sprintf("命运抉择：神之试炼 第%d阶段通关奖励", i+1), now.Unix(),
			fmt.Sprintf("destiny3-2026:%s:%s:%d", a.name, day, i+1)).Scan(&id)
		if err != nil {
			return empty, err
		}
		if err = tx.QueryRowContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?) RETURNING mail_id`,
			id, string(payload)).Scan(&id); err != nil {
			return empty, err
		}
		out.Paid[i] = true
		a.paid |= 1 << i
	}
	if err = tx.QueryRowContext(ctx, `INSERT INTO destiny3_accounts(account,day,paid,total) VALUES(?,?,?,?)
		ON CONFLICT(account) DO UPDATE SET day=excluded.day,paid=excluded.paid,total=excluded.total RETURNING total`,
		a.name, day, a.paid, out.Total).Scan(&out.Total); err != nil {
		return empty, err
	}
	if err = tx.QueryRowContext(ctx, `UPDATE destiny3_runs SET stages=?,points=? WHERE run=? RETURNING stages`,
		stages, points, run).Scan(&completed); err != nil {
		return empty, err
	}
	if source != "" && len(rewards.Relics) > 0 {
		if _, err = collectDestiny3Relics(ctx, tx, a.name, source, rewards); err != nil {
			return empty, err
		}
		// Backfill can also add older receipts. Only show the current boss's
		// item on the ground, and never roll a second copy for display.
		if err = tx.QueryRowContext(ctx, `SELECT coalesce(max(item),0) FROM destiny3_relics
			WHERE account=? AND run=? AND stage=?`, a.name, run, stages).Scan(&out.Relic); err != nil {
			return empty, err
		}
	}
	if source != "" && stages == len(rewards.Phases) {
		// Like ProgressQuest, credit only a local acceptance. A completion
		// claimed by another role already shadows this row in Quests.
		// The account-wide claim still belongs to FinishQuest at the NPC.
		var pending bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM quests WHERE character_id=? AND quest_id=? AND source=?
			AND status='accepted' AND remaining>0 AND NOT EXISTS(
				SELECT 1 FROM primeval_road_quests WHERE account=? AND source=? AND quest_id=?))`,
			role, catalog.Destiny3Clear, source, a.name, source, catalog.Destiny3Clear).Scan(&pending)
		if err != nil {
			return empty, err
		}
		if pending {
			var remaining uint32
			err = tx.QueryRowContext(ctx, `UPDATE quests SET remaining=0
				WHERE character_id=? AND quest_id=? AND source=? AND status='accepted' RETURNING remaining`,
				role, catalog.Destiny3Clear, source).Scan(&remaining)
			if err != nil {
				return empty, err
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return empty, err
	}
	return out, nil
}
