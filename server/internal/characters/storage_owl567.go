package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

// Native owl use does not consume any quantity. The original C# records
// shared cooldown group 70 even though it is an unlimited waste item.
func (s *Store) UseStorageOwl567(ctx context.Context, role int64, slot uint16, rule catalog.StorageOwlRule567, now time.Time) (Item, error) {
	if role <= 0 || (rule.Template != catalog.StorageOwl567 && rule.Template != catalog.StorageOwlNew567) || rule.MinimumLevel != 1 || rule.Group != 70 || rule.CooldownMS != 3000 || !compatibleBagSlot(catalog.Item{Kind: "[unlimited waste]", Stackable: true}, slot) {
		return Item{}, fmt.Errorf("invalid storage owl use")
	}
	if e := s.OpenUpgradePotionState(ctx); e != nil {
		return Item{}, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Item{}, e
	}
	defer tx.Rollback()
	var lv uint32
	if e = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&lv); e != nil {
		return Item{}, e
	}
	if lv < rule.MinimumLevel {
		return Item{}, fmt.Errorf("owl level restriction")
	}
	it := Item{Space: 0, Slot: slot, Template: rule.Template}
	if e = tx.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0`, role, slot, rule.Template).Scan(&it.Quantity); e != nil {
		return Item{}, e
	}
	ms := now.UnixMilli()
	res, e := tx.ExecContext(ctx, `INSERT INTO character_item_cooldown(character_id,cooldown_key,until_ms) VALUES(?,?,?) ON CONFLICT(character_id,cooldown_key) DO UPDATE SET until_ms=excluded.until_ms WHERE until_ms<=?`, role, "group:70", ms+3000, ms)
	if e != nil {
		return Item{}, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return Item{}, e
	}
	if n != 1 {
		return Item{}, ErrMedicineCooldown
	}
	return it, tx.Commit()
}
