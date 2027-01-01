package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
)

const (
	SecondVaultSpace byte = 49
	// The CN mall starts with the 24 -> 40 product. The legacy 8 -> 24
	// commodity is absent. Only enable the 24-slot floor for the CN client.
	cnVaultFloor = 24
)

func IsVaultSpace(space byte) bool {
	return space == VaultSpace || space == SecondVaultSpace || space == AccountVaultSpace
}

func (s *Store) ConfigureVaultCN(rules catalog.CNVaultRules, scripts *catalog.UpgradeTicketCatalog) {
	s.vaultRules = &rules
	s.vaultScripts = scripts
}

func (s *Store) ConfigureMigratedVaultCN(rules *catalog.AccountVaultRules, lookup func(uint32) (catalog.Item, bool)) {
	s.nativeVaultRules, s.nativeVaultLookup = rules, lookup
}

type VaultPage struct {
	Space    byte
	Capacity uint16
	Gold     uint32
	Items    []Item
}

type vaultAddress struct {
	owner int64
	slots uint16
	gold  uint32
}

// Account inventory is stored under a stable negative owner. Character ids
// are positive. Deleting the depositing character cannot delete shared
// equipment, and a client can never supply an owner or account id.
func (s *Store) vaultAddress(ctx context.Context, tx *sql.Tx, role int64, space byte) (vaultAddress, error) {
	if role <= 0 {
		return vaultAddress{}, fmt.Errorf("金库角色无效")
	}
	var v vaultAddress
	v.owner = role
	switch space {
	case 0:
		return v, nil
	case VaultSpace:
		slots, e := s.vaultSlots(ctx, tx, role)
		v.slots = slots
		return v, e
	case SecondVaultSpace:
		start := s.policy.InitialVaultSlots
		if s.vaultRules != nil {
			start = max(start, cnVaultFloor)
		}
		if _, e := tx.ExecContext(ctx, "INSERT OR IGNORE INTO second_vaults(character_id,slots) VALUES(?,?)", role, start); e != nil {
			return v, e
		}
		e := tx.QueryRowContext(ctx, "SELECT slots FROM second_vaults WHERE character_id=?", role).Scan(&v.slots)
		return v, e
	case AccountVaultSpace:
		if s.nativeVaultRules != nil {
			return v, fmt.Errorf("migrated account vault requires canonical handler")
		}
		account, e := accountForCera(ctx, tx, role)
		if e != nil {
			return v, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO cn_account_vaults(account) SELECT ? WHERE NOT EXISTS (SELECT 1 FROM cn_account_vaults WHERE account=?)", account, account); e != nil {
			return v, e
		}
		e = tx.QueryRowContext(ctx, "SELECT -id,slots,gold FROM cn_account_vaults WHERE account=?", account).Scan(&v.owner, &v.slots, &v.gold)
		if e == nil && v.owner >= 0 {
			return v, fmt.Errorf("无效账号金库")
		}
		return v, e
	}
	return v, fmt.Errorf("unsupported vault space %d", space)
}

func (s *Store) VaultPage(ctx context.Context, role int64, space byte) (VaultPage, error) {
	page := VaultPage{Space: space}
	if space == AccountVaultSpace && s.nativeVaultRules != nil {
		v, e := s.AccountVault(ctx, role, s.nativeVaultRules, s.nativeVaultLookup)
		return VaultPage{Space: space, Capacity: v.Capacity, Gold: v.Gold, Items: v.Items}, e
	}
	if !IsVaultSpace(space) {
		return page, fmt.Errorf("unknown vault")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return page, e
	}
	defer tx.Rollback()
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return page, e
	}
	v, e := s.vaultAddress(ctx, tx, role, space)
	if e != nil {
		return page, e
	}
	page.Capacity = v.slots
	page.Gold = v.gold
	items, e := inventoryItems(ctx, tx, v.owner)
	if e != nil {
		return page, e
	}
	for _, it := range items {
		if it.Space == space {
			page.Items = append(page.Items, it)
		}
	}
	rows, e := tx.QueryContext(ctx, "SELECT slot,template,quantity FROM "+stackTable(space)+" WHERE character_id=?", v.owner)
	if e != nil {
		return page, e
	}
	defer rows.Close()
	for rows.Next() {
		item := Item{Space: space}
		if e = rows.Scan(&item.Slot, &item.Template, &item.Quantity); e != nil {
			return page, e
		}
		page.Items = append(page.Items, item)
	}
	if e = rows.Err(); e != nil {
		return page, e
	}
	sortVaultItems(page.Items)
	for j, it := range page.Items {
		if it.Slot >= v.slots || j > 0 && it.Slot == page.Items[j-1].Slot {
			return page, fmt.Errorf("invalid vault %d slot %d", space, it.Slot)
		}
	}
	if e = tx.Commit(); e != nil {
		return page, e
	}
	if space != AccountVaultSpace {
		e = s.OverlayAccountVaultStacks(ctx, role, page.Items)
	}
	return page, e
}

func (s *Store) accountTier(slots uint16) (int, error) {
	if s.vaultRules == nil || len(s.vaultRules.Tiers) == 0 {
		return -1, fmt.Errorf("账号金库缺少升级规则")
	}
	if slots == 0 {
		return -1, nil
	}
	for j, t := range s.vaultRules.Tiers {
		if t.Slots == slots {
			return j, nil
		}
	}
	return -1, fmt.Errorf("未知账号金库档位")
}

// Only one payment method can authorize a tier: the normal button (gold or
// materials), its matching cash shop commodity, or a verified upgrade ticket.
func (s *Store) upgradeAccountVault(ctx context.Context, tx *sql.Tx, role int64, create bool, commodity uint32, ticket bool) (uint16, error) {
	var v vaultAddress
	var account string
	var e error
	if s.nativeVaultRules != nil {
		account, e = s.accountVaultPrepare(ctx, tx, role, s.nativeVaultRules, s.nativeVaultLookup)
		if e != nil {
			return 0, e
		}
		native, err := readAccountVault(ctx, tx, account)
		if err != nil {
			return 0, err
		}
		v.slots = native.Capacity
	} else {
		v, e = s.vaultAddress(ctx, tx, role, AccountVaultSpace)
		if e != nil {
			return 0, e
		}
	}
	i, e := s.accountTier(v.slots)
	if e != nil {
		return 0, e
	}
	if create != (i < 0) {
		if create {
			return 0, fmt.Errorf("账号金库已经开通")
		}
		return 0, fmt.Errorf("请先开通账号金库")
	}
	if i+1 >= len(s.vaultRules.Tiers) {
		return 0, fmt.Errorf("账号金库已到最高等级")
	}
	var level byte
	if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=?", role).Scan(&level); e != nil {
		return 0, e
	}
	if level < s.vaultRules.Minimum {
		return 0, fmt.Errorf("账号金库需要角色达到%d级", s.vaultRules.Minimum)
	}
	t := s.vaultRules.Tiers[i+1]
	if !ticket {
		if commodity != t.Commodity {
			return 0, fmt.Errorf("请按账号金库下一档的要求升级")
		}
		if t.Cost > 0 {
			res, err := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", t.Cost, role, t.Cost)
			if err != nil {
				return 0, err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				return 0, fmt.Errorf("金币不足，需要%d金币", t.Cost)
			}
		}
		if t.Count > 0 {
			cost := DungeonEntryCost{Amount: t.Count, Alternatives: []DungeonEntryMaterial{{Template: t.Material, Name: fmt.Sprintf("材料%d", t.Material)}}}
			if _, e = planDungeonMaterials(ctx, tx, role, []DungeonEntryCost{cost}, true); e != nil {
				return 0, fmt.Errorf("账号金库升级需要%d个材料%d", t.Count, t.Material)
			}
		}
	}
	if account != "" {
		if _, e = tx.ExecContext(ctx, "UPDATE account_vaults SET slots=? WHERE account=? AND slots=?", t.Slots, account, v.slots); e != nil {
			return 0, e
		}
		return t.Slots, nil
	}
	if _, e = tx.ExecContext(ctx, "UPDATE cn_account_vaults SET slots=? WHERE id=?", t.Slots, -v.owner); e != nil {
		return 0, e
	}
	return t.Slots, nil
}

// AccountVaultCommand handles C305/306/307/308 without accepting costs or
// limits from the request. Both balances change in one transaction.
func (s *Store) AccountVaultCommand(ctx context.Context, role int64, cmd uint16, amount uint32) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.ensureVaultTables(ctx, tx); e != nil {
		return e
	}
	switch cmd {
	case 305, 306:
		if amount != 0 {
			return fmt.Errorf("无效的账号金库升级请求")
		}
		if _, e = s.upgradeAccountVault(ctx, tx, role, cmd == 305, 0, false); e != nil {
			return e
		}
	case 307, 308:
		if amount == 0 {
			return fmt.Errorf("请输入大于零的金币数量")
		}
		v, err := s.vaultAddress(ctx, tx, role, AccountVaultSpace)
		if err != nil {
			return err
		}
		i, err := s.accountTier(v.slots)
		if err != nil {
			return err
		}
		if i < 0 {
			return fmt.Errorf("请先开通账号金库")
		}
		delta := int64(amount)
		if cmd == 308 {
			delta = -delta
		}
		newGold := int64(v.gold) + delta
		if newGold < 0 || newGold > int64(s.vaultRules.Tiers[i].GoldLimit) {
			return fmt.Errorf("账号金库金币不足或超过储存上限")
		}
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO wallets(character_id,gold) VALUES(?,0)", role); e != nil {
			return e
		}
		res, err := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold-? BETWEEN 0 AND 4294967295", delta, role, delta)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("角色金币不足或超过持有上限")
		}
		if _, e = tx.ExecContext(ctx, "UPDATE cn_account_vaults SET gold=? WHERE id=?", newGold, -v.owner); e != nil {
			return e
		}
	default:
		return fmt.Errorf("unknown account vault command")
	}
	return tx.Commit()
}
