package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
)

const nativeWeaponSkinOwnedSchema567 = "CREATE TABLE IF NOT EXISTS weapon_skin_owned_567(character_id INTEGER NOT NULL, skin_id INTEGER NOT NULL CHECK(skin_id BETWEEN 1 AND 4294967294), PRIMARY KEY(character_id,skin_id))"

func IsWeaponSkinProduct567(id uint32) bool { return id == 490012391 || id == 10308800 }

func WeaponSkinProductSource567(template uint32, raw []byte) (uint32, bool) {
	if !IsWeaponSkinProduct567(template) || len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != template || binary.LittleEndian.Uint32(raw[6:]) != 1 {
		return 0, false
	}
	id := binary.LittleEndian.Uint32(raw[14:])
	if id == 0 && binary.LittleEndian.Uint32(raw[196:]) == 0x31534b57 {
		id = binary.LittleEndian.Uint32(raw[200:])
	}
	return id, id != 0 && id != ^uint32(0)
}

// Role-specific registration from an exact unique consumable, never from a generic stack.
// The source weapon descriptor comes from the original 212-byte item record.
func (s *Store) RegisterWeaponSkin567(ctx context.Context, role int64, itemID int64, slot uint16, template uint32, before []byte, eligible func(uint32) bool) (WeaponSkinState567, bool, error) {
	return s.RegisterWeaponSkinOnce567(ctx, role, itemID, slot, template, before, eligible, "", nil, nil)
}
func (s *Store) RegisterWeaponSkinOnce567(ctx context.Context, role int64, itemID int64, slot uint16, template uint32, before []byte, eligible func(uint32) bool, key string, hash, response []byte) (WeaponSkinState567, bool, error) {
	if key != "" && (len(hash) != 32 || len(response) != 16) {
		return WeaponSkinState567{}, false, fmt.Errorf("invalid registration receipt")
	}

	var state WeaponSkinState567
	skin, ok := WeaponSkinProductSource567(template, before)
	if !ok || itemID <= 0 || slot < 3 || slot > 120 || eligible == nil || !eligible(skin) {
		return state, false, fmt.Errorf("invalid or incompatible weapon skin product")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return state, false, e
	}
	defer tx.Rollback()
	state, e = readWeaponSkins567(ctx, tx, role, eligible)
	if e != nil {
		return state, false, e
	}
	if slices.Contains(state.Owned, skin) {
		return state, true, nil
	}
	var current []byte
	e = tx.QueryRowContext(ctx, "SELECT g.state FROM items i JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE i.id=? AND i.character_id=? AND i.space=0 AND i.slot=? AND i.template=?", itemID, role, slot, template).Scan(&current)
	if e != nil || !bytes.Equal(before, current) {
		return state, false, fmt.Errorf("weapon skin product changed: %v", e)
	}
	if _, e = tx.ExecContext(ctx, nativeWeaponSkinOwnedSchema567); e != nil {
		return state, false, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO weapon_skin_owned_567(character_id,skin_id) VALUES(?,?)", role, skin); e != nil {
		return state, false, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM item_growth WHERE item_id=? AND character_id=?", itemID, role); e != nil {
		return state, false, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND character_id=?", itemID, role); e != nil {
		return state, false, e
	}
	if key != "" {
		if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", role, key, hash, response, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
			return state, false, e
		}
	}
	state.Owned = append(state.Owned, skin)
	slices.Sort(state.Owned)
	return state, false, tx.Commit()
}

type WeaponSkinForge567 struct {
	Role, SourceID int64
	SourceSlot     uint16
	SourceTemplate uint32
	SourceBefore   []byte
	Recipe         uint32
	MoldSlot       uint16
	MoldTemplate   uint32
	MoldBefore     uint32
	OperationKey   string
	RequestHash    []byte
}

// Only the two exact base recipes of the current skin/weaponskincontainer.etc.
// Callers must validate current PVF weapon kind and eligibility before entry.
func (s *Store) ForgeWeaponSkin567(ctx context.Context, c WeaponSkinForge567) (Item, bool, error) {
	var out Item
	product, mold := uint32(490012391), uint32(490704427)
	if c.Recipe == 2 {
		product, mold = 10308800, 490704411
	} else if c.Recipe != 1 {
		return out, false, fmt.Errorf("unknown weapon skin recipe")
	}
	// Native base grants/selection-box equipment may have no item_growth row.
	// Missing raw bytes are valid only when the exact stored instance also has
	// no growth; any present partial/locked/sealed state remains rejected.
	validState := len(c.SourceBefore) == 0 || len(c.SourceBefore) == 212 && c.SourceBefore[96] == 0 && c.SourceBefore[109] == 0 && c.SourceBefore[13] == 0 && binary.LittleEndian.Uint32(c.SourceBefore[2:]) == c.SourceTemplate
	if c.MoldTemplate != mold || c.MoldBefore == 0 || c.SourceID <= 0 || c.SourceSlot < 9 || c.SourceSlot > 64 || c.SourceTemplate == 0 || c.SourceTemplate == ^uint32(0) || !validState || c.OperationKey == "" || len(c.RequestHash) != 32 {
		return out, false, fmt.Errorf("invalid weapon skin forge input")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, false, e
	}
	defer tx.Rollback()
	if _, e = accountForCera(ctx, tx, c.Role); e != nil {
		return out, false, e
	}
	var hash, response []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", c.Role, c.OperationKey).Scan(&hash, &response)
	if e == nil {
		if !bytes.Equal(hash, c.RequestHash) {
			return out, false, fmt.Errorf("forge replay mismatch")
		}
		return out, true, nil
	}
	if e != sql.ErrNoRows {
		return out, false, e
	}
	var state []byte
	e = tx.QueryRowContext(ctx, "SELECT g.state FROM items i LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE i.id=? AND i.character_id=? AND i.space=0 AND i.slot=? AND i.template=?", c.SourceID, c.Role, c.SourceSlot, c.SourceTemplate).Scan(&state)
	if e != nil || !bytes.Equal(state, c.SourceBefore) {
		return out, false, fmt.Errorf("forge source changed: %v", e)
	}
	// Refuse if any secondary item metadata cannot be accounted for.
	for _, name := range []string{"item_random_options", "item_fusions"} {
		has, e := skinTable567(ctx, tx, name)
		if e != nil {
			return out, false, e
		}
		if has {
			var count int
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM "+name+" WHERE item_id=?", c.SourceID).Scan(&count); e != nil || count != 0 {
				return out, false, fmt.Errorf("forge secondary state: %s", name)
			}
		}
	}
	var quantity uint32
	e = tx.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=?", c.Role, c.MoldSlot, mold).Scan(&quantity)
	if e != nil || quantity != c.MoldBefore {
		return out, false, fmt.Errorf("forge mold changed: %v", e)
	}
	used, e := usedBagSlots(ctx, tx, c.Role)
	if e != nil {
		return out, false, e
	}
	var slot uint16
	for j := uint16(65); j <= 120; j++ {
		if !used[uint32(j)] {
			slot = j
			break
		}
	}
	if slot == 0 {
		return out, false, fmt.Errorf("consumable bag full")
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint16(raw, slot)
	binary.LittleEndian.PutUint32(raw[2:], product)
	binary.LittleEndian.PutUint32(raw[6:], 1)
	binary.LittleEndian.PutUint32(raw[14:], c.SourceTemplate)
	binary.LittleEndian.PutUint32(raw[56:], 2145916800)
	if _, e = tx.ExecContext(ctx, "DELETE FROM item_growth WHERE item_id=? AND character_id=?", c.SourceID, c.Role); e != nil {
		return out, false, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND character_id=?", c.SourceID, c.Role); e != nil {
		return out, false, e
	}
	if quantity == 1 {
		_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=?", c.Role, c.MoldSlot)
	} else {
		_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=?", c.Role, c.MoldSlot)
	}
	if e != nil {
		return out, false, e
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, e := tx.ExecContext(ctx, "INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,?,?,0,?)", c.Role, slot, product, fmt.Sprintf("weapon-skin-forge:%d:%s", c.Role, c.OperationKey))
	if e != nil {
		return out, false, e
	}
	id, e := result.LastInsertId()
	if e != nil {
		return out, false, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", id, c.Role, raw, now); e != nil {
		return out, false, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", c.Role, c.OperationKey, c.RequestHash, []byte{1}, now); e != nil {
		return out, false, e
	}
	return Item{ID: id, Slot: slot, Template: product, State: raw}, false, tx.Commit()
}
