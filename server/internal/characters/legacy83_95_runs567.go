package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

// Independent receipts: neither content shares the normal raid/legion or 2025
// conquest counters. Never mark a reward paid merely because the run cleared.
func (s *Store) openLegacy83_95Runs567(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS legacy_content_runs567(
 character_id INTEGER NOT NULL, run TEXT NOT NULL, channel INTEGER NOT NULL,
 dungeon INTEGER NOT NULL, source TEXT NOT NULL, period TEXT NOT NULL,
 difficulty INTEGER NOT NULL, route INTEGER NOT NULL, started INTEGER NOT NULL,
 map_id INTEGER NOT NULL, next_index INTEGER NOT NULL DEFAULT 0, targets INTEGER NOT NULL DEFAULT 0,
 cleared INTEGER NOT NULL DEFAULT 0, reward_recipe INTEGER NOT NULL DEFAULT 0,
 rewarded INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(character_id,run))`)
	return e
}

type LegacyRun83_95State567 struct {
	Channel, Dungeon, Difficulty, Route, Map, Next, Targets, Recipe uint32
	Started                                                         int64
	Cleared, Rewarded                                               bool
	Period, Source                                                  string
}

func legacyState567(ctx context.Context, tx *sql.Tx, id int64, run string) (LegacyRun83_95State567, error) {
	var v LegacyRun83_95State567
	e := tx.QueryRowContext(ctx, `SELECT channel,dungeon,difficulty,route,map_id,next_index,targets,reward_recipe,started,cleared,rewarded,period,source FROM legacy_content_runs567 WHERE character_id=? AND run=?`, id, run).Scan(&v.Channel, &v.Dungeon, &v.Difficulty, &v.Route, &v.Map, &v.Next, &v.Targets, &v.Recipe, &v.Started, &v.Cleared, &v.Rewarded, &v.Period, &v.Source)
	return v, e
}
func legacyPeriod567(r *catalog.LegacyRoute567, now time.Time) string {
	t := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	return t.AddDate(0, 0, -((int(t.Weekday()) - int(r.ResetDay) + 7) % 7)).Format("2006-01-02")
}
func legacyValid567(r *catalog.LegacyRoute567) bool {
	return r != nil && r.Source == catalog.LateQuestResourceSource && ((r.Channel == 83 && r.Dungeon == catalog.TotalWarDungeon567 && r.Fatigue == 0 && r.ResetDay == 6) || (r.Channel == 95 && r.Dungeon == catalog.BorderlineDungeon567 && r.Fatigue == 30 && r.ResetDay == 4)) && r.WeeklyEntries == 3 && r.WeeklyRewards == 1
}
func (s *Store) BeginLegacy83_95Run567(ctx context.Context, role Role, run, questSource string, r *catalog.LegacyRoute567, difficulty, route uint32, now time.Time) error {
	// Authenticated session owner must pass server-computed Fame and server route.
	// This is a one-role candidate; a future verified party manager must freeze
	// the actual roster and charge every eligible member atomically.
	if !legacyValid567(r) || role.ID <= 0 || run == "" || questSource == "" || now.IsZero() || uint32(role.Level) < r.MinLevel || int(difficulty) >= len(r.Fame) || role.Fame < r.Fame[difficulty] || r.Channel == 83 && route != 0 || r.Channel == 95 && int(route) >= len(r.Routes) {
		return fmt.Errorf("legacy entry invalid")
	}
	if e := s.RefreshDailyFatigue(ctx, now); e != nil {
		return e
	}
	if e := s.openLegacy83_95Runs567(ctx); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := legacyState567(ctx, tx, role.ID, run)
	if e == nil {
		if v.Channel != r.Channel || v.Dungeon != r.Dungeon || v.Difficulty != difficulty || v.Route != route || v.Source != questSource {
			return fmt.Errorf("legacy replay changed")
		}
		return nil
	}
	if e != sql.ErrNoRows {
		return e
	}
	var level uint32
	var used, limit uint16
	if e = tx.QueryRowContext(ctx, `SELECT level,fatigue_used,fatigue FROM characters WHERE id=?`, role.ID).Scan(&level, &used, &limit); e != nil {
		return e
	}
	if level < r.MinLevel || uint32(max(0, int(limit)-int(used))) < r.Fatigue {
		return fmt.Errorf("legacy level or full fatigue unmet")
	}
	for _, q := range []uint32{r.UnlockQuest, r.JoinQuest} {
		var complete bool
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM quests WHERE character_id=? AND source=? AND quest_id=? AND status='completed' AND remaining=0)`, role.ID, questSource, q).Scan(&complete); e != nil {
			return e
		}
		if !complete {
			return fmt.Errorf("legacy prerequisite %d", q)
		}
	}
	period := legacyPeriod567(r, now)
	var count uint32
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM legacy_content_runs567 WHERE character_id=? AND channel=? AND period=?`, role.ID, r.Channel, period).Scan(&count); e != nil {
		return e
	}
	if count >= r.WeeklyEntries {
		return fmt.Errorf("legacy weekly entry cap")
	}
	if r.Fatigue > 0 {
		if _, e = tx.ExecContext(ctx, `UPDATE characters SET fatigue_used=fatigue_used+? WHERE id=?`, r.Fatigue, role.ID); e != nil {
			return e
		}
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO legacy_content_runs567(character_id,run,channel,dungeon,source,period,difficulty,route,started,map_id) VALUES(?,?,?,?,?,?,?,?,?,?)`, role.ID, run, r.Channel, r.Dungeon, questSource, period, difficulty, route, now.Unix(), r.Start)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func legacyActive567(v LegacyRun83_95State567, r *catalog.LegacyRoute567, now time.Time) bool {
	return legacyValid567(r) && v.Channel == r.Channel && v.Dungeon == r.Dungeon && !v.Cleared && now.Unix() >= v.Started && now.Unix()-v.Started <= int64(r.Seconds)
}

// Only the battle owner may call on completed, verified load/room clear. The
// source boundary route must proceed through all three normal rooms in each
// wing; this deliberately refuses inferred teleports from arbitrary C45s.
func (s *Store) ObserveBoundaryRoomClear567(ctx context.Context, id int64, run string, r *catalog.LegacyRoute567, mapID uint32, now time.Time) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := legacyState567(ctx, tx, id, run)
	if e != nil {
		return e
	}
	if !legacyActive567(v, r, now) || r.Channel != 95 || int(v.Route) >= len(r.Routes) {
		return fmt.Errorf("boundary owner inactive")
	}
	seq := r.Routes[v.Route]
	if v.Next > 0 && seq[v.Next-1] == mapID {
		return nil
	}
	if int(v.Next) >= len(seq)-1 || seq[v.Next] != mapID {
		return fmt.Errorf("boundary source order")
	}
	_, e = tx.ExecContext(ctx, `UPDATE legacy_content_runs567 SET next_index=next_index+1,map_id=? WHERE character_id=? AND run=?`, mapID, id, run)
	if e != nil {
		return e
	}
	return tx.Commit()
}

// Called only with the authentic server entity death/clear observation.
// Total war clears on all three dragon targets; the empty result room is
// not a boss. Borderline only after preceding source route + Zenon death.
func (s *Store) ObserveLegacyFinalTarget567(ctx context.Context, id int64, run string, r *catalog.LegacyRoute567, mapID, monster uint32, now time.Time) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	v, e := legacyState567(ctx, tx, id, run)
	if e != nil {
		return false, e
	}
	if v.Cleared {
		return false, nil
	}
	if !legacyActive567(v, r, now) || r.FinalTargets[mapID] != monster || monster == 0 {
		return false, fmt.Errorf("legacy final target invalid")
	}
	targets := v.Targets
	won := false
	if r.Channel == 83 {
		var bit uint32
		switch mapID {
		case 100007882:
			bit = 1
		case 100007891:
			bit = 2
		case 100007900:
			bit = 4
		}
		if bit == 0 {
			return false, fmt.Errorf("total war target")
		}
		if targets&bit != 0 {
			return false, nil
		}
		targets |= bit
		won = targets == 7
	} else {
		if int(v.Route) >= len(r.Routes) || int(v.Next) != len(r.Routes[v.Route])-1 || r.Routes[v.Route][v.Next] != mapID {
			return false, fmt.Errorf("borderline premature final")
		}
		targets = 1
		won = true
	}
	_, e = tx.ExecContext(ctx, `UPDATE legacy_content_runs567 SET targets=?,map_id=?,cleared=? WHERE character_id=? AND run=?`, targets, mapID, won, id, run)
	if e != nil {
		return false, e
	}
	if e = tx.Commit(); e != nil {
		return false, e
	}
	return won, nil
}

// Freeze a source normal root once after actual clear, but do NOT grant the
// root ID itself or mark a reward paid. Nested reward carriers and conditions
// are a distinct projection; the recorded reservation prevents reroll abuse.
func (s *Store) FreezeLegacyRewardRoot567(ctx context.Context, id int64, run string, r *catalog.LegacyRoute567, roll func(uint64) uint64) (uint32, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	v, e := legacyState567(ctx, tx, id, run)
	if e != nil {
		return 0, e
	}
	if !legacyValid567(r) || r.Channel != v.Channel || r.Dungeon != v.Dungeon || !v.Cleared {
		return 0, fmt.Errorf("legacy reward not available")
	}
	if v.Recipe != 0 {
		return v.Recipe, nil
	}
	var reservations uint32
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM legacy_content_runs567 WHERE character_id=? AND channel=? AND period=? AND (reward_recipe<>0 OR rewarded=1)`, id, r.Channel, v.Period).Scan(&reservations); e != nil {
		return 0, e
	}
	if reservations >= r.WeeklyRewards {
		return 0, nil
	}
	sub := uint32(0)
	if r.Channel == 83 {
		sub = 1
	}
	var total uint64
	var pool []catalog.LegacyRewardRoot567
	for _, g := range r.RewardRoots {
		if g.Kind == 0 && g.Difficulty == v.Difficulty && g.Subselector == sub && g.Weight > 0 {
			pool = append(pool, g)
			total += uint64(g.Weight)
		}
	}
	if total == 0 || roll == nil {
		return 0, fmt.Errorf("legacy normal reward pool absent")
	}
	n := roll(total)
	if n >= total {
		return 0, fmt.Errorf("legacy reward roll out of range")
	}
	for _, g := range pool {
		if n < uint64(g.Weight) {
			if _, e = tx.ExecContext(ctx, `UPDATE legacy_content_runs567 SET reward_recipe=? WHERE character_id=? AND run=?`, g.Recipe, id, run); e != nil {
				return 0, e
			}
			if e = tx.Commit(); e != nil {
				return 0, e
			}
			return g.Recipe, nil
		}
		n -= uint64(g.Weight)
	}
	return 0, fmt.Errorf("legacy reward pool exhausted")
}
