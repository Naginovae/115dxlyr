package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"errors"
	"fmt"
)

// Exact55 144f9af30 maps current expansion level 0/1/2 to these PVF IDs.
// NOTI13 14572d838 shifts its u16 header right three bits for the UI level.
var inventoryUpgradeTickets55 = [3]uint32{2660296, 2660297, 2683675}

var ErrInventoryExpansion = errors.New("物品栏扩展失败")

func IsFixedInventoryTicket(template uint32) bool {
	for _, id := range inventoryUpgradeTickets55 {
		if template == id {
			return true
		}
	}
	return false
}

func IsInventoryTicket(template uint32, tickets *catalog.UpgradeTicketCatalog) bool {
	if IsFixedInventoryTicket(template) {
		return true
	}
	// These legacy next-tier items predate the [upgrade inventory] action.
	switch template {
	case 8251, 2660298, 10005280, 10008054:
		return true
	}
	def, ok := tickets.StackableDef(template)
	return ok && catalog.InventoryTicket(def)
}

func upgradeInventoryPurchase(ctx context.Context, tx *sql.Tx, role int64, template, count uint32) (uint16, error) {
	if count != 1 || !IsFixedInventoryTicket(template) {
		return 0, fmt.Errorf("%w，每次只能购买一张当前阶段的扩展券", ErrInventoryExpansion)
	}
	return advanceInventory(ctx, tx, role, template)
}

func advanceInventory(ctx context.Context, tx *sql.Tx, role int64, template uint32) (uint16, error) {
	level, err := inventoryTier(ctx, tx, role)
	if err != nil {
		return 0, err
	}
	if level >= uint16(len(inventoryUpgradeTickets55)) {
		return level, fmt.Errorf("%w，物品栏已达到56格上限", ErrInventoryExpansion)
	}
	if IsFixedInventoryTicket(template) && template != inventoryUpgradeTickets55[level] {
		return level, fmt.Errorf("%w，当前需要第%d阶段扩展券", ErrInventoryExpansion, level+1)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO inventory_expansion_v110(character_id,level) VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET level=excluded.level`, role, level+1)
	return level + 1, err
}

func (s *Store) OpenInventoryUpgrade(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS inventory_expansion_v110(character_id INTEGER PRIMARY KEY,level INTEGER NOT NULL CHECK(level BETWEEN 0 AND 3))`)
	return e
}
func (s *Store) InventoryExpansion(ctx context.Context, role int64) (uint16, error) {
	return inventoryTier(ctx, s.db, role)
}

// Page bases are fixed at 9,65,121,177,233, regardless of the unlocked rows.
// Earlier servers allocated up to all 56 slots even at level 0. Keep occupied
// legacy rows visible without relocating items or writing a free upgrade.
func inventoryTier(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, role int64) (uint16, error) {
	var level uint16
	e := q.QueryRowContext(ctx, `
		SELECT max(coalesce((SELECT level FROM inventory_expansion_v110 WHERE character_id=?1),0),
		           coalesce((max((slot-9)%56)-24)/8,0))
		FROM (SELECT slot FROM items WHERE character_id=?1 AND space=0 AND slot BETWEEN 9 AND 288
		      UNION ALL SELECT slot FROM stackable_items WHERE character_id=?1 AND slot BETWEEN 9 AND 288)`, role).Scan(&level)
	return level, e
}

func inventorySlotLocked(slot, level uint16) bool {
	return slot >= 9 && slot <= 288 && (slot-9)%56 >= 32+8*level
}

func checkInventoryDestination(ctx context.Context, tx *sql.Tx, role int64, slot uint16) error {
	if IsSharedSlotCN(slot) {
		return fmt.Errorf("reserved material slot %d", slot)
	}
	if !inventorySlotLocked(slot, 0) {
		return nil
	}
	level, err := inventoryTier(ctx, tx, role)
	if err != nil {
		return err
	}
	if inventorySlotLocked(slot, level) {
		return fmt.Errorf("物品栏格位尚未解锁")
	}
	return nil
}

func (s *Store) UpgradeInventory(ctx context.Context, role int64, slot uint16) (Item, uint16, error) {
	return s.UseInventoryTicket(ctx, Role{ID: role}, slot, 0, nil, "")
}

// UseInventoryTicket resolves the ticket from the same transaction that
// consumes it. CMD44 additionally supplies a claimed template, CMD422 does not.
func (s *Store) UseInventoryTicket(ctx context.Context, r Role, slot uint16, expected uint32, tickets *catalog.UpgradeTicketCatalog, job string) (Item, uint16, error) {
	role := r.ID
	out := Item{Slot: slot}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, 0, e
	}
	defer tx.Rollback()
	if e = tx.QueryRowContext(ctx, `SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?`, role, slot).Scan(&out.Template, &out.Quantity); e != nil {
		if e == sql.ErrNoRows {
			return out, 0, fmt.Errorf("背包中没有对应扩展券，请先将扩展券放入背包")
		}
		return out, 0, e
	}
	if out.Quantity == 0 || expected != 0 && expected != out.Template || !IsInventoryTicket(out.Template, tickets) {
		return out, 0, fmt.Errorf("指定格位中没有对应的物品栏扩展券")
	}
	if def, ok := tickets.StackableDef(out.Template); ok {
		if err := catalog.CheckInventoryTicket(def, r.Level, r.Growth, job); err != nil {
			return out, 0, err
		}
	}
	level, e := advanceInventory(ctx, tx, role, out.Template)
	if e != nil {
		return out, level, e
	}
	out.Quantity--
	if out.Quantity == 0 {
		_, e = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=?`, role, slot)
	} else {
		_, e = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=?`, out.Quantity, role, slot)
	}
	if e != nil {
		return out, level, e
	}
	return out, level, tx.Commit()
}
