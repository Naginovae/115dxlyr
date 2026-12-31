package characters

import (
	"context"
	"database/sql"
	"fmt"
)

func openSkillCommandsTx(ctx context.Context, tx *sql.Tx, role int64) error {
	if role <= 0 {
		return fmt.Errorf("invalid skill command owner")
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS character_skill_commands(
		character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
		skill INTEGER NOT NULL CHECK(skill BETWEEN 1 AND 65535),
		keys BLOB NOT NULL CHECK(typeof(keys)='blob' AND length(keys)<=255),
		PRIMARY KEY(character_id,skill)) WITHOUT ROWID`); err != nil {
		return err
	}
	var owned bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM characters WHERE id=? AND account='local-stage1')`, role).Scan(&owned); err != nil {
		return err
	}
	if !owned {
		return fmt.Errorf("unknown skill command owner")
	}
	return nil
}

// SkillCommands returns explicit overrides only. An empty sequence has a
// map entry of its own, distinct from a skill using its script default.
func (s *Store) SkillCommands(ctx context.Context, role int64) (map[uint16][]byte, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := openSkillCommandsTx(ctx, tx, role); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT skill,keys FROM character_skill_commands WHERE character_id=?", role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	commands := make(map[uint16][]byte)
	for rows.Next() {
		var id uint16
		var keys []byte
		if err := rows.Scan(&id, &keys); err != nil {
			return nil, err
		}
		if id == 0 || len(keys) > 255 || len(commands) >= 255 {
			return nil, fmt.Errorf("invalid stored skill commands")
		}
		commands[id] = keys
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return commands, nil
}

// ReplaceSkillCommands atomically replaces one character's full command
// list. A client reset supplies no entries and restores all defaults.
func (s *Store) ReplaceSkillCommands(ctx context.Context, role int64, commands map[uint16][]byte) error {
	if len(commands) > 255 {
		return fmt.Errorf("too many skill commands")
	}
	for id, keys := range commands {
		if id == 0 || len(keys) > 255 {
			return fmt.Errorf("invalid command for skill %d", id)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := openSkillCommandsTx(ctx, tx, role); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM character_skill_commands WHERE character_id=?", role); err != nil {
		return err
	}
	if len(commands) > 0 {
		insert, err := tx.PrepareContext(ctx, `INSERT INTO character_skill_commands(character_id,skill,keys)
			VALUES(?,?,coalesce(?,zeroblob(0)))`)
		if err != nil {
			return err
		}
		defer insert.Close()
		for id, keys := range commands {
			if _, err := insert.ExecContext(ctx, role, id, keys); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
