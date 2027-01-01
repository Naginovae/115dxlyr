package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
)

func (s *Store) EnableEpilogueQuest567(q *catalog.QuestCatalog) error {
	if q == nil || len(q.Source.Checksum) != 64 || !q.Quests[catalog.EpilogueQuest567].LateStory567() {
		return fmt.Errorf("invalid epilogue account quest")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec(createRoadCompletions); e != nil {
		return e
	}
	// Only actual completed receipts can seed a previously missing account claim.
	if _, e = tx.Exec(`INSERT OR IGNORE INTO primeval_road_quests(account,source,quest_id) SELECT c.account,q.source,q.quest_id FROM quests q JOIN characters c ON c.id=q.character_id JOIN quest_receipts r ON r.character_id=q.character_id AND r.quest_id=q.quest_id AND r.source=q.source WHERE q.source=? AND q.quest_id=23159 AND q.status='completed' AND c.account<>'' AND c.account NOT LIKE 'deleted:%'`, q.Source.Checksum); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.epiloQuestSource567 = q.Source.Checksum
	return nil
}

const oathReinforceSchema567 = `CREATE TABLE IF NOT EXISTS character_oath_reinforce567(character_id INTEGER PRIMARY KEY REFERENCES characters(id), source TEXT NOT NULL, level INTEGER NOT NULL CHECK(level BETWEEN 0 AND 9), choices BLOB NOT NULL CHECK(length(choices)=9))`

// Import exact saved character reinforcement, not the unrelated season XP.
// A row already stored natively takes precedence; repeated migration is safe.
func (s *Store) ImportOathReinforce567(ctx context.Context, rules *catalog.OathReinforceRules567) error {
	if rules == nil || !rules.Valid() {
		return fmt.Errorf("current oath reinforcement rules missing")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, oathReinforceSchema567); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='legacy_character_oath_reinforce')`).Scan(&exists); e != nil {
		return e
	}
	if !exists {
		return tx.Commit()
	}
	rows, e := tx.QueryContext(ctx, `SELECT o.character_id,o.level,o.choices, EXISTS(SELECT 1 FROM characters c JOIN legacy_character l ON l.character_id=c.id AND l.name=c.name WHERE c.id=o.character_id AND c.account<>'' AND c.account NOT LIKE 'deleted:%') FROM legacy_character_oath_reinforce o`)
	if e != nil {
		return e
	}
	type saved struct {
		id      int64
		level   uint32
		choices []byte
	}
	var list []saved
	for rows.Next() {
		var v saved
		var match bool
		if e = rows.Scan(&v.id, &v.level, &v.choices, &match); e != nil {
			rows.Close()
			return e
		}
		if !match || !rules.Allows(v.level, v.choices) {
			rows.Close()
			return fmt.Errorf("oath reinforcement saved role or choices mismatch %d", v.id)
		}
		list = append(list, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range list {
		if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO character_oath_reinforce567 VALUES(?,?,?,?)`, v.id, catalog.LateQuestResourceSource, v.level, v.choices); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) OathReinforceLevel567(ctx context.Context, role int64) (uint32, error) {
	var v uint32
	e := s.db.QueryRowContext(ctx, `SELECT o.level FROM character_oath_reinforce567 o JOIN characters c ON c.id=o.character_id WHERE o.character_id=? AND o.source=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'`, role, catalog.LateQuestResourceSource).Scan(&v)
	if e == sql.ErrNoRows {
		return 0, nil
	}
	return v, e
}
