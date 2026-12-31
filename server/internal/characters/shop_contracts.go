package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"math"
	"time"
)

// Configure once before serving connections. A client without this catalog
// continues using its original inventory rules.
func (s *Store) OpenShopContracts(ctx context.Context, rules catalog.ShopContracts) error {
	if len(rules.ByItem) == 0 {
		return fmt.Errorf("empty shop contract catalog")
	}
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS account_shop_contracts_cn(
        account TEXT NOT NULL, kind INTEGER NOT NULL CHECK(kind BETWEEN 1 AND 255),
        expires INTEGER NOT NULL CHECK(expires>0), PRIMARY KEY(account,kind))`)
	if err == nil {
		s.shopContracts = &rules
	}
	return err
}

func (s *Store) IsShopContract(template uint32) bool {
	if s.shopContracts == nil {
		return false
	}
	_, ok := s.shopContracts.ByItem[template]
	return ok
}

func (s *Store) grantShopContract(ctx context.Context, tx *sql.Tx, role int64, template, count uint32) error {
	r := s.shopContracts.ByItem[template]
	if r.Type == 0 || count == 0 || r.Seconds <= 0 || r.Seconds > math.MaxInt64/int64(count) {
		return fmt.Errorf("invalid shop contract %d", template)
	}
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	var until int64
	err = tx.QueryRowContext(ctx, "SELECT expires FROM account_shop_contracts_cn WHERE account=? AND kind=?", account, r.Type).Scan(&until)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	start := max(now, until)
	extra := r.Seconds * int64(count)
	if extra > math.MaxInt64-start {
		return fmt.Errorf("contract duration overflow")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO account_shop_contracts_cn(account,kind,expires) VALUES(?,?,?)
      ON CONFLICT(account,kind) DO UPDATE SET expires=excluded.expires`, account, r.Type, start+extra)
	return err
}

// Accept a physical contract left in a bag by an older build. The source slot
// must still contain the requested item; a stale request cannot consume a neighbour.
func (s *Store) UseBagContract(ctx context.Context, role int64, slot uint16, template uint32) (Item, error) {
	item := Item{Slot: slot, Template: template}
	if !s.IsShopContract(template) || slot < 65 || slot > 120 {
		return Item{}, fmt.Errorf("invalid bag contract")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0", role, slot, template).Scan(&item.Quantity)
	if err != nil {
		return Item{}, err
	}
	item.Quantity--
	if item.Quantity == 0 {
		_, err = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, slot, template)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=?", role, slot, template)
	}
	if err != nil {
		return Item{}, err
	}
	if err = s.grantShopContract(ctx, tx, role, template, 1); err != nil {
		return Item{}, err
	}
	return item, tx.Commit()
}

type ActiveShopContract struct {
	Type      byte
	Remaining int64
}

func (s *Store) ShopContracts(ctx context.Context, role int64) ([]ActiveShopContract, error) {
	if s.shopContracts == nil {
		return nil, nil
	}
	now := time.Now().Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT p.kind,p.expires-? FROM account_shop_contracts_cn p JOIN characters c ON p.account=c.account WHERE c.id=? AND p.expires>? ORDER BY p.kind`, now, role, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var active []ActiveShopContract
	for rows.Next() {
		var c ActiveShopContract
		if err = rows.Scan(&c.Type, &c.Remaining); err != nil {
			return nil, err
		}
		active = append(active, c)
	}
	return active, rows.Err()
}

func (s *Store) hasShopContract(ctx context.Context, role int64, kind byte) bool {
	if s.shopContracts == nil {
		return false
	}
	var active bool
	return s.db.QueryRowContext(ctx, `SELECT expires>? FROM account_shop_contracts_cn WHERE account=(SELECT account FROM characters WHERE id=?) AND kind=?`, time.Now().Unix(), role, kind).Scan(&active) == nil && active
}

// Only monster and dungeon payouts use this multiplier. Quest, admin and
// character creation level grants must preserve their original target.
func (s *Store) CombatXP(ctx context.Context, role int64, base uint64) uint64 {
	if base == 0 || base > 1<<40 || !s.hasShopContract(ctx, role, catalog.ContractGrowth) {
		return base
	}
	return base + base*uint64(s.shopContracts.GrowthPercent)/100
}

func (s *Store) skillContractBonus(ctx context.Context, role int64) int {
	if s.hasShopContract(ctx, role, catalog.ContractSkill) {
		return s.shopContracts.SkillLevels
	}
	return 0
}
