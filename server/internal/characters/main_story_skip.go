package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"dnflocal/internal/catalog"
)

// PreviewMainStory has no side effects. The applying transaction always
// recomputes the plan from its own current character and quest snapshot.
func (s *Store) PreviewMainStory(ctx context.Context, role int64, starter *catalog.Starter, qc *catalog.QuestCatalog) ([]uint16, error) {
	return s.mainStory(ctx, role, starter, qc, false)
}

// SkipMainStory records no-reward completion receipts. A subsequent ordinary
// FinishQuest retry returns the existing zero receipt before charging materials
// or applying any XP, items, profession changes, or currency.
func (s *Store) SkipMainStory(ctx context.Context, role int64, starter *catalog.Starter, qc *catalog.QuestCatalog) ([]uint16, error) {
	return s.mainStory(ctx, role, starter, qc, true)
}

func (s *Store) mainStory(ctx context.Context, role int64, starter *catalog.Starter, qc *catalog.QuestCatalog, apply bool) ([]uint16, error) {
	if role <= 0 || starter == nil || qc == nil || qc.Source.Checksum == "" || qc.Source.Checksum != starter.Source.Checksum || len(qc.Quests) == 0 {
		return nil, fmt.Errorf("主线任务数据与角色目录不匹配")
	}
	source := qc.Source.Checksum
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !apply})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var profession, level byte
	var options []byte
	var xp uint64
	var complete bool
	err = tx.QueryRowContext(ctx, `SELECT c.profession,c.level,c.options,coalesce(x.total,0),
		EXISTS(SELECT 1 FROM tutorial_progress t WHERE t.character_id=c.id AND t.complete=1 AND t.source=?)
		FROM characters c LEFT JOIN experience x ON x.character_id=c.id
		WHERE c.id=? AND c.account<>'' AND c.account NOT LIKE 'deleted:%'`, source, role).Scan(&profession, &level, &options, &xp, &complete)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("主线角色不存在")
	}
	if err != nil {
		return nil, err
	}
	if level < 2 || !complete {
		return nil, fmt.Errorf("请先完成新手教程并达到 2 级")
	}
	if CharacterMode(options) != CharacterModeOrdinary {
		return nil, fmt.Errorf("仅普通模式角色可一键完成主线")
	}
	p, err := starter.Profession(profession)
	if err != nil {
		return nil, err
	}
	if p.Job == "" {
		return nil, fmt.Errorf("缺少主线职业信息")
	}
	rows, err := tx.QueryContext(ctx, `SELECT quest_id,status,source FROM quests WHERE character_id=?`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := map[uint32]string{}
	for rows.Next() {
		var id uint32
		var status, src string
		if err := rows.Scan(&id, &status, &src); err != nil {
			return nil, err
		}
		if src != source {
			return nil, fmt.Errorf("任务 %d 与当前目录来源不一致", id)
		}
		states[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := catalog.MainStorySkipPlan(qc, level, p.Job, CreationGrowth(options), states)
	if !apply || len(ids) == 0 {
		return ids, nil
	}
	mark, err := tx.PrepareContext(ctx, `INSERT INTO quests(character_id,quest_id,source,status,remaining)
		VALUES(?,?,?,'completed',0)
		ON CONFLICT(character_id,quest_id) DO UPDATE SET status='completed',remaining=0
		WHERE quests.source=excluded.source AND quests.status IN ('accepted','abandoned')`)
	if err != nil {
		return nil, err
	}
	defer mark.Close()
	receipt, err := tx.PrepareContext(ctx, `INSERT INTO quest_receipts(character_id,quest_id,source,receipt) VALUES(?,?,?,?)`)
	if err != nil {
		return nil, err
	}
	defer receipt.Close()
	for _, id := range ids {
		res, err := mark.ExecContext(ctx, role, id, source)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, fmt.Errorf("主线任务 %d 状态已变更", id)
		}
		b, err := json.Marshal(struct {
			QuestReceipt
			MainStorySkip bool `json:"main_story_skip"`
		}{QuestReceipt{Quest: id, Total: xp, Level: level}, true})
		if err != nil {
			return nil, err
		}
		if _, err = receipt.ExecContext(ctx, role, id, source, string(b)); err != nil {
			return nil, fmt.Errorf("主线任务 %d 结算记录冲突，已取消本次操作: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}
