package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
)

type AvatarPresetBinding567 struct {
	Position   byte
	Main, Look int64
}
type AvatarPresetPage567 struct {
	Name     []byte
	Bindings []AvatarPresetBinding567
}
type AvatarPresetState567 struct {
	Active byte
	Pages  []AvatarPresetPage567
}
type AvatarPresetRef567 struct {
	Present bool
	Space   byte
	Slot    uint16
}
type AvatarPresetEdit567 struct {
	Op          uint16
	Page, Other byte
	Name        []byte
	Reset       bool
	Refs        [24]AvatarPresetRef567
}

const presetSchema567 = `CREATE TABLE IF NOT EXISTS avatar_presets_567(character_id INTEGER PRIMARY KEY REFERENCES characters(id),state BLOB NOT NULL); CREATE TABLE IF NOT EXISTS avatar_preset_receipts_567(character_id INTEGER NOT NULL,opkey TEXT NOT NULL,digest BLOB NOT NULL,PRIMARY KEY(character_id,opkey));`

func presetRead567(ctx context.Context, tx *sql.Tx, role int64) (AvatarPresetState567, error) {
	st := AvatarPresetState567{Active: 255, Pages: make([]AvatarPresetPage567, 1)}
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=?)", role).Scan(&exists); e != nil || !exists {
		return st, fmt.Errorf("unknown preset owner")
	}
	if _, e := tx.ExecContext(ctx, presetSchema567); e != nil {
		return st, e
	}
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT state FROM avatar_presets_567 WHERE character_id=?", role).Scan(&raw)
	if e == sql.ErrNoRows {
		return st, nil
	}
	if e != nil {
		return st, e
	}
	if e = json.Unmarshal(raw, &st); e != nil {
		return st, e
	}
	if len(st.Pages) < 1 || len(st.Pages) > 10 || st.Active != 255 && int(st.Active) >= len(st.Pages) {
		return st, fmt.Errorf("invalid preset state")
	}
	return st, nil
}
func (s *Store) AvatarPreset567(ctx context.Context, role int64) (AvatarPresetState567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return AvatarPresetState567{}, e
	}
	defer tx.Rollback()
	st, e := presetRead567(ctx, tx, role)
	if e != nil {
		return st, e
	}
	return st, tx.Commit()
}

// Validity is checked against the same owned item snapshot as each mutation.
// A callback may impose further current PVF job/expiry restrictions.
func (s *Store) EditAvatarPreset567(ctx context.Context, role int64, req AvatarPresetEdit567, key string, identity []byte, classify AvatarClassifier, validate func(Item) bool, preview func([]Item) error) (AvatarPresetState567, error) {
	var st AvatarPresetState567
	if key == "" || len(identity) == 0 || classify == nil || validate == nil {
		return st, fmt.Errorf("missing preset validation")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return st, e
	}
	defer tx.Rollback()
	st, e = presetRead567(ctx, tx, role)
	if e != nil {
		return st, e
	}
	digest := sha256.Sum256(identity)
	var old []byte
	e = tx.QueryRowContext(ctx, "SELECT digest FROM avatar_preset_receipts_567 WHERE character_id=? AND opkey=?", role, key).Scan(&old)
	if e == nil {
		if !bytes.Equal(old, digest[:]) {
			return st, fmt.Errorf("preset receipt conflict")
		}
		return st, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return st, e
	}
	if int(req.Page) >= len(st.Pages) {
		return st, fmt.Errorf("locked preset")
	}
	page := &st.Pages[req.Page]
	items, e := inventoryItems(ctx, tx, role)
	if e != nil {
		return st, e
	}
	byID := map[int64]Item{}
	for _, it := range items {
		if it.ID > 0 && (it.Space == 1 || it.Space == 3 && it.Slot < 12) {
			byID[it.ID] = it
		}
	}
	wearable := func(it Item, pos byte) (bool, bool) {
		p, c, ok := classify(it.Template)
		return c, ok && p == pos && it.ID > 0 && validate(it)
	}
	switch req.Op {
	case 1585:
		if len(req.Name) < 1 || len(req.Name) > 64 || bytes.Contains(req.Name, []byte{0}) {
			return st, fmt.Errorf("invalid preset name")
		}
		page.Name = append([]byte(nil), req.Name...)
	case 1587:
		if req.Other == req.Page || int(req.Other) >= len(st.Pages) {
			return st, fmt.Errorf("invalid swap")
		}
		st.Pages[req.Page], st.Pages[req.Other] = st.Pages[req.Other], st.Pages[req.Page]
		if st.Active == req.Page {
			st.Active = req.Other
		} else if st.Active == req.Other {
			st.Active = req.Page
		}
	case 2096:
		bindings := []AvatarPresetBinding567{}
		used := map[int64]bool{}
		for pos := byte(0); pos < 12; pos++ {
			var ids [2]int64
			for j, ref := range []AvatarPresetRef567{req.Refs[pos], req.Refs[pos+12]} {
				if !ref.Present {
					continue
				}
				it, ok := avatarEndpoints(items, ref.Space, ref.Slot)
				if _, good := wearable(it, pos); !ok || !good || used[it.ID] || !(ref.Space == 1 || ref.Space == 3 && ref.Slot < 12) {
					return st, fmt.Errorf("invalid preset item")
				}
				used[it.ID] = true
				ids[j] = it.ID
			}
			if ids[0] == 0 {
				if ids[1] != 0 {
					return st, fmt.Errorf("look without clone")
				}
				continue
			}
			c, _ := wearable(byID[ids[0]], pos)
			if ids[1] != 0 {
				lc, _ := wearable(byID[ids[1]], pos)
				if !c || lc || byID[ids[1]].Space != 1 {
					return st, fmt.Errorf("invalid clone look")
				}
			}
			bindings = append(bindings, AvatarPresetBinding567{pos, ids[0], ids[1]})
		}
		page.Bindings = bindings
	case 1586:
		if req.Reset {
			*page = AvatarPresetPage567{}
			if st.Active == req.Page {
				st.Active = 255
			}
			break
		}
		links, e := avatarRelations(ctx, tx, role)
		if e != nil {
			return st, e
		}
		desired := map[int64]uint16{}
		looks := map[int64]int64{}
		used := map[int64]bool{}
		positions := map[byte]bool{}
		for _, b := range page.Bindings {
			main := byID[b.Main]
			c, ok := wearable(main, b.Position)
			if b.Position >= 12 || positions[b.Position] || used[b.Main] || !ok {
				return st, fmt.Errorf("preset item no longer wearable")
			}
			positions[b.Position] = true
			used[b.Main] = true
			desired[b.Main] = uint16(b.Position)
			if b.Look != 0 {
				lc, lok := wearable(byID[b.Look], b.Position)
				if !c || lc || !lok || used[b.Look] {
					return st, fmt.Errorf("preset appearance missing")
				}
				used[b.Look] = true
				looks[b.Main] = b.Look
			}
		}
		occupied := map[uint16]bool{}
		moves := map[int64]struct {
			space byte
			slot  uint16
		}{}
		for _, it := range items {
			if it.Space == 1 {
				if _, chosen := desired[it.ID]; !chosen {
					occupied[it.Slot] = true
				}
			}
		}
		affected := map[int64]bool{}
		for _, it := range items {
			if it.Space != 3 || it.Slot >= 12 {
				continue
			}
			if _, _, ok := classify(it.Template); !ok {
				return st, fmt.Errorf("unknown worn avatar")
			}
			affected[it.ID] = true
			if _, chosen := desired[it.ID]; chosen {
				continue
			}
			free := uint16(0)
			for free < 120 && occupied[free] {
				free++
			}
			if free >= 120 {
				return st, fmt.Errorf("avatar bag full")
			}
			occupied[free] = true
			moves[it.ID] = struct {
				space byte
				slot  uint16
			}{1, free}
		}
		for id, pos := range desired {
			affected[id] = true
			it := byID[id]
			if it.Space != 3 || it.Slot != pos {
				moves[id] = struct {
					space byte
					slot  uint16
				}{3, pos}
			}
		}
		for b, l := range links {
			if affected[b] {
				continue
			}
			if used[l] {
				return st, fmt.Errorf("look assigned to unrelated clone")
			}
		}
		// The temporary address uses the instance ID to avoid collisions between
		// moving rows; no transient state escapes this transaction.
		for id := range moves {
			if _, e = tx.ExecContext(ctx, "UPDATE items SET space=255,slot=? WHERE character_id=? AND id=?", -id, role, id); e != nil {
				return st, e
			}
		}
		for id, d := range moves {
			if _, e = tx.ExecContext(ctx, "UPDATE items SET space=?,slot=? WHERE character_id=? AND id=?", d.space, d.slot, role, id); e != nil {
				return st, e
			}
			if len(byID[id].State) == 212 {
				raw := append([]byte(nil), byID[id].State...)
				binary.LittleEndian.PutUint16(raw, d.slot)
				if _, e = tx.ExecContext(ctx, "UPDATE item_growth SET state=? WHERE character_id=? AND item_id=?", raw, role, id); e != nil {
					return st, e
				}
			}
		}
		for id := range affected {
			if e = saveAvatarRelation(ctx, tx, role, id, looks[id]); e != nil {
				return st, e
			}
		}
		st.Active = req.Page
		if preview != nil {
			updated, e := inventoryItems(ctx, tx, role)
			if e != nil {
				return st, e
			}
			if e = preview(updated); e != nil {
				return st, e
			}
		}
	default:
		return st, fmt.Errorf("unknown preset operation")
	}
	raw, e := json.Marshal(st)
	if e != nil {
		return st, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_presets_567 VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET state=excluded.state", role, raw); e != nil {
		return st, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_preset_receipts_567 VALUES(?,?,?)", role, key, digest[:]); e != nil {
		return st, e
	}
	return st, tx.Commit()
}

// Preserve the original legacy socket block in the optional display packet;
// V7 account emblem board is independent and is not reconstructed here.
func (s *Store) AvatarPresetSockets567(ctx context.Context, role int64) (map[int64][]byte, error) {
	out := map[int64][]byte{}
	var has bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character_item')").Scan(&has); e != nil || !has {
		return out, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT i.id,l.sockets FROM items i JOIN legacy_character_item l ON l.instance_id=i.id AND l.character_id=i.character_id AND l.item_id=i.template WHERE i.character_id=? AND i.origin LIKE 'csharp-migration:%' AND (i.space=1 OR i.space=3 AND i.slot<12)", role)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var b []byte
		if e = rows.Scan(&id, &b); e != nil {
			return nil, e
		}
		if len(b) != 0 && len(b) != 30 {
			return nil, fmt.Errorf("unknown avatar socket extent")
		}
		out[id] = b
	}
	return out, rows.Err()
}
