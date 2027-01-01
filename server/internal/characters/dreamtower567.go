package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

type DreamRun567 struct {
	Role                           int64
	ID, Month                      string
	Floor, Phase, Progress, Coins  uint32
	Ready, Deadline, DisconnectDue time.Time
	Retreated, Claimed             bool
	Killed                         []uint32
	Score                          uint64
	Elapsed                        uint32
}
type DreamFloorRecord567 struct {
	Floor, Progress uint32
	Score           uint64
	Cleared         bool
}

func dreamPeriod567(now time.Time) string {
	return now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour).Format("2006-01")
}
func dreamSchema567(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{`CREATE TABLE IF NOT EXISTS dream_runs567(character_id INTEGER NOT NULL,run TEXT NOT NULL,active INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(character_id,run))`, `CREATE UNIQUE INDEX IF NOT EXISTS dream_active567 ON dream_runs567(character_id) WHERE active=1`, `CREATE TABLE IF NOT EXISTS dream_monthly567(character_id INTEGER NOT NULL,month TEXT NOT NULL,floor INTEGER NOT NULL,score INTEGER NOT NULL,PRIMARY KEY(character_id,month,floor))`} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) DreamMonthly567(ctx context.Context, role int64, now time.Time) ([]DreamFloorRecord567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = dreamSchema567(ctx, tx); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT floor,score FROM dream_monthly567 WHERE character_id=? AND month=? ORDER BY floor", role, dreamPeriod567(now))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []DreamFloorRecord567{}
	for rows.Next() {
		var r DreamFloorRecord567
		if e = rows.Scan(&r.Floor, &r.Score); e != nil {
			return nil, e
		}
		r.Progress = 100
		r.Cleared = true
		out = append(out, r)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	return out, tx.Commit()
}
func (s *Store) BeginDream567(ctx context.Context, role int64, run string, floor uint32, rules *catalog.DreamTowerRules567, now time.Time) (DreamRun567, error) {
	var r DreamRun567
	if run == "" || floor < 1 || floor > 10 || rules == nil || len(rules.Floors) != 10 || rules.Floors[floor-1].Level != floor || now.IsZero() {
		return r, fmt.Errorf("dream tower admission")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return r, e
	}
	defer tx.Rollback()
	if e = dreamSchema567(ctx, tx); e != nil {
		return r, e
	}
	var raw string
	e = tx.QueryRowContext(ctx, "SELECT payload FROM dream_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw)
	if e == nil {
		if e = json.Unmarshal([]byte(raw), &r); e != nil || r.Floor != floor {
			return r, fmt.Errorf("dream tower changed replay")
		}
		return r, nil
	}
	if e != sql.ErrNoRows {
		return r, e
	}
	var owner bool
	e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&owner)
	if e != nil || !owner {
		return r, fmt.Errorf("dream tower owner missing")
	}
	r = DreamRun567{Role: role, ID: run, Month: dreamPeriod567(now), Floor: floor, Phase: 1, Ready: now.Add(3 * time.Second), Deadline: now.Add(time.Duration(3+rules.Floors[floor-1].Seconds) * time.Second)}
	b, e := json.Marshal(r)
	if e != nil {
		return r, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO dream_runs567 VALUES(?,?,1,?)", role, run, string(b)); e != nil {
		return r, e
	}
	return r, tx.Commit()
}
func (r *DreamRun567) tick(now time.Time) {
	if r.Phase == 1 && !now.Before(r.Ready) {
		r.Phase = 2
	}
	if r.Phase == 2 && (!now.Before(r.Deadline) || !r.DisconnectDue.IsZero() && !now.Before(r.DisconnectDue)) {
		r.Phase = 5
		r.Elapsed = uint32(max(0, now.Sub(r.Ready)/time.Second))
	}
}
func (s *Store) UpdateDream567(ctx context.Context, role int64, run string, rules *catalog.DreamTowerRules567, op string, mapID, row, monster, coins uint32, now time.Time) (DreamRun567, error) {
	var r DreamRun567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return r, e
	}
	defer tx.Rollback()
	var raw string
	if e = tx.QueryRowContext(ctx, "SELECT payload FROM dream_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw); e != nil {
		return r, e
	}
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return r, e
	}
	r.tick(now)
	fl := rules.Floors[r.Floor-1]
	if op != "tick" && r.Phase != 2 && !(r.Phase == 1 && (op == "disconnect" || op == "retreat" || op == "resume" || op == "fail")) {
		return r, fmt.Errorf("dream tower inactive")
	}
	switch op {
	case "tick":
	case "kill":
		if r.Retreated {
			return r, fmt.Errorf("dream tower retreat")
		}
		var actual bool
		for _, room := range fl.Dungeon.Rooms {
			if room.ID == mapID && int(row) < len(room.Monsters) && room.Monsters[row].Template == monster {
				actual = true
				break
			}
		}
		if !actual {
			return r, fmt.Errorf("dream tower wrong actual actor")
		}
		if slices.Contains(fl.Bosses, monster) && !slices.Contains(r.Killed, monster) {
			for _, prev := range fl.Bosses {
				if prev == monster {
					break
				}
				if !slices.Contains(r.Killed, prev) {
					return r, fmt.Errorf("dream tower prior boss alive")
				}
			}
			r.Killed = append(r.Killed, monster)
			r.Progress = uint32(100 * len(r.Killed) / len(fl.Bosses))
			if len(r.Killed) == len(fl.Bosses) {
				r.Phase = 3
				r.Score = uint64(fl.Score)
				r.Elapsed = uint32(max(0, now.Sub(r.Ready)/time.Second))
			}
		}
	case "coin":
		if r.Retreated || coins != r.Coins+1 || coins > 64 {
			return r, fmt.Errorf("dream tower invalid coin count")
		}
		r.Coins = coins
		r.Deadline = r.Deadline.Add(-time.Duration(fl.CoinPenalty) * time.Second)
		r.tick(now)
	case "retreat":
		r.Retreated = true
	case "disconnect":
		r.Retreated = true
		r.DisconnectDue = now.Add(300 * time.Second)
	case "resume":
		if !r.Retreated {
			return r, fmt.Errorf("dream tower not retreated")
		}
		r.Retreated = false
		r.DisconnectDue = time.Time{}
	case "fail":
		r.Phase = 5
	default:
		return r, fmt.Errorf("dream tower unsupported action")
	}
	b, e := json.Marshal(r)
	if e != nil {
		return r, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE dream_runs567 SET payload=?,active=? WHERE character_id=? AND run=?", string(b), r.Phase <= 2, role, run); e != nil {
		return r, e
	}
	return r, tx.Commit()
}
func (s *Store) ClaimDream567(ctx context.Context, role int64, run string, rules *catalog.DreamTowerRules567) ([]Item, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var raw string
	var r DreamRun567
	if e = tx.QueryRowContext(ctx, "SELECT payload FROM dream_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw); e != nil {
		return nil, e
	}
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return nil, e
	}
	fl := rules.Floors[r.Floor-1]
	if r.Phase != 3 || len(r.Killed) != len(fl.Bosses) || r.Progress != 100 || r.Score != uint64(fl.Score) {
		return nil, fmt.Errorf("dream tower no verified clear")
	}
	if r.Claimed {
		return nil, nil
	}
	res, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO dream_monthly567 VALUES(?,?,?,?)", role, r.Month, r.Floor, r.Score)
	if e != nil {
		return nil, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return nil, e
	}
	var out []Item
	if n == 1 {
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return nil, e
		}
		var count uint32
		for _, m := range fl.Milestones {
			count += m.Count
		}
		item, e := placeStackable(ctx, tx, role, rules.RewardItem, count, rules.RewardStack, 121, 176, used)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	r.Claimed = true
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE dream_runs567 SET payload=? WHERE character_id=? AND run=?", string(b), role, run); e != nil {
		return nil, e
	}
	return out, tx.Commit()
}

func (s *Store) ActiveDream567(ctx context.Context, role int64, now time.Time) (*DreamRun567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = dreamSchema567(ctx, tx); e != nil {
		return nil, e
	}
	var raw string
	e = tx.QueryRowContext(ctx, "SELECT payload FROM dream_runs567 WHERE character_id=? AND active=1", role).Scan(&raw)
	if e == sql.ErrNoRows {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var r DreamRun567
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return nil, e
	}
	r.tick(now)
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE dream_runs567 SET payload=?,active=? WHERE character_id=? AND run=?", string(b), r.Phase <= 2, role, r.ID); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	if r.Phase == 5 {
		return nil, nil
	}
	return &r, nil
}
func (s *Store) RecoverDream567(ctx context.Context, role int64, rules *catalog.DreamTowerRules567) (int, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = dreamSchema567(ctx, tx); e != nil {
		return 0, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT payload FROM dream_runs567 WHERE character_id=? AND active=0", role)
	if e != nil {
		return 0, e
	}
	var ids []string
	for rows.Next() {
		var raw string
		var r DreamRun567
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return 0, e
		}
		if e = json.Unmarshal([]byte(raw), &r); e != nil {
			rows.Close()
			return 0, e
		}
		if r.Phase == 3 && !r.Claimed {
			ids = append(ids, r.ID)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, e
	}
	if e = tx.Commit(); e != nil {
		return 0, e
	}
	n := 0
	for _, id := range ids {
		it, e := s.ClaimDream567(ctx, role, id, rules)
		if e != nil {
			return n, e
		}
		if len(it) > 0 {
			n++
		}
	}
	return n, nil
}
