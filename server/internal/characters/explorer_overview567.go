package characters

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
)

// ExplorerOverview567 is a read-only view of genuine account records used by
// the current CN client adventure overview. Earliest owned character creation
// is the only surviving creation date in the migrated database.
type ExplorerOverview567 struct {
	Wallet      ExplorerWalletState
	Characters  uint16
	CreatedDate uint32
	Purchases   map[uint32]uint32
}

func (s *Store) ExplorerOverview567(ctx context.Context, actor int64, rules *catalog.ExplorerWalletCatalog) (ExplorerOverview567, error) {
	var out ExplorerOverview567
	if rules == nil {
		return out, fmt.Errorf("explorer rules unavailable")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	a, err := explorerAccount(ctx, tx, actor)
	if err != nil {
		return out, err
	}
	out.Wallet, err = explorerWalletState(ctx, tx, a, rules)
	if err != nil {
		return out, err
	}
	var count int
	var created string
	if err = tx.QueryRowContext(ctx, "SELECT count(*),min(created_at) FROM characters WHERE account=?", a).Scan(&count, &created); err != nil {
		return out, err
	}
	if count < 1 || count > 100 {
		return out, fmt.Errorf("invalid account roster count %d", count)
	}
	out.Characters = uint16(count)
	dt, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return out, err
	}
	dt = dt.In(time.FixedZone("CN", 8*3600))
	out.CreatedDate = uint32(dt.Year()*10000 + int(dt.Month())*100 + dt.Day())
	out.Purchases = make(map[uint32]uint32)
	// Only purchases valid in the current wallet period are included. This is
	// the same per-item aggregate the old C# overview used.
	rows, err := tx.QueryContext(ctx, `SELECT p.item,sum(p.quantity) FROM explorer_native_purchase p JOIN explorer_native_wallet w ON w.account=p.account AND w.shop=p.shop AND w.period=p.period WHERE p.account=? GROUP BY p.item ORDER BY p.item`, a)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id, qty uint32
		if err = rows.Scan(&id, &qty); err != nil {
			rows.Close()
			return out, err
		}
		out.Purchases[id] = qty
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}
