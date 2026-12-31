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
// Groups 19 and 20 hold character-only lists of command-locked skill IDs.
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

// Existing hotkeys_cn tables constrain the group IDs to 3, 4 and 7. Store
// the new character-only groups separately, without rebuilding that table.
const skillLocksCNSchema = `CREATE TABLE IF NOT EXISTS skill_locks_cn(
	account TEXT NOT NULL,
	character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE CHECK(character_id>0),
	group_id INTEGER NOT NULL CHECK(group_id IN (19,20)),
	bindings BLOB NOT NULL CHECK(typeof(bindings)='blob' AND length(bindings)<=512 AND length(bindings)%4=0),
	PRIMARY KEY(account,character_id,group_id)) WITHOUT ROWID`

func IsSkillLockGroupCN(group byte) bool {
	return group == 19 || group == 20
}

func hotkeyTableCN(group byte) (table, schema string) {
	if IsSkillLockGroupCN(group) {
		return "skill_locks_cn", skillLocksCNSchema
	}
	return "hotkeys_cn", hotkeysCNSchema
}

func HotkeyShapeCN(group byte) (slots, width int) {
	switch group {
	case 3, 4:
		return 158, 2
	case 7:
		return 10, 60
	case 19, 20:
		return 128, 2
	}
	return 0, 0
}

// Each lock group has two pages of 64 positions. The client addresses
// skills within a per-page 512-element flag array. 0xffff ends a list.
func ValidHotkeyEntryCN(group byte, slot uint16, value []byte) bool {
	n, width := HotkeyShapeCN(group)
	if int(slot) >= n || len(value) != width {
		return false
	}
	if IsSkillLockGroupCN(group) {
		id := binary.LittleEndian.Uint16(value)
		return id < 512 || id == 0xffff
	}
	return true
}

func readHotkeysCN(ctx context.Context, tx *sql.Tx, role int64, group byte) (HotkeysCN, string, error) {
	limit, width := HotkeyShapeCN(group)
	if role <= 0 || limit == 0 {
		return HotkeysCN{}, "", fmt.Errorf("invalid hotkey owner or group")
	}
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return HotkeysCN{}, "", err
	}
	table, schema := hotkeyTableCN(group)
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return HotkeysCN{}, "", err
	}
	rows, err := tx.QueryContext(ctx, `SELECT character_id,bindings FROM `+table+`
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
		if len(data)%stride != 0 || len(data)/stride > limit {
			return HotkeysCN{}, "", fmt.Errorf("invalid hotkey data length for group %d", group)
		}
		values := make(map[uint16][]byte, len(data)/stride)
		for len(data) != 0 {
			id := binary.LittleEndian.Uint16(data)
			if !ValidHotkeyEntryCN(group, id, data[2:stride]) || values[id] != nil {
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
	limit, width := HotkeyShapeCN(group)
	if scope > 1 || limit == 0 || len(changes) > limit || (scope != 0 && IsSkillLockGroupCN(group)) {
		return HotkeysCN{}, fmt.Errorf("invalid hotkey scope, group or count")
	}
	for id, value := range changes {
		if !ValidHotkeyEntryCN(group, id, value) {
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
	if (group == 7 || IsSkillLockGroupCN(group)) && len(changes) == 0 {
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
	table, _ := hotkeyTableCN(group)
	if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+`(account,character_id,group_id,bindings)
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
