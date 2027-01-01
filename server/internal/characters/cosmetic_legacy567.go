package characters

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
)

const displayEffect567Table = `CREATE TABLE IF NOT EXISTS character_display_effect_567(character_id INTEGER PRIMARY KEY, effect INTEGER NOT NULL CHECK(effect BETWEEN 0 AND 3))`
const titleAnimation567Table = `CREATE TABLE IF NOT EXISTS character_title_animation_567(character_id INTEGER PRIMARY KEY, item_id INTEGER NOT NULL CHECK(item_id BETWEEN 0 AND 4294967294))`

// ExplorerName567 restores the original account's saved name through its
// current owned roles. Never guess a name or query a different account.
func (s *Store) ExplorerName567(ctx context.Context, role int64) ([]byte, error) {
	if role < 1 {
		return nil, nil
	}
	var n int
	if e := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('legacy_character','legacy_account_explorer')").Scan(&n); e != nil {
		return nil, e
	}
	if n != 2 {
		return nil, nil
	}
	rs, e := s.db.QueryContext(ctx, `SELECT DISTINCT e.name FROM characters c JOIN characters peer ON peer.account=c.account JOIN legacy_character l ON l.character_id=peer.id JOIN legacy_account_explorer e ON e.account_id=l.account_id WHERE c.id=?`, role)
	if e != nil {
		return nil, e
	}
	defer rs.Close()
	var out []byte
	for rs.Next() {
		var raw []byte
		if e = rs.Scan(&raw); e != nil {
			return nil, e
		}
		if len(raw) == 0 {
			continue
		}
		if out != nil && !bytes.Equal(out, raw) {
			return nil, fmt.Errorf("ambiguous legacy explorer name")
		}
		out = append([]byte(nil), raw...)
	}
	return out, rs.Err()
}

func (s *Store) CharacterDisplayEffect567(ctx context.Context, role int64) (uint8, bool, error) {
	if role < 1 {
		return 0, false, nil
	}
	if _, e := s.db.ExecContext(ctx, displayEffect567Table); e != nil {
		return 0, false, e
	}
	var v uint8
	e := s.db.QueryRowContext(ctx, `SELECT d.effect FROM character_display_effect_567 d JOIN characters c ON c.id=d.character_id WHERE d.character_id=?`, role).Scan(&v)
	if e == nil {
		return v, true, nil
	}
	if e != sql.ErrNoRows {
		return 0, false, e
	}
	var n int
	if e = s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_character_client_option'").Scan(&n); e != nil {
		return 0, false, e
	}
	if n == 0 {
		return 0, false, nil
	}
	e = s.db.QueryRowContext(ctx, `SELECT o.option_value FROM legacy_character_client_option o JOIN characters c ON c.id=o.character_id WHERE o.character_id=? AND o.option_group=1 AND o.option_key=1 AND o.option_value BETWEEN 0 AND 3`, role).Scan(&v)
	if e == sql.ErrNoRows {
		return 0, false, nil
	}
	return v, e == nil, e
}

// Keep character key1 and account keys in one transaction. The legacy table
// remains an immutable import fallback; an explicit effect0 is retained.
func (s *Store) SaveCharacterDisplaySettings567(ctx context.Context, role int64, changes map[uint16]uint16) error {
	if role < 1 {
		return fmt.Errorf("missing character display owner")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var account string
	if e = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=?", role).Scan(&account); e != nil {
		return e
	}
	for _, q := range []string{displayEffect567Table, displaySettingsCNSchema} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	for k, v := range changes {
		if k > 297 {
			return fmt.Errorf("invalid display setting")
		}
		if k == 1 {
			if v > 3 {
				return fmt.Errorf("invalid character display effect")
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO character_display_effect_567 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET effect=excluded.effect`, role, v)
		} else {
			_, e = tx.ExecContext(ctx, `INSERT INTO account_display_settings_cn VALUES(?,?,?) ON CONFLICT(account,setting_id) DO UPDATE SET setting_value=excluded.setting_value`, account, k, v)
		}
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}

func (s *Store) TitleAnimation567(ctx context.Context, role int64) (uint32, error) {
	if role < 1 {
		return 0, nil
	}
	if _, e := s.db.ExecContext(ctx, titleAnimation567Table); e != nil {
		return 0, e
	}
	var id uint32
	e := s.db.QueryRowContext(ctx, `SELECT a.item_id FROM character_title_animation_567 a JOIN characters c ON c.id=a.character_id WHERE a.character_id=?`, role).Scan(&id)
	if e == nil {
		return id, nil
	}
	if e != sql.ErrNoRows {
		return 0, e
	}
	var n int
	if e = s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_character_title_animation'").Scan(&n); e != nil || n == 0 {
		return 0, e
	}
	e = s.db.QueryRowContext(ctx, `SELECT a.item_id FROM legacy_character_title_animation a JOIN characters c ON c.id=a.character_id WHERE a.character_id=? AND a.item_id BETWEEN 1 AND 4294967294`, role).Scan(&id)
	if e == sql.ErrNoRows {
		return 0, nil
	}
	return id, e
}

// Candidate old C560: validate real owned title (inventory or imported title
// book), never permit arbitrary catalog items. Zero clears persistently.
func (s *Store) SetTitleAnimation567(ctx context.Context, role int64, id uint32, isTitle func(uint32) bool) error {
	if role < 1 || id == ^uint32(0) || id != 0 && (isTitle == nil || !isTitle(id)) {
		return fmt.Errorf("invalid title animation")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var owner int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM characters WHERE id=?", role).Scan(&owner); e != nil {
		return e
	}
	if owner != 1 {
		return fmt.Errorf("missing title owner")
	}
	if id != 0 {
		var count int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE character_id=? AND template=? AND space IN (0,3)", role, id).Scan(&count); e != nil {
			return e
		}
		if count == 0 {
			var n int
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_cn115_character_title_book'").Scan(&n); e != nil {
				return e
			}
			if n == 1 {
				if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_cn115_character_title_book WHERE character_id=? AND item_id=?", role, id).Scan(&count); e != nil {
					return e
				}
			}
		}
		if count == 0 {
			return fmt.Errorf("title not owned")
		}
	}
	if _, e = tx.ExecContext(ctx, titleAnimation567Table); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO character_title_animation_567 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET item_id=excluded.item_id`, role, id); e != nil {
		return e
	}
	return tx.Commit()
}
