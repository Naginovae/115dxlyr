package characters

import (
	"context"
	"database/sql"
	"fmt"
)

type AvatarLook struct {
	Instance int64
	Template uint32
	Slot     uint16
}

const avatarAppearanceTable = `CREATE TABLE IF NOT EXISTS avatar_appearance_overrides(character_id INTEGER NOT NULL,base_instance INTEGER NOT NULL,look_instance INTEGER NOT NULL,PRIMARY KEY(character_id,base_instance))`

type avatarQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Native v12 choices take precedence over imported defaults. New role-scoped
// overrides come last, including zero tombstones that clear either old source.
func avatarRelations(ctx context.Context, q avatarQuery, role int64) (map[int64]int64, error) {
	links := make(map[int64]int64)
	check, e := q.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name IN ('legacy_character_item_appearance','legacy_character_item','avatar_looks','avatar_appearance_overrides')")
	if e != nil {
		return nil, e
	}
	tables := map[string]bool{}
	for check.Next() {
		var name string
		if e = check.Scan(&name); e != nil {
			check.Close()
			return nil, e
		}
		tables[name] = true
	}
	if e = check.Err(); e != nil {
		check.Close()
		return nil, e
	}
	check.Close()
	read := func(query string, args ...any) error {
		rs, e := q.QueryContext(ctx, query, args...)
		if e != nil {
			return e
		}
		defer rs.Close()
		for rs.Next() {
			var b, l int64
			if e = rs.Scan(&b, &l); e != nil {
				return e
			}
			if l == 0 {
				delete(links, b)
			} else {
				links[b] = l
			}
		}
		return rs.Err()
	}
	if tables["legacy_character_item_appearance"] && tables["legacy_character_item"] {
		if e = read(`SELECT a.base_instance,a.look_instance FROM legacy_character_item_appearance a JOIN legacy_character_item b ON b.instance_id=a.base_instance JOIN legacy_character_item l ON l.instance_id=a.look_instance WHERE b.character_id=? AND l.character_id=?`, role, role); e != nil {
			return nil, e
		}
	}
	if tables["avatar_looks"] {
		// v12 stored only instance IDs. Validate both current owners and
		// positions before using the link for a preview or a swap.
		if e = read(`SELECT a.clone_id,a.look_id FROM avatar_looks a
			JOIN items b ON b.id=a.clone_id AND b.space=3 AND b.slot BETWEEN 0 AND 11
			JOIN items l ON l.id=a.look_id AND l.space=1 AND l.slot BETWEEN 0 AND 639
			WHERE b.character_id=? AND l.character_id=?`, role, role); e != nil {
			return nil, e
		}
	}
	if tables["avatar_appearance_overrides"] {
		if e = read("SELECT base_instance,look_instance FROM avatar_appearance_overrides WHERE character_id=?", role); e != nil {
			return nil, e
		}
	}
	return links, nil
}
func attachMigratedAvatarLooks(ctx context.Context, q avatarQuery, role int64, items []Item) error {
	has := false
	byID := map[int64]*Item{}
	for i := range items {
		x := &items[i]
		if x.Space == 3 && x.Slot < 12 {
			has = true
		}
		if x.ID > 0 {
			byID[x.ID] = x
		}
	}
	if !has {
		return nil
	}
	links, e := avatarRelations(ctx, q, role)
	if e != nil {
		return e
	}
	for b, l := range links {
		base, look := byID[b], byID[l]
		if base == nil || look == nil || b == l || base.Space != 3 || base.Slot >= 12 || look.Space != 1 || look.Slot >= 640 || look.Template == 0 {
			continue
		}
		base.AvatarLook = &AvatarLook{Instance: l, Template: look.Template, Slot: look.Slot}
	}
	return nil
}
func saveAvatarRelation(ctx context.Context, tx *sql.Tx, role, base, look int64) error {
	if _, e := tx.ExecContext(ctx, avatarAppearanceTable); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO avatar_appearance_overrides(character_id,base_instance,look_instance) VALUES(?,?,?) ON CONFLICT(character_id,base_instance) DO UPDATE SET look_instance=excluded.look_instance", role, base, look)
	return e
}

type AvatarClassifier func(uint32) (part byte, clone, ok bool)

func avatarEndpoints(items []Item, space byte, slot uint16) (Item, bool) {
	for _, i := range items {
		if i.ID > 0 && i.Space == space && i.Slot == slot {
			return i, true
		}
	}
	return Item{}, false
}

// Apply a CMD19 clone attach/clear without moving either owned item.
// handled=false identifies the remaining ordinary equipment swap path.
func (s *Store) ApplyAvatarAppearance(ctx context.Context, role int64, move BagMove, classify AvatarClassifier, preview func([]Item) error) (handled bool, e error) {
	if move.FromSpace != 1 || move.ToSpace != 3 || move.ToSlot >= 12 {
		if move.AppearanceFlag != 0 {
			return true, fmt.Errorf("invalid clone appearance address")
		}
		return false, nil
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return true, e
	}
	defer tx.Rollback()
	items, e := inventoryItems(ctx, tx, role)
	if e != nil {
		return true, e
	}
	look, lookOK := avatarEndpoints(items, 1, move.FromSlot)
	base, baseOK := avatarEndpoints(items, 3, move.ToSlot)
	part, clone, baseValid := classify(base.Template)
	lp, lc, lookValid := classify(look.Template)
	if !baseOK || !baseValid || !clone || !lookOK || !lookValid || lc || lp != part || uint16(part) != move.ToSlot {
		if move.AppearanceFlag != 0 {
			return true, fmt.Errorf("invalid clone source or base")
		}
		return false, nil
	}
	if move.Amount > 1 {
		return true, fmt.Errorf("invalid avatar appearance count")
	}
	links, e := avatarRelations(ctx, tx, role)
	if e != nil {
		return true, e
	}
	if move.AppearanceFlag == 1 {
		if move.FromID != 0 || move.ToID != look.Template || links[base.ID] != look.ID {
			return true, fmt.Errorf("stale clone appearance clear")
		}
		e = saveAvatarRelation(ctx, tx, role, base.ID, 0)
	} else {
		if move.FromID != look.Template || move.ToID != base.Template {
			return false, nil
		}
		for b, l := range links {
			if l == look.ID && b != base.ID {
				return true, fmt.Errorf("avatar source already in use")
			}
		}
		e = saveAvatarRelation(ctx, tx, role, base.ID, look.ID)
	}
	if e != nil {
		return true, e
	}
	items, e = inventoryItems(ctx, tx, role)
	if e != nil {
		return true, e
	}
	if e = preview(items); e != nil {
		return true, e
	}
	return true, tx.Commit()
}

// Ordinary swaps that equip a clone inherit the previous visible nonclone
// owned instance. Clear links when a clone leaves the body; bag-sort of a
// linked source retains its stable link and therefore follows its new slot.
func (s *Store) SwapAvatarSlots(ctx context.Context, role int64, move BagMove, classify AvatarClassifier, previews ...EquipmentPreview) (EquipmentSwapResult, error) {
	validate := func(tx *sql.Tx, src, dst Item, had bool) error {
		// Aura skin slot 11 requires its own persisted unlock, unlike aura stats slot 9.
		if (move.ToSpace == 3 && move.ToSlot == 11) || (had && move.FromSpace == 3 && move.FromSlot == 11) {
			flags, err := equipmentSlotFlags(ctx, tx, role)
			if err != nil {
				return err
			}
			if flags&SlotAuraAppearance == 0 {
				return fmt.Errorf("aura appearance slot is locked")
			}
		}
		if move.FromSpace == 1 && move.ToSpace == 1 {
			return nil
		}
		items, e := inventoryItems(ctx, tx, role)
		if e != nil {
			return e
		}
		links, e := avatarRelations(ctx, tx, role)
		if e != nil {
			return e
		}
		for _, l := range links {
			if l == src.ID || (had && l == dst.ID) {
				return fmt.Errorf("clone appearance source is still linked")
			}
		}
		var entering, previous Item
		if move.ToSpace == 3 {
			entering = src
			if had {
				previous = dst
			}
		} else if move.FromSpace == 3 && had {
			entering = dst
			previous = src
		}
		// The old C# Swap removed the two bases, not their actual gear.
		for _, id := range []int64{src.ID, dst.ID} {
			if id > 0 && links[id] != 0 {
				if e = saveAvatarRelation(ctx, tx, role, id, 0); e != nil {
					return e
				}
			}
		}
		p, clone, ok := classify(entering.Template)
		if entering.ID == 0 || !ok || !clone || previous.ID == 0 {
			return nil
		}
		look := previous
		pp, pc, pok := classify(previous.Template)
		if !pok || pp != p {
			return nil
		}
		if pc {
			inherited := links[previous.ID]
			look = Item{}
			for _, it := range items {
				if it.ID == inherited {
					look = it
					break
				}
			}
		}
		lp, lc, lok := classify(look.Template)
		if look.ID == 0 || !lok || lc || lp != p {
			return nil
		}
		for b, l := range links {
			if l == look.ID && b != previous.ID && b != entering.ID {
				return fmt.Errorf("clone source already in use")
			}
		}
		return saveAvatarRelation(ctx, tx, role, entering.ID, look.ID)
	}
	return s.swapEquipmentSlots(ctx, role, move.FromSpace, move.FromSlot, move.ToSpace, move.ToSlot, move.FromID, move.ToID, validate, previews...)
}
