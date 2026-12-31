package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
)

// HotkeysCN keeps absence (nil) distinct from a saved, empty profile.
// Actions in groups 3 and 4 contain a two-byte key, including explicit
// unbindings. Group 7 contains fixed-width chat text in the client encoding.
type HotkeysCN struct {
	Account, Character map[uint16][]byte
}

// Character zero holds the account defaults. Keep the account on character
// rows too, so that a role moving to a different account cannot inherit data.
const hotkeysCNSchema = `CREATE TABLE IF NOT EXISTS hotkeys_cn(
	account TEXT NOT NULL,
	character_id INTEGER NOT NULL CHECK(character_id>=0),
	group_id INTEGER NOT NULL CHECK(group_id IN (3,4,7)),
	bindings BLOB NOT NULL CHECK(typeof(bindings)='blob' AND
		((group_id IN (3,4) AND length(bindings)<=632 AND length(bindings)%4=0) OR
		 (group_id=7 AND length(bindings)<=620 AND length(bindings)%62=0))),
	PRIMARY KEY(account,character_id,group_id)) WITHOUT ROWID`

func hotkeyShapeCN(group byte) (limit uint16, width int) {
	switch group {
	case 3, 4:
		return 158, 2
	case 7:
		return 10, 60
	}
	return 0, 0
}

func readHotkeysCN(ctx context.Context, tx *sql.Tx, role int64, group byte) (HotkeysCN, string, error) {
	limit, width := hotkeyShapeCN(group)
	if role <= 0 || limit == 0 {
		return HotkeysCN{}, "", fmt.Errorf("invalid hotkey owner or group")
	}
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return HotkeysCN{}, "", err
	}
	if _, err := tx.ExecContext(ctx, hotkeysCNSchema); err != nil {
		return HotkeysCN{}, "", err
	}
	rows, err := tx.QueryContext(ctx, `SELECT character_id,bindings FROM hotkeys_cn
		WHERE account=? AND character_id IN (0,?) AND group_id=?`, account, role, group)
	if err != nil {
		return HotkeysCN{}, "", err
	}
	defer rows.Close()
	var snapshot HotkeysCN
	for rows.Next() {
		var owner int64
		var data []byte
		if err := rows.Scan(&owner, &data); err != nil {
			return HotkeysCN{}, "", err
		}
		stride := 2 + width
		if len(data)%stride != 0 || len(data)/stride > int(limit) {
			return HotkeysCN{}, "", fmt.Errorf("invalid hotkey data length for group %d", group)
		}
		values := make(map[uint16][]byte, len(data)/stride)
		for len(data) != 0 {
			id := binary.LittleEndian.Uint16(data)
			if id >= limit || values[id] != nil {
				return HotkeysCN{}, "", fmt.Errorf("invalid or repeated hotkey %d in group %d", id, group)
			}
			values[id] = data[2:stride:stride]
			data = data[stride:]
		}
		if owner == 0 {
			snapshot.Account = values
		} else {
			snapshot.Character = values
		}
	}
	return snapshot, account, rows.Err()
}

func (s *Store) LoadHotkeysCN(ctx context.Context, role int64, group byte) (HotkeysCN, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return HotkeysCN{}, err
	}
	defer tx.Rollback()
	snapshot, _, err := readHotkeysCN(ctx, tx, role, group)
	if err != nil {
		return HotkeysCN{}, err
	}
	return snapshot, tx.Commit()
}

// SaveHotkeysCN merges only the changed slots into the requested scope.
// Saving account keyboard settings switches this character back to shared
// bindings for that group. Chat shortcuts retain their own per-role overrides.
func (s *Store) SaveHotkeysCN(ctx context.Context, role int64, scope, group byte, changes map[uint16][]byte) (HotkeysCN, error) {
	limit, width := hotkeyShapeCN(group)
	if scope > 1 || limit == 0 || len(changes) > int(limit) {
		return HotkeysCN{}, fmt.Errorf("invalid hotkey scope, group or count")
	}
	for id, value := range changes {
		if id >= limit || len(value) != width {
			return HotkeysCN{}, fmt.Errorf("invalid hotkey slot %d in group %d", id, group)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return HotkeysCN{}, err
	}
	defer tx.Rollback()
	snapshot, account, err := readHotkeysCN(ctx, tx, role, group)
	if err != nil {
		return HotkeysCN{}, err
	}
	if group == 7 && len(changes) == 0 {
		return snapshot, tx.Commit()
	}
	owner, target := role, &snapshot.Character
	if scope == 1 {
		owner, target = 0, &snapshot.Account
	}
	if *target == nil {
		*target = make(map[uint16][]byte)
	}
	for id, value := range changes {
		(*target)[id] = bytes.Clone(value)
	}
	data := make([]byte, 0, len(*target)*(2+width))
	for _, id := range slices.Sorted(maps.Keys(*target)) {
		data = binary.LittleEndian.AppendUint16(data, id)
		data = append(data, (*target)[id]...)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO hotkeys_cn(account,character_id,group_id,bindings)
		VALUES(?,?,?,?) ON CONFLICT(account,character_id,group_id)
		DO UPDATE SET bindings=excluded.bindings`, account, owner, group, data); err != nil {
		return HotkeysCN{}, err
	}
	if scope == 1 && group != 7 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM hotkeys_cn WHERE account=? AND character_id=? AND group_id=?`, account, role, group); err != nil {
			return HotkeysCN{}, err
		}
		snapshot.Character = nil
	}
	return snapshot, tx.Commit()
}
