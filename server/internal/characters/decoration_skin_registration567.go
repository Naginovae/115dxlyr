package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

var ErrDecorationSkinOwned567 = errors.New("decoration skin already owned")

type DecorationSkinReceipt567 struct {
	Category byte
	Item     Item
	Replayed bool
}

func (s *Store) RegisterDecorationSkin567(ctx context.Context, role int64, cat *catalog.DecorationSkinCatalog567, slot uint16, key string, identity []byte, check func(uint32, byte, uint32, []byte) (catalog.DecorationSkinRegistration567, error)) (DecorationSkinReceipt567, error) {
	var result DecorationSkinReceipt567
	result.Item.Slot = slot
	if cat == nil || slot < 3 || key == "" || len(identity) == 0 || check == nil {
		return result, fmt.Errorf("invalid decoration registration")
	}
	h := sha256.Sum256(identity)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return result, e
	}
	defer tx.Rollback()
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return result, e
	}
	var oldHash, reply []byte
	e = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, key).Scan(&oldHash, &reply)
	if e == nil {
		if !bytes.Equal(oldHash, h[:]) || len(reply) != 9 || reply[0] != 7 && reply[0] != 8 {
			return result, fmt.Errorf("decoration skin use replay conflict")
		}
		result.Category = reply[0]
		result.Item.Template = binary.LittleEndian.Uint32(reply[1:])
		result.Item.Quantity = binary.LittleEndian.Uint32(reply[5:])
		result.Replayed = true
		return result, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return result, e
	}
	var level byte
	if e = tx.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account=?`, role, account).Scan(&level); e != nil {
		return result, e
	}
	i := &result.Item
	if e = tx.QueryRowContext(ctx, `SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?`, role, slot).Scan(&i.Template, &i.Quantity); e != nil {
		return result, e
	}
	has, e := skinTable567(ctx, tx, "account_vault_stack_state")
	if e != nil {
		return result, e
	}
	if has {
		e = tx.QueryRowContext(ctx, `SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?`, role, slot, i.Template).Scan(&i.State)
		if e != nil && e != sql.ErrNoRows {
			return result, e
		}
	}
	if len(i.State) != 0 && (len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[2:]) != i.Template || binary.LittleEndian.Uint32(i.State[6:]) != i.Quantity) {
		return result, fmt.Errorf("invalid decoration source instance")
	}
	r, e := check(i.Template, level, i.Quantity, i.State)
	if e != nil || i.Quantity == 0 {
		return result, fmt.Errorf("decoration ticket eligibility: %v", e)
	}
	if f, ok := cat.Family(r.Skin); !ok || f != r.Category || r.Skin == cat.Defaults[r.Category] {
		return result, fmt.Errorf("invalid decoration skin family")
	}
	state, e := readDecorationSkins567(ctx, tx, role, r.Category, cat)
	if e != nil {
		return result, e
	}
	if state.Owns(r.Skin) {
		return result, ErrDecorationSkinOwned567
	}
	if _, e = tx.ExecContext(ctx, decorationOwnedSchema567); e != nil {
		return result, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO decoration_skin_account_567(account,skin_id) VALUES(?,?)`, account, r.Skin); e != nil {
		return result, e
	}
	i.Quantity--
	if i.Quantity == 0 {
		_, e = tx.ExecContext(ctx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?`, role, slot, i.Template)
		if e == nil && has {
			_, e = tx.ExecContext(ctx, `DELETE FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=? AND template=?`, role, slot, i.Template)
		}
	} else {
		_, e = tx.ExecContext(ctx, `UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?`, i.Quantity, role, slot, i.Template)
		if e == nil && len(i.State) == 212 {
			binary.LittleEndian.PutUint32(i.State[6:], i.Quantity)
			_, e = tx.ExecContext(ctx, `UPDATE account_vault_stack_state SET state=? WHERE character_id=? AND space=0 AND slot=? AND template=?`, i.State, role, slot, i.Template)
		}
	}
	if e != nil {
		return result, e
	}
	result.Category = r.Category
	reply = binary.LittleEndian.AppendUint32([]byte{r.Category}, i.Template)
	reply = binary.LittleEndian.AppendUint32(reply, i.Quantity)
	if _, e = tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)`, role, key, h[:], reply, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		return result, e
	}
	return result, tx.Commit()
}
