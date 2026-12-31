package characters

import (
	"context"
	"database/sql"
	"fmt"
)

// Exact55 146d86910 initializes 14e58eff0 (17 rows, stride16). These are
// EXE capacities, not invented PVF values. 146463e40 sends CMD400 with the
// bag slot of 2660237: safe_next_upgradekit.stk, [upgrade cargo].
var vaultCapacities55 = [...]uint16{8, 24, 40, 56, 72, 88, 104, 120, 136, 152, 168, 184, 200, 216, 232, 248, 264}

// The shop's two personal cargo tables contain a fixed item per tier. The
// second starts at 40, with 24 already available once the first is full.
var firstVaultKits = [...]uint32{50, 57, 58, 59, 60, 61, 62, 2660235, 2660236, 10098631, 10098632, 10098633, 10304724, 10304725, 10304726, 10304727}

type vaultUpgrade struct {
	space     byte
	target    uint16
	commodity uint32
}

func (s *Store) vaultKit(id uint32) vaultUpgrade {
	if id == 0 {
		return vaultUpgrade{}
	}
	for i, item := range firstVaultKits {
		if id == item {
			return vaultUpgrade{space: VaultSpace, target: vaultCapacities55[i+1]}
		}
	}
	if id >= 10333160 && id <= 10333174 {
		return vaultUpgrade{space: SecondVaultSpace, target: vaultCapacities55[2+id-10333160]}
	}
	if s.vaultRules != nil {
		for _, t := range s.vaultRules.Tiers {
			if t.Template == id && t.Commodity != 0 {
				return vaultUpgrade{space: AccountVaultSpace, target: t.Slots, commodity: t.Commodity}
			}
		}
	}
	switch id {
	case 110, 490000463:
		return vaultUpgrade{space: VaultSpace, target: 40}
	case 415, 10334926:
		return vaultUpgrade{space: VaultSpace, target: 56}
	case 68:
		return vaultUpgrade{space: VaultSpace, target: 72}
	case 10332501:
		return vaultUpgrade{space: VaultSpace, target: 88}
	case 490709687:
		return vaultUpgrade{space: VaultSpace, target: 104}
	case 490705297:
		return vaultUpgrade{space: VaultSpace, target: 120}
	case 2660237:
		return vaultUpgrade{space: VaultSpace}
	}
	return vaultUpgrade{}
}

func (s *Store) IsVaultProduct(commodity, id uint32) bool {
	if s.vaultKit(id).target != 0 {
		return true
	}
	if s.vaultRules != nil {
		for _, t := range s.vaultRules.Tiers {
			if commodity != 0 && commodity == t.Commodity {
				return true
			}
		}
	}
	return false
}

func (s *Store) vaultTicket(id uint32) vaultUpgrade {
	u := s.vaultKit(id)
	if u.space == 0 && s.vaultScripts != nil {
		switch s.vaultScripts.VaultTicketAction(id) {
		case "[upgrade cargo]":
			u.space = VaultSpace
		case "[upgrade second cargo]":
			u.space = SecondVaultSpace
		case "[upgrade account cargo]":
			u.space = AccountVaultSpace
		}
	}
	return u
}

func (s *Store) IsVaultTicket(id uint32) bool { return id > 0 && s.vaultTicket(id).space != 0 }

func (s *Store) applyVaultUpgrade(ctx context.Context, tx *sql.Tx, role int64, u vaultUpgrade, purchase bool) (uint16, error) {
	if u.space == AccountVaultSpace {
		return s.upgradeAccountVault(ctx, tx, role, false, u.commodity, u.target == 0 && !purchase)
	}
	if u.space != VaultSpace && u.space != SecondVaultSpace {
		return 0, fmt.Errorf("此道具不能升级金库")
	}
	if u.space == SecondVaultSpace {
		first, e := s.vaultSlots(ctx, tx, role)
		if e != nil {
			return 0, e
		}
		if first != 264 {
			return 0, fmt.Errorf("请先将金库1升级到264格")
		}
	}
	v, e := s.vaultAddress(ctx, tx, role, u.space)
	if e != nil {
		return 0, e
	}
	if v.slots < 8 || v.slots >= 264 || (v.slots-8)%16 != 0 {
		return 0, fmt.Errorf("当前金库已到容量上限或档位不正确")
	}
	next := v.slots + 16
	if u.target != 0 {
		if u.target <= v.slots || purchase && u.target != next {
			return 0, fmt.Errorf("请按金库下一档升级，当前为%d格", v.slots)
		}
		next = u.target
	}
	table := "character_vaults"
	if u.space == SecondVaultSpace {
		table = "second_vaults"
	}
	res, e := tx.ExecContext(ctx, "UPDATE "+table+" SET slots=? WHERE character_id=? AND slots=?", next, role, v.slots)
	if e != nil {
		return 0, e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return 0, fmt.Errorf("金库容量发生变化，请重试")
	}
	return next, nil
}

func (s *Store) purchaseVault(ctx context.Context, tx *sql.Tx, role int64, def ItemPlacement, count uint32) (Item, error) {
	u := s.vaultKit(def.Template)
	if !def.Stackable || count != 1 || u.target == 0 || u.commodity != 0 && u.commodity != def.VaultCommodity {
		return Item{}, fmt.Errorf("金库升级只能购买适用的下一档，且每次限1件")
	}
	if e := s.ensureVaultTables(ctx, tx); e != nil {
		return Item{}, e
	}
	if _, e := s.applyVaultUpgrade(ctx, tx, role, u, true); e != nil {
		return Item{}, e
	}
	return Item{Space: u.space, Template: def.Template, Quantity: 1}, nil
}

// UpgradeVault is the legacy one-slot C400 interface.
func (s *Store) UpgradeVault(ctx context.Context, role int64, slot uint16) (Item, uint16, error) {
	i, _, capacity, e := s.UseVaultTicket(ctx, role, slot, 0, false)
	return i, capacity, e
}

// UseVaultTicket resolves the actual stack in the same transaction as the
// upgrade. A generic account action cannot spend a personal or fixed kit.
func (s *Store) UseVaultTicket(ctx context.Context, role int64, slot uint16, expected uint32, accountAction bool) (Item, byte, uint16, error) {
	var item Item
	if role <= 0 {
		return item, 0, 0, fmt.Errorf("请选择角色后再扩充金库")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return item, 0, 0, e
	}
	defer tx.Rollback()
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return item, 0, 0, e
	}
	var id uint32
	var level byte
	e = tx.QueryRowContext(ctx, "SELECT b.template,c.level FROM stackable_items b JOIN characters c ON c.id=b.character_id WHERE b.character_id=? AND b.slot=? AND b.quantity>0", role, slot).Scan(&id, &level)
	if e == sql.ErrNoRows || e == nil && expected != 0 && id != expected {
		return item, 0, 0, fmt.Errorf("未找到对应的金库升级工具")
	}
	if e != nil {
		return item, 0, 0, e
	}
	u := s.vaultTicket(id)
	if u.space == 0 || accountAction && (u.space != AccountVaultSpace || u.target != 0) {
		return item, 0, 0, fmt.Errorf("此道具不能用于本次金库升级")
	}
	if s.vaultScripts != nil {
		if e = s.vaultScripts.CheckVaultTicket(id, level); e != nil {
			return item, 0, 0, e
		}
	}
	n, e := s.applyVaultUpgrade(ctx, tx, role, u, false)
	if e != nil {
		return item, 0, 0, e
	}
	item, e = consumeMedicine(ctx, tx, role, slot, id)
	if e != nil {
		return item, 0, 0, e
	}
	return item, u.space, n, tx.Commit()
}
