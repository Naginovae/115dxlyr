package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
)

// The CN adventure guide sends C34 directly for read markers. Restrict
// this path to the exact rewardless, unconditional PVF shape. In particular
// it must never accept ordinary guide quests or story and event objectives.
func adventureGuideMarker(d catalog.QuestDefinition) bool {
	if d.ID == 0 || d.ID >= 40000 || d.Grade != "[adventure guide]" || d.Kind != "[no conditions]" ||
		d.JobChangeQuest != 0 || d.IsEvent || d.HasCreatureRequirement || d.HasExpertRequirement || d.ExposedByNPC == 0 ||
		len(d.Pending)+len(d.ObjectiveCells)+len(d.RewardCells)+len(d.Prerequisites)+len(d.PrerequisiteGroups)+len(d.CollisionQuests) != 0 ||
		!slices.Equal(d.Jobs, []string{"[all]"}) || !slices.Equal(d.GrowTypes, []int32{-1}) {
		return false
	}
	none := false
	for i, token := range d.Script.Cells {
		if token.Type != 3 {
			continue
		}
		switch token.Text {
		case "[grade]", "[job]", "[grow type]", "[level]", "[type]", "[name]", "[condition message]":
		case "[reward type]":
			if none || i+1 >= len(d.Script.Cells) || d.Script.Cells[i+1].Type != 6 ||
				d.Script.Cells[i+1].Text != "[none]" || i+2 < len(d.Script.Cells) && d.Script.Cells[i+2].Type != 3 {
				return false
			}
			none = true
		default:
			return false
		}
	}
	return none
}

// CompleteAdventureGuide saves only the client-confirmed marker, without
// taking up one of the thirty active slots or opening the reward pipeline.
func (s *Store) CompleteAdventureGuide(ctx context.Context, role int64, source string, d catalog.QuestDefinition) error {
	if role <= 0 || source == "" || !adventureGuideMarker(d) {
		return fmt.Errorf("unsupported adventure guide marker %d", d.ID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	receipt := QuestReceipt{Quest: uint16(d.ID)}
	var status, priorSource string
	var remaining uint32
	err = tx.QueryRowContext(ctx, `SELECT c.level, coalesce(x.total,0), coalesce(q.source,''), coalesce(q.status,''), coalesce(q.remaining,0)
		FROM characters c JOIN tutorial_progress t ON t.character_id=c.id AND t.source=? AND t.complete=1
		LEFT JOIN experience x ON x.character_id=c.id
		LEFT JOIN quests q ON q.character_id=c.id AND q.quest_id=?
		WHERE c.id=? AND c.account='local-stage1' AND c.level BETWEEN ? AND ?`,
		source, d.ID, role, d.MinimumLevel, d.MaximumLevel).Scan(&receipt.Level, &receipt.Total, &priorSource, &status, &remaining)
	if err == sql.ErrNoRows {
		return fmt.Errorf("adventure guide %d not available for this character", d.ID)
	}
	if err != nil {
		return err
	}
	if status != "" && priorSource != source || remaining != 0 {
		return fmt.Errorf("adventure guide state mismatch")
	}
	if status == "completed" {
		return nil
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO quests(character_id,quest_id,source,status,remaining) VALUES(?,?,?,'completed',0)
		ON CONFLICT(character_id,quest_id) DO UPDATE SET status='completed'
		WHERE quests.source=excluded.source AND quests.status IN ('accepted','abandoned') AND quests.remaining=0`, role, d.ID, source)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("adventure guide %d no longer available", d.ID)
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO quest_receipts(character_id,quest_id,source,receipt) VALUES(?,?,?,?)", role, d.ID, source, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}
