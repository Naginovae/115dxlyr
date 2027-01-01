package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"
)

type ArbitratorProgress567 struct {
	Gauge, Safety uint32
	Revision      uint64
}
type ArbitratorGround567 struct {
	Template, Count, StackLimit uint32
	Kind                        string
	Equipment                   bool
	Durability                  uint16
	State                       [212]byte
}
type ArbitratorEntry567 struct {
	Receipt       DungeonEntryReceipt
	Before, After ArbitratorProgress567
	Rewards       []ArbitratorGround567
	Preview       byte
}

func arbSchema567(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{`CREATE TABLE IF NOT EXISTS arbitrator_progress567(character_id INTEGER PRIMARY KEY,gauge INTEGER NOT NULL CHECK(gauge BETWEEN 0 AND 200),safety INTEGER NOT NULL CHECK(safety BETWEEN 0 AND 1000000),revision INTEGER NOT NULL)`, `CREATE TABLE IF NOT EXISTS arbitrator_runs567(character_id INTEGER NOT NULL,run TEXT NOT NULL,maze INTEGER NOT NULL,difficulty INTEGER NOT NULL,receipt TEXT NOT NULL,state INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(character_id,run))`, `CREATE UNIQUE INDEX IF NOT EXISTS arbitrator_active567 ON arbitrator_runs567(character_id) WHERE state=0`, `CREATE TABLE IF NOT EXISTS arbitrator_ground567(character_id INTEGER NOT NULL,run TEXT NOT NULL,object INTEGER NOT NULL,payload TEXT NOT NULL,claimed INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(character_id,run,object))`, `CREATE TABLE IF NOT EXISTS fatigue_events(event_key TEXT PRIMARY KEY,character_id INTEGER NOT NULL,amount INTEGER NOT NULL)`} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return nil
}
func arbProgress567(ctx context.Context, tx *sql.Tx, role int64) (ArbitratorProgress567, error) {
	var p ArbitratorProgress567
	e := tx.QueryRowContext(ctx, "SELECT gauge,safety,revision FROM arbitrator_progress567 WHERE character_id=?", role).Scan(&p.Gauge, &p.Safety, &p.Revision)
	if e == sql.ErrNoRows {
		return p, nil
	}
	return p, e
}
func (s *Store) ArbitratorProgress567(ctx context.Context, role int64) (ArbitratorProgress567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return ArbitratorProgress567{}, e
	}
	defer tx.Rollback()
	if e = arbSchema567(ctx, tx); e != nil {
		return ArbitratorProgress567{}, e
	}
	p, e := arbProgress567(ctx, tx, role)
	if e != nil {
		return p, e
	}
	return p, tx.Commit()
}

// Old user's explicit local policy (2026-10-04), not official odds. Exact
// current PVF pool weights and fixed option codes; legacy 105 level 72..75
// experience curve from current randomoptionleveldesign.etc.
func arbRoll567(r *catalog.Arbitrator567, before ArbitratorProgress567) (ArbitratorEntry567, error) {
	out := ArbitratorEntry567{Before: before, After: before, Preview: 17}
	if r == nil || len(r.GaugeGains) != 4 || r.LocalEquipmentPercent != 10 || r.LocalMaterialPercent != 10 {
		return out, fmt.Errorf("invalid arb local policy")
	}
	choose := func(equip, epic bool) (ArbitratorGround567, error) {
		var candidates []catalog.ArbitratorReward567
		var total uint64
		for _, x := range r.Rewards {
			if x.Weight == 0 || equip == x.Stackable || epic && x.Rarity != 4 {
				continue
			}
			total += uint64(x.Weight)
			candidates = append(candidates, x)
		}
		if total == 0 {
			return ArbitratorGround567{}, fmt.Errorf("empty arb reward pool")
		}
		ticket := rand.Uint64N(total)
		var c catalog.ArbitratorReward567
		for _, x := range candidates {
			if ticket < uint64(x.Weight) {
				c = x
				break
			}
			ticket -= uint64(x.Weight)
		}
		if c.Item == 0 {
			return ArbitratorGround567{}, fmt.Errorf("missing arb roll")
		}
		a := ArbitratorGround567{Template: c.Item, Count: 1, StackLimit: c.StackLimit, Kind: c.Kind, Equipment: !c.Stackable, Durability: c.Durability}
		binary.LittleEndian.PutUint32(a.State[2:], a.Template)
		binary.LittleEndian.PutUint16(a.State[11:], a.Durability)
		if !a.Equipment {
			if _, _, ok := StackableSlotRange(a.Kind); !ok {
				return a, fmt.Errorf("unsupported arb material %d", a.Template)
			}
			binary.LittleEndian.PutUint32(a.State[6:], 1)
		} else {
			if c.Growth {
				if c.Level != 105 {
					return a, fmt.Errorf("unsupported arb growth level")
				}
				for i, id := range c.Options {
					if id == 0 {
						return a, fmt.Errorf("unverified fixed arb option")
					}
					binary.LittleEndian.PutUint16(a.State[154+2*i:], id)
				}
				xp := [4]uint64{368602, 468125, 594519, 755039}
				binary.LittleEndian.PutUint64(a.State[167:], xp[rand.IntN(len(xp))])
			}
			if c.Rarity == 4 {
				out.Preview = 18
			}
		}
		return a, nil
	}
	pity := before.Gauge >= r.GaugeGuide
	if pity || rand.Uint32N(100) < r.LocalEquipmentPercent {
		a, e := choose(true, pity)
		if e != nil {
			return out, e
		}
		out.Rewards = append(out.Rewards, a)
		if pity {
			out.After.Gauge -= r.GaugeGuide
		}
	}
	if rand.Uint32N(100) < r.LocalMaterialPercent {
		a, e := choose(false, false)
		if e != nil {
			return out, e
		}
		out.Rewards = append(out.Rewards, a)
	}
	// Current effective custom safety recipes remain unresolved by V7. Preserve
	// the fully balanced meter, never debit or substitute ordinary equipment.
	out.After.Gauge = min(r.GaugeMax, out.After.Gauge+r.GaugeGains[rand.IntN(len(r.GaugeGains))])
	out.After.Safety = min(r.SafetyMax, out.After.Safety+r.SafetyMinGain+rand.Uint32N(r.SafetyMaxGain-r.SafetyMinGain+1))
	out.After.Revision++
	return out, nil
}

// Select one actual ticket first, or interchangeable actual stones. Begin,
// freeze reward, debit ticket/materials/fatigue, and save run in one transaction.
func (s *Store) BeginArbitrator567(ctx context.Context, role int64, run string, maze, difficulty byte, r *catalog.Arbitrator567) (ArbitratorEntry567, error) {
	var out ArbitratorEntry567
	if role <= 0 || run == "" || maze > 3 || difficulty > 1 || r == nil {
		return out, fmt.Errorf("bad arb admission")
	}
	if e := s.RefreshDailyFatigue(ctx, time.Now()); e != nil {
		return out, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = arbSchema567(ctx, tx); e != nil {
		return out, e
	}
	var old string
	var oldMaze, oldDiff byte
	e = tx.QueryRowContext(ctx, "SELECT receipt,maze,difficulty FROM arbitrator_runs567 WHERE character_id=? AND run=?", role, run).Scan(&old, &oldMaze, &oldDiff)
	if e == nil {
		if maze != oldMaze || difficulty != oldDiff {
			return out, fmt.Errorf("arb replay changed route")
		}
		if e = json.Unmarshal([]byte(old), &out); e != nil {
			return out, e
		}
		out.Receipt.Charged = false
		out.Receipt.Items = nil
		return out, nil
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	var used, limit uint16
	e = tx.QueryRowContext(ctx, "SELECT fatigue_used,fatigue FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&used, &limit)
	if e != nil {
		return out, e
	}
	var quests bool
	e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM quests WHERE character_id=? AND quest_id=? AND source=? AND status='completed')", role, r.Quest, catalog.Arbitrator567Source).Scan(&quests)
	if e != nil {
		return out, e
	}
	if !quests {
		return out, fmt.Errorf("missing arbitrator quest 21237")
	}
	fee := uint16(r.Fatigue)
	var costs []DungeonEntryCost
	for _, p := range r.Passes {
		var n uint64
		e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=?", role, p.Item).Scan(&n)
		if e != nil {
			return out, e
		}
		if n > 0 {
			costs = []DungeonEntryCost{{Amount: 1, Alternatives: []DungeonEntryMaterial{{Template: p.Item}}}}
			if p.Free {
				fee = 0
			}
			break
		}
	}
	if len(costs) == 0 {
		var alternatives []DungeonEntryMaterial
		for _, id := range r.Stones {
			alternatives = append(alternatives, DungeonEntryMaterial{Template: id})
		}
		costs = []DungeonEntryCost{{Amount: r.StoneCost, Alternatives: alternatives}}
	}
	if fee > 0 && used >= limit {
		return out, &DungeonEntryDenied{Message: "仲裁者至少需要1点疲劳"}
	}
	p, e := arbProgress567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	out, e = arbRoll567(r, p)
	if e != nil {
		return out, e
	}
	items, e := planDungeonMaterials(ctx, tx, role, costs, true)
	if e != nil {
		return out, e
	}
	spent := uint16(0)
	if used < limit {
		spent = min(fee, limit-used)
	}
	if spent > 0 {
		if _, e = tx.ExecContext(ctx, "UPDATE characters SET fatigue_used=? WHERE id=?", used+spent, role); e != nil {
			return out, e
		}
		if e = s.grantCreatureExperienceTx(ctx, tx, role, spent); e != nil {
			return out, e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO fatigue_events VALUES(?,?,?)", fmt.Sprintf("arbitrator567:%d:%s", role, run), role, spent); e != nil {
		return out, e
	}
	out.Receipt = DungeonEntryReceipt{Used: used + spent, Limit: limit, Spent: spent, Charged: true, Items: items}
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO arbitrator_runs567(character_id,run,maze,difficulty,receipt) VALUES(?,?,?,?,?)", role, run, maze, difficulty, string(raw)); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// A verified final dummy death commits the frozen roll and progress exactly
// once; no output or gauge consumption on ordinary abandonment/death.
func (s *Store) FinishArbitrator567(ctx context.Context, role int64, run string) (ArbitratorEntry567, error) {
	var out ArbitratorEntry567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	var raw string
	var state int
	e = tx.QueryRowContext(ctx, "SELECT receipt,state FROM arbitrator_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw, &state)
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal([]byte(raw), &out); e != nil {
		return out, e
	}
	if state == 1 {
		return out, nil
	}
	if state != 0 {
		return out, fmt.Errorf("arb run abandoned")
	}
	p, e := arbProgress567(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if p != out.Before {
		return out, fmt.Errorf("arb progress revision changed")
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO arbitrator_progress567 VALUES(?,?,?,?) ON CONFLICT(character_id) DO UPDATE SET gauge=excluded.gauge,safety=excluded.safety,revision=excluded.revision", role, out.After.Gauge, out.After.Safety, out.After.Revision); e != nil {
		return out, e
	}
	for i, a := range out.Rewards {
		b, e := json.Marshal(a)
		if e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO arbitrator_ground567(character_id,run,object,payload) VALUES(?,?,?,?)", role, run, 8192+i, string(b)); e != nil {
			return out, e
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE arbitrator_runs567 SET state=1 WHERE character_id=? AND run=? AND state=0", role, run); e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func (s *Store) AbandonArbitrator567(ctx context.Context, role int64, run string) error {
	_, e := s.db.ExecContext(ctx, "UPDATE arbitrator_runs567 SET state=2 WHERE character_id=? AND run=? AND state=0", role, run)
	return e
}

// Full 212-byte native equipment record retained by the same transaction as
// the claim. An interrupted bag delivery cannot consume the ground receipt.
func (s *Store) CollectArbitrator567(ctx context.Context, role int64, run string, object uint32) (Item, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Item{}, e
	}
	defer tx.Rollback()
	var raw string
	e = tx.QueryRowContext(ctx, "UPDATE arbitrator_ground567 SET claimed=1 WHERE character_id=? AND run=? AND object=? AND claimed=0 RETURNING payload", role, run, object).Scan(&raw)
	if e != nil {
		return Item{}, e
	}
	var a ArbitratorGround567
	if e = json.Unmarshal([]byte(raw), &a); e != nil {
		return Item{}, e
	}
	used, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return Item{}, e
	}
	var item Item
	if a.Equipment {
		item, e = placeEquipment(ctx, tx, role, a.Template, a.Durability, fmt.Sprintf("arb567:%d:%s:%d", role, run, object), used)
		if e != nil {
			return item, e
		}
		binary.LittleEndian.PutUint16(a.State[:], item.Slot)
		if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth VALUES(?,?,?,?)", item.ID, role, a.State[:], time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
			return item, e
		}
		item.State = a.State[:]
	} else {
		lo, hi, ok := StackableSlotRange(a.Kind)
		if !ok {
			return item, fmt.Errorf("invalid arb stack")
		}
		item, e = placeStackable(ctx, tx, role, a.Template, a.Count, a.StackLimit, lo, hi, used)
		if e != nil {
			return item, e
		}
	}
	return item, tx.Commit()
}
func (s *Store) RecoverArbitrator567(ctx context.Context, role int64) (int, error) {
	var has bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='arbitrator_ground567')").Scan(&has); e != nil || !has {
		return 0, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT run,object FROM arbitrator_ground567 WHERE character_id=? AND claimed=0 ORDER BY rowid", role)
	if e != nil {
		return 0, e
	}
	type receipt struct {
		run string
		obj uint32
	}
	var todo []receipt
	for rows.Next() {
		var x receipt
		if e = rows.Scan(&x.run, &x.obj); e != nil {
			rows.Close()
			return 0, e
		}
		todo = append(todo, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, e
	}
	n := 0
	for _, x := range todo {
		if _, e = s.CollectArbitrator567(ctx, role, x.run, x.obj); e != nil {
			break
		}
		n++
	}
	return n, nil
}
