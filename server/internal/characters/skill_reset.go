package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"dnflocal/internal/catalog"
)

// C483 identifies a single page. C332 (commands) and C2348 (chains)
// are separate operations and cannot be used to refund learned ranks.
func DecodeSkillReset(body []byte) (SkillPurchase, error) {
	if len(body) != 8 || body[0] > 1 || body[1] > 1 || body[2] != 7 || !bytes.Equal(body[3:], []byte{0, 0, 0, 0, 0}) {
		return SkillPurchase{}, fmt.Errorf("invalid skill reset request")
	}
	return SkillPurchase{Tree: body[0], Mode: body[1], Reset: true}, nil
}

func resetSkillPage(ctx context.Context, tx *sql.Tx, role int64, tree byte, source string, saved map[uint16]LearnedSkill) error {
	// Expert grants share the rank table with manually learned zero-cost
	// skills. Keep grants by identity, not by SP cost. Profession, creation
	// and awakening grants are reconstructed separately from the catalog.
	var state catalog.ExpertInitial
	var raw []byte
	var src string
	err := tx.QueryRowContext(ctx, "SELECT source,state FROM expert_job_v121 WHERE character_id=?", role).Scan(&src, &raw)
	if err == nil {
		if src != source {
			return fmt.Errorf("expert skill source mismatch")
		}
		if err = json.Unmarshal(raw, &state); err != nil {
			return err
		}
	} else if err != sql.ErrNoRows {
		return err
	}

	if _, err = tx.ExecContext(ctx, "DELETE FROM learned_skills WHERE character_id=? AND tree=? AND source=?", role, tree, source); err != nil {
		return err
	}
	clear(saved)
	for _, sk := range state.Skills {
		if sk.ID == 0 || sk.Level == 0 {
			return fmt.Errorf("invalid expert skill grant")
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO learned_skills(character_id,tree,skill,level,spent,source) VALUES(?,?,?,?,0,?)", role, tree, sk.ID, sk.Level, source); err != nil {
			return err
		}
		saved[sk.ID] = LearnedSkill{ID: sk.ID, Level: sk.Level}
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM skill_options WHERE character_id=? AND tree=? AND source=?", role, tree, source)
	return err
}

// Refund only the historical 50-SP debit for the now free one-rank
// EscapeBackStep. Other skills, including existing grandfathered ranks,
// are not repriced on login. Repeated startups do not create extra SP.
func (s *Store) ReconcileBackstep567(ctx context.Context, c catalog.Starter) (int64, error) {
	if !s.skillEnhancement567 || c.Source.Checksum == "" {
		return 0, fmt.Errorf("missing 567 skill profile")
	}
	for job := byte(0); job < 18; job++ {
		p, err := c.Profession(job)
		if err != nil || !strings.EqualFold(p.SkillDefinitions[170].Path, "skill/common/escapebackstep.skl") {
			return 0, fmt.Errorf("missing 567 backstep catalog for job %d", job)
		}
		cost, err := p.SkillLearningCost(170, 0, 1, 0, 115, 0, map[uint16]byte{169: 1})
		if err != nil || cost != 0 {
			return 0, fmt.Errorf("unexpected 567 backstep rule for job %d", p.ID)
		}
	}
	result, err := s.db.ExecContext(ctx, `UPDATE learned_skills SET spent=0
 WHERE source=? AND tree IN (0,1) AND skill=170 AND level=1 AND spent=50
 AND character_id IN (SELECT id FROM characters WHERE account='local-stage1' AND profession BETWEEN 0 AND 17)`, c.Source.Checksum)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
