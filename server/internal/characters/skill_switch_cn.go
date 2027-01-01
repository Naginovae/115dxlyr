package characters

import (
	"context"
	"database/sql"
	"fmt"
)

func openSkillSwitchCN(ctx context.Context, tx *sql.Tx, role int64) error {
	if role <= 0 {
		return fmt.Errorf("invalid switch owner")
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS character_skill_switch_cn(
        character_id INTEGER NOT NULL PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
        state BLOB NOT NULL CHECK(typeof(state)='blob' AND length(state)=20)
    ) WITHOUT ROWID`); err != nil {
		return err
	}
	var owns bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')`, role).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return fmt.Errorf("unknown switch owner")
	}
	return nil
}

func (s *Store) SaveSkillSwitchCN(ctx context.Context, role int64, state []byte) error {
	if len(state) != 20 {
		return fmt.Errorf("invalid switch state")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = openSkillSwitchCN(ctx, tx, role); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO character_skill_switch_cn(character_id,state) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET state=excluded.state`, role, state); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LoadSkillSwitchCN(ctx context.Context, role int64) ([]byte, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = openSkillSwitchCN(ctx, tx, role); err != nil {
		return nil, err
	}
	var state []byte
	err = tx.QueryRowContext(ctx, `SELECT state FROM character_skill_switch_cn WHERE character_id=?`, role).Scan(&state)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil && len(state) != 20 {
		return nil, fmt.Errorf("invalid saved switch state")
	}
	return state, tx.Commit()
}
