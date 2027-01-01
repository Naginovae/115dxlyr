package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
)

const Pet567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
const PetFood567 uint32 = 24
const PetRename567 uint32 = 25

//go:embed pet567_eggs.json
var petEggSource567 []byte

type petEgg567 struct {
	Egg, Output                            uint32
	Start, Max                             byte
	Name, EggHash, OutputHash, SpeciesHash string
}

var petEggs567 map[uint32]petEgg567
var petEnabled567 bool
var petCaps567 = map[uint32]byte{}

func init() {
	var rows []petEgg567
	if e := json.Unmarshal(petEggSource567, &rows); e != nil {
		panic(e)
	}
	petEggs567 = map[uint32]petEgg567{}
	for _, r := range rows {
		petEggs567[r.Egg] = r
	}
}
func PetEgg567(id uint32) bool         { _, ok := petEggs567[id]; return ok }
func PetEggOutput567(id uint32) uint32 { return petEggs567[id].Output }

// Enable source-verified outputs before accepting characters. The old
// whitelist remains unchanged until this explicit source-specific feature.
func EnablePet567(source string) error {
	if source != Pet567Source {
		return fmt.Errorf("pet source mismatch")
	}
	petEnabled567 = true
	for _, r := range petEggs567 {
		petCaps567[r.Output] = r.Max
		if _, ok := creatureTemplates[r.Output]; !ok {
			creatureTemplates[r.Output] = struct{ kind, name string }{"[creature]", r.Name}
		}
	}
	return nil
}
func pet567Schema(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS creature_fraction567(item_id INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,fraction INTEGER NOT NULL CHECK(fraction BETWEEN -359 AND 359))`,
		`CREATE TABLE IF NOT EXISTS creature_clock567(character_id INTEGER PRIMARY KEY,session TEXT NOT NULL,last_seconds INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS creature_food_cooldown567(character_id INTEGER NOT NULL,template INTEGER NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(character_id,template))`,
		`CREATE TABLE IF NOT EXISTS creature_migration567(id INTEGER PRIMARY KEY)`,
	} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return nil
}
func petOwn567(ctx context.Context, tx *sql.Tx, role int64) error {
	var ok bool
	e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account='local-stage1')", role).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return fmt.Errorf("pet role not owned")
	}
	return nil
}
func petReplay567(ctx context.Context, tx *sql.Tx, role int64, key string, body []byte) ([]byte, bool, error) {
	if key == "" || len(body) == 0 {
		return nil, false, fmt.Errorf("invalid pet receipt")
	}
	h := sha256.Sum256(body)
	var saved, resp []byte
	e := tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&saved, &resp)
	if e == sql.ErrNoRows {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if !bytes.Equal(saved, h[:]) {
		return nil, false, fmt.Errorf("pet replay mismatch")
	}
	return resp, true, nil
}
func petSave567(ctx context.Context, tx *sql.Tx, role int64, key string, body, resp []byte) error {
	h := sha256.Sum256(body)
	_, e := tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", role, key, h[:], resp, time.Now().UTC().Format(time.RFC3339Nano))
	return e
}

// Preserve stable item ID and all raw attributes; only replace template and
// initialize native creature state according to the real output species.
func (s *Store) HatchPet567(ctx context.Context, role int64, slot uint16, key string, body []byte) ([]byte, error) {
	return s.hatchPet567(ctx, role, slot, key, body, nil)
}
func (s *Store) HatchEquipPet567(ctx context.Context, role int64, m BagMove, key string, body []byte) ([]byte, error) {
	if m.FromSpace != 7 || m.ToSpace != 3 || m.ToSlot != 26 || m.Amount > 1 || !PetEgg567(m.FromID) {
		return nil, fmt.Errorf("invalid hatch equip route")
	}
	return s.hatchPet567(ctx, role, m.FromSlot, key, body, &m)
}
func (s *Store) hatchPet567(ctx context.Context, role int64, slot uint16, key string, body []byte, equip *BagMove) ([]byte, error) {
	if slot > 319 {
		return nil, fmt.Errorf("invalid egg slot")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = petOwn567(ctx, tx, role); e != nil {
		return nil, e
	}
	if resp, ok, e := petReplay567(ctx, tx, role, key, body); ok || e != nil {
		return resp, e
	}
	var id int64
	var tid uint32
	var state []byte
	var existing bool
	e = tx.QueryRowContext(ctx, `SELECT i.id,i.template,g.state,EXISTS(SELECT 1 FROM item_creature c WHERE c.item_id=i.id) FROM items i JOIN item_growth g ON i.id=g.item_id AND i.character_id=g.character_id WHERE i.character_id=? AND i.space=7 AND i.slot=?`, role, slot).Scan(&id, &tid, &state, &existing)
	if e != nil {
		return nil, e
	}
	r, ok := petEggs567[tid]
	if !ok || existing || len(state) != 212 || binary.LittleEndian.Uint32(state[2:]) != tid {
		return nil, fmt.Errorf("not an intact verified egg")
	}
	if equip != nil {
		if equip.FromID != tid {
			return nil, fmt.Errorf("stale egg source")
		}
		var destID int64
		var destTemplate uint32
		var hatched bool
		err := tx.QueryRowContext(ctx, `SELECT i.id,i.template,EXISTS(SELECT 1 FROM item_creature p WHERE p.item_id=i.id) FROM items i WHERE i.character_id=? AND i.space=3 AND i.slot=26`, role).Scan(&destID, &destTemplate, &hatched)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if destTemplate != equip.ToID || err == nil && !hatched {
			return nil, fmt.Errorf("stale worn pet")
		}
		if err == nil {
			if _, e = tx.ExecContext(ctx, "UPDATE items SET space=255,slot=32767 WHERE id=? AND character_id=?", destID, role); e != nil {
				return nil, e
			}
		}
		if _, e = tx.ExecContext(ctx, "UPDATE items SET space=3,slot=26 WHERE id=? AND character_id=?", id, role); e != nil {
			return nil, e
		}
		if destID != 0 {
			if _, e = tx.ExecContext(ctx, "UPDATE items SET space=7,slot=? WHERE id=? AND character_id=?", slot, destID, role); e != nil {
				return nil, e
			}
		}
	}
	levels := s.creatureThresholds.Load()
	if levels == nil {
		return nil, fmt.Errorf("missing native pet growth table")
	}
	var xp uint32
	if r.Start > 1 {
		xp = levels[r.Start-2]
	}
	binary.LittleEndian.PutUint32(state[2:], r.Output)
	if _, e = tx.ExecContext(ctx, "UPDATE items SET template=? WHERE id=? AND character_id=?", r.Output, id, role); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE item_growth SET state=? WHERE item_id=? AND character_id=?", state, id, role); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_creature(item_id,name,experience,level) VALUES(?,?,?,?)", id, r.Name, xp, r.Start); e != nil {
		return nil, e
	}
	resp := []byte{1}
	if e = petSave567(ctx, tx, role, key, body, resp); e != nil {
		return nil, e
	}
	return resp, tx.Commit()
}

// Food and rename cards retain their original 212-byte state in pet bag.
func consumePet567(ctx context.Context, tx *sql.Tx, role int64, slot uint16, template uint32) error {
	var id int64
	var st []byte
	e := tx.QueryRowContext(ctx, `SELECT i.id,g.state FROM items i JOIN item_growth g ON i.id=g.item_id AND i.character_id=g.character_id WHERE i.character_id=? AND i.space=7 AND i.slot=? AND i.template=?`, role, slot, template).Scan(&id, &st)
	if e != nil {
		return e
	}
	if len(st) != 212 || binary.LittleEndian.Uint32(st[2:]) != template {
		return fmt.Errorf("invalid pet consumable state")
	}
	qty := binary.LittleEndian.Uint32(st[6:])
	if qty == 0 {
		return fmt.Errorf("empty pet consumable")
	}
	if qty == 1 {
		if _, e = tx.ExecContext(ctx, "DELETE FROM item_growth WHERE item_id=? AND character_id=?", id, role); e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND character_id=?", id, role)
		return e
	}
	binary.LittleEndian.PutUint32(st[6:], qty-1)
	_, e = tx.ExecContext(ctx, "UPDATE item_growth SET state=? WHERE item_id=? AND character_id=?", st, id, role)
	return e
}
func (s *Store) UsePetConsumable567(ctx context.Context, role int64, slot uint16, template uint32, rawName []byte, key string, body, resp []byte, now time.Time) ([]byte, error) {
	if slot < 376 || slot > 431 || (template != PetFood567 && template != PetRename567) {
		return nil, fmt.Errorf("invalid pet consumable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = petOwn567(ctx, tx, role); e != nil {
		return nil, e
	}
	if e = pet567Schema(ctx, tx); e != nil {
		return nil, e
	}
	if old, ok, e := petReplay567(ctx, tx, role, key, body); ok || e != nil {
		return old, e
	}
	var id int64
	var tid uint32
	var sat, level byte
	e = tx.QueryRowContext(ctx, `SELECT i.id,i.template,p.satiety,p.level FROM items i JOIN item_creature p ON i.id=p.item_id WHERE i.character_id=? AND i.space=3 AND i.slot=26`, role).Scan(&id, &tid, &sat, &level)
	if e != nil {
		return nil, e
	}
	if level < 1 {
		return nil, fmt.Errorf("pet level")
	}
	var until int64
	e = tx.QueryRowContext(ctx, "SELECT until_ms FROM creature_food_cooldown567 WHERE character_id=? AND template=?", role, template).Scan(&until)
	if e != nil && e != sql.ErrNoRows {
		return nil, e
	}
	if until > now.UnixMilli() {
		return nil, fmt.Errorf("pet cooldown")
	}
	if template == PetFood567 {
		if sat >= 100 || len(rawName) != 0 {
			return nil, fmt.Errorf("pet not hungry")
		}
		if _, e = tx.ExecContext(ctx, "UPDATE item_creature SET satiety=100 WHERE item_id=?", id); e != nil {
			return nil, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO creature_fraction567 VALUES(?,0) ON CONFLICT(item_id) DO UPDATE SET fraction=0", id); e != nil {
			return nil, e
		}
	} else {
		if len(rawName) < 1 || len(rawName) > 19 || bytes.IndexByte(rawName, 0) >= 0 {
			return nil, fmt.Errorf("invalid pet name")
		}
		name, e := decodeName(rawName)
		if e != nil {
			return nil, e
		}
		if strings.IndexFunc(name, func(c rune) bool { return unicode.IsSpace(c) || strings.ContainsRune("\"%'<>\\|", c) }) >= 0 {
			return nil, fmt.Errorf("invalid pet name")
		}
		if name == "没有名字" {
			name = creatureTemplates[tid].name
			if name == "" {
				return nil, fmt.Errorf("missing source default name")
			}
		}
		if _, e = tx.ExecContext(ctx, "UPDATE item_creature SET name=? WHERE item_id=?", name, id); e != nil {
			return nil, e
		}
	}
	if e = consumePet567(ctx, tx, role, slot, template); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO creature_food_cooldown567 VALUES(?,?,?) ON CONFLICT(character_id,template) DO UPDATE SET until_ms=excluded.until_ms", role, template, now.UnixMilli()+10000); e != nil {
		return nil, e
	}
	if e = petSave567(ctx, tx, role, key, body, resp); e != nil {
		return nil, e
	}
	return resp, tx.Commit()
}

// Restore only source-owned previously pending pet-bag materials and fractions.
// The old clock's session key/timestamp is deliberately never resumed.
func (s *Store) RestorePet567(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = pet567Schema(ctx, tx); e != nil {
		return e
	}
	var has int
	e = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('legacy_item_creature','legacy_character_item','migration_item_map')").Scan(&has)
	if e != nil {
		return e
	}
	if has != 3 {
		return tx.Commit()
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO creature_fraction567(item_id,fraction) SELECT p.item_id,l.fraction FROM item_creature p JOIN items i ON i.id=p.item_id JOIN legacy_item_creature l ON l.instance_id=i.id AND l.creature_key=p.creature_key AND l.item_id=i.template WHERE l.fraction BETWEEN -359 AND 359 ON CONFLICT(item_id) DO NOTHING`); e != nil {
		return e
	}
	rows, e := tx.QueryContext(ctx, `SELECT m.original_id,m.character_id,m.template,m.slot,m.raw_state FROM migration_item_map m JOIN legacy_character_item l ON l.instance_id=m.original_id AND l.character_id=m.character_id AND l.item_id=m.template AND l.space=m.space AND l.slot=m.slot AND l.state=m.raw_state JOIN characters c ON c.id=m.character_id AND c.account='local-stage1' WHERE m.space=7 AND m.slot BETWEEN 376 AND 431 AND m.template IN (24,25) AND m.disposition='pending_container' AND length(l.sockets)=0 AND length(l.auxiliary)=0 AND length(l.fusion)=0 AND NOT EXISTS(SELECT 1 FROM creature_migration567 WHERE id=m.original_id)`)
	if e != nil {
		return e
	}
	type row struct {
		id, role int64
		tid      uint32
		slot     uint16
		raw      []byte
	}
	var found []row
	for rows.Next() {
		var x row
		if e = rows.Scan(&x.id, &x.role, &x.tid, &x.slot, &x.raw); e != nil {
			rows.Close()
			return e
		}
		found = append(found, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, x := range found {
		if len(x.raw) != 212 || binary.LittleEndian.Uint16(x.raw) != x.slot || binary.LittleEndian.Uint32(x.raw[2:]) != x.tid || binary.LittleEndian.Uint32(x.raw[6:]) == 0 {
			return fmt.Errorf("invalid migrated pet consumable")
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES(?,?,7,?,?,?,?)", x.id, x.role, x.slot, x.tid, binary.LittleEndian.Uint16(x.raw[11:]), fmt.Sprintf("pet567:legacy:%d", x.id)); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth VALUES(?,?,?,?)", x.id, x.role, x.raw, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO creature_migration567 VALUES(?)", x.id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) BeginPetClock567(ctx context.Context, role int64, session string, now time.Time) error {
	if session == "" {
		return fmt.Errorf("empty clock session")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = petOwn567(ctx, tx, role); e != nil {
		return e
	}
	if e = pet567Schema(ctx, tx); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO creature_clock567 VALUES(?,?,?) ON CONFLICT(character_id) DO UPDATE SET session=excluded.session,last_seconds=excluded.last_seconds", role, session, now.Unix()); e != nil {
		return e
	}
	return tx.Commit()
}

// A single admitted online clock; superseded sessions cannot charge food or
// change hunger. Fractions are measured in 1/360 point and persist.
func (s *Store) AdvancePetClock567(ctx context.Context, role int64, session string, now time.Time, inDungeon bool) (bool, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	if e = petOwn567(ctx, tx, role); e != nil {
		return false, e
	}
	var before int64
	e = tx.QueryRowContext(ctx, "SELECT last_seconds FROM creature_clock567 WHERE character_id=? AND session=?", role, session).Scan(&before)
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	elapsed := now.Unix() - before
	if elapsed <= 0 {
		return false, nil
	}
	if elapsed > 86400 {
		return false, fmt.Errorf("invalid pet clock observation interval")
	}
	rows, e := tx.QueryContext(ctx, `SELECT i.id,p.satiety,coalesce(f.fraction,0),i.space=3 AND i.slot=26 FROM items i JOIN item_creature p ON p.item_id=i.id LEFT JOIN creature_fraction567 f ON f.item_id=i.id WHERE i.character_id=? AND i.space IN (3,7)`, role)
	if e != nil {
		return false, e
	}
	type pet struct {
		id, points, fraction int64
		worn                 bool
	}
	var pets []pet
	for rows.Next() {
		var x pet
		if e = rows.Scan(&x.id, &x.points, &x.fraction, &x.worn); e != nil {
			rows.Close()
			return false, e
		}
		pets = append(pets, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return false, e
	}
	changed := false
	for _, x := range pets {
		points, fraction, remain := x.points, x.fraction, elapsed
		rate := int64(1)
		if x.worn && inDungeon {
			rate = -6
		}
		apply := func(seconds int64) {
			v := fraction + rate*seconds
			points += v / 360
			fraction = v % 360
			if points < 0 || points == 0 && fraction < 0 {
				points, fraction = 0, 0
			}
			if points > 100 || points == 100 && fraction > 0 {
				points, fraction = 100, 0
			}
		}
		for {
			if x.worn && points <= 10 {
				var slot uint16
				err := tx.QueryRowContext(ctx, `SELECT i.slot FROM items i JOIN item_growth g ON i.id=g.item_id AND i.character_id=g.character_id WHERE i.character_id=? AND i.space=7 AND i.slot BETWEEN 376 AND 431 AND i.template=24 ORDER BY i.slot LIMIT 1`, role).Scan(&slot)
				if err != nil && err != sql.ErrNoRows {
					return false, err
				}
				if err == nil {
					if err = consumePet567(ctx, tx, role, slot, PetFood567); err != nil {
						return false, err
					}
					points, fraction = 100, 0
					changed = true
					continue
				}
			}
			if rate >= 0 || !x.worn || points <= 10 {
				break
			}
			need := ((points-10)*360 + fraction + 5) / 6
			if need > remain || need <= 0 {
				break
			}
			var food bool
			if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=7 AND slot BETWEEN 376 AND 431 AND template=24)", role).Scan(&food); e != nil {
				return false, e
			}
			if !food {
				break
			}
			apply(need)
			remain -= need
		}
		apply(remain)
		changed = changed || points != x.points
		if _, e = tx.ExecContext(ctx, "UPDATE item_creature SET satiety=? WHERE item_id=?", points, x.id); e != nil {
			return false, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO creature_fraction567 VALUES(?,?) ON CONFLICT(item_id) DO UPDATE SET fraction=excluded.fraction", x.id, fraction); e != nil {
			return false, e
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE creature_clock567 SET last_seconds=? WHERE character_id=? AND session=?", now.Unix(), role, session); e != nil {
		return false, e
	}
	return changed, tx.Commit()
}
