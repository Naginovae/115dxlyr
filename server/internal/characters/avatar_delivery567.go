package characters

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"time"
)

// Exact native client equipment part types, not a name or substring match.
func AvatarPartKind(kind string) (byte, bool) {
	switch kind {
	case "[hat avatar]":
		return 0, true
	case "[hair avatar]":
		return 1, true
	case "[face avatar]":
		return 2, true
	case "[coat avatar]":
		return 3, true
	case "[pants avatar]":
		return 4, true
	case "[shoes avatar]":
		return 5, true
	case "[breast avatar]":
		return 6, true
	case "[waist avatar]":
		return 7, true
	case "[skin avatar]":
		return 8, true
	case "[aurora avatar]":
		return 9, true
	case "[weapon avatar]":
		return 10, true
	case "[aura skin avatar]":
		return 11, true
	}
	return 0, false
}
func (a MailAttachment) IsAvatarAttachment() bool {
	_, ok := AvatarPartKind(a.Kind)
	return a.Equipment && ok && (a.Space == 0 || a.Space == 1)
}

// Every new GM/mail outfit instance has a real avatar bag address and full state.
// The option in core[11:13] is the verified PVF option, not gear durability.
func placeMailedAvatar(ctx context.Context, tx *sql.Tx, role int64, a MailAttachment, origin string) (Item, error) {
	var it Item
	if !a.IsAvatarAttachment() || a.hasGrowth() || !a.validGrowth() {
		return it, fmt.Errorf("invalid avatar attachment")
	}
	it, e := placeAvatar(ctx, tx, role, a.Template, origin)
	if e != nil {
		return it, e
	}
	// The current unexpanded native inventory has 120 visible slots.
	// Never create an invisible item; leave existing expanded/legacy rows intact.
	if it.Slot >= 120 {
		return Item{}, fmt.Errorf("visible avatar inventory full")
	}
	it.Durability = a.Durability
	if _, e = tx.ExecContext(ctx, "UPDATE items SET durability=? WHERE id=? AND character_id=? AND space=1", it.Durability, it.ID, role); e != nil {
		return Item{}, e
	}
	state := a.EquipmentItem(it.Slot).State
	if len(state) == 0 {
		state = make([]byte, 212)
		binary.LittleEndian.PutUint16(state, it.Slot)
		binary.LittleEndian.PutUint32(state[2:], it.Template)
		binary.LittleEndian.PutUint16(state[11:], it.Durability)
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)", it.ID, role, state, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		return Item{}, e
	}
	it.State = state
	return it, nil
}
