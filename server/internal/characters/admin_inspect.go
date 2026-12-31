package characters

import (
	"context"
	"database/sql"
	"fmt"
)

// AdminInspection is a single point-in-time view of the character's live
// inventory and quest progress. Only the fields needed by the GM are read.
type AdminInspection struct {
	Items     []Item
	Active    []QuestState
	Completed int
}

func (s *Store) AdminInspect(ctx context.Context, role int64, source string) (AdminInspection, error) {
	var out AdminInspection
	if role <= 0 || source == "" {
		return out, fmt.Errorf("请选择有效角色和数据来源")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM characters
		WHERE id=? AND account NOT LIKE 'deleted:%')`, role).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		return out, fmt.Errorf("找不到角色，请刷新角色列表")
	}

	rows, err := tx.QueryContext(ctx, `SELECT i.id,i.space,i.slot,i.template,i.durability,1,g.state
		FROM items i LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id
		WHERE i.character_id=?
		UNION ALL SELECT 0,0,slot,template,0,quantity,NULL FROM carried_stacks_cn
		WHERE character_id=? ORDER BY 2,3`, role, role)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Item
		if err = rows.Scan(&item.ID, &item.Space, &item.Slot, &item.Template, &item.Durability, &item.Quantity, &item.State); err != nil {
			return out, err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}

	// The source recorded at character creation identifies the creation
	// layout. The quest rows carry the actual game catalog checksum.
	quests, err := tx.QueryContext(ctx, `SELECT quest_id,status,remaining FROM quests
		WHERE character_id=? AND source=? AND status IN ('accepted','completed') ORDER BY quest_id`, role, source)
	if err != nil {
		return out, err
	}
	defer quests.Close()
	for quests.Next() {
		var q QuestState
		if err = quests.Scan(&q.ID, &q.Status, &q.Remaining); err != nil {
			return out, err
		}
		if q.Status == "completed" {
			out.Completed++
		} else {
			out.Active = append(out.Active, q)
		}
	}
	if err = quests.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
