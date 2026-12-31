package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// Persist growth separately from each week's best result. The event town
// quests use the normal account ledger. Scores belong to the playing role.
type CloisterProfile struct {
	Period                int64
	Best, Floors, Seconds uint32
	Rate                  uint16
	Weekly, Available     uint32
	Spent                 [7]uint32
}
type CloisterRecord struct {
	Floors, Seconds uint32
	Rate            uint16
	Score, Gain     uint32
	Improved        bool
}

func (s *Store) OpenCloister() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS cloister_profile(
 character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
 profile TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS cloister_results(
 character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 run TEXT NOT NULL, result TEXT NOT NULL,PRIMARY KEY(character_id,run))`)
	return err
}

func readCloister(ctx context.Context, tx *sql.Tx, id int64, week *catalog.CloisterWeek, now time.Time) (CloisterProfile, error) {
	var p CloisterProfile
	if week == nil || now.Before(week.Start) || !now.Before(week.End) {
		return p, fmt.Errorf("回廊本期已结束。")
	}
	var data string
	err := tx.QueryRowContext(ctx, `SELECT profile FROM cloister_profile WHERE character_id=?`, id).Scan(&data)
	if err == nil {
		err = json.Unmarshal([]byte(data), &p)
	} else if err == sql.ErrNoRows {
		err = nil
	}
	if err != nil {
		return p, err
	}
	const interval = 7 * 24 * time.Hour
	period := week.Start.Add((now.Sub(week.Start) / interval) * interval).Unix()
	if period < p.Period {
		return p, fmt.Errorf("expired cloister period")
	}
	if period != p.Period {
		p = CloisterProfile{Period: period, Spent: p.Spent, Available: p.Available}
	}
	return p, nil
}
func writeCloister(ctx context.Context, tx *sql.Tx, id int64, p CloisterProfile) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO cloister_profile(character_id,profile) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET profile=excluded.profile`, id, string(data))
	return err
}

func (s *Store) CloisterGrowth(ctx context.Context, id int64, rules *catalog.Cloister, now time.Time, set *[7]uint32) (CloisterProfile, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CloisterProfile{}, err
	}
	defer tx.Rollback()
	p, err := readCloister(ctx, tx, id, rules.Current(now), now)
	if err != nil || set == nil {
		return p, err
	}
	funds := uint64(p.Available)
	for _, spent := range p.Spent {
		funds += uint64(spent)
	}
	for _, spent := range set {
		cost := uint32(0)
		for _, v := range rules.GrowthCosts {
			if cost >= spent {
				break
			}
			cost += v
		}
		if cost != spent || uint64(spent) > funds {
			return p, fmt.Errorf("成长点不足或等级不匹配。")
		}
		funds -= uint64(spent)
	}
	p.Spent = *set
	p.Available = uint32(funds)
	if err = writeCloister(ctx, tx, id, p); err != nil {
		return p, err
	}
	return p, tx.Commit()
}

func (s *Store) FinishCloister(ctx context.Context, id int64, key string, rules *catalog.Cloister, started time.Time, floors, seconds uint32, rate uint16) (CloisterProfile, CloisterRecord, error) {
	var r CloisterRecord
	if key == "" || rules == nil || id <= 0 || floors > 15 || seconds > uint32(rules.TimeLimit/time.Second) || rate > 1000 {
		return CloisterProfile{}, r, fmt.Errorf("invalid cloister settlement")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CloisterProfile{}, r, err
	}
	defer tx.Rollback()
	p, err := readCloister(ctx, tx, id, rules.Current(started), started)
	if err != nil {
		return p, r, err
	}
	var old string
	err = tx.QueryRowContext(ctx, `SELECT result FROM cloister_results WHERE character_id=? AND run=?`, id, key).Scan(&old)
	if err == nil {
		err = json.Unmarshal([]byte(old), &r)
		return p, r, err
	}
	if err != sql.ErrNoRows {
		return p, r, err
	}
	r = CloisterRecord{Floors: floors, Seconds: seconds, Rate: rate, Score: floors * rules.FloorScore}
	if floors > 0 {
		r.Score += uint32(rate) * rules.RateScore / 10
	}
	if floors == 15 {
		r.Score += (uint32(rules.TimeLimit/time.Second) - seconds) * rules.TimeScore
	}
	for _, tier := range rules.Rewards {
		if r.Score >= tier[0] {
			r.Gain = tier[1]
		}
	}
	r.Gain = min(r.Gain, rules.WeeklyCap-min(p.Weekly, rules.WeeklyCap))
	p.Available += r.Gain
	p.Weekly += r.Gain
	if r.Score > p.Best {
		r.Improved = true
		p.Best, p.Floors, p.Seconds, p.Rate = r.Score, r.Floors, r.Seconds, r.Rate
	}
	data, err := json.Marshal(r)
	if err != nil {
		return p, r, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO cloister_results(character_id,run,result) VALUES(?,?,?)`, id, key, string(data)); err != nil {
		return p, r, err
	}
	if err = writeCloister(ctx, tx, id, p); err != nil {
		return p, r, err
	}
	return p, r, tx.Commit()
}
