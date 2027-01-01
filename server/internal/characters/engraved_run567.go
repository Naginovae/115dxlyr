package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

func (s *Store) openEngravedRuns567(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS engraved_runs567 (
 character_id INTEGER NOT NULL, run TEXT NOT NULL, source TEXT NOT NULL,
 period TEXT NOT NULL, dungeon INTEGER NOT NULL, started INTEGER NOT NULL,
 map_id INTEGER NOT NULL, phase INTEGER NOT NULL DEFAULT 1, phase_at INTEGER NOT NULL DEFAULT 0,
 earned INTEGER NOT NULL DEFAULT 0, done INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(character_id,run), UNIQUE(character_id,period))`)
	return e
}

// All methods are internal owner callbacks, not network handlers. The caller
// must authenticate the selected role, observed NPC interaction and actual
// active rotation. Never consume admission on a create-party preview.
func (s *Store) BeginEngraved567(ctx context.Context, role int64, run string, rules *catalog.EngravedRules567, dungeon uint32, source string, now time.Time) error {
	if rules == nil || rules.Source != catalog.LateQuestResourceSource || rules.WeeklyEntries != 1 || role <= 0 || run == "" || source == "" || now.Before(rules.RotationStart) {
		return fmt.Errorf("invalid engraved admission")
	}
	route, ok := rules.Routes[dungeon]
	if !ok || len(route.Maps) == 0 {
		return fmt.Errorf("invalid engraved dungeon")
	}
	if e := s.openEngravedRuns567(ctx); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	week := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	week = week.AddDate(0, 0, -((int(week.Weekday()-time.Thursday) + 7) % 7))
	period := week.Format("2006-01-02")
	var oldDungeon uint32
	var oldSource string
	e = tx.QueryRowContext(ctx, `SELECT dungeon,source FROM engraved_runs567 WHERE character_id=? AND run=?`, role, run).Scan(&oldDungeon, &oldSource)
	if e == nil {
		if oldDungeon != dungeon || oldSource != source {
			return fmt.Errorf("engraved admission replay changed")
		}
		return nil
	}
	if e != sql.ErrNoRows {
		return e
	}
	var valid bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM characters c JOIN quests q ON q.character_id=c.id WHERE c.id=? AND c.level>=? AND q.quest_id=? AND q.source=? AND q.status='completed')`, role, rules.MinimumLevel, rules.Prerequisite, source).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return fmt.Errorf("engraved level or prerequisite unmet")
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO engraved_runs567(character_id,run,source,period,dungeon,started,map_id) VALUES(?,?,?,?,?,?,?)`, role, run, source, period, dungeon, now.Unix(), route.Maps[0])
	if e != nil {
		return e
	}
	return tx.Commit()
}

type EngravedRunState567 struct {
	Dungeon, Map, Phase, Earned uint32
	Started, PhaseAt            int64
	Done                        bool
	Source                      string
}

func engravedState567(ctx context.Context, tx *sql.Tx, role int64, run string) (EngravedRunState567, error) {
	var v EngravedRunState567
	e := tx.QueryRowContext(ctx, `SELECT dungeon,map_id,phase,earned,started,phase_at,done,source FROM engraved_runs567 WHERE character_id=? AND run=?`, role, run).Scan(&v.Dungeon, &v.Map, &v.Phase, &v.Earned, &v.Started, &v.PhaseAt, &v.Done, &v.Source)
	return v, e
}
func engravedValid567(v EngravedRunState567, rules *catalog.EngravedRules567, now time.Time) (catalog.EngravedRoute567, error) {
	if rules == nil || rules.Source != catalog.LateQuestResourceSource || v.Done || now.Unix() < v.Started || now.Unix()-v.Started > int64(rules.LimitSeconds) {
		return catalog.EngravedRoute567{}, fmt.Errorf("engraved run expired or inactive")
	}
	r, ok := rules.Routes[v.Dungeon]
	if !ok {
		return r, fmt.Errorf("engraved route absent")
	}
	return r, nil
}

// Callback after the battle owner verified native map load; arbitrary C45,
// old conquest IDs and map IDs alone must not call this method.
func (s *Store) EnterEngravedMap567(ctx context.Context, role int64, run string, rules *catalog.EngravedRules567, mapID uint32, now time.Time) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := engravedState567(ctx, tx, role, run)
	if e != nil {
		return e
	}
	r, e := engravedValid567(v, rules, now)
	if e != nil {
		return e
	}
	if mapID == v.Map {
		return nil
	}
	from, to := -1, -1
	for i, m := range r.Maps {
		if m == v.Map {
			from = i
		}
		if m == mapID {
			to = i
		}
	}
	if from < 0 || to != from+1 || to < 0 || mapID == 100017792 || v.Map == r.TrialMap && v.Phase != 2 || v.Phase == 1 && mapID != r.TrialMap || mapID == r.FinalMap && v.Phase != 2 {
		return fmt.Errorf("engraved route order")
	}
	phaseAt := v.PhaseAt
	if mapID == r.TrialMap || mapID == r.FinalMap {
		phaseAt = now.Unix()
	}
	_, e = tx.ExecContext(ctx, `UPDATE engraved_runs567 SET map_id=?,phase_at=? WHERE character_id=? AND run=?`, mapID, phaseAt, role, run)
	if e != nil {
		return e
	}
	return tx.Commit()
}

// Only authoritative server damage/phase events may call this. The integer
// threshold is cumulative (20/40/60/80/100), not client-reported HP. Reward
// and receipt are a single transaction; replays do not duplicate material.
func (s *Store) EarnEngravedTrial567(ctx context.Context, role int64, run string, rules *catalog.EngravedRules567, monster, threshold uint32, now time.Time) ([]Item, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	v, e := engravedState567(ctx, tx, role, run)
	if e != nil {
		return nil, e
	}
	r, e := engravedValid567(v, rules, now)
	if e != nil {
		return nil, e
	}
	if v.Phase != 1 || v.Map != r.TrialMap || monster != r.TrialBoss || v.PhaseAt == 0 || now.Unix()-v.PhaseAt > int64(r.TrialSeconds) || threshold == 0 || threshold > 100 || threshold%20 != 0 {
		return nil, fmt.Errorf("engraved trial observation invalid")
	}
	if threshold <= v.Earned {
		return nil, nil
	}
	var count uint32
	for _, g := range r.Rewards {
		if g.Percent > v.Earned && g.Percent <= threshold {
			count += g.Count
		}
	}
	d := rules.Items[10428266]
	if count == 0 || d.Kind != "[material]" {
		return nil, fmt.Errorf("engraved source reward absent")
	}
	lo, hi, ok := StackableSlotRange(d.Kind)
	if !ok {
		return nil, fmt.Errorf("engraved material page absent")
	}
	items, e := grantQuestStack(ctx, tx, role, d.ID, count, d.StackLimit, [2]uint16{lo, hi})
	if e != nil {
		return nil, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE engraved_runs567 SET earned=? WHERE character_id=? AND run=?`, threshold, role, run)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return items, nil
}

// A phase-end receipt is separate from boss kill (trial time-out can end
// with partial earned rewards). Call only after actual native owner event.
func (s *Store) FinishEngravedTrial567(ctx context.Context, role int64, run string, rules *catalog.EngravedRules567, monster uint32, now time.Time) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := engravedState567(ctx, tx, role, run)
	if e != nil {
		return e
	}
	r, e := engravedValid567(v, rules, now)
	if e != nil {
		return e
	}
	if v.Map != r.TrialMap || v.Phase != 1 || monster != r.TrialBoss || v.PhaseAt == 0 || v.Earned != 100 && now.Unix()-v.PhaseAt < int64(r.TrialSeconds) {
		return fmt.Errorf("engraved premature trial end")
	}
	_, e = tx.ExecContext(ctx, `UPDATE engraved_runs567 SET phase=2,phase_at=0 WHERE character_id=? AND run=?`, role, run)
	if e != nil {
		return e
	}
	return tx.Commit()
}

// Actual final boss death only, not the nominal [boss map] trial. Complete
// the owned side quest in the same transaction as the successful clear.
func (s *Store) FinishEngravedBoss567(ctx context.Context, role int64, run string, rules *catalog.EngravedRules567, dungeon, mapID, monster uint32, now time.Time) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	v, e := engravedState567(ctx, tx, role, run)
	if e != nil {
		return false, e
	}
	if v.Done {
		return false, nil
	}
	r, e := engravedValid567(v, rules, now)
	if e != nil {
		return false, e
	}
	if v.Phase != 2 || v.Dungeon != dungeon || mapID != v.Map || mapID != r.FinalMap || monster != r.FinalBoss || v.PhaseAt == 0 || now.Unix()-v.PhaseAt > int64(r.ChallengeSeconds) {
		return false, fmt.Errorf("engraved final boss observation invalid")
	}
	_, e = tx.ExecContext(ctx, `UPDATE engraved_runs567 SET done=1 WHERE character_id=? AND run=?`, role, run)
	if e != nil {
		return false, e
	}
	var advanced bool
	if dungeon == catalog.EngravedBossDungeon && mapID == catalog.EngravedBossMap && monster == catalog.EngravedBoss {
		out, e := tx.ExecContext(ctx, `UPDATE quests SET remaining=0 WHERE character_id=? AND quest_id=? AND source=? AND status='accepted' AND remaining=1 AND EXISTS(SELECT 1 FROM quests q WHERE q.character_id=? AND q.quest_id=? AND q.source=? AND q.status='completed')`, role, catalog.EngravedRewardQuest, v.Source, role, catalog.EngravedGuideQuest, v.Source)
		if e != nil {
			return false, e
		}
		n, e := out.RowsAffected()
		if e != nil {
			return false, e
		}
		advanced = n == 1
	}
	if e = tx.Commit(); e != nil {
		return false, e
	}
	return advanced, nil
}

// Exact old C160 selection envelope: slot, count1, (0,0), both item IDs,
// no avatar options and zero alignment. The two grant types are preserved.
func (s *Store) OpenEngravedBox567(ctx context.Context, role int64, slot uint16, rules *catalog.EngravedRules567, ids [2]uint32) (Item, []BoosterGranted, error) {
	if rules == nil || rules.Source != catalog.LateQuestResourceSource || !(ids == [2]uint32{10429028, 100333546} || ids == [2]uint32{100333546, 10429028}) {
		return Item{}, nil, fmt.Errorf("engraved box requires both source items")
	}
	a, b := rules.Items[10429028], rules.Items[100333546]
	lo, hi, ok := StackableSlotRange(a.Kind)
	if !ok || a.Kind != "[random disguise]" || b.Kind != "[title name]" || !a.Stackable || b.Stackable {
		return Item{}, nil, fmt.Errorf("engraved choice source")
	}
	return s.UseBooster(ctx, BoosterUse{Role: role, Slot: slot, Template: 10429026, Count: 1, Origin: fmt.Sprintf("engraved-box:%d:%d", role, time.Now().UnixNano()), Rewards: []BoosterReward{{Template: a.ID, Count: 1, Stackable: true, StackLimit: a.StackLimit, SlotMin: lo, SlotMax: hi}, {Template: b.ID, Count: 1, Durability: b.Durability}}})
}
