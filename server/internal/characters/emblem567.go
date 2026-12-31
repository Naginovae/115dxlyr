package characters

import (
	"context"
	"errors"
	"fmt"
	"math"

	"dnflocal/internal/catalog"
)

// Zero is empty in memory. Only populated sockets are persisted; the wire
// uses a different sentinel, translated at the gamewire boundary.
type EmblemBoard567 [7][6]uint32
type EmblemChange567 struct {
	Group, Slot, BagSlot int
	Template, Previous   uint32
}

func EmblemSlots567(group int) int {
	switch group {
	case 0, 1, 2, 3:
		return 4
	case 4:
		return 6
	case 5, 6:
		return 2
	default:
		return 0
	}
}
func (r EmblemChange567) Validate() error {
	if r.Group < 0 || r.Slot < 0 || r.Slot >= EmblemSlots567(r.Group) || r.Template == math.MaxUint32 || r.Previous == math.MaxUint32 || r.Template == r.Previous {
		return fmt.Errorf("invalid emblem position or unchanged item")
	}
	if r.Template == 0 {
		if r.BagSlot != -1 {
			return fmt.Errorf("invalid emblem removal")
		}
	} else if r.BagSlot < 289 || r.BagSlot > 360 {
		return fmt.Errorf("source outside emblem bag")
	}
	return nil
}

func (s *Store) OpenEmblems567(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS emblems_567(
 character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 socket_group INTEGER NOT NULL CHECK(socket_group BETWEEN 0 AND 6),
 slot INTEGER NOT NULL CHECK(slot>=0 AND slot<CASE WHEN socket_group<4 THEN 4 WHEN socket_group=4 THEN 6 ELSE 2 END),
 template INTEGER NOT NULL CHECK(template>0 AND template<4294967295),
 PRIMARY KEY(character_id,socket_group,slot)) WITHOUT ROWID`)
	return err
}
func (s *Store) Emblems567(ctx context.Context, role int64) (EmblemBoard567, error) {
	var board EmblemBoard567
	rows, err := s.db.QueryContext(ctx, `SELECT socket_group,e.slot,template FROM emblems_567 e
 JOIN characters c ON c.id=e.character_id WHERE c.id=? AND c.account='local-stage1'`, role)
	if err != nil {
		return board, err
	}
	defer rows.Close()
	for rows.Next() {
		var group, slot int
		var id uint32
		if err := rows.Scan(&group, &slot, &id); err != nil {
			return board, err
		}
		if group < 0 || slot < 0 || slot >= EmblemSlots567(group) || id == 0 || id == math.MaxUint32 || board[group][slot] != 0 {
			return board, fmt.Errorf("invalid saved emblem")
		}
		board[group][slot] = id
	}
	return board, rows.Err()
}

func allowsEmblem567(def catalog.Item, group int) bool {
	if !def.Stackable || def.Kind != "[avatar emblem]" || group < 0 || group > 6 {
		return false
	}
	for _, value := range catalog.SectionTokens(def.Source, "[avatar emblem target type]") {
		if value.Type != 6 {
			continue
		}
		switch value.Text {
		case "[A socket]", "[B socket]", "[C socket]", "[D socket]":
			if group == 4 || group == int(value.Text[1]-'A') {
				return true
			}
		case "[S socket]":
			if group == 5 || group == 6 {
				return true
			}
		}
	}
	return false
}

var ErrEmblemStale567 = errors.New("star emblem position changed")

// ExchangeEmblem567 compares the previous emblem and the bag stack with
// authoritative data in the same transaction. Free the incoming slot first
// so a full compartment can swap a last unit with the old emblem.
func (s *Store) ExchangeEmblem567(ctx context.Context, role int64, r EmblemChange567, lookup func(uint32) (catalog.Item, bool)) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if role <= 0 || lookup == nil {
		return fmt.Errorf("invalid emblem owner or lookup")
	}
	var previous catalog.Item
	for _, id := range []uint32{r.Template, r.Previous} {
		if id == 0 {
			continue
		}
		def, ok := lookup(id)
		if !ok || def.ID != id || !allowsEmblem567(def, r.Group) {
			return fmt.Errorf("emblem %d does not match socket %d", id, r.Group)
		}
		if id == r.Previous {
			previous = def
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current uint32
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(e.template,0) FROM characters c
 LEFT JOIN emblems_567 e ON e.character_id=c.id AND e.socket_group=? AND e.slot=?
 WHERE c.id=? AND c.account='local-stage1'`, r.Group, r.Slot, role).Scan(&current)
	if err != nil {
		return err
	}
	if current != r.Previous {
		return ErrEmblemStale567
	}
	if r.Template != 0 {
		var units uint32
		err = tx.QueryRowContext(ctx, `SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity>0`, role, r.BagSlot, r.Template).Scan(&units)
		if err != nil {
			return fmt.Errorf("emblem stack unavailable: %w", err)
		}
		query := `UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=? AND quantity=?`
		if units == 1 {
			query = `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=?`
		}
		result, err := tx.ExecContext(ctx, query, role, r.BagSlot, r.Template, units)
		if err != nil {
			return err
		}
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return ErrEmblemStale567
		}
	}
	if current != 0 {
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return e
		}
		returned, e := placeStackable(ctx, tx, role, current, 1, previous.StackLimit, 289, 360, used)
		if e != nil {
			return e
		}
		if returned.Slot < 289 || returned.Slot > 360 {
			return fmt.Errorf("invalid emblem return slot")
		}
		deleted, e := tx.ExecContext(ctx, `DELETE FROM emblems_567 WHERE character_id=? AND socket_group=? AND slot=? AND template=?`, role, r.Group, r.Slot, current)
		if e != nil {
			return e
		}
		if n, e := deleted.RowsAffected(); e != nil || n != 1 {
			return ErrEmblemStale567
		}
	}
	if r.Template != 0 {
		if _, err = tx.ExecContext(ctx, `INSERT INTO emblems_567(character_id,socket_group,slot,template) VALUES(?,?,?,?)`, role, r.Group, r.Slot, r.Template); err != nil {
			return err
		}
	}
	return tx.Commit()
}
