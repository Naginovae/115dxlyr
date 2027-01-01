package characters

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/catalog"
)

type CutsceneEmoteState567 struct {
	CutsceneCharacter, CutsceneAccount []uint32
	EmoteCharacter, EmoteAccount       []uint32
	Cutscenes                          [20]uint32
	Emotes                             [4]uint32
}

const cutsceneEmoteSchema567 = `
CREATE TABLE IF NOT EXISTS cutscene_emote_character_owned_567(character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,skin_id INTEGER NOT NULL CHECK(skin_id BETWEEN 1 AND 4294967294),PRIMARY KEY(character_id,skin_id));
CREATE TABLE IF NOT EXISTS cutscene_emote_account_owned_567(account TEXT NOT NULL,skin_id INTEGER NOT NULL CHECK(skin_id BETWEEN 1 AND 4294967294),PRIMARY KEY(account,skin_id));
CREATE TABLE IF NOT EXISTS cutscene_emote_selections_567(character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,category INTEGER NOT NULL CHECK(category IN (1,3)),skin_ids BLOB NOT NULL CHECK((category=1 AND length(skin_ids)=80) OR (category=3 AND length(skin_ids)=16)),PRIMARY KEY(character_id,category));`

func (state CutsceneEmoteState567) owns(page byte, id uint32) bool {
	if id == 0 {
		return true
	}
	if page == 1 {
		return slices.Contains(state.CutsceneCharacter, id) || slices.Contains(state.CutsceneAccount, id)
	}
	if page == 3 {
		return slices.Contains(state.EmoteCharacter, id) || slices.Contains(state.EmoteAccount, id)
	}
	return false
}
func (state CutsceneEmoteState567) ownsAccount(page byte, id uint32) bool {
	if page == 1 {
		return slices.Contains(state.CutsceneAccount, id)
	}
	if page == 3 {
		return slices.Contains(state.EmoteAccount, id)
	}
	return false
}
func readCutsceneEmotes567(ctx context.Context, tx *sql.Tx, role int64, c *catalog.CutsceneEmoteCatalog567) (CutsceneEmoteState567, error) {
	var s CutsceneEmoteState567
	if c == nil || !c.Fits(1, 0, c.SecondDefault) || !c.Fits(1, 10, c.FirstDefault) || c.SecondDefault == 0 || c.FirstDefault == 0 {
		return s, fmt.Errorf("missing or invalid skin catalog")
	}
	account, e := accountForCera(ctx, tx, role)
	if e != nil {
		return s, e
	}
	legacy, e := frameLegacyAccount567(ctx, tx, account)
	if e != nil {
		return s, e
	}
	for _, src := range []struct {
		table, key string
		owner      any
		acct       bool
	}{
		{"legacy_character_skin", "character_id", role, false},
		{"legacy_account_skin", "account_id", legacy, true},
		{"cutscene_emote_character_owned_567", "character_id", role, false},
		{"cutscene_emote_account_owned_567", "account", account, true},
	} {
		if src.table == "legacy_account_skin" && legacy <= 0 {
			continue
		}
		ok, err := skinTable567(ctx, tx, src.table)
		if err != nil {
			return s, err
		}
		if !ok {
			continue
		}
		rows, err := tx.QueryContext(ctx, "SELECT DISTINCT skin_id FROM "+src.table+" WHERE "+src.key+"=? AND skin_id BETWEEN 1 AND 4294967294", src.owner)
		if err != nil {
			return s, err
		}
		for rows.Next() {
			var id uint32
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return s, err
			}
			page, ok := c.Page(id)
			if !ok || c.Default(id) {
				continue
			}
			switch page {
			case 1:
				if src.acct {
					s.CutsceneAccount = append(s.CutsceneAccount, id)
				} else {
					s.CutsceneCharacter = append(s.CutsceneCharacter, id)
				}
			case 3:
				if src.acct {
					s.EmoteAccount = append(s.EmoteAccount, id)
				} else {
					s.EmoteCharacter = append(s.EmoteCharacter, id)
				}
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return s, err
		}
	}
	s.CutsceneAccount = frameSkinSort567(s.CutsceneAccount)
	s.EmoteAccount = frameSkinSort567(s.EmoteAccount)
	s.CutsceneCharacter = frameSkinSort567(append(s.CutsceneCharacter, c.SecondDefault, c.FirstDefault))
	s.EmoteCharacter = frameSkinSort567(s.EmoteCharacter)
	s.CutsceneCharacter = slices.DeleteFunc(s.CutsceneCharacter, func(id uint32) bool { return slices.Contains(s.CutsceneAccount, id) })
	s.EmoteCharacter = slices.DeleteFunc(s.EmoteCharacter, func(id uint32) bool { return slices.Contains(s.EmoteAccount, id) })
	s.Cutscenes[0], s.Cutscenes[10] = c.SecondDefault, c.FirstDefault
	for _, category := range []uint32{1, 3} {
		var b []byte
		live := false
		has, err := skinTable567(ctx, tx, "cutscene_emote_selections_567")
		if err != nil {
			return s, err
		}
		if has {
			err = tx.QueryRowContext(ctx, "SELECT skin_ids FROM cutscene_emote_selections_567 WHERE character_id=? AND category=?", role, category).Scan(&b)
			if err != nil && err != sql.ErrNoRows {
				return s, err
			}
			live = err == nil
		}
		if !live {
			table := "legacy_character_skin_selection_ext"
			where := "character_id=? AND category=3"
			if category == 1 {
				table = "legacy_character_skin_cutscene"
				where = "character_id=?"
			}
			has, err = skinTable567(ctx, tx, table)
			if err != nil {
				return s, err
			}
			if has {
				var n int
				if err = tx.QueryRowContext(ctx, "SELECT count(DISTINCT skin_ids) FROM "+table+" WHERE "+where, role).Scan(&n); err != nil {
					return s, err
				}
				if n == 1 {
					if err = tx.QueryRowContext(ctx, "SELECT skin_ids FROM "+table+" WHERE "+where+" LIMIT 1", role).Scan(&b); err != nil {
						return s, err
					}
				}
			}
		}
		var target []uint32
		if category == 1 {
			target = s.Cutscenes[:]
		} else {
			target = s.Emotes[:]
		}
		if len(b) != len(target)*4 {
			continue
		}
		values, err := frameSkinIDs567(b)
		if err != nil {
			return s, err
		}
		// Exactly like old ResolveSelected: zero is a real empty slot in these
		// categories. An invalid saved value becomes zero, never a fabricated skin.
		for slot, id := range values {
			target[slot] = 0
			if c.Fits(category, slot, id) && s.owns(byte(category), id) {
				target[slot] = id
			}
		}
	}
	return s, nil
}
func (s *Store) CutsceneEmotes567(ctx context.Context, role int64, c *catalog.CutsceneEmoteCatalog567) (CutsceneEmoteState567, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return CutsceneEmoteState567{}, e
	}
	defer tx.Rollback()
	return readCutsceneEmotes567(ctx, tx, role, c)
}

func (s *Store) SelectCutsceneEmote567(ctx context.Context, role int64, c *catalog.CutsceneEmoteCatalog567, category uint32, ids []uint32) (CutsceneEmoteState567, error) {
	var empty CutsceneEmoteState567
	if category != 1 && category != 3 || category == 1 && len(ids) != 20 || category == 3 && len(ids) != 4 {
		return empty, fmt.Errorf("invalid skin selection width")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback()
	state, e := readCutsceneEmotes567(ctx, tx, role, c)
	if e != nil {
		return empty, e
	}
	for slot, id := range ids {
		if !c.Fits(category, slot, id) || !state.owns(byte(category), id) {
			return empty, fmt.Errorf("skin selection family or ownership mismatch")
		}
	}
	if _, e = tx.ExecContext(ctx, cutsceneEmoteSchema567); e != nil {
		return empty, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO cutscene_emote_selections_567 VALUES(?,?,?) ON CONFLICT(character_id,category) DO UPDATE SET skin_ids=excluded.skin_ids", role, category, frameSkinBlob567(ids)); e != nil {
		return empty, e
	}
	if category == 1 {
		copy(state.Cutscenes[:], ids)
	} else {
		copy(state.Emotes[:], ids)
	}
	return state, tx.Commit()
}

type CutsceneEmoteRegistration567 struct {
	Role           int64
	Slot           uint16
	Rule           catalog.CutsceneEmoteUnlock567
	Key            string
	Hash, Response []byte
	Now            time.Time
}

// Apply all new IDs and debit exactly one owned consumable in one transaction.
// The scope check mirrors SqliteSkinStore.Unlock: an account unlock may promote
// an already-character-owned skin to account ownership; a character unlock
// cannot add an account-owned ID. A wholly owned bundle never consumes.
func (s *Store) RegisterCutsceneEmote567(ctx context.Context, c *catalog.CutsceneEmoteCatalog567, u CutsceneEmoteRegistration567) (CutsceneEmoteState567, bool, error) {
	var empty CutsceneEmoteState567
	r := u.Rule
	if c == nil || u.Role <= 0 || u.Slot < 3 || u.Slot > 120 || r.Template == 0 || r.Page != 1 && r.Page != 3 || len(r.IDs) == 0 || u.Key == "" || len(u.Hash) != 32 || len(u.Response) != 16 || u.Now.IsZero() {
		return empty, false, fmt.Errorf("invalid skin registration use")
	}
	seen := map[uint32]bool{}
	for _, id := range r.IDs {
		p, ok := c.Page(id)
		if !ok || p != r.Page || c.Default(id) || seen[id] {
			return empty, false, fmt.Errorf("invalid skin registration IDs")
		}
		seen[id] = true
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return empty, false, e
	}
	defer tx.Rollback()
	state, e := readCutsceneEmotes567(ctx, tx, u.Role, c)
	if e != nil {
		return empty, false, e
	}
	var h, b []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", u.Role, u.Key).Scan(&h, &b)
	if e == nil {
		if !bytes.Equal(h, u.Hash) || !bytes.Equal(b, u.Response) {
			return empty, false, fmt.Errorf("skin registration replay mismatch")
		}
		return state, true, nil
	}
	if e != sql.ErrNoRows {
		return empty, false, e
	}
	account, e := accountForCera(ctx, tx, u.Role)
	if e != nil {
		return empty, false, e
	}
	var fresh []uint32
	for _, id := range r.IDs {
		if r.AccountWide {
			if !state.ownsAccount(r.Page, id) {
				fresh = append(fresh, id)
			}
		} else if !state.owns(r.Page, id) {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		return empty, false, fmt.Errorf("all skin registration IDs already owned")
	}
	if _, e = tx.ExecContext(ctx, cutsceneEmoteSchema567); e != nil {
		return empty, false, e
	}
	if r.CooldownMS > 0 {
		key := fmt.Sprintf("item:%d", r.Template)
		if r.CooldownGroup > 0 {
			key = fmt.Sprintf("group:%d", r.CooldownGroup)
		}
		if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS character_item_cooldown(character_id INTEGER NOT NULL,cooldown_key TEXT NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(character_id,cooldown_key))"); e != nil {
			return empty, false, e
		}
		var prior int64
		if e = tx.QueryRowContext(ctx, "SELECT coalesce(max(until_ms),0) FROM character_item_cooldown WHERE character_id=? AND cooldown_key=?", u.Role, key).Scan(&prior); e != nil {
			return empty, false, e
		}
		has, e := skinTable567(ctx, tx, "legacy_character_item_cooldown")
		if e != nil {
			return empty, false, e
		}
		if has {
			var legacy int64
			if e = tx.QueryRowContext(ctx, "SELECT coalesce(max(until_ms),0) FROM legacy_character_item_cooldown WHERE character_id=? AND cooldown_key=?", u.Role, key).Scan(&legacy); e != nil {
				return empty, false, e
			}
			if legacy > prior {
				prior = legacy
			}
		}
		if prior > u.Now.UnixMilli() {
			return empty, false, fmt.Errorf("skin registration on cooldown")
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO character_item_cooldown VALUES(?,?,?) ON CONFLICT(character_id,cooldown_key) DO UPDATE SET until_ms=excluded.until_ms", u.Role, key, u.Now.UnixMilli()+int64(r.CooldownMS)); e != nil {
			return empty, false, e
		}
	}
	if _, e = consumeMedicine(ctx, tx, u.Role, u.Slot, r.Template); e != nil {
		return empty, false, e
	}
	for _, id := range fresh {
		if r.AccountWide {
			_, e = tx.ExecContext(ctx, "INSERT INTO cutscene_emote_account_owned_567 VALUES(?,?)", account, id)
		} else {
			_, e = tx.ExecContext(ctx, "INSERT INTO cutscene_emote_character_owned_567 VALUES(?,?)", u.Role, id)
		}
		if e != nil {
			return empty, false, e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", u.Role, u.Key, u.Hash, u.Response, u.Now.UTC().Format(time.RFC3339Nano)); e != nil {
		return empty, false, e
	}
	state, e = readCutsceneEmotes567(ctx, tx, u.Role, c)
	if e != nil {
		return empty, false, e
	}
	return state, false, tx.Commit()
}
