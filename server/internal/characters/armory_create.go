package characters

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
)

type ArmoryCreation struct {
	Template   uint32
	Durability uint16
}

var ErrArmoryCreateBagFull = errors.New("equipment bag full for armory creation")

// The replay record, physical items and journal debits all share
// ChangeArmoryOnce's transaction. No existing equipment is replaced.
func applyArmoryCreation(ctx context.Context, tx *sql.Tx, role int64, key, now string, change ArmoryChange, base map[uint32]uint32) error {
	if len(change.Creations) > 11 || len(change.Replacements) != 0 || change.HolySet != 0 ||
		(change.Gold == 0 && len(change.Materials) == 0) {
		return fmt.Errorf("invalid armory creation plan")
	}
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return err
	}
	free := 0
	for slot := uint32(9); slot <= 64; slot++ {
		if !used[slot] {
			free++
		}
	}
	if free < len(change.Creations) {
		return ErrArmoryCreateBagFull
	}
	seen := map[uint32]bool{}
	for i, g := range change.Creations {
		if g.Template == 0 || base[g.Template] != 0 || seen[g.Template] {
			return fmt.Errorf("invalid armory creation template")
		}
		seen[g.Template] = true
		if err = armoryUpdate(ctx, tx, "UPDATE character_armory_item SET quantity=quantity-1 WHERE character_id=? AND item_id=? AND quantity>0", role, g.Template); err != nil {
			return err
		}
		origin := fmt.Sprintf("armory-create:%d:%s:%d", role, key, i)
		it, err := placeEquipment(ctx, tx, role, g.Template, g.Durability, origin, used)
		if err != nil {
			return err
		}
		var state [212]byte
		binary.LittleEndian.PutUint16(state[:], it.Slot)
		binary.LittleEndian.PutUint32(state[2:], it.Template)
		binary.LittleEndian.PutUint16(state[11:], it.Durability)
		state[123] = 0x80 // armory origin, same as a converted piece
		if err = armoryUpdate(ctx, tx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", it.ID, role, state[:], now); err != nil {
			return err
		}
	}
	return nil
}
