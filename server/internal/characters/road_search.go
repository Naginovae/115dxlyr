package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// Never reuse the old event-801 time attendance counters. An account has
// one permanent row per cumulative mission and one row per CN day for the
// daily tasks. Crossing a threshold and mailing the grant commit together.
const roadSearchSchema = `
CREATE TABLE IF NOT EXISTS road_search_1126 (
 account TEXT NOT NULL, period TEXT NOT NULL, mission INTEGER NOT NULL, progress INTEGER NOT NULL,
 PRIMARY KEY(account,period,mission));
CREATE TABLE IF NOT EXISTS road_search_runs_1126 (
 role INTEGER NOT NULL, run TEXT NOT NULL, action TEXT NOT NULL,
 PRIMARY KEY(role,run,action))`

// Called at startup only, after validating the 56.5.15 mission and loot data.
func (s *Store) EnableRoadSearch(road *catalog.PrimevalRoad) error {
	if road == nil || road.Loot == nil || road.Loot.Search == nil {
		return fmt.Errorf("missing primeval road search rules")
	}
	for i, m := range road.Loot.Search.Missions {
		if m.Goal < 1 || m.Limit < 1 || m.Kind == "" || i < 9 && !roadReward(road, m).Supported() {
			return fmt.Errorf("invalid primeval road search reward %d", i)
		}
	}
	if err := s.OpenMail(context.Background()); err != nil {
		return err
	}
	if _, err := s.db.Exec(roadSearchSchema); err != nil {
		return err
	}
	s.roadSearch = road
	return nil
}

func roadReward(road *catalog.PrimevalRoad, m catalog.RoadSearchMission) CNMail {
	item := road.Loot.Items[m.Item]
	return CNMail{Attachment: MailAttachment{Template: item.ID, Kind: item.Kind, StackLimit: item.StackLimit, Count: m.Count}}
}

func (s *Store) roadDay(t time.Time) string {
	p := s.policy.DailyFatigueReset
	if p == nil {
		p = &FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480}
	}
	return p.day(t)
}

// A login can be replayed from any role. The daily count cap, applied to
// account progress inside the same write transaction, permits just one gift.
func (s *Store) RoadSearchLogin(ctx context.Context, role int64, road *catalog.PrimevalRoad, now time.Time) (int, error) {
	return s.roadAction(ctx, role, "", road, "connect", 0, now)
}

func (s *Store) RoadSearchClear(ctx context.Context, role int64, run string, road *catalog.PrimevalRoad, now time.Time) error {
	_, err := s.roadAction(ctx, role, run, road, "dungeon_clear_by_index", catalog.PrimevalRoadDungeonID, now)
	return err
}

func (s *Store) RoadSearchKill(ctx context.Context, role int64, run string, road *catalog.PrimevalRoad, monster uint32) error {
	if monster != 407005643 && monster != 407005644 {
		return nil
	}
	_, err := s.roadAction(ctx, role, run, road, "kill_monster", monster, time.Now())
	return err
}

func (s *Store) roadAction(ctx context.Context, role int64, run string, road *catalog.PrimevalRoad, action string, target uint32, now time.Time) (int, error) {
	if s.roadSearch == nil {
		return 0, nil
	}
	if road != s.roadSearch || role <= 0 || now.Unix() <= 0 || action != "connect" && run == "" {
		return 0, fmt.Errorf("invalid road search action")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if run != "" {
		// Each current map contains at most one of the two named intruders.
		// Their death is independent of the crack, which grants the clear.
		// Replays across a reset may never score the previous run again.
		key := fmt.Sprintf("dungeon-entry:%d:%s", role, run)
		res, err := tx.ExecContext(ctx, `INSERT INTO road_search_runs_1126(role,run,action)
			SELECT character_id,?,? FROM fatigue_events WHERE event_key=? AND character_id=? AND amount>0
			ON CONFLICT(role,run,action) DO NOTHING`, run, action, key, role)
		if err != nil {
			return 0, err
		}
		if n, e := res.RowsAffected(); e != nil || n == 0 {
			return 0, e
		}
	}
	sent, err := s.creditRoad(ctx, tx, role, action, target, now)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return sent, nil
}

// The UPDATE of order_ground.destination is the one-shot receipt. Credit a
// tagged item only on successful pickup or transfer to the recovery mailbox,
// never on the roll, on a failed pickup, or when claiming that mail later.
func (s *Store) creditRoadEquipment(ctx context.Context, tx *sql.Tx, role int64, g orderGroundItem) error {
	if s.roadSearch == nil || !g.RoadSearch || !g.Equipment || !s.roadSearch.Loot.SearchEquipment(g.Template) {
		return nil
	}
	_, err := s.creditRoad(ctx, tx, role, "acquire_primeval_item", 0, time.Now())
	return err
}

const roadSearchOwner = "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'"

func (s *Store) creditRoad(ctx context.Context, tx *sql.Tx, role int64, action string, target uint32, now time.Time) (int, error) {
	var account string
	if err := tx.QueryRowContext(ctx, roadSearchOwner, role).Scan(&account); err != nil {
		return 0, err
	}
	sent := 0
	for i, m := range s.roadSearch.Loot.Search.Missions {
		if m.Kind != action || m.Target != target {
			continue
		}
		period := "all"
		if m.Daily {
			period = s.roadDay(now)
		}
		var n int
		err := tx.QueryRowContext(ctx, `INSERT INTO road_search_1126(account,period,mission,progress) VALUES(?,?,?,1)
			ON CONFLICT(account,period,mission) DO UPDATE SET progress=progress+1
			WHERE progress<? RETURNING progress`, account, period, i, m.Goal*m.Limit).Scan(&n)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return 0, err
		}
		if m.Item == 0 || n%m.Goal != 0 {
			continue
		}
		payload, err := json.Marshal(MailAssets{Items: []MailAttachment{roadReward(s.roadSearch, m).Attachment}})
		if err != nil {
			return 0, err
		}
		var id int64
		key := fmt.Sprintf("road-search-1126:%s:%s:%d:%d", account, period, i, n/m.Goal)
		err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
			VALUES(0,?,'太初之路','扭曲边界探索任务奖励，请查收。',?,1,?) RETURNING id`, role, now.Unix(), key).Scan(&id)
		if err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(payload)); err != nil {
			return 0, err
		}
		sent++
	}
	return sent, nil
}

func (s *Store) RoadSearchStatus(ctx context.Context, role int64, now time.Time) (string, error) {
	if s.roadSearch == nil {
		return "太初之路探索奖励尚未启用。", nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT mission,progress FROM road_search_1126 WHERE account=("+roadSearchOwner+") AND period IN ('all',?)", role, s.roadDay(now))
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var counts [10]int
	for rows.Next() {
		var i, n int
		if err := rows.Scan(&i, &n); err != nil {
			return "", err
		}
		if i >= 0 && i < len(counts) {
			counts[i] = n
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("太初之路 今日通关%d/5 累计%d/600 依卡%d/36 血之兽%d/36 太初装备%d/54，达标自动寄信。", counts[1], counts[8], counts[2], counts[3], counts[4]), nil
}
