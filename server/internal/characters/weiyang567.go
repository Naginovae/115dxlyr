package characters

import (
	"bytes"
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"time"
)

// RestoreWeiyangCompasses567 only restores original full instance records.
// New compass generation, ordinary stack relocation and run consumption need
// verified affix/population handling; no zeroed replacement is created here.
func (s *Store) RestoreWeiyangCompasses567(ctx context.Context, role int64, c *catalog.WeiyangCatalog567) (int, error) {
	if c == nil {
		return 0, fmt.Errorf("weiyang catalog required")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	var exists bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%')`, role).Scan(&exists); e != nil || !exists {
		return 0, fmt.Errorf("invalid role %d: %v", role, e)
	}
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migration_compass_receipts(original_id INTEGER PRIMARY KEY, character_id INTEGER NOT NULL,item_id INTEGER NOT NULL)`); e != nil {
		return 0, e
	}
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='migration_item_map')`).Scan(&exists); e != nil {
		return 0, e
	}
	if !exists {
		return 0, tx.Commit()
	}
	rows, e := tx.QueryContext(ctx, `SELECT original_id,template,slot,quantity,raw_state FROM migration_item_map WHERE character_id=? AND space=48 AND disposition='pending_container' AND NOT EXISTS(SELECT 1 FROM migration_compass_receipts r WHERE r.original_id=migration_item_map.original_id) ORDER BY original_id`, role)
	if e != nil {
		return 0, e
	}
	type original struct {
		id       int64
		template uint32
		slot     uint16
		quantity uint32
		state    []byte
	}
	var entries []original
	for rows.Next() {
		var v original
		if e = rows.Scan(&v.id, &v.template, &v.slot, &v.quantity, &v.state); e != nil {
			rows.Close()
			return 0, e
		}
		entries = append(entries, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, e
	}
	n := 0
	for _, v := range entries {
		if _, ok := c.Routes[v.template]; !ok || v.quantity != 1 || len(v.state) != 212 || binary.LittleEndian.Uint32(v.state[2:]) != v.template {
			return 0, fmt.Errorf("invalid migrated compass %d", v.id)
		}
		origin := fmt.Sprintf("csharp-migration:%d", v.id)
		var id, owner int64
		var template uint32
		var space byte
		e = tx.QueryRowContext(ctx, `SELECT id,character_id,template,space FROM items WHERE origin=?`, origin).Scan(&id, &owner, &template, &space)
		if e == nil {
			if owner != role || template != v.template || space != 48 {
				return 0, fmt.Errorf("compass receipt identity mismatch")
			}
		}
		if e == sql.ErrNoRows {
			slot := v.slot
			var occupied bool
			if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=48 AND slot=?)`, role, slot).Scan(&occupied); e != nil {
				return 0, e
			}
			if occupied || slot >= catalog.WeiyangCompassCapacity {
				for slot = 0; slot < catalog.WeiyangCompassCapacity; slot++ {
					if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=48 AND slot=?)`, role, slot).Scan(&occupied); e != nil {
						return 0, e
					}
					if !occupied {
						break
					}
				}
			}
			if slot >= catalog.WeiyangCompassCapacity {
				return 0, fmt.Errorf("compass inventory full")
			}
			if e = tx.QueryRowContext(ctx, `INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,48,?,?,?,?) RETURNING id`, role, slot, v.template, binary.LittleEndian.Uint16(v.state[11:]), origin).Scan(&id); e != nil {
				return 0, e
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?)`, id, role, v.state, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
				return 0, e
			}
			n++
		} else if e != nil {
			return 0, e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO migration_compass_receipts VALUES(?,?,?)`, v.id, role, id); e != nil {
			return 0, e
		}
	}
	if e = tx.Commit(); e != nil {
		return 0, e
	}
	return n, nil
}

// InspectWeiyangCompass567 is an ownership-bound, non-mutating preview.
// A caller must independently establish a current legal dungeon session and
// validate population, odd power and costs before any consumption.
func (s *Store) InspectWeiyangCompass567(ctx context.Context, role int64, slot uint16, c *catalog.WeiyangCatalog567) (Item, catalog.WeiyangCompassRoute567, error) {
	var it Item
	var route catalog.WeiyangCompassRoute567
	if c == nil || slot >= catalog.WeiyangCompassCapacity {
		return it, route, fmt.Errorf("invalid compass address")
	}
	it.Space = 48
	it.Slot = slot
	var lvl uint32
	e := s.db.QueryRowContext(ctx, `SELECT i.id,i.template,i.durability,g.state,ch.level FROM items i JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id JOIN characters ch ON ch.id=i.character_id WHERE i.character_id=? AND i.space=48 AND i.slot=? AND ch.account<>'' AND ch.account NOT LIKE 'deleted:%'`, role, slot).Scan(&it.ID, &it.Template, &it.Durability, &it.State, &lvl)
	if e != nil {
		return Item{}, route, e
	}
	route, ok := c.Routes[it.Template]
	if !ok || len(it.State) != 212 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template || lvl < route.MinimumLevel {
		return Item{}, route, fmt.Errorf("invalid compass instance or level")
	}
	return it, route, nil
}

// WeiyangSoloReceipt567 is the durable paid-entry reservation. It is not a
// completed dungeon, has no reward claim, and retains the consumed exact core.
type WeiyangSoloReceipt567 struct {
	Run               string
	Role, Compass     int64
	Template, Dungeon uint32
	State             []byte
	Spent             uint16
	Replayed          bool
}

// BeginWeiyangSolo567 is the atomic backend for a fully prepared and validated
// real scene. No current client route calls it yet: 56.7.15 gate/room/spawn
// messages must be verified first. Never call it for a preview or unknown run.
func (s *Store) BeginWeiyangSolo567(ctx context.Context, role int64, run string, selected Item, c *catalog.WeiyangCatalog567) (WeiyangSoloReceipt567, error) {
	var out WeiyangSoloReceipt567
	if role <= 0 || run == "" || len(run) > 128 || c == nil || selected.ID <= 0 || selected.Space != 48 || selected.Slot >= catalog.WeiyangCompassCapacity || len(selected.State) != 212 || binary.LittleEndian.Uint32(selected.State[2:]) != selected.Template {
		return out, fmt.Errorf("invalid prepared compass identity")
	}
	route, ok := c.Routes[selected.Template]
	if !ok || route.PartyLimit != 1 || route.MinimumFatigue == 0 || route.EntryFatigue < route.MinimumFatigue || route.EntryFatigue > 65535 || !route.DisableClearReward {
		return out, fmt.Errorf("unverified solo route")
	}
	if e := s.RefreshDailyFatigue(ctx, time.Now()); e != nil {
		return out, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS weiyang_solo_entries_567(run TEXT PRIMARY KEY,role INTEGER NOT NULL,compass INTEGER UNIQUE NOT NULL,template INTEGER NOT NULL,dungeon INTEGER NOT NULL,raw_state BLOB NOT NULL CHECK(length(raw_state)=212),spent INTEGER NOT NULL,status TEXT NOT NULL CHECK(status IN ('reserved','closed')))`); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS fatigue_events(event_key TEXT PRIMARY KEY,character_id INTEGER NOT NULL,amount INTEGER NOT NULL)`); e != nil {
		return out, e
	}
	var status string
	e = tx.QueryRowContext(ctx, `SELECT run,role,compass,template,dungeon,raw_state,spent,status FROM weiyang_solo_entries_567 WHERE run=? OR compass=?`, run, selected.ID).Scan(&out.Run, &out.Role, &out.Compass, &out.Template, &out.Dungeon, &out.State, &out.Spent, &status)
	if e == nil {
		if out.Run != run || out.Role != role || out.Compass != selected.ID || out.Template != selected.Template || out.Dungeon != route.Dungeon || !bytes.Equal(out.State, selected.State) || status != "reserved" {
			return WeiyangSoloReceipt567{}, fmt.Errorf("stale or conflicting entry receipt")
		}
		out.Replayed = true
		return out, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	var active bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM weiyang_solo_entries_567 WHERE role=? AND status='reserved')`, role).Scan(&active); e != nil {
		return out, e
	}
	if active {
		return out, fmt.Errorf("another weiyang run is active")
	}
	var actual Item
	var lvl uint32
	var used, limit uint16
	var profession byte
	e = tx.QueryRowContext(ctx, `SELECT i.id,i.template,i.durability,g.state,ch.level,ch.profession,ch.fatigue_used,ch.fatigue FROM items i JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id JOIN characters ch ON ch.id=i.character_id WHERE i.character_id=? AND i.space=48 AND i.slot=? AND ch.account<>'' AND ch.account NOT LIKE 'deleted:%'`, role, selected.Slot).Scan(&actual.ID, &actual.Template, &actual.Durability, &actual.State, &lvl, &profession, &used, &limit)
	if e != nil {
		return out, e
	}
	if actual.ID != selected.ID || actual.Template != selected.Template || !bytes.Equal(actual.State, selected.State) || lvl < route.MinimumLevel || used > limit || uint32(limit-used) < route.MinimumFatigue {
		return out, fmt.Errorf("compass changed, level or fatigue ineligible")
	}
	// Only genuine worn virtual jades belong to odd power; ordinary/bag/real
	// jade slots cannot inflate it. A malformed worn instance blocks charging.
	rows, e := tx.QueryContext(ctx, `SELECT i.slot,i.template,g.state FROM items i LEFT JOIN item_growth g ON g.item_id=i.id AND g.character_id=i.character_id WHERE i.character_id=? AND i.space=47 AND i.slot BETWEEN 201 AND 208 ORDER BY i.slot`, role)
	if e != nil {
		return out, e
	}
	var power uint32
	job := ""
	if s.oddJob != nil {
		job = s.oddJob(profession)
	}
	for rows.Next() {
		var slot uint16
		var template uint32
		var raw []byte
		if e = rows.Scan(&slot, &template, &raw); e != nil {
			rows.Close()
			return out, e
		}
		rule, ok := s.oddRule(template)
		if !ok || !rule.Fits(slot, byte(lvl), job) || len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != template {
			rows.Close()
			return out, fmt.Errorf("invalid mounted odd")
		}
		n, e := c.VirtualOddPower(raw, slot)
		if e != nil {
			rows.Close()
			return out, e
		}
		power += n
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if power < route.OddPower {
		return out, fmt.Errorf("odd power %d below %d", power, route.OddPower)
	}
	var options uint32
	for _, v := range actual.State[128:136] {
		if v != 0 {
			options++
		}
	}
	if options < route.Options {
		return out, fmt.Errorf("compass affixes not initialized")
	}
	spent := min(uint16(route.EntryFatigue), limit-used)
	if _, e = tx.ExecContext(ctx, `INSERT INTO weiyang_solo_entries_567 VALUES(?,?,?,?,?,?,?,'reserved')`, run, role, actual.ID, actual.Template, route.Dungeon, actual.State, spent); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM item_growth WHERE item_id=? AND character_id=?`, actual.ID, role); e != nil {
		return out, e
	}
	res, e := tx.ExecContext(ctx, `DELETE FROM items WHERE id=? AND character_id=? AND space=48 AND slot=?`, actual.ID, role, selected.Slot)
	if e != nil {
		return out, e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return out, fmt.Errorf("compass moved during entry")
	}
	if _, e = tx.ExecContext(ctx, `UPDATE characters SET fatigue_used=? WHERE id=?`, used+spent, role); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO fatigue_events VALUES(?,?,?)`, fmt.Sprintf("weiyang-solo:%d:%s", role, run), role, spent); e != nil {
		return out, e
	}
	if e = s.grantCreatureExperienceTx(ctx, tx, role, spent); e != nil {
		return out, e
	}
	if e = tx.Commit(); e != nil {
		return out, e
	}
	return WeiyangSoloReceipt567{run, role, actual.ID, actual.Template, route.Dungeon, actual.State, spent, false}, nil
}
