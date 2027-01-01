package characters

import (
	"context"
	"encoding/binary"
	"fmt"
)

type ExtraComboPresetCNCP struct {
	Page    byte
	Skill   uint16
	Entries [5]uint16
}

func (r ExtraComboPresetCNCP) Valid() bool {
	return r.Page <= 1 && r.Skill >= 453 && r.Skill <= 460 && r.Entries[4] <= 5000
}
func (r ExtraComboPresetCNCP) Empty() bool {
	return r.Entries[0] == 65535 && r.Entries[1] == 65535 && r.Entries[2] == 65535 && r.Entries[3] == 65535
}

const extraComboCNCPSchema = `CREATE TABLE IF NOT EXISTS character_extra_combo_cncp(
 character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 source TEXT NOT NULL,page INTEGER NOT NULL CHECK(page IN(0,1)),
 skill INTEGER NOT NULL CHECK(skill BETWEEN 453 AND 460),
 entries BLOB NOT NULL CHECK(typeof(entries)='blob' AND length(entries)=10),
 PRIMARY KEY(character_id,source,page,skill)) WITHOUT ROWID`

// ApplyExtraComboCNCP stores only caller-validated records for the selected
// profession/skill page. Old and new source identity are kept separate.
// All edits are one transaction, including an all-empty clear.
func (s *Store) ApplyExtraComboCNCP(ctx context.Context, r Role, source string, records []ExtraComboPresetCNCP) error {
	if r.ID <= 0 || source == "" || len(records) > 16 {
		return fmt.Errorf("invalid extra combo owner")
	}
	seen := map[[2]uint16]bool{}
	for _, cell := range records {
		key := [2]uint16{uint16(cell.Page), cell.Skill}
		if seen[key] || !cell.Valid() {
			return fmt.Errorf("invalid or duplicate extra combo record")
		}
		seen[key] = true
	}
	if len(records) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, extraComboCNCPSchema); err != nil {
		return err
	}
	var owns bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND profession=? AND account='local-stage1')`, r.ID, r.Profession).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return fmt.Errorf("unknown extra combo owner")
	}
	for _, cell := range records {
		if cell.Empty() {
			_, err = tx.ExecContext(ctx, `DELETE FROM character_extra_combo_cncp WHERE character_id=? AND source=? AND page=? AND skill=?`, r.ID, source, cell.Page, cell.Skill)
		} else {
			raw := make([]byte, 10)
			for i, v := range cell.Entries {
				binary.LittleEndian.PutUint16(raw[i*2:], v)
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO character_extra_combo_cncp(character_id,source,page,skill,entries) VALUES(?,?,?,?,?) ON CONFLICT DO UPDATE SET entries=excluded.entries`, r.ID, source, cell.Page, cell.Skill, raw)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) LoadExtraComboCNCP(ctx context.Context, r Role, source string) ([]ExtraComboPresetCNCP, error) {
	if r.ID <= 0 || source == "" {
		return nil, fmt.Errorf("invalid extra combo owner")
	}
	if _, err := s.db.ExecContext(ctx, extraComboCNCPSchema); err != nil {
		return nil, err
	}
	rs, err := s.db.QueryContext(ctx, `SELECT x.page,x.skill,x.entries FROM character_extra_combo_cncp x JOIN characters c ON c.id=x.character_id WHERE x.character_id=? AND x.source=? AND c.profession=? AND c.account='local-stage1' ORDER BY x.page,x.skill`, r.ID, source, r.Profession)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []ExtraComboPresetCNCP
	for rs.Next() {
		var cell ExtraComboPresetCNCP
		var raw []byte
		if err = rs.Scan(&cell.Page, &cell.Skill, &raw); err != nil {
			return nil, err
		}
		if len(raw) != 10 {
			return nil, fmt.Errorf("invalid stored combo bytes")
		}
		for i := range cell.Entries {
			cell.Entries[i] = binary.LittleEndian.Uint16(raw[2*i:])
		}
		if !cell.Valid() || cell.Empty() {
			return nil, fmt.Errorf("invalid stored combo")
		}
		out = append(out, cell)
	}
	return out, rs.Err()
}
