package characters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type DungeonEntryMaterial struct {
	Template uint32
	Name     string
}

// Each cost must be paid in full. Alternatives are interchangeable units in
// script priority order, with the base material last.
type DungeonEntryCost struct {
	Amount       uint32
	Alternatives []DungeonEntryMaterial
	// Any currently valid reusable pass waives this cost. The caller resolves
	// eligibility from the script and expiry policy, the transaction checks
	// that the character still carries the pass.
	RetainedPasses []uint32
}

type DungeonEntryReceipt struct {
	Used, Limit, Spent uint16
	Charged            bool
	Items              []Item // final states of changed slots, zero quantity clears a slot
}

// DungeonEntryDenied is safe to display to the player. Storage and rule
// errors are returned separately.
type DungeonEntryDenied struct {
	Message string
}

func (e *DungeonEntryDenied) Error() string { return e.Message }

// ChargeDungeonEntry commits the run marker, materials and fatigue together.
// A retry returns current fatigue without replaying stale inventory updates.
// A positive fatigue cost accepts the last point and spends at most the
// requested amount. A zero cost has no fatigue requirement.
func (s *Store) ChargeDungeonEntry(ctx context.Context, role int64, run string, fatigue uint16, costs []DungeonEntryCost) (DungeonEntryReceipt, error) {
	return s.chargeDungeonEntry(ctx, role, run, fatigue, costs, nil)
}

func (s *Store) chargeDungeonEntry(ctx context.Context, role int64, run string, fatigue uint16, costs []DungeonEntryCost, legion *LegionAdmission) (DungeonEntryReceipt, error) {
	var out DungeonEntryReceipt
	if role <= 0 || run == "" {
		return out, fmt.Errorf("invalid dungeon entry identity")
	}
	if err := s.RefreshDailyFatigue(ctx, time.Now()); err != nil {
		return out, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS fatigue_events(event_key TEXT PRIMARY KEY,character_id INTEGER NOT NULL,amount INTEGER NOT NULL)`); err != nil {
		return out, err
	}
	// Take the write lock before reading balances, including on material-only
	// runs. Rollback releases this reservation if any later step is refused.
	key := fmt.Sprintf("dungeon-entry:%d:%s", role, run)
	res, err := tx.ExecContext(ctx, `INSERT INTO fatigue_events(event_key,character_id,amount) VALUES(?,?,0) ON CONFLICT(event_key) DO NOTHING`, key, role)
	if err != nil {
		return out, err
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT fatigue_used,fatigue FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&out.Used, &out.Limit); err != nil {
		return out, err
	}
	if inserted == 0 {
		return out, nil
	}
	if legion != nil {
		if err := legion.reserve(ctx, tx, role, run); err != nil {
			return out, err
		}
	}
	if fatigue > 0 && out.Used >= out.Limit {
		return out, &DungeonEntryDenied{Message: "疲劳值不足，入场至少需要 1 点，当前还缺 1 点。"}
	}
	if len(costs) != 0 {
		items, err := planDungeonMaterials(ctx, tx, role, costs, true)
		if err != nil {
			return out, err
		}
		out.Items = items
	}
	if fatigue > 0 {
		out.Spent = min(fatigue, out.Limit-out.Used)
		out.Used += out.Spent
		if _, err = tx.ExecContext(ctx, `UPDATE characters SET fatigue_used=? WHERE id=?`, out.Used, role); err != nil {
			return DungeonEntryReceipt{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE fatigue_events SET amount=? WHERE event_key=?`, out.Spent, key); err != nil {
			return DungeonEntryReceipt{}, err
		}
		if err = s.grantCreatureExperienceTx(ctx, tx, role, out.Spent); err != nil {
			return DungeonEntryReceipt{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return DungeonEntryReceipt{}, err
	}
	out.Charged = true
	return out, nil
}

// CheckDungeonEntry previews the same costs as the actual transaction.
// Closing the card panel must not reserve a run or consume any materials.
func (s *Store) CheckDungeonEntry(ctx context.Context, role int64, fatigue uint16, costs []DungeonEntryCost) error {
	if err := s.RefreshDailyFatigue(ctx, time.Now()); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var used, limit uint16
	if err := tx.QueryRowContext(ctx, "SELECT fatigue_used,fatigue FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&used, &limit); err != nil {
		return err
	}
	if fatigue > 0 && used >= limit {
		return &DungeonEntryDenied{Message: "疲劳值不足，入场至少需要 1 点，当前还缺 1 点。"}
	}
	_, err = planDungeonMaterials(ctx, tx, role, costs, false)
	return err
}

func planDungeonMaterials(ctx context.Context, tx *sql.Tx, role int64, costs []DungeonEntryCost, apply bool) ([]Item, error) {
	// Carried items plus the current account's CN balances, never vaults.
	rows, err := tx.QueryContext(ctx, `SELECT slot,template,quantity FROM carried_stacks_cn WHERE character_id=? AND quantity>0 ORDER BY slot`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type stack struct {
		Item
		before uint32
	}
	var stacks []stack
	byTemplate := make(map[uint32][]int)
	for rows.Next() {
		var st stack
		if err = rows.Scan(&st.Slot, &st.Template, &st.Quantity); err != nil {
			return nil, err
		}
		st.before = st.Quantity
		byTemplate[st.Template] = append(byTemplate[st.Template], len(stacks))
		stacks = append(stacks, st)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var missing []string
	for _, cost := range costs {
		if cost.Amount == 0 || len(cost.Alternatives) == 0 {
			return nil, fmt.Errorf("invalid dungeon entry cost")
		}
		left := cost.Amount
		for _, pass := range cost.RetainedPasses {
			if pass == 0 {
				return nil, fmt.Errorf("invalid dungeon entry pass")
			}
			for _, i := range byTemplate[pass] {
				if stacks[i].Quantity > 0 {
					left = 0
					break
				}
			}
		}
		for _, material := range cost.Alternatives {
			if material.Template == 0 {
				return nil, fmt.Errorf("invalid dungeon entry material")
			}
			for _, i := range byTemplate[material.Template] {
				if left == 0 {
					break
				}
				take := min(stacks[i].Quantity, left)
				stacks[i].Quantity -= take
				left -= take
			}
		}
		if left != 0 {
			base := cost.Alternatives[len(cost.Alternatives)-1]
			name := base.Name
			if name == "" {
				name = "材料"
			}
			missing = append(missing, fmt.Sprintf("%s（ID %d）还缺 %d 个（需要 %d 个，已有 %d 个）", name, base.Template, left, cost.Amount, cost.Amount-left))
		}
	}
	if len(missing) != 0 {
		return nil, &DungeonEntryDenied{Message: "入场材料不足，" + strings.Join(missing, "，") + "。"}
	}
	if !apply {
		return nil, nil
	}
	var changed []Item
	for _, st := range stacks {
		if st.Quantity == st.before {
			continue
		}
		if IsSharedSlotCN(st.Slot) {
			item, e := debitSharedCN(ctx, tx, role, st.Slot, st.Template, st.before-st.Quantity)
			if e != nil {
				return nil, e
			}
			changed = append(changed, item)
			continue
		}
		var res sql.Result
		if st.Quantity == 0 {
			res, err = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=?`, role, st.Slot, st.Template, st.before)
		} else {
			res, err = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=? AND quantity=?`, st.Quantity, role, st.Slot, st.Template, st.before)
		}
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n != 1 {
			return nil, fmt.Errorf("dungeon entry material changed in slot %d", st.Slot)
		}
		changed = append(changed, st.Item)
	}
	return changed, nil
}
