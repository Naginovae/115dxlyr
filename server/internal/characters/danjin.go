package characters

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// UseDanjinSeal applies the [sealing removal item] recipe for the notebook.
// C208/C1122 name both source slots, so a second stack of keys cannot pay
// for a short first stack. The receipt captures the resulting jar stack.
func (s *Store) UseDanjinSeal(ctx context.Context, role int64, key string, slot, materialSlot uint16, count uint32) (Item, bool, error) {
	const notebook, sealKey, jar = 490711261, 490711262, 490711263
	if role <= 0 || strings.TrimSpace(key) == "" || count == 0 || count > 100 || slot == materialSlot ||
		!compatibleBagSlot(catalog.Item{Stackable: true, Kind: "[random upgradable legacy]"}, slot) ||
		!compatibleBagSlot(catalog.Item{Stackable: true, Kind: "[material]"}, materialSlot) {
		return Item{}, false, fmt.Errorf("invalid Danjin seal request")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, false, err
	}
	defer tx.Rollback()

	// Reserve under the SQLite write lock before checking the inventory.
	// A retry may refer to a notebook slot now occupied by the jar itself.
	key = "danjin-seal:" + key
	hash := sha256.Sum256(fmt.Appendf(nil, "%d:%d:%d", slot, materialSlot, count))
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at)
		VALUES(?,?,?,x'',?) ON CONFLICT(character_id,operation_key) DO NOTHING`,
		role, key, hash[:], time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return Item{}, false, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return Item{}, false, err
	} else if n == 0 {
		var raw []byte
		err = tx.QueryRowContext(ctx, `SELECT response FROM item_use_replay
			WHERE character_id=? AND operation_key=? AND request_hash=?`, role, key, hash[:]).Scan(&raw)
		if err != nil {
			return Item{}, false, fmt.Errorf("conflicting Danjin replay: %w", err)
		}
		if len(raw) != 6 {
			return Item{}, false, fmt.Errorf("invalid Danjin receipt")
		}
		saved := Item{Template: jar, Slot: binary.LittleEndian.Uint16(raw), Quantity: binary.LittleEndian.Uint32(raw[2:])}
		if !compatibleBagSlot(catalog.Item{Stackable: true, Kind: "[new lucky box]"}, saved.Slot) || saved.Quantity < count {
			return Item{}, false, fmt.Errorf("invalid Danjin jar stack")
		}
		return saved, true, nil
	}

	for _, src := range []Item{{Slot: slot, Template: notebook}, {Slot: materialSlot, Template: sealKey}} {
		it, ok, err := bagItem(ctx, tx, role, src.Slot)
		if err != nil {
			return Item{}, false, err
		}
		if !ok || it.ID != 0 || it.Template != src.Template {
			return Item{}, false, fmt.Errorf("stale Danjin source at slot %d", src.Slot)
		}
		if it.Quantity < count {
			return Item{}, false, ErrInsufficientStack
		}
		if it.Quantity == count {
			_, err = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, it.Slot, it.Template)
		} else {
			err = writeStackable(ctx, tx, role, 0, it.Slot, it.Template, it.Quantity-count)
		}
		if err != nil {
			return Item{}, false, err
		}
	}

	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return Item{}, false, err
	}
	first, last, _ := StackableSlotRange("[new lucky box]")
	out, err := placeStackable(ctx, tx, role, jar, count, 0, first, last, used)
	if err != nil {
		return Item{}, false, err
	}
	var raw [6]byte
	binary.LittleEndian.PutUint16(raw[:], out.Slot)
	binary.LittleEndian.PutUint32(raw[2:], out.Quantity)
	if _, err := tx.ExecContext(ctx, "UPDATE item_use_replay SET response=? WHERE character_id=? AND operation_key=?", raw[:], role, key); err != nil {
		return Item{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, false, err
	}
	return out, false, nil
}
