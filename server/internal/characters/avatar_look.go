package characters

import (
	"context"
	"database/sql"
	"fmt"
)

// Keep the source instance in the bag. Slots and duplicate template numbers
// aren't identities; reordering the bag must move the source marker with it.
const avatarLookSchema = `CREATE TABLE IF NOT EXISTS avatar_looks(
	clone_id INTEGER PRIMARY KEY, look_id INTEGER NOT NULL UNIQUE,
	CHECK (clone_id != look_id))`

const avatarLookCleanup = `CREATE TRIGGER IF NOT EXISTS avatar_look_deleted
	AFTER DELETE ON items WHEN OLD.space IN (1,3)
	BEGIN DELETE FROM avatar_looks WHERE clone_id=OLD.id OR look_id=OLD.id; END`

type AvatarLook struct {
	ID       int64
	Template uint32
	Slot     uint16
}

type AvatarRule func(template uint32) (part uint16, clone, known bool)

// MoveAvatar handles bag/body moves after empty-endpoint normalization.
// Passing a normal piece onto a worn clone only assigns its appearance.
// Passing a clone onto a normal piece actually equips the clone, and the
// previous worn piece becomes the source at its new bag position.
func (s *Store) MoveAvatar(ctx context.Context, role int64, m BagMove, rule AvatarRule, preview EquipmentPreview) error {
	if rule == nil || preview == nil || m.Amount > 1 ||
		!(m.FromSpace == 1 && m.ToSpace == 3 || m.FromSpace == 3 && m.ToSpace == 1) {
		return fmt.Errorf("invalid avatar move")
	}
	part := m.ToSlot
	if m.FromSpace == 3 {
		part = m.FromSlot
	}
	if part > 11 {
		return fmt.Errorf("invalid avatar part %d", part)
	}
	if m.FromSpace == 1 && m.ToID != 0 {
		_, targetClone, _ := rule(m.ToID)
		_, sourceClone, _ := rule(m.FromID)
		if m.ClearAppearance || targetClone && !sourceClone {
			return s.setAvatarLook(ctx, role, m, rule, preview)
		}
	}
	if m.ClearAppearance || m.FromID == 0 {
		return fmt.Errorf("invalid avatar move identities")
	}
	link := func(tx *sql.Tx, source, destination Item, occupied bool) error {
		bag, worn := source, destination
		if m.FromSpace == 3 {
			bag, worn = worn, bag
		}
		var incomingClone, previousClone bool
		if bag.ID != 0 {
			p, clone, ok := rule(bag.Template)
			if !ok || p != part {
				return fmt.Errorf("invalid incoming avatar for part %d", part)
			}
			incomingClone = clone
		}
		if worn.ID != 0 {
			p, clone, ok := rule(worn.Template)
			if !ok || p != part {
				return fmt.Errorf("invalid worn avatar for part %d", part)
			}
			previousClone = clone
		}
		if !previousClone && !incomingClone {
			return nil
		}
		lookID := worn.ID
		if previousClone {
			// A replacement clone inherits the original source, never the clone.
			err := tx.QueryRowContext(ctx, `SELECT l.id FROM avatar_looks a JOIN items l ON l.id=a.look_id
				WHERE a.clone_id=? AND l.character_id=? AND l.space=1`, worn.ID, role).Scan(&lookID)
			if err == sql.ErrNoRows {
				lookID = 0
			} else if err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM avatar_looks WHERE clone_id IN (?,?)", worn.ID, bag.ID); err != nil {
			return err
		}
		if incomingClone && lookID != 0 {
			_, err := tx.ExecContext(ctx, "INSERT INTO avatar_looks(clone_id,look_id) VALUES(?,?)", bag.ID, lookID)
			return err
		}
		return nil
	}
	_, err := s.swapEquipmentSlots(ctx, role, m.FromSpace, m.FromSlot, m.ToSpace, m.ToSlot, m.FromID, m.ToID, link, preview)
	return err
}

func (s *Store) setAvatarLook(ctx context.Context, role int64, m BagMove, rule AvatarRule, preview EquipmentPreview) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	items, err := inventoryItems(ctx, tx, role)
	if err != nil {
		return err
	}
	var worn, bag *Item
	for i := range items {
		it := &items[i]
		if it.Space == 1 && it.Slot == m.FromSlot {
			bag = it
		}
		if it.Space == 3 && it.Slot == m.ToSlot {
			worn = it
		}
	}
	if worn == nil || bag == nil {
		return fmt.Errorf("missing clone or appearance source")
	}
	p, clone, ok := rule(worn.Template)
	q, clear, valid := rule(bag.Template)
	if !ok || !valid || !clone || clear || q != p || p != m.ToSlot {
		return fmt.Errorf("incompatible avatar appearance")
	}
	if m.ClearAppearance {
		// The client names the bag look as the right endpoint on release.
		if m.FromID != 0 || m.ToID != bag.Template || worn.AvatarLook.ID != bag.ID {
			return fmt.Errorf("stale avatar appearance release")
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM avatar_looks WHERE clone_id=? AND look_id=?", worn.ID, bag.ID)
		worn.AvatarLook = AvatarLook{}
	} else {
		if m.FromID != bag.Template || m.ToID != worn.Template {
			return fmt.Errorf("stale avatar appearance assignment")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO avatar_looks(clone_id,look_id) VALUES(?,?)
			ON CONFLICT(clone_id) DO UPDATE SET look_id=excluded.look_id`, worn.ID, bag.ID)
		worn.AvatarLook = AvatarLook{ID: bag.ID, Template: bag.Template, Slot: bag.Slot}
	}
	if err != nil {
		return err
	}
	// Preview expects the item now at the right endpoint first, and the
	// item now at the left endpoint second. Neither piece physically moved.
	if err = preview(EquipmentSwapResult{SourceMoved: *worn, DestinationMoved: *bag, DestinationHad: true}, items); err != nil {
		return err
	}
	return tx.Commit()
}
