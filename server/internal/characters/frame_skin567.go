package characters

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
)

type FrameSkinState567 struct {
	Character, Account []uint32
	Selected           [3]uint32
	Raid               []uint32
	Expiry             map[uint32]uint32
}
type FrameSkinFamily567 func(uint32) (byte, bool)

const frameSkinSelectionSchema567 = `CREATE TABLE IF NOT EXISTS frame_skin_selections_567(
    character_id INTEGER PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
    selected BLOB NOT NULL CHECK(length(selected)=12),
    raid BLOB NOT NULL CHECK(length(raid)%4=0))`

func frameSkinIDs567(b []byte) ([]uint32, error) {
	if len(b)%4 != 0 {
		return nil, fmt.Errorf("invalid stored frame skin array")
	}
	ids := make([]uint32, len(b)/4)
	for i := range ids {
		ids[i] = binary.LittleEndian.Uint32(b[i*4:])
	}
	return ids, nil
}
func frameSkinBlob567(ids []uint32) []byte {
	b := make([]byte, 4*len(ids))
	for i, id := range ids {
		binary.LittleEndian.PutUint32(b[i*4:], id)
	}
	return b
}
func frameSkinSort567(ids []uint32) []uint32 { slices.Sort(ids); return slices.Compact(ids) }
func (state FrameSkinState567) owns(id uint32) bool {
	return slices.Contains(state.Character, id) || slices.Contains(state.Account, id)
}

// Resolve actual account binding via migrated role IDs, not account-name or
// numerical guesses. A legacy account mapped to multiple live accounts is
// not considered safe to restore into either; character-owned rows still work.
func frameLegacyAccount567(ctx context.Context, tx *sql.Tx, account string) (int64, error) {
	has, e := skinTable567(ctx, tx, "legacy_character")
	if e != nil || !has {
		return 0, e
	}
	var n int
	var id int64
	e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT l.account_id),coalesce(min(l.account_id),0) FROM legacy_character l JOIN characters c ON c.id=l.character_id WHERE c.account=?`, account).Scan(&n, &id)
	if e != nil || n != 1 || id <= 0 {
		return 0, e
	}
	e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT c.account) FROM legacy_character l JOIN characters c ON c.id=l.character_id WHERE l.account_id=? AND c.account NOT LIKE 'deleted:%'`, id).Scan(&n)
	if e != nil || n != 1 {
		return 0, e
	}
	return id, nil
}
func readFrameSkins567(ctx context.Context, tx *sql.Tx, role int64, defaults [3]uint32, raidDefault uint32, family FrameSkinFamily567) (FrameSkinState567, error) {
	return readFrameSkinsAt567(ctx, tx, role, defaults, raidDefault, family, time.Now())
}
func readFrameSkinsAt567(ctx context.Context, tx *sql.Tx, role int64, defaults [3]uint32, raidDefault uint32, family FrameSkinFamily567, now time.Time) (FrameSkinState567, error) {
	var state FrameSkinState567
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return state, e
	}
	if family == nil {
		return state, fmt.Errorf("missing frame skin catalog")
	}
	for i, id := range defaults {
		f, ok := family(id)
		if !ok || f != byte(i) || id == 0 {
			return state, fmt.Errorf("invalid default frame family")
		}
	}
	if raidDefault != 0 {
		f, ok := family(raidDefault)
		if !ok || f != 3 {
			return state, fmt.Errorf("invalid default raid family")
		}
	}
	state.Character = append(state.Character, defaults[:]...)
	if raidDefault != 0 {
		state.Character = append(state.Character, raidDefault)
	}
	c, a, err := readFrameFontOwned567(ctx, tx, role, account, 0, func(id uint32) bool { f, ok := family(id); return ok && f <= 3 })
	if err != nil {
		return state, err
	}
	odysseySelected := false
	if f, valid := family(20078); valid && f == 0 {
		has, err := skinTable567(ctx, tx, "odyssey_frame567")
		if err != nil {
			return state, err
		}
		if has {
			err = tx.QueryRowContext(ctx, "SELECT selected FROM odyssey_frame567 WHERE character_id=?", role).Scan(&odysseySelected)
			if err != nil && err != sql.ErrNoRows {
				return state, err
			}
			if err == nil {
				state.Character = append(state.Character, 20078)
			}
		}
	}
	state.Character = append(state.Character, c...)
	state.Account = append(state.Account, a...)
	state.Character, state.Account, state.Expiry, e = readTimedFrameFontOwned567(ctx, tx, role, account, 0, func(id uint32) bool { f, ok := family(id); return ok && f <= 3 }, now, state.Character, state.Account)
	if e != nil {
		return state, e
	}
	state.Account = frameSkinSort567(state.Account)
	state.Character = frameSkinSort567(state.Character)
	// Keep one ownership instance per skin; innate defaults remain character
	// owned, other genuinely account-wide skins occupy the account list.
	state.Account = slices.DeleteFunc(state.Account, func(id uint32) bool { return slices.Contains(defaults[:], id) || id == raidDefault })
	state.Character = slices.DeleteFunc(state.Character, func(id uint32) bool { return slices.Contains(state.Account, id) })
	state.Selected = defaults
	if raidDefault != 0 {
		state.Raid = []uint32{raidDefault}
	}
	var selected, raid []byte
	has, e := skinTable567(ctx, tx, "frame_skin_selections_567")
	if e != nil {
		return state, e
	}
	live := false
	if has {
		e = tx.QueryRowContext(ctx, `SELECT selected,raid FROM frame_skin_selections_567 WHERE character_id=?`, role).Scan(&selected, &raid)
		if e != nil && e != sql.ErrNoRows {
			return state, e
		}
		live = e == nil
	}
	if !live {
		has, e = skinTable567(ctx, tx, "legacy_character_skin_selection")
		if e != nil {
			return state, e
		}
		if has {
			var n int
			if e = tx.QueryRowContext(ctx, `SELECT count(DISTINCT skin_ids) FROM legacy_character_skin_selection WHERE character_id=? AND category=0`, role).Scan(&n); e != nil {
				return state, e
			}
			if n == 1 {
				if e = tx.QueryRowContext(ctx, `SELECT skin_ids FROM legacy_character_skin_selection WHERE character_id=? AND category=0 LIMIT 1`, role).Scan(&selected); e != nil {
					return state, e
				}
			}
		}
		has, e = skinTable567(ctx, tx, "legacy_character_skin_raid_frame")
		if e != nil {
			return state, e
		}
		if has {
			rows, e := tx.QueryContext(ctx, `SELECT DISTINCT skin_id FROM legacy_character_skin_raid_frame WHERE character_id=? AND skin_id BETWEEN 1 AND 4294967294 ORDER BY skin_id`, role)
			if e != nil {
				return state, e
			}
			for rows.Next() {
				var id uint32
				if e = rows.Scan(&id); e != nil {
					rows.Close()
					return state, e
				}
				raid = append(raid, frameSkinBlob567([]uint32{id})...)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return state, e
			}
		}
	}
	if len(selected) == 12 {
		ids, e := frameSkinIDs567(selected)
		if e != nil {
			return state, e
		}
		for i, id := range ids {
			if f, ok := family(id); ok && f == byte(i) && state.owns(id) {
				state.Selected[i] = id
			}
		}
	}
	// The original Odyssey record can override slot0 only while no newer
	// unified frame selection exists. Preserve the other original slots.
	if !live && odysseySelected && state.owns(20078) {
		state.Selected[0] = 20078
	}
	if len(raid) > 0 {
		ids, e := frameSkinIDs567(raid)
		if e != nil {
			return state, e
		}
		var valid []uint32
		for _, id := range ids {
			if f, ok := family(id); ok && f == 3 && state.owns(id) {
				valid = append(valid, id)
			}
		}
		if len(valid) > 0 {
			state.Raid = frameSkinSort567(valid)
		}
	}
	return state, nil
}
func (s *Store) FrameSkins567(ctx context.Context, role int64, defaults [3]uint32, raidDefault uint32, family FrameSkinFamily567) (FrameSkinState567, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return FrameSkinState567{}, e
	}
	defer tx.Rollback()
	return readFrameSkins567(ctx, tx, role, defaults, raidDefault, family)
}

// Category0 C1565 normal selection and raid-list selection match old C#.
// No records are unlocked by selection; wrong role/family/ownership fails.
func (s *Store) SelectFrameSkins567(ctx context.Context, role int64, defaults [3]uint32, raidDefault uint32, family FrameSkinFamily567, kind uint32, ids [20]uint32) (FrameSkinState567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return FrameSkinState567{}, e
	}
	defer tx.Rollback()
	state, e := readFrameSkins567(ctx, tx, role, defaults, raidDefault, family)
	if e != nil {
		return state, e
	}
	f, ok := family(ids[0])
	if f == 3 && ok && (kind == 0 || kind == 4) && slices.Equal(ids[1:], make([]uint32, 19)) {
		if !state.owns(ids[0]) {
			return state, fmt.Errorf("raid frame not owned")
		}
		if kind == 0 {
			if !slices.Contains(state.Raid, ids[0]) {
				state.Raid = append(state.Raid, ids[0])
			}
		} else {
			state.Raid = slices.DeleteFunc(state.Raid, func(id uint32) bool { return id == ids[0] })
		}
		if len(state.Raid) == 0 && raidDefault != 0 {
			state.Raid = []uint32{raidDefault}
		}
		state.Raid = frameSkinSort567(state.Raid)
	} else {
		if kind != 0 || !slices.Equal(ids[3:], make([]uint32, 17)) {
			return state, fmt.Errorf("unsupported frame selection context")
		}
		// Native 56.7.15 C1565 sends the clicked family first, then the
		// other active families (stage57 seq63/67/76). N1546 and storage
		// remain canonical party/request/character-info order.
		var selected [3]uint32
		for _, id := range ids[:3] {
			f, ok := family(id)
			if !ok || f >= 3 || selected[f] != 0 || !state.owns(id) {
				return state, fmt.Errorf("frame is not owned or wrong family")
			}
			selected[f] = id
		}
		state.Selected = selected
	}
	if has, err := skinTable567(ctx, tx, "odyssey_frame567"); err != nil {
		return state, err
	} else if has {
		if _, err = tx.ExecContext(ctx, "UPDATE odyssey_frame567 SET selected=? WHERE character_id=?", state.Selected[0] == 20078, role); err != nil {
			return state, err
		}
	}
	if _, e = tx.ExecContext(ctx, frameSkinSelectionSchema567); e != nil {
		return state, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO frame_skin_selections_567(character_id,selected,raid) VALUES(?,?,?) ON CONFLICT(character_id) DO UPDATE SET selected=excluded.selected,raid=excluded.raid`, role, frameSkinBlob567(state.Selected[:]), frameSkinBlob567(state.Raid)); e != nil {
		return state, e
	}
	if e = tx.Commit(); e != nil {
		return state, e
	}
	return state, nil
}
