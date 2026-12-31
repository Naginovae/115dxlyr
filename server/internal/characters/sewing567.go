package characters

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

const (
	SewingMachine567 uint32 = 490720605
	SewingThread567  uint32 = 490720606
)

var ErrNotSewing567 = errors.New("different sealing recipe")

// UseSewing567 takes both named stacks, draws once per machine, and saves the
// exact results and the replay receipt in the same transaction. The draw
// callback uses the already validated season catalog and performs no DB reads.
func (s *Store) UseSewing567(ctx context.Context, role int64, key string, slot, thread uint16, count uint32, draw func() (BoosterReward, error)) ([]Item, error) {
	if role <= 0 || strings.TrimSpace(key) == "" || count == 0 || count > 100 {
		return nil, fmt.Errorf("invalid sewing request")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	key = "sewing567:" + key
	hash := sha256.Sum256(fmt.Appendf(nil, "%d:%d:%d", slot, thread, count))
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at)
		VALUES(?,?,?,x'',?) ON CONFLICT(character_id,operation_key) DO NOTHING`, role, key, hash[:], time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	if n, e := res.RowsAffected(); e != nil {
		return nil, e
	} else if n == 0 {
		// The selector may have occupied the last machine's slot. Replay
		// before consulting either stack, without drawing a replacement.
		var b []byte
		if err = tx.QueryRowContext(ctx, `SELECT response FROM item_use_replay
			WHERE character_id=? AND operation_key=? AND request_hash=?`, role, key, hash[:]).Scan(&b); err != nil {
			return nil, fmt.Errorf("conflicting sewing replay: %w", err)
		}
		if len(b) != int(count)*7 {
			return nil, fmt.Errorf("invalid sewing receipt")
		}
		rows := make([]Item, count)
		for i := range rows {
			row := Item{Space: b[0], Slot: binary.LittleEndian.Uint16(b[1:]), Template: binary.LittleEndian.Uint32(b[3:])}
			if row.Space == 0 {
				row.Quantity = 1
			}
			if row.Template <= 2 || row.Space > 1 {
				return nil, fmt.Errorf("invalid sewing receipt item")
			}
			rows[i] = row
			b = b[7:]
		}
		return rows, nil
	}
	machine, _, err := bagItem(ctx, tx, role, slot)
	if err != nil {
		return nil, err
	}
	spool, _, err := bagItem(ctx, tx, role, thread)
	if err != nil {
		return nil, err
	}
	if machine.Template != SewingMachine567 && spool.Template != SewingThread567 {
		return nil, ErrNotSewing567
	}
	if draw == nil || slot == thread ||
		!compatibleBagSlot(catalog.Item{Stackable: true, Kind: "[grouped random box]"}, slot) ||
		!compatibleBagSlot(catalog.Item{Stackable: true, Kind: "[material]"}, thread) ||
		machine.ID != 0 || spool.ID != 0 || machine.Template != SewingMachine567 || spool.Template != SewingThread567 {
		return nil, fmt.Errorf("invalid sewing source")
	}
	// [sealing removal item] 490720606 2. A different thread stack
	// cannot make up a shortfall in the one the player selected.
	if machine.Quantity < count || spool.Quantity < 2*count {
		return nil, ErrInsufficientStack
	}
	for _, src := range []Item{machine, spool} {
		cost := count
		if src.Template == SewingThread567 {
			cost *= 2
		}
		if src.Quantity == cost {
			_, err = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, src.Slot, src.Template)
		} else {
			err = writeStackable(ctx, tx, role, 0, src.Slot, src.Template, src.Quantity-cost)
		}
		if err != nil {
			return nil, err
		}
	}
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return nil, err
	}
	rows := make([]Item, 0, count)
	receipt := make([]byte, 0, count*7)
	for i := uint32(0); i < count; i++ {
		prize, e := draw()
		if e != nil {
			return nil, e
		}
		if prize.Template <= 2 || prize.Template == SewingMachine567 || prize.Template == SewingThread567 || prize.Count != 1 || prize.Avatar == prize.Stackable {
			return nil, fmt.Errorf("invalid sewing reward")
		}
		var row Item
		if prize.Avatar {
			row, err = placeAvatar(ctx, tx, role, prize.Template, fmt.Sprintf("%s:%d:%d", key, role, i))
		} else {
			lo, hi, _ := StackableSlotRange("[booster selection]")
			row, err = placeStackable(ctx, tx, role, prize.Template, 1, prize.StackLimit, lo, hi, used)
			// The result window shows the amount awarded. N14 carries the
			// live total, including any stack this reward merged into.
			row.Quantity = 1
		}
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
		receipt = append(receipt, row.Space)
		receipt = binary.LittleEndian.AppendUint16(receipt, row.Slot)
		receipt = binary.LittleEndian.AppendUint32(receipt, row.Template)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE item_use_replay SET response=? WHERE character_id=? AND operation_key=?`, receipt, role, key); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return rows, nil
}
