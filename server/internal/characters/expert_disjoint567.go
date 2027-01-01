package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"reflect"
)

type ExpertDisjointCommit567 struct {
	Before                catalog.ExpertInitial
	Experience, Endurance uint32
	QuestSource           string
}

func applyExpertDisjoint567(ctx context.Context, tx *sql.Tx, role int64, v ExpertDisjointCommit567) error {
	var raw, source string
	var level, kind byte
	if err := tx.QueryRowContext(ctx, `SELECT c.level,e.kind,e.state,e.source FROM characters c JOIN expert_job_v121 e ON e.character_id=c.id WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&level, &kind, &raw, &source); err != nil {
		return err
	}
	var actual catalog.ExpertInitial
	if err := json.Unmarshal([]byte(raw), &actual); err != nil {
		return err
	}
	if kind != 3 || actual.Type != 3 || !reflect.DeepEqual(actual, v.Before) || v.Endurance == 0 || v.Endurance > actual.Endurance {
		return fmt.Errorf("personal machine state changed or endurance insufficient")
	}
	actual.Endurance -= v.Endurance
	actual = catalog.AddExpertExperience567(actual, level, v.Experience)
	b, err := json.Marshal(actual)
	if err != nil {
		return err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE expert_job_v121 SET state=? WHERE character_id=? AND kind=3 AND state=?`, string(b), role, raw); err != nil {
		return err
	}
	// Personal machine operation, not NPC disjoint or client claimed progress.
	if v.QuestSource != "" && source == v.QuestSource {
		if _, err = tx.ExecContext(ctx, `UPDATE quests SET remaining=0 WHERE character_id=? AND quest_id=10021 AND source=? AND status='accepted' AND remaining>0 AND EXISTS(SELECT 1 FROM quests p WHERE p.character_id=quests.character_id AND p.source=quests.source AND p.quest_id=10020 AND p.status='completed')`, role, v.QuestSource); err != nil {
			return err
		}
	}
	return nil
}
