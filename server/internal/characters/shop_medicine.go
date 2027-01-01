package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

// Both recovery and fatigue potions are stackables, including when dragged
// to the quickbar. Check ownership and the current slot in the same transaction
// as the effect or cooldown, even when the wire request only supplied a slot.
func consumeMedicine(ctx context.Context, tx *sql.Tx, role int64, slot uint16, template uint32) (Item, error) {
	if template == 0 || !compatibleBagSlot(catalog.Item{Kind: "[waste]", Stackable: true}, slot) {
		return Item{}, fmt.Errorf("invalid medicine slot or template")
	}
	item := Item{Slot: slot, Template: template}
	if err := tx.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0`, role, slot, template).Scan(&item.Quantity); err != nil {
		return Item{}, err
	}
	item.Quantity--
	var err error
	if item.Quantity == 0 {
		_, err = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?`, role, slot, template)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?`, item.Quantity, role, slot, template)
	}
	return item, err
}

// The CN client applies the HP/MP or stat change after the CMD44 success.
// Only the inventory and the script's shared cooldown live on the server.
func (s *Store) UseShopMedicine(ctx context.Context, role int64, slot uint16, rule catalog.ShopMedicine, now time.Time, use ...NightmareRecoveryUse) (Item, error) {
	// Mana juice is explicitly cooldown-free. Danjin's non-refreshable
	// timer lives on the channel session and expires on character change.
	untimed := rule.Template == catalog.ManaJuice && rule.RecoveryEffect == 1119 ||
		rule.Template == catalog.DanjinSpeed && rule.TownSpeedPercent == 20 && rule.TownSpeedSeconds == 300
	if rule.Template == 0 || !untimed && (rule.CooldownMS == 0 || rule.Group == 0) || untimed && (rule.CooldownMS != 0 || rule.Group != 0) {
		return Item{}, fmt.Errorf("invalid shop medicine")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	var level uint32
	if err := tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&level); err != nil {
		return Item{}, err
	}
	if level < rule.MinimumLevel {
		return Item{}, fmt.Errorf("medicine level too low")
	}
	if !untimed {
		ms := now.UnixMilli()
		res, err := tx.ExecContext(ctx, `INSERT INTO character_item_cooldown(character_id,cooldown_key,until_ms) VALUES(?,?,?)
		ON CONFLICT(character_id,cooldown_key) DO UPDATE SET until_ms=excluded.until_ms WHERE until_ms<=?`,
			role, fmt.Sprintf("group:%d", rule.Group), ms+int64(rule.CooldownMS), ms)
		if err != nil {
			return Item{}, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return Item{}, err
		} else if n != 1 {
			return Item{}, ErrMedicineCooldown
		}
	}
	item, err := consumeMedicine(ctx, tx, role, slot, rule.Template)
	if err != nil {
		return Item{}, err
	}
	if err = recordNightmareRecovery(ctx, tx, role, use); err != nil {
		return Item{}, err
	}
	return item, tx.Commit()
}
