package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
)

// Keep the creation preset unchanged. Only CN display fields combine both
// values. Skill and quest predicates continue to use the raw growth index.
func (r Role) PackedGrowth() byte {
	return r.Growth&0x0f | r.Awakening<<4
}

type awakeningRefusal string

func (r awakeningRefusal) Error() string { return string(r) }

func AwakeningNotice(err error) string {
	var why awakeningRefusal
	if errors.As(err, &why) {
		return string(why)
	}
	return "暂时无法保存觉醒进度，请重新选择角色后再试。"
}

// In the CN story data the quest carrying the marker replaces the old
// per-branch quests listed inside it. Those old quest IDs need no grants.
func firstAwakeningQuest(q catalog.QuestDefinition, job string, growth byte) bool {
	if len(q.Jobs) > 0 && !slices.Contains(q.Jobs, "[all]") && !slices.Contains(q.Jobs, job) {
		return false
	}
	for _, v := range q.GrowTypes {
		if v != -1 && v != int32(growth) {
			return false
		}
	}
	cells := q.Script.Cells
	for i, c := range cells {
		if c.Type == 3 && c.Text == "[deprecated awakening quest]" {
			return i+1 < len(cells) && cells[i+1].Text != "[/deprecated awakening quest]"
		}
	}
	return false
}

func hasFirstAwakeningQuest(ctx context.Context, tx *sql.Tx, r Role, job string, qc *catalog.QuestCatalog) (bool, error) {
	for id, q := range qc.Quests {
		if id == 0 || q.ID != id || !firstAwakeningQuest(q, job, r.Growth) {
			continue
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM quests
            WHERE character_id=? AND quest_id=? AND source=? AND status='completed' AND remaining=0)`,
			r.ID, id, qc.Source.Checksum).Scan(&ok); err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// Awaken commits exactly one CN stage. Replayed commands return the actual
// stage so a stale client can be refreshed without downgrading the character.
func (s *Store) Awaken(ctx context.Context, role int64, target byte, starter *catalog.Starter, qc *catalog.QuestCatalog) (Role, error) {
	if role <= 0 || target < 1 || target > 3 {
		return Role{}, awakeningRefusal("无效的角色或觉醒阶段。")
	}
	if starter == nil || qc == nil || starter.Source.Checksum == "" || starter.Source.Checksum != qc.Source.Checksum {
		return Role{}, awakeningRefusal("觉醒资料与任务目录不匹配。")
	}
	if target == 3 {
		if err := s.OpenLearnedSkills(ctx); err != nil {
			return Role{}, err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Role{}, err
	}
	defer tx.Rollback()
	r, err := scanRosterRole(tx.QueryRowContext(ctx, rosterSelect+" AND c.id=?", role))
	if err != nil {
		return Role{}, err
	}
	p, err := starter.Profession(r.Profession)
	if err != nil || !p.SupportsAwakening(r.Growth, target) {
		return Role{}, awakeningRefusal("当前职业分支不支持该阶段觉醒，请先确认转职。")
	}
	if target <= r.Awakening {
		return r, nil
	}
	if target != r.Awakening+1 {
		return Role{}, awakeningRefusal("请先完成上一阶段觉醒。")
	}
	// CN115 deploy/config/server.json, skillAwakeningLevels.
	minimum := [...]byte{50, 75, 100}[target-1]
	if r.Level < minimum {
		return Role{}, awakeningRefusal(fmt.Sprintf("当前觉醒阶段需要达到%d级。", minimum))
	}
	var complete bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tutorial_progress
        WHERE character_id=? AND source=? AND complete=1)`, role, starter.Source.Checksum).Scan(&complete); err != nil {
		return Role{}, err
	}
	if !complete {
		return Role{}, awakeningRefusal("请先完成新手教程。")
	}
	if target == 1 {
		ok, err := hasFirstAwakeningQuest(ctx, tx, r, p.Job, qc)
		if err != nil {
			return Role{}, err
		}
		if !ok {
			return Role{}, awakeningRefusal("请先完成50级觉醒前置主线任务。")
		}
	}
	// Some skills are only sold between the second and third awakening.
	// SP is computed from learned_skills, so retiring the purchase returns
	// exactly the recorded cost to the shared pool in the same transaction.
	if target == 3 {
		for id := range p.SkillDefinitions {
			if !p.RetiredAwakeningSkill(id, r.Growth, r.Awakening, target) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM learned_skills
				WHERE character_id=? AND source=? AND skill=? AND tree IN (0,1) AND level>0 AND spent>0`,
				role, starter.Source.Checksum, id); err != nil {
				return Role{}, err
			}
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE characters SET awakening=? WHERE id=? AND account='local-stage1' AND awakening=?`, target, r.ID, r.Awakening)
	if err != nil {
		return Role{}, err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return Role{}, fmt.Errorf("awakening not updated: rows=%d err=%v", n, e)
	}
	if err = tx.Commit(); err != nil {
		return Role{}, err
	}
	r.Awakening = target
	return r, nil
}
