package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"dnflocal/internal/catalog"
)

// The 56.7 weekly blessing meter is out of 10,000. The separate lifetime
// limit and rank costs come from the two III event scripts.
const destiny3WeeklyLimit uint32 = 10000

const destiny3GrowthSchema = `
	CREATE TABLE IF NOT EXISTS destiny3_weekly(
		account TEXT PRIMARY KEY, week TEXT NOT NULL, earned INTEGER NOT NULL CHECK(earned BETWEEN 0 AND 10000));
	CREATE TABLE IF NOT EXISTS destiny3_relics(
		account TEXT NOT NULL, item INTEGER NOT NULL, run TEXT NOT NULL REFERENCES destiny3_runs(run),
		stage INTEGER NOT NULL CHECK(stage BETWEEN 1 AND 5), PRIMARY KEY(account,item), UNIQUE(run,stage));
	CREATE TABLE IF NOT EXISTS destiny3_builds(
		account TEXT PRIMARY KEY, ranks TEXT NOT NULL, equipped TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS destiny3_endless(
		run TEXT PRIMARY KEY REFERENCES destiny3_runs(run),
		floor INTEGER NOT NULL CHECK(floor BETWEEN 1 AND 255));
	CREATE INDEX IF NOT EXISTS destiny3_account_runs ON destiny3_runs(account,run);`

type Destiny3Profile struct {
	Total, Weekly uint32
	BestFloor     uint32
	Bless         [8]uint32
	Equipped      [3]uint32  // equipment effect IDs
	Owned         [24]uint32 // account event inventory IDs
}

// Only a run settled through five consecutive bosses is eligible. Require
// the same character, account and event source with no gaps in the floors.
// Regular phase rewards are never re-issued for an endless checkpoint.
func (s *Store) RecordDestiny3Floor(ctx context.Context, role int64, run string, floor byte, source string) error {
	if role <= 0 || run == "" || floor == 0 || len(source) != 64 {
		return fmt.Errorf("invalid destiny III endless checkpoint")
	}
	var saved byte
	return s.db.QueryRowContext(ctx, `INSERT INTO destiny3_endless(run,floor)
		SELECT r.run,? FROM destiny3_runs r
		JOIN characters c ON c.id=r.role AND c.account=r.account
		JOIN destiny3_stage_sources s ON s.run=r.run
		LEFT JOIN destiny3_endless e ON e.run=r.run
		WHERE r.run=? AND r.role=? AND r.stages=5 AND s.source=?
		AND ? BETWEEN coalesce(e.floor,0) AND coalesce(e.floor,0)+1
		ON CONFLICT(run) DO UPDATE SET floor=excluded.floor RETURNING floor`,
		floor, run, role, source, floor).Scan(&saved)
}

func bestDestiny3Floor(ctx context.Context, tx *sql.Tx, account string) (uint32, error) {
	var best uint32
	err := tx.QueryRowContext(ctx, `SELECT coalesce(max(e.floor),0) FROM destiny3_runs r
		JOIN destiny3_endless e ON e.run=r.run WHERE r.account=? AND r.stages=5`, account).Scan(&best)
	return best, err
}

// day has already been shifted to the game's reset hour by the store.
func destiny3WeekStart(day string) string {
	t, _ := time.Parse(time.DateOnly, day)
	delta := (int(t.Weekday()) + 7 - int(time.Thursday)) % 7
	return t.AddDate(0, 0, -delta).Format(time.DateOnly)
}

func destiny3Weekly(ctx context.Context, tx *sql.Tx, a destiny3Account, day string) (uint32, error) {
	var week string
	var earned uint32
	err := tx.QueryRowContext(ctx, `SELECT week,earned FROM destiny3_weekly WHERE account=?`, a.name).Scan(&week, &earned)
	start := destiny3WeekStart(day)
	if errors.Is(err, sql.ErrNoRows) {
		// Only the old cumulative balance and last settlement day are certain.
		// Do not carry a previous week's balance into a new week.
		var legacy uint32
		err = tx.QueryRowContext(ctx, `SELECT coalesce(max(total),0) FROM destiny3_accounts WHERE account=? AND day>=?`, a.name, start).Scan(&legacy)
		return min(legacy, destiny3WeeklyLimit), err
	}
	if err != nil {
		return 0, err
	}
	if week > start || earned > destiny3WeeklyLimit {
		return 0, fmt.Errorf("invalid destiny III weekly balance")
	}
	if week != start {
		earned = 0
	}
	return earned, nil
}

func saveDestiny3Weekly(ctx context.Context, tx *sql.Tx, account, day string, earned uint32) error {
	var saved uint32
	return tx.QueryRowContext(ctx, `INSERT INTO destiny3_weekly(account,week,earned) VALUES(?,?,?)
		ON CONFLICT(account) DO UPDATE SET week=excluded.week,earned=excluded.earned RETURNING earned`, account, destiny3WeekStart(day), earned).Scan(&saved)
}

// Both current clears and pre-upgrade saves use the same source-bound III
// receipts. The scripts supply the pool but no weights. Local policy awards
// one unowned relic per verified run/stage, independent of the daily mail.
func collectDestiny3Relics(ctx context.Context, tx *sql.Tx, account, source string, r *catalog.Destiny3Rewards) ([24]uint32, error) {
	var owned [24]uint32
	if len(r.Relics) != len(owned) {
		return owned, fmt.Errorf("invalid destiny III relic pool")
	}
	rows, err := tx.QueryContext(ctx, `SELECT item FROM destiny3_relics WHERE account=? ORDER BY rowid`, account)
	if err != nil {
		return owned, err
	}
	defer rows.Close()
	n := 0
	seen := make(map[uint32]bool, len(owned))
	for rows.Next() {
		var id uint32
		if err = rows.Scan(&id); err != nil {
			return owned, err
		}
		if n >= len(owned) || r.Relics[id] == 0 {
			return owned, fmt.Errorf("invalid destiny III relic %d", id)
		}
		owned[n] = id
		n++
		seen[id] = true
	}
	if err = rows.Err(); err != nil || n == len(owned) {
		return owned, err
	}
	type clear struct {
		run   string
		stage int
	}
	var missing []clear
	unpaid, err := tx.QueryContext(ctx, `WITH phases(stage) AS (VALUES(1),(2),(3),(4),(5))
		SELECT r.run,p.stage FROM destiny3_runs r JOIN destiny3_stage_sources s ON s.run=r.run
		JOIN phases p ON p.stage<=r.stages
		WHERE r.account=? AND s.source=? AND r.points>0 AND NOT EXISTS (
			SELECT 1 FROM destiny3_relics d WHERE d.run=r.run AND d.stage=p.stage)
		ORDER BY r.run,p.stage LIMIT ?`, account, source, len(owned)-n)
	if err != nil {
		return owned, err
	}
	defer unpaid.Close()
	for unpaid.Next() {
		var c clear
		if err = unpaid.Scan(&c.run, &c.stage); err != nil {
			return owned, err
		}
		missing = append(missing, c)
	}
	if err = unpaid.Err(); err != nil || len(missing) == 0 {
		return owned, err
	}
	pool := make([]uint32, 0, len(owned)-n)
	for id := range r.Relics {
		if !seen[id] {
			pool = append(pool, id)
		}
	}
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	for i, c := range missing {
		if err = tx.QueryRowContext(ctx, `INSERT INTO destiny3_relics(account,item,run,stage) VALUES(?,?,?,?) RETURNING item`,
			account, pool[i], c.run, c.stage).Scan(&owned[n+i]); err != nil {
			return owned, err
		}
	}
	return owned, nil
}

type Destiny3Change struct {
	// A non-nil rank array replaces all eight allocations. Otherwise change
	// the specified equipment slot (effect zero unequips).
	Ranks        *[8]uint32
	Slot, Effect uint32
}

func (p Destiny3Profile) validate(r *catalog.Destiny3Rewards) error {
	var cost uint64
	for i, rank := range p.Bless {
		b := r.Blessing[i]
		if rank > b.MaxRank || b.Cost == 0 {
			return fmt.Errorf("invalid destiny III blessing %d rank %d", i+1, rank)
		}
		cost += uint64(rank) * uint64(b.Cost)
	}
	if p.Total > r.MaxAngel || cost > uint64(p.Total) {
		return fmt.Errorf("insufficient destiny III blessing energy")
	}
	for i, effect := range p.Equipped {
		if effect == 0 {
			continue
		}
		owned := false
		for _, item := range p.Owned {
			if item != 0 && r.Relics[item] == effect {
				owned = true
				break
			}
		}
		if !owned {
			return fmt.Errorf("unowned destiny III relic %d", effect)
		}
		for _, prev := range p.Equipped[:i] {
			if prev == effect {
				return fmt.Errorf("duplicate destiny III relic %d", effect)
			}
		}
	}
	return nil
}

// Destiny3Profile loads or atomically changes only the III account build.
// Changing ranks never spends the same points twice. The client computes
// unallocated energy by subtracting the saved costs from Total.
func (s *Store) Destiny3Profile(ctx context.Context, role int64, now time.Time, r *catalog.Destiny3Rewards, source string, change *Destiny3Change) (Destiny3Profile, error) {
	var empty, p Destiny3Profile
	if r == nil || !s.accountQuestEvents(source).destiny3 {
		return empty, fmt.Errorf("inactive destiny III profile")
	}
	day, err := s.openDestiny3Settlement(ctx, now)
	if err != nil {
		return empty, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	// Reserve the write lock before resolving any old uncredited boss receipts.
	_, err = tx.ExecContext(ctx, `INSERT INTO destiny3_builds(account,ranks,equipped)
		SELECT account,'[0,0,0,0,0,0,0,0]','[0,0,0]' FROM characters
		WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%' ON CONFLICT(account) DO NOTHING`, role)
	if err != nil {
		return empty, err
	}
	a, err := readDestiny3Account(tx.QueryRowContext(ctx, destiny3AccountQuery, role), day)
	if err != nil {
		return empty, err
	}
	p.Total = a.total
	p.BestFloor, err = bestDestiny3Floor(ctx, tx, a.name)
	if err != nil {
		return empty, err
	}
	p.Weekly, err = destiny3Weekly(ctx, tx, a, day)
	if err != nil {
		return empty, err
	}
	p.Owned, err = collectDestiny3Relics(ctx, tx, a.name, source, r)
	if err != nil {
		return empty, err
	}
	var ranks, equipped string
	if err = tx.QueryRowContext(ctx, `SELECT ranks,equipped FROM destiny3_builds WHERE account=?`, a.name).Scan(&ranks, &equipped); err != nil {
		return empty, err
	}
	if err = json.Unmarshal([]byte(ranks), &p.Bless); err != nil {
		return empty, err
	}
	if err = json.Unmarshal([]byte(equipped), &p.Equipped); err != nil {
		return empty, err
	}
	if change != nil {
		if change.Ranks != nil {
			p.Bless = *change.Ranks
		} else if change.Slot < uint32(len(p.Equipped)) {
			p.Equipped[change.Slot] = change.Effect
		} else {
			return empty, fmt.Errorf("invalid destiny III equipment slot")
		}
	}
	if err = p.validate(r); err != nil {
		return empty, err
	}
	if change != nil {
		ranks, _ := json.Marshal(p.Bless)
		equipped, _ := json.Marshal(p.Equipped)
		if err = tx.QueryRowContext(ctx, `UPDATE destiny3_builds SET ranks=?,equipped=? WHERE account=? RETURNING account`, string(ranks), string(equipped), a.name).Scan(&a.name); err != nil {
			return empty, err
		}
	}
	if err = tx.Commit(); err != nil {
		return empty, err
	}
	return p, nil
}
