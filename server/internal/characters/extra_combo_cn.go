package characters

import (
	"context"
	"fmt"
)

// CN keeps the ordinary preset shared by both skill trees. Dark Knight
// arrangements have independent pages. No skill ranks or slots live here.
const SharedPresetCN = 2

const comboTableCN = `CREATE TABLE IF NOT EXISTS character_combos_cn(
	character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
	page INTEGER NOT NULL CHECK(page IN (0,1,2)),
	source TEXT NOT NULL,
	body BLOB NOT NULL CHECK(typeof(body)='blob' AND
		((page=2 AND length(body)=14) OR (page IN (0,1) AND length(body) BETWEEN 2 AND 65536))),
	PRIMARY KEY(character_id,page)) WITHOUT ROWID`

func validComboRecordCN(page int, body []byte) bool {
	if page == SharedPresetCN {
		return len(body) == 14
	}
	return (page == 0 || page == 1) && len(body) >= 2 && len(body) <= 65536 && int(body[0]) == page
}

func (s *Store) SaveComboCN(ctx context.Context, r Role, source string, page int, body []byte) error {
	if r.ID <= 0 || source == "" || !validComboRecordCN(page, body) {
		return fmt.Errorf("invalid combo record")
	}
	if _, err := s.db.ExecContext(ctx, comboTableCN); err != nil {
		return err
	}
	// Each upload replaces exactly one complete page, including empty pages.
	result, err := s.db.ExecContext(ctx, `INSERT INTO character_combos_cn(character_id,page,source,body)
		SELECT id,?,?,? FROM characters WHERE id=? AND profession=? AND account='local-stage1'
		ON CONFLICT(character_id,page) DO UPDATE SET body=excluded.body
		WHERE character_combos_cn.source=excluded.source`, page, source, body, r.ID, r.Profession)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("combo owner or catalog mismatch")
	}
	return nil
}

func (s *Store) LoadCombosCN(ctx context.Context, r Role, source string) ([3][]byte, error) {
	var out [3][]byte
	if r.ID <= 0 || source == "" {
		return out, fmt.Errorf("invalid combo owner or catalog")
	}
	if _, err := s.db.ExecContext(ctx, comboTableCN); err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.page,p.body FROM character_combos_cn p
		JOIN characters c ON c.id=p.character_id WHERE c.account='local-stage1'
		AND c.id=? AND c.profession=? AND p.source=? ORDER BY p.page`, r.ID, r.Profession, source)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var page int
		var body []byte
		if err := rows.Scan(&page, &body); err != nil {
			return out, err
		}
		if !validComboRecordCN(page, body) {
			return out, fmt.Errorf("invalid saved combo record")
		}
		out[page] = body
	}
	return out, rows.Err()
}
